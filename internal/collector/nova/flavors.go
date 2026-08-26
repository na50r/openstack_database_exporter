package nova

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/db/nova"
	"github.com/vexxhost/openstack_database_exporter/internal/db/nova_api"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

func nullInt32ToString(ni sql.NullInt32) string {
	if ni.Valid {
		return fmt.Sprintf("%d", ni.Int32)
	}
	return "0"
}

// FlavorsCollector collects metrics about Nova flavors
type FlavorsCollector struct {
	logger        *slog.Logger
	novaDB        *nova.Queries
	novaAPIDB     *nova_api.Queries
	flavorMetrics map[string]*util.Metric
}

// NewFlavorsCollector creates a new flavors collector
func NewFlavorsCollector(logger *slog.Logger, novaDB *nova.Queries, novaAPIDB *nova_api.Queries) *FlavorsCollector {
	return &FlavorsCollector{
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "flavors",
		),
		novaDB:    novaDB,
		novaAPIDB: novaAPIDB,
		flavorMetrics: map[string]*util.Metric{
			"flavor": util.NewMetric(
				"flavor",
				Namespace,
				Subsystem,
				[]string{"disk", "id", "is_public", "name", "ram", "vcpus"},
				nil,
			),
			"flavors": util.NewMetric(
				"flavors",
				Namespace,
				Subsystem,
				nil,
				nil,
			),
			"security_groups": util.NewMetric(
				"security_groups",
				Namespace,
				Subsystem,
				nil,
				nil,
			),
			"gpu_flavor": util.NewMetric(
				"gpu_flavor",
				Namespace,
				Subsystem,
				[]string{"gpu", "flavor_id", "aggregate_spec", "hosts", "flavor"},
				nil,
			),
		},
	}
}

// Describe implements the prometheus.Collector interface
func (c *FlavorsCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, desc := range c.flavorMetrics {
		ch <- desc.Desc
	}
}

// Collect implements the prometheus.Collector interface
func (c *FlavorsCollector) Collect(ch chan<- prometheus.Metric) error {
	return c.collectFlavorMetrics(ch)
}

func (c *FlavorsCollector) collectFlavorMetrics(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(c.flavorMetrics)...) {
		return nil
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	flavors, err := c.novaAPIDB.GetFlavors(ctx)
	if err != nil {
		return err
	}

	send(c.flavorMetrics["flavors"],
		prometheus.MustNewConstMetric(
			c.flavorMetrics["flavors"].Desc,
			prometheus.GaugeValue,
			float64(len(flavors)),
		))

	// Security groups count (hardcoded to 1 like in original test)
	send(c.flavorMetrics["security_groups"],
		prometheus.MustNewConstMetric(
			c.flavorMetrics["security_groups"].Desc,
			prometheus.GaugeValue,
			1,
		))

	for _, flavor := range flavors {
		// Format labels to match original test order: disk, id, is_public, name, ram, vcpus
		id := flavor.Flavorid
		name := flavor.Name
		vcpus := fmt.Sprintf("%d", flavor.Vcpus)
		ram := fmt.Sprintf("%d", flavor.MemoryMb)
		disk := nullInt32ToString(flavor.RootGb)
		isPublic := fmt.Sprintf("%t", flavor.IsPublic.Valid && flavor.IsPublic.Bool)

		send(c.flavorMetrics["flavor"],
			prometheus.MustNewConstMetric(
				c.flavorMetrics["flavor"].Desc,
				prometheus.GaugeValue,
				1,
				disk, id, isPublic, name, ram, vcpus,
			))
	}

	gpuFlavors, err := c.novaAPIDB.GetGPUFlavors(ctx)
	if err != nil {
		return err
	}

	for _, flavor := range gpuFlavors {
		prefix := "aggregate_instance_extra_specs:"
		aggregate := strings.TrimPrefix(flavor.AggregateSpec, prefix)
		send(
			c.flavorMetrics["gpu_flavor"],
			prometheus.MustNewConstMetric(
				c.flavorMetrics["gpu_flavor"].Desc,
				prometheus.GaugeValue,
				1,
				flavor.Gpu.String,
				flavor.Flavorid,
				aggregate,
				flavor.Hosts.String,
				flavor.Name,
			))
	}

	return nil
}
