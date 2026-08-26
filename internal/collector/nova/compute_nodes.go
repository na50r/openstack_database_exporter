package nova

import (
	"context"
	"log/slog"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/spf13/cast"
	"github.com/vexxhost/openstack_database_exporter/internal/db/nova"
	"github.com/vexxhost/openstack_database_exporter/internal/db/nova_api"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

// ComputeNodesCollector collects metrics about Nova compute nodes
type ComputeNodesCollector struct {
	logger             *slog.Logger
	novaDB             *nova.Queries
	novaAPIDB          *nova_api.Queries
	computeNodeMetrics map[string]*util.Metric
}

// NewComputeNodesCollector creates a new compute nodes collector
func NewComputeNodesCollector(logger *slog.Logger, novaDB *nova.Queries, novaAPIDB *nova_api.Queries) *ComputeNodesCollector {
	return &ComputeNodesCollector{
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "compute_nodes",
		),
		novaDB:    novaDB,
		novaAPIDB: novaAPIDB,
		computeNodeMetrics: map[string]*util.Metric{
			"current_workload": util.NewMetric("current_workload",
				Namespace,
				Subsystem,
				[]string{"aggregates", "availability_zone", "hostname"},
				nil,
			),
			"free_disk_bytes": util.NewMetric("free_disk_bytes",
				Namespace, Subsystem,
				[]string{"aggregates", "availability_zone", "hostname"},
				nil,
			),
			"local_storage_available_bytes": util.NewMetric("local_storage_available_bytes",
				Namespace, Subsystem,
				[]string{"aggregates", "availability_zone", "hostname"},
				nil,
			),
			"local_storage_used_bytes": util.NewMetric("local_storage_used_bytes",
				Namespace, Subsystem,
				[]string{"aggregates", "availability_zone", "hostname"},
				nil,
			),
			"memory_available_bytes": util.NewMetric("memory_available_bytes",
				Namespace, Subsystem,
				[]string{"aggregates", "availability_zone", "hostname"},
				nil,
			),
			"memory_used_bytes": util.NewMetric("memory_used_bytes",
				Namespace, Subsystem,
				[]string{"aggregates", "availability_zone", "hostname"},
				nil,
			),
			"running_vms": util.NewMetric("running_vms",
				Namespace, Subsystem,
				[]string{"aggregates", "availability_zone", "hostname"},
				nil,
			),
			"vcpus_available": util.NewMetric("vcpus_available",
				Namespace, Subsystem,
				[]string{"aggregates", "availability_zone", "hostname"},
				nil,
			),
			"vcpus_used": util.NewMetric("vcpus_used",
				Namespace, Subsystem,
				[]string{"aggregates", "availability_zone", "hostname"},
				nil,
			),
			"gpu_aggregate": util.NewMetric("gpu_aggregate",
				Namespace, Subsystem,
				[]string{"id", "aggregate", "hosts"},
				nil,
			),
		},
	}
}

// Describe implements the prometheus.Collector interface
func (c *ComputeNodesCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, desc := range c.computeNodeMetrics {
		ch <- desc.Desc
	}
}

// Collect implements the prometheus.Collector interface
func (c *ComputeNodesCollector) Collect(ch chan<- prometheus.Metric) error {
	return c.collectComputeNodeMetrics(ch)
}

func (c *ComputeNodesCollector) collectComputeNodeMetrics(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(c.computeNodeMetrics)...) {
		return nil
	}

	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	computeNodes, err := c.novaDB.GetComputeNodes(ctx)
	if err != nil {
		return err
	}

	// Get aggregates info for compute nodes
	aggregates, err := c.novaAPIDB.GetAggregateHosts(ctx)
	if err != nil {
		c.logger.Error("Failed to get aggregate hosts", "error", err)
	}

	// Build a map of hostname -> aggregates
	hostAggregates := make(map[string][]string)
	for _, agg := range aggregates {
		hostname := agg.Host.String
		if hostname != "" {
			hostAggregates[hostname] = append(hostAggregates[hostname], agg.AggregateName.String)
		}
	}

	for _, node := range computeNodes {
		hostname := node.HypervisorHostname.String
		if hostname == "" {
			continue
		}

		// Get aggregates for this host
		var aggregatesStr string
		if aggList, exists := hostAggregates[hostname]; exists {
			aggregatesStr = strings.Join(aggList, ",")
		}

		availabilityZone := "" // Compute nodes don't have direct AZ assignment

		send(c.computeNodeMetrics["current_workload"],
			prometheus.MustNewConstMetric(
				c.computeNodeMetrics["current_workload"].Desc,
				prometheus.GaugeValue,
				float64(node.CurrentWorkload.Int32),
				aggregatesStr, availabilityZone, hostname,
			))

		send(c.computeNodeMetrics["free_disk_bytes"],
			prometheus.MustNewConstMetric(
				c.computeNodeMetrics["free_disk_bytes"].Desc,
				prometheus.GaugeValue,
				float64(node.FreeDiskGb.Int32)*1024*1024*1024,
				aggregatesStr, availabilityZone, hostname,
			))

		send(c.computeNodeMetrics["local_storage_available_bytes"],
			prometheus.MustNewConstMetric(
				c.computeNodeMetrics["local_storage_available_bytes"].Desc,
				prometheus.GaugeValue,
				float64(node.LocalGb-node.LocalGbUsed)*1024*1024*1024,
				aggregatesStr, availabilityZone, hostname,
			))

		send(c.computeNodeMetrics["local_storage_used_bytes"],
			prometheus.MustNewConstMetric(
				c.computeNodeMetrics["local_storage_used_bytes"].Desc,
				prometheus.GaugeValue,
				float64(node.LocalGbUsed)*1024*1024*1024,
				aggregatesStr, availabilityZone, hostname,
			))

		send(c.computeNodeMetrics["memory_available_bytes"],
			prometheus.MustNewConstMetric(
				c.computeNodeMetrics["memory_available_bytes"].Desc,
				prometheus.GaugeValue,
				float64(node.MemoryMb-node.MemoryMbUsed)*1024*1024,
				aggregatesStr, availabilityZone, hostname,
			))

		send(c.computeNodeMetrics["memory_used_bytes"],
			prometheus.MustNewConstMetric(
				c.computeNodeMetrics["memory_used_bytes"].Desc,
				prometheus.GaugeValue,
				float64(node.MemoryMbUsed)*1024*1024,
				aggregatesStr, availabilityZone, hostname,
			))

		send(c.computeNodeMetrics["running_vms"],
			prometheus.MustNewConstMetric(
				c.computeNodeMetrics["running_vms"].Desc,
				prometheus.GaugeValue,
				float64(node.RunningVms.Int32),
				aggregatesStr, availabilityZone, hostname,
			))

		send(c.computeNodeMetrics["vcpus_available"],
			prometheus.MustNewConstMetric(
				c.computeNodeMetrics["vcpus_available"].Desc,
				prometheus.GaugeValue,
				float64(node.Vcpus-node.VcpusUsed),
				aggregatesStr, availabilityZone, hostname,
			))

		send(c.computeNodeMetrics["vcpus_used"],
			prometheus.MustNewConstMetric(
				c.computeNodeMetrics["vcpus_used"].Desc,
				prometheus.GaugeValue,
				float64(node.VcpusUsed),
				aggregatesStr, availabilityZone, hostname,
			))
	}

	gpuAggregates, err := c.novaAPIDB.GetGPUAggregates(ctx)
	if err != nil {
		return err
	}
	for _, ga := range gpuAggregates {
		send(c.computeNodeMetrics["gpu_aggregate"],
			prometheus.MustNewConstMetric(
				c.computeNodeMetrics["gpu_aggregate"].Desc,
				prometheus.GaugeValue,
				float64(1),
				cast.ToString(ga.ID),
				ga.Name.String,
				ga.Hosts.String,
			))
	}
	return nil
}
