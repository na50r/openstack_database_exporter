package cinder

import (
	"context"
	"database/sql"
	"log/slog"
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/api"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	cinderdb "github.com/vexxhost/openstack_database_exporter/internal/db/cinder"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	volumesUpDesc = util.NewMetric(
		"up",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	volumeGbDesc = util.NewMetric(
		"volume_gb",
		Namespace,
		Subsystem,
		[]string{
			"id",
			"name",
			"status",
			"availability_zone",
			"bootable",
			"tenant_id",
			"tenant",
			"user_id",
			"volume_type",
			"server_id",
		},
		nil,
	)

	volumeStatusDesc = util.NewMetric(
		"volume_status",
		Namespace,
		Subsystem,
		[]string{
			"id",
			"name",
			"status",
			"bootable",
			"tenant_id",
			"tenant",
			"size",
			"volume_type",
			"server_id",
		},
		nil,
	)

	volumeStatusCounterDesc = util.NewMetric(
		"volume_status_counter",
		Namespace,
		Subsystem,
		[]string{"status"},
		nil,
	)

	volumesDesc = util.NewMetric(
		"volumes",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	poolCapFreeDesc = util.NewMetric(
		"pool_capacity_free_gb",
		Namespace,
		Subsystem,
		[]string{
			"name",
			"volume_backend_name",
			"vendor_name",
		},
		nil,
	)

	poolCapTotalDesc = util.NewMetric(
		"pool_capacity_total_gb",
		Namespace,
		Subsystem,
		[]string{
			"name",
			"volume_backend_name",
			"vendor_name",
		},
		nil,
	)

	volumeAllDescs = map[string]*util.Metric{
		"up":                    volumesUpDesc,
		"volume_gb":             volumeGbDesc,
		"volume_status":         volumeStatusDesc,
		"volume_status_counter": volumeStatusCounterDesc,
		"volumes":               volumesDesc,
	}

	poolCapAllDescs = map[string]*util.Metric{
		"pool_capacity_free_gb":  poolCapFreeDesc,
		"pool_capacity_total_gb": poolCapTotalDesc,
	}
)

type VolumesCollector struct {
	db              *sql.DB
	queries         *cinderdb.Queries
	logger          *slog.Logger
	projectResolver *project.Resolver
}

func NewVolumesCollector(db *sql.DB, logger *slog.Logger, projectResolver *project.Resolver) *VolumesCollector {
	return &VolumesCollector{
		db:      db,
		queries: cinderdb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "volumes",
		),
		projectResolver: projectResolver,
	}
}

func (c *VolumesCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range volumeAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *VolumesCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(volumeAllDescs)...) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	volumes, err := c.queries.GetAllVolumes(ctx)
	if err != nil {
		send(volumesUpDesc, prometheus.MustNewConstMetric(volumesUpDesc.Desc, prometheus.GaugeValue, 0))
		c.logger.Error("failed to query", "error", err)
		return
	}

	volume_status_counter := map[string]int{
		"creating":          0,
		"available":         0,
		"reserved":          0,
		"attaching":         0,
		"detaching":         0,
		"in-use":            0,
		"maintenance":       0,
		"deleting":          0,
		"awaiting-transfer": 0,
		"error":             0,
		"error_deleting":    0,
		"backing-up":        0,
		"restoring-backup":  0,
		"error_backing-up":  0,
		"error_restoring":   0,
		"error_extending":   0,
		"downloading":       0,
		"uploading":         0,
		"retyping":          0,
		"extending":         0,
	}

	for _, volume := range volumes {
		volume_status_counter[volume.Status.String]++

		projectName, _ := c.projectResolver.Resolve(volume.ProjectID.String)

		send(volumeGbDesc, prometheus.MustNewConstMetric(
			volumeGbDesc.Desc,
			prometheus.GaugeValue,
			float64(volume.Size.Int32),
			volume.ID,
			volume.Name.String,
			volume.Status.String,
			volume.AvailabilityZone.String,
			strconv.FormatBool(volume.Bootable.Bool),
			volume.ProjectID.String,
			projectName,
			volume.UserID.String,
			volume.VolumeType.String,
			volume.ServerID.String,
		))

		send(volumeStatusDesc, prometheus.MustNewConstMetric(
			volumeStatusDesc.Desc,
			prometheus.GaugeValue,
			util.StatusToValue(volume.Status.String, []string{
				"creating",
				"available",
				"reserved",
				"attaching",
				"detaching",
				"in-use",
				"maintenance",
				"deleting",
				"awaiting-transfer",
				"error",
				"error_deleting",
				"backing-up",
				"restoring-backup",
				"error_backing-up",
				"error_restoring",
				"error_extending",
				"downloading",
				"uploading",
				"retyping",
				"extending",
			}),
			volume.ID,
			volume.Name.String,
			volume.Status.String,
			strconv.FormatBool(volume.Bootable.Bool),
			volume.ProjectID.String,
			projectName,
			strconv.Itoa(int(volume.Size.Int32)),
			volume.VolumeType.String,
			volume.ServerID.String,
		))
	}

	for status, count := range volume_status_counter {
		send(volumeStatusCounterDesc, prometheus.MustNewConstMetric(
			volumeStatusCounterDesc.Desc,
			prometheus.GaugeValue,
			float64(count),
			status,
		))
	}

	send(volumesDesc, prometheus.MustNewConstMetric(
		volumesDesc.Desc,
		prometheus.GaugeValue,
		float64(len(volumes)),
	))

	send(volumesUpDesc, prometheus.MustNewConstMetric(volumesUpDesc.Desc, prometheus.GaugeValue, 1))
	c.collectPoolCapacity(ch)
}

func (c *VolumesCollector) collectPoolCapacity(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(poolCapAllDescs)...) {
		return
	}
	send := util.NewSender(ch, c.logger, isDisabled)
	caller := api.GetCaller()
	var err error
	var poolCaps []api.PoolCapacity
	if caller != nil {
		poolCaps, err = caller.GetPoolCapacitiesWithTimeout(30)
		if err != nil {
			c.logger.Error("failed to call cinder volume pool cap endpoint")
			poolCaps = []api.PoolCapacity{}
		}
	} else {
		poolCaps = []api.PoolCapacity{}
	}

	for _, poolCap := range poolCaps {
		send(poolCapFreeDesc, prometheus.MustNewConstMetric(
			poolCapFreeDesc.Desc,
			prometheus.GaugeValue,
			poolCap.FreeCapacityGB,
			poolCap.Name,
			poolCap.VolumeBackendName,
			poolCap.VendorName,
		))

		send(poolCapTotalDesc, prometheus.MustNewConstMetric(
			poolCapTotalDesc.Desc,
			prometheus.GaugeValue,
			poolCap.TotalCapacityGB,
			poolCap.Name,
			poolCap.VolumeBackendName,
			poolCap.VendorName,
		))
	}
}
