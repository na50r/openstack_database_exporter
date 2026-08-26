package keystone

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/api"
	keystonedb "github.com/vexxhost/openstack_database_exporter/internal/db/keystone"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	regionsCountDesc = util.NewMetric(
		"regions",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	regionAllDescs = map[string]*util.Metric{
		regionsCountDesc.Key: regionsCountDesc,
	}
)

type RegionsCollector struct {
	db      *sql.DB
	queries *keystonedb.Queries
	logger  *slog.Logger
}

func NewRegionsCollector(db *sql.DB, logger *slog.Logger) *RegionsCollector {
	return &RegionsCollector{
		db:      db,
		queries: keystonedb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "regions",
		),
	}
}

func (c *RegionsCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range regionAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *RegionsCollector) Collect(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(regionAllDescs)...) {
		return nil
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	rows, err := c.queries.GetRegionMetrics(ctx)
	if err != nil {
		c.logger.Error("Failed to query regions", "error", err)
		return err
	}

	var regions []api.Region
	if len(rows) < 2 {
		c.logger.Debug("Too few regions from DB, falling back to API", "count", len(rows))
		caller := api.GetCaller()
		if caller == nil {
			c.logger.Error("API caller is nil, cannot fall back to API")
			return nil
		}
		apiRegions, err := caller.GetRegionsWithTimeout(30)
		if err != nil {
			c.logger.Error("Failed to load regions from API", "error", err)
			return err
		}
		regions = apiRegions
	} else {
		regions = make([]api.Region, 0, len(rows))
		for _, row := range rows {
			regions = append(regions, api.Region{
				ID: row.ID,
			})
		}
	}
	// regions count
	send(regionsCountDesc,
		prometheus.MustNewConstMetric(
			regionsCountDesc.Desc,
			prometheus.GaugeValue,
			float64(len(regions)),
		))
	return nil
}
