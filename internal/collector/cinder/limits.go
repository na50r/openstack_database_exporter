package cinder

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	"github.com/vexxhost/openstack_database_exporter/internal/config"
	cinderdb "github.com/vexxhost/openstack_database_exporter/internal/db/cinder"
	"github.com/vexxhost/openstack_database_exporter/internal/dynamic"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	limitsVolumeMaxGbDesc = util.NewMetric(
		"limits_volume_max_gb",
		Namespace,
		Subsystem,
		[]string{
			"tenant",
			"tenant_id",
		},
		nil,
	)

	limitsVolumeUsedGbDesc = util.NewMetric(
		"limits_volume_used_gb",
		Namespace,
		Subsystem,
		[]string{
			"tenant",
			"tenant_id",
		},
		nil,
	)

	limitsBackupMaxGbDesc = util.NewMetric(
		"limits_backup_max_gb",
		Namespace,
		Subsystem,
		[]string{
			"tenant",
			"tenant_id",
		},
		nil,
	)

	limitsBackupUsedGbDesc = util.NewMetric(
		"limits_backup_used_gb",
		Namespace,
		Subsystem,
		[]string{
			"tenant",
			"tenant_id",
		},
		nil,
	)

	volumeTypeQuotaGigabytesDesc = util.NewMetric(
		"volume_type_quota_gigabytes",
		Namespace,
		Subsystem,
		[]string{
			"tenant",
			"tenant_id",
			"volume_type",
		},
		nil,
	)

	volumeLimitsAllDescs = map[string]*util.Metric{
		limitsBackupMaxGbDesc.Key:        limitsBackupMaxGbDesc,
		limitsBackupUsedGbDesc.Key:       limitsBackupUsedGbDesc,
		limitsVolumeMaxGbDesc.Key:        limitsVolumeMaxGbDesc,
		limitsVolumeUsedGbDesc.Key:       limitsVolumeUsedGbDesc,
		volumeTypeQuotaGigabytesDesc.Key: volumeTypeQuotaGigabytesDesc,
	}
)

type projectQuotaInfo struct {
	volumeMaxGB  int32
	volumeUsedGB int32
	backupMaxGB  int32
	backupUsedGB int32
	hasVolume    bool
	hasBackup    bool
}

type LimitsCollector struct {
	db              *sql.DB
	queries         *cinderdb.Queries
	logger          *slog.Logger
	projectResolver *project.Resolver
}

type quotaKey struct {
	ProjectID string
	Resource  string
}

func NewLimitsCollector(db *sql.DB, logger *slog.Logger, projectResolver *project.Resolver) *LimitsCollector {
	return &LimitsCollector{
		db:      db,
		queries: cinderdb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "limits",
		),
		projectResolver: projectResolver,
	}
}

func (c *LimitsCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range volumeLimitsAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *LimitsCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(volumeLimitsAllDescs)...) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	var quotas *[]dynamic.CinderQuota
	if !config.PConfig.DynamicQueries {
		quotaLimits, err := c.queries.GetProjectQuotaLimits(ctx)
		if err != nil {
			c.logger.Error("failed to query quota limits", "error", err)
			return
		}
		_quotas := make([]dynamic.CinderQuota, 0, len(quotaLimits))
		for _, q := range quotaLimits {
			quota := dynamic.CinderQuota{
				Resource: q.Resource,
			}
			if q.ProjectID.Valid {
				quota.ProjectID = q.ProjectID.String
			}
			if q.HardLimit.Valid {
				quota.HardLimit = int64(q.HardLimit.Int32)
			}
			_quotas = append(_quotas, quota)
			quotas = &_quotas
		}
		c.logger.Debug("All quotas", "size", len(_quotas))

	} else {
		_quotas, err := dynamic.GetCinderQuotas(config.PConfig.Cinder.ConnectionString, c.projectResolver.AllProjectsIds())
		if err != nil {
			c.logger.Error("failed to query quota limits", "error", err)
			return
		}
		c.logger.Debug("Dynamic Cinder Quotas", "size", len(_quotas))
		quotas = &_quotas
	}

	// Get quota usages (in_use) from quota_usages table
	quotaUsages, err := c.queries.GetProjectQuotaUsages(ctx)
	if err != nil {
		c.logger.Error("failed to query quota usages", "error", err)
		return
	}

	// Get volume types for volume_type_quota_gigabytes
	volumeTypes, err := c.queries.GetVolumeTypes(ctx)
	if err != nil {
		c.logger.Error("failed to query volume types", "error", err)
		return
	}

	// Build per-project quota limits from quotas table
	projectQuotasSet := map[string]bool{}
	projectQuotas := make(map[string]*projectQuotaInfo)
	for _, quota := range *quotas {
		pid := quota.ProjectID
		projectQuotasSet[pid] = true
		if _, ok := projectQuotas[pid]; !ok {
			projectQuotas[pid] = &projectQuotaInfo{}
		}
		pq := projectQuotas[pid]

		switch quota.Resource {
		case "gigabytes":
			pq.volumeMaxGB = int32(quota.HardLimit)
			pq.hasVolume = true
		case "backup_gigabytes":
			pq.backupMaxGB = int32(quota.HardLimit)
			pq.hasBackup = true
		}
	}

	// Overlay usage data from quota_usages table
	for _, usage := range quotaUsages {
		pid := usage.ProjectID.String
		if _, ok := projectQuotas[pid]; !ok {
			projectQuotas[pid] = &projectQuotaInfo{}
		}
		pq := projectQuotas[pid]

		switch usage.Resource.String {
		case "gigabytes":
			pq.volumeUsedGB = usage.InUse
		case "backup_gigabytes":
			pq.backupUsedGB = usage.InUse
		}
	}

	// Build the full set of project IDs: union of DB projects and keystone projects
	allProjectIDs := make(map[string]string) // projectID -> projectName

	// Add projects from DB quotas (resolve name via keystone if available)
	// Add them only if dynamic queries is disabled, otherwise we solely rely on keystone
	if !config.PConfig.DynamicQueries {
		for pid := range projectQuotas {
			name, _ := c.projectResolver.Resolve(pid)
			allProjectIDs[pid] = name
		}
	}
	// Add projects from keystone that may not have explicit quotas
	for pid, info := range c.projectResolver.AllProjects() {
		allProjectIDs[pid] = info.Name
	}

	c.logger.Debug("stats",
		"projects", len(allProjectIDs),
		"volume_types", len(volumeTypes),
		"quotas", len(*quotas),
		"quota_usages", len(quotaUsages),
	)

	quotaLookup := make(map[quotaKey]int32, len(*quotas))
	for _, q := range *quotas {
		quotaLookup[quotaKey{
			ProjectID: q.ProjectID,
			Resource:  q.Resource,
		}] = int32(q.HardLimit)
	}

	// Emit metrics for all projects
	for projectID, projectName := range allProjectIDs {
		pq, hasExplicitQuota := projectQuotas[projectID]
		if !hasExplicitQuota {
			pq = &projectQuotaInfo{}
		}

		// Volume limits
		volumeMax := int32(config.PConfig.Cinder.DefaultGigabytesQuotas)
		if pq.hasVolume {
			volumeMax = pq.volumeMaxGB
		}
		send(limitsVolumeMaxGbDesc,
			prometheus.MustNewConstMetric(
				limitsVolumeMaxGbDesc.Desc,
				prometheus.GaugeValue,
				float64(volumeMax),
				projectName,
				projectID,
			))

		send(limitsVolumeUsedGbDesc,
			prometheus.MustNewConstMetric(
				limitsVolumeUsedGbDesc.Desc,
				prometheus.GaugeValue,
				float64(pq.volumeUsedGB),
				projectName,
				projectID,
			))

		// Backup limits (default 1000, 0 used)
		backupMax := int32(config.PConfig.Cinder.DefaultGigabytesQuotas)
		if pq.hasBackup {
			backupMax = pq.backupMaxGB
		}
		send(limitsBackupMaxGbDesc,
			prometheus.MustNewConstMetric(
				limitsBackupMaxGbDesc.Desc,
				prometheus.GaugeValue,
				float64(backupMax),
				projectName,
				projectID,
			))
		send(limitsBackupUsedGbDesc,
			prometheus.MustNewConstMetric(
				limitsBackupUsedGbDesc.Desc,
				prometheus.GaugeValue,
				float64(pq.backupUsedGB),
				projectName,
				projectID,
			))

		// Volume type quota gigabytes (default -1 per type)
		for _, vt := range volumeTypes {
			vtName := vt.Name.String
			// Check if there's an explicit per-type quota (e.g., "gigabytes_standard")
			perTypeResource := "gigabytes_" + vtName
			perTypeLimit := int32(-1) // default
			if limit, ok := quotaLookup[quotaKey{
				ProjectID: projectID,
				Resource:  perTypeResource,
			}]; ok {
				perTypeLimit = limit
			}

			send(volumeTypeQuotaGigabytesDesc,
				prometheus.MustNewConstMetric(
					volumeTypeQuotaGigabytesDesc.Desc,
					prometheus.GaugeValue,
					float64(perTypeLimit),
					projectName,
					projectID,
					vtName,
				))
		}
	}
}
