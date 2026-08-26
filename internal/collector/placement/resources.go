package placement

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	placementdb "github.com/vexxhost/openstack_database_exporter/internal/db/placement"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	placementUpDesc = util.NewMetric(
		"up",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	resourceTotalDesc = util.NewMetric(
		"resource_total",
		Namespace,
		Subsystem,
		[]string{
			"hostname",
			"resourcetype",
		},
		nil,
	)

	resourceAllocationRatioDesc = util.NewMetric(
		"resource_allocation_ratio",
		Namespace,
		Subsystem,
		[]string{
			"hostname",
			"resourcetype",
		},
		nil,
	)

	resourceReservedDesc = util.NewMetric(
		"resource_reserved",
		Namespace,
		Subsystem,
		[]string{
			"hostname",
			"resourcetype",
		},
		nil,
	)

	resourceUsageDesc = util.NewMetric(
		"resource_usage",
		Namespace,
		Subsystem,
		[]string{
			"hostname",
			"resourcetype",
		},
		nil,
	)

	resourcesAllDescs = map[string]*util.Metric{
		placementUpDesc.Key:             placementUpDesc,
		resourceTotalDesc.Key:           resourceTotalDesc,
		resourceAllocationRatioDesc.Key: resourceAllocationRatioDesc,
		resourceReservedDesc.Key:        resourceReservedDesc,
		resourceUsageDesc.Key:           resourceUsageDesc,
	}
)

type ResourcesCollector struct {
	db      *sql.DB
	queries *placementdb.Queries
	logger  *slog.Logger
}

func NewResourcesCollector(db *sql.DB, logger *slog.Logger) *ResourcesCollector {
	return &ResourcesCollector{
		db:      db,
		queries: placementdb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "resources",
		),
	}
}

func (c *ResourcesCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range resourcesAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *ResourcesCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(resourcesAllDescs)...) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	resources, err := c.queries.GetResourceMetrics(ctx)
	if err != nil {
		c.logger.Error("Failed to collect placement resources", "error", err)
		send(placementUpDesc, prometheus.MustNewConstMetric(placementUpDesc.Desc, prometheus.GaugeValue, 0))
		return
	}

	send(placementUpDesc, prometheus.MustNewConstMetric(placementUpDesc.Desc, prometheus.GaugeValue, 1))

	for _, resource := range resources {
		hostname := ""
		if resource.Hostname.Valid {
			hostname = resource.Hostname.String
		}

		resourceType := resource.ResourceType

		allocationRatio := resource.AllocationRatio

		used := resource.Used

		send(resourceTotalDesc,
			prometheus.MustNewConstMetric(
				resourceTotalDesc.Desc,
				prometheus.GaugeValue,
				float64(resource.Total),
				hostname,
				resourceType,
			))

		send(resourceAllocationRatioDesc,
			prometheus.MustNewConstMetric(
				resourceAllocationRatioDesc.Desc,
				prometheus.GaugeValue,
				allocationRatio,
				hostname,
				resourceType,
			))

		send(resourceReservedDesc,
			prometheus.MustNewConstMetric(
				resourceReservedDesc.Desc,
				prometheus.GaugeValue,
				float64(resource.Reserved),
				hostname,
				resourceType,
			))

		send(resourceUsageDesc,
			prometheus.MustNewConstMetric(
				resourceUsageDesc.Desc,
				prometheus.GaugeValue,
				float64(used),
				hostname,
				resourceType,
			))
	}
}
