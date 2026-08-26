package nova

import (
	"context"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	"github.com/vexxhost/openstack_database_exporter/internal/config"
	"github.com/vexxhost/openstack_database_exporter/internal/db/nova"
	"github.com/vexxhost/openstack_database_exporter/internal/db/nova_api"
	"github.com/vexxhost/openstack_database_exporter/internal/db/placement"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

// LimitsCollector collects Nova limits metrics using placement as the
// authoritative source for quota usage (covers both DbQuotaDriver and
// UnifiedLimitsDriver).
type LimitsCollector struct {
	logger          *slog.Logger
	novaDB          *nova.Queries
	novaAPIDB       *nova_api.Queries
	placementDB     *placement.Queries
	projectResolver *project.Resolver
	limitsMetrics   map[string]*util.Metric
}

// NewLimitsCollector creates a new limits collector
func NewLimitsCollector(logger *slog.Logger, novaDB *nova.Queries, novaAPIDB *nova_api.Queries, placementDB *placement.Queries, projectResolver *project.Resolver) *LimitsCollector {
	return &LimitsCollector{
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "limits",
		),
		novaDB:          novaDB,
		novaAPIDB:       novaAPIDB,
		placementDB:     placementDB,
		projectResolver: projectResolver,
		limitsMetrics: map[string]*util.Metric{
			"limits_instances_max": util.NewMetric(
				"limits_instances_max",
				Namespace,
				Subsystem,
				[]string{"domain_id", "tenant", "tenant_id"},
				nil,
			),
			"limits_instances_used": util.NewMetric(
				"limits_instances_used",
				Namespace,
				Subsystem,
				[]string{"domain_id", "tenant", "tenant_id"},
				nil,
			),
			"limits_memory_max": util.NewMetric(
				"limits_memory_max",
				Namespace,
				Subsystem,
				[]string{"domain_id", "tenant", "tenant_id"},
				nil,
			),
			"limits_memory_used": util.NewMetric(
				"limits_memory_used",
				Namespace,
				Subsystem,
				[]string{"domain_id", "tenant", "tenant_id"},
				nil,
			),
			"limits_vcpus_max": util.NewMetric(
				"limits_vcpus_max",
				Namespace,
				Subsystem,
				[]string{"domain_id", "tenant", "tenant_id"},
				nil,
			),
			"limits_vcpus_used": util.NewMetric(
				"limits_vcpus_used",
				Namespace,
				Subsystem,
				[]string{"domain_id", "tenant", "tenant_id"},
				nil,
			),
		},
	}
}

// Describe implements the prometheus.Collector interface
func (c *LimitsCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, desc := range c.limitsMetrics {
		ch <- desc.Desc
	}
}

// Collect implements the prometheus.Collector interface
func (c *LimitsCollector) Collect(ch chan<- prometheus.Metric) error {
	return c.collectLimitsMetrics(ch)
}

func (c *LimitsCollector) collectLimitsMetrics(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(c.limitsMetrics)...) {
		return nil
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	// Get quotas (limits) from Nova API DB
	quotas, err := c.novaAPIDB.GetQuotas(ctx)
	if err != nil {
		return err
	}

	// Get default quota class overrides from DB (class_name = 'default')
	dbDefaults := make(map[string]float64)
	quotaClassDefaults, err := c.novaAPIDB.GetQuotaClassDefaults(ctx)
	if err != nil {
		c.logger.Error("Failed to get quota class defaults", "error", err)
	} else {
		for _, qc := range quotaClassDefaults {
			if qc.Resource.Valid {
				dbDefaults[qc.Resource.String] = float64(qc.HardLimit.Int32)
			}
		}
	}

	// Hardcoded Nova defaults (fallback when no DB default exists)
	hardcodedDefaults := config.PConfig.Nova.GetNovaDefaultLimits()

	// Merge: DB defaults override hardcoded defaults
	effectiveDefaults := make(map[string]float64)
	for k, v := range hardcodedDefaults {
		effectiveDefaults[k] = v
	}
	for k, v := range dbDefaults {
		effectiveDefaults[k] = v
	}

	// Build limits maps by project and resource
	limitsByProject := make(map[string]map[string]float64)
	projectHasQuota := make(map[string]map[string]bool)
	for _, quota := range quotas {
		projectID := quota.ProjectID.String
		resource := quota.Resource
		hardLimit := float64(quota.HardLimit.Int32)

		if limitsByProject[projectID] == nil {
			limitsByProject[projectID] = make(map[string]float64)
			projectHasQuota[projectID] = make(map[string]bool)
		}
		limitsByProject[projectID][resource] = hardLimit
		projectHasQuota[projectID][resource] = true
	}

	// Get usage from placement (authoritative source for quota usage)
	vcpusUsedByProject := make(map[string]float64)
	memoryUsedByProject := make(map[string]float64)
	instanceCountByProject := make(map[string]float64)

	if c.placementDB != nil {
		// Get resource allocations (VCPU, MEMORY_MB) from placement
		allocations, err := c.placementDB.GetAllocationsByProject(ctx)
		if err != nil {
			c.logger.Error("Failed to get allocations from placement", "error", err)
		} else {
			for _, alloc := range allocations {
				used := float64(alloc.Used)
				switch alloc.ResourceType.String {
				case "VCPU":
					vcpusUsedByProject[alloc.ProjectID] = used
				case "MEMORY_MB":
					memoryUsedByProject[alloc.ProjectID] = used
				}
			}
		}

		// Get instance count (consumer count) from placement
		consumerCounts, err := c.placementDB.GetConsumerCountByProject(ctx)
		if err != nil {
			c.logger.Error("Failed to get consumer count from placement", "error", err)
		} else {
			for _, cc := range consumerCounts {
				instanceCountByProject[cc.ProjectID] = float64(cc.InstanceCount)
			}
		}
	} else {
		c.logger.Warn("Placement database not configured, limits_*_used metrics will be 0")
	}

	// Iterate ALL projects from keystone — default quotas apply to every project
	allProjectInfos := c.projectResolver.AllProjects()

	for projectID, info := range allProjectInfos {
		tenantName := info.Name
		domainID := info.DomainID

		// Instances
		instancesMax := effectiveDefaults["instances"]
		if projectHasQuota[projectID] != nil && projectHasQuota[projectID]["instances"] {
			instancesMax = limitsByProject[projectID]["instances"]
		}

		send(c.limitsMetrics["limits_instances_max"],
			prometheus.MustNewConstMetric(
				c.limitsMetrics["limits_instances_max"].Desc,
				prometheus.GaugeValue,
				instancesMax,
				domainID, tenantName, projectID,
			))
		send(c.limitsMetrics["limits_instances_used"],
			prometheus.MustNewConstMetric(
				c.limitsMetrics["limits_instances_used"].Desc,
				prometheus.GaugeValue,
				instanceCountByProject[projectID],
				domainID, tenantName, projectID,
			))

		// Memory
		memoryMax := effectiveDefaults["ram"]
		if projectHasQuota[projectID] != nil && projectHasQuota[projectID]["ram"] {
			memoryMax = limitsByProject[projectID]["ram"]
		}

		send(c.limitsMetrics["limits_memory_max"],
			prometheus.MustNewConstMetric(
				c.limitsMetrics["limits_memory_max"].Desc,
				prometheus.GaugeValue,
				memoryMax,
				domainID, tenantName, projectID,
			))
		send(c.limitsMetrics["limits_memory_used"],
			prometheus.MustNewConstMetric(
				c.limitsMetrics["limits_memory_used"].Desc,
				prometheus.GaugeValue,
				memoryUsedByProject[projectID],
				domainID, tenantName, projectID,
			))

		// VCPUs
		vcpusMax := effectiveDefaults["cores"]
		if projectHasQuota[projectID] != nil && projectHasQuota[projectID]["cores"] {
			vcpusMax = limitsByProject[projectID]["cores"]
		}

		send(c.limitsMetrics["limits_vcpus_max"],
			prometheus.MustNewConstMetric(
				c.limitsMetrics["limits_vcpus_max"].Desc,
				prometheus.GaugeValue,
				vcpusMax,
				domainID, tenantName, projectID,
			))
		send(c.limitsMetrics["limits_vcpus_used"],
			prometheus.MustNewConstMetric(
				c.limitsMetrics["limits_vcpus_used"].Desc,
				prometheus.GaugeValue,
				vcpusUsedByProject[projectID],
				domainID, tenantName, projectID,
			))
	}

	return nil
}
