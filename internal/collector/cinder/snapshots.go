package cinder

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	cinderdb "github.com/vexxhost/openstack_database_exporter/internal/db/cinder"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	snapshotsDesc = util.NewMetric(
		"snapshots",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	snapshotsAllDescs = map[string]*util.Metric{
		snapshotsDesc.Key: snapshotsDesc,
	}
)

type SnapshotsCollector struct {
	db      *sql.DB
	queries *cinderdb.Queries
	logger  *slog.Logger
}

func NewSnapshotsCollector(db *sql.DB, logger *slog.Logger) *SnapshotsCollector {
	return &SnapshotsCollector{
		db:      db,
		queries: cinderdb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "snapshots",
		),
	}
}

func (c *SnapshotsCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range snapshotsAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *SnapshotsCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(snapshotsAllDescs)...) {
		return
	}

	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	count, err := c.queries.GetSnapshotCount(ctx)
	if err != nil {
		c.logger.Error("failed to query", "error", err)
		return
	}

	send(snapshotsDesc,
		prometheus.MustNewConstMetric(
			snapshotsDesc.Desc,
			prometheus.GaugeValue,
			float64(count),
		))
}
