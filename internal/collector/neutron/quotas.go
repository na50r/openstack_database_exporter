package neutron

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	"github.com/vexxhost/openstack_database_exporter/internal/config"
	neutrondb "github.com/vexxhost/openstack_database_exporter/internal/db/neutron"
	"github.com/vexxhost/openstack_database_exporter/internal/dynamic"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

// quotaResources is the ordered list of resource types to emit.
var quotaResources = []string{
	"floatingip",
	"network",
	"port",
	"rbac_policy",
	"router",
	"security_group",
	"security_group_rule",
	"subnet",
	"subnetpool",
}

var quotaAllDescs map[string]*util.Metric

func init() {
	quotaAllDescs = make(map[string]*util.Metric, len(quotaResources))
	for _, r := range quotaResources {
		quotaAllDescs[r] = util.NewMetric(
			"quota_"+r,
			Namespace,
			Subsystem,
			[]string{"tenant", "type"},
			nil,
		)
	}
}

type QuotaCollector struct {
	db              *sql.DB
	queries         *neutrondb.Queries
	logger          *slog.Logger
	projectResolver *project.Resolver
}

func NewQuotaCollector(db *sql.DB, logger *slog.Logger, projectResolver *project.Resolver) *QuotaCollector {
	return &QuotaCollector{
		db:      db,
		queries: neutrondb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "quotas",
		),
		projectResolver: projectResolver,
	}
}

func (c *QuotaCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range quotaAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *QuotaCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(quotaAllDescs)...) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	// Get explicit quota limits from DB

	var quotas *[]dynamic.NeutronQuota
	if !config.PConfig.DynamicQueries {
		quotaLimits, err := c.queries.GetQuotas(ctx)
		if err != nil {
			c.logger.Error("failed to query quotas", "error", err)
			return
		}
		_quotas := make([]dynamic.NeutronQuota, 0, len(quotaLimits))
		for _, q := range quotaLimits {
			quota := dynamic.NeutronQuota{}
			if q.ProjectID.Valid {
				quota.ProjectID = q.ProjectID.String
			}
			if q.Limit.Valid {
				quota.Limit = q.Limit.Int32
			}
			if q.Resource.Valid {
				quota.Resource = q.Resource.String
			}
			_quotas = append(_quotas, quota)
			quotas = &_quotas
		} 
	} else {
		_quotas, err := dynamic.GetNeutronQuotas(config.PConfig.Neutron.ConnectionString, c.projectResolver.AllProjectsIds())
		if err != nil {
			c.logger.Error("failed to quoery quotas", "error", err)
			return
		}
		c.logger.Debug("Dynmic Neutron Quotas", "size", len(_quotas))
		quotas = &_quotas
	}

	// Get resource counts per project
	resourceCounts, err := c.queries.GetResourceCountsByProject(ctx)
	if err != nil {
		c.logger.Error("failed to query resource counts", "error", err)
		return
	}

	// Build per-project quota limit map: project_id -> resource -> limit
	projectLimits := make(map[string]map[string]int32)
	for _, q := range *quotas {
		pid := q.ProjectID
		if _, ok := projectLimits[pid]; !ok {
			projectLimits[pid] = make(map[string]int32)
		}
		projectLimits[pid][q.Resource] = q.Limit
	}

	// Build per-project resource usage map: project_id -> resource -> count
	projectUsage := make(map[string]map[string]int64)
	for _, rc := range resourceCounts {
		pid := rc.ProjectID.String
		if _, ok := projectUsage[pid]; !ok {
			projectUsage[pid] = make(map[string]int64)
		}
		projectUsage[pid][rc.Resource] = rc.Cnt
	}

	// Collect all project IDs: union of DB projects and keystone projects
	allProjectIDs := make(map[string]string) // projectID -> projectName

	for pid := range projectLimits {
		name, _ := c.projectResolver.Resolve(pid)
		allProjectIDs[pid] = name
	}

	for pid, info := range c.projectResolver.AllProjects() {
		if _, exists := allProjectIDs[pid]; !exists {
			allProjectIDs[pid] = info.Name
		}
	}

	// Emit metrics for all projects
	neutronDefaultQuotas := config.PConfig.Neutron.GetNeutronDefaultQuotas()
	for projectID, projectName := range allProjectIDs {
		limits := projectLimits[projectID]
		usage := projectUsage[projectID]

		for _, resource := range quotaResources {
			desc := quotaAllDescs[resource]

			// Limit: explicit override or default
			limit := neutronDefaultQuotas[resource]
			if explicitLimit, ok := limits[resource]; ok {
				limit = explicitLimit
			}

			// Used: resource count or 0
			var used int64
			if usage != nil {
				used = usage[resource]
			}

			send(desc, prometheus.MustNewConstMetric(desc.Desc, prometheus.GaugeValue, float64(limit), projectName, "limit"))
			send(desc, prometheus.MustNewConstMetric(desc.Desc, prometheus.GaugeValue, 0, projectName, "reserved"))
			send(desc, prometheus.MustNewConstMetric(desc.Desc, prometheus.GaugeValue, float64(used), projectName, "used"))
		}
	}
}
