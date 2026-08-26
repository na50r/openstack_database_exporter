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
	groupsCountDesc = util.NewMetric(
		"groups",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	groupsAllDescs = map[string]*util.Metric{
		groupsCountDesc.Key: groupsCountDesc,
	}
)

type GroupsCollector struct {
	db      *sql.DB
	queries *keystonedb.Queries
	logger  *slog.Logger
}

func NewGroupsCollector(db *sql.DB, logger *slog.Logger) *GroupsCollector {
	return &GroupsCollector{
		db:      db,
		queries: keystonedb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "groups",
		),
	}
}

func (c *GroupsCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range groupsAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *GroupsCollector) Collect(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(groupsAllDescs)...) {
		return nil
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	rows, err := c.queries.GetGroupMetrics(ctx)
	if err != nil {
		c.logger.Error("Failed to query groups", "error", err)
		return err
	}

	var groups []api.Group
	if len(rows) < 2 {
		c.logger.Debug("Too few groups from DB, falling back to API", "count", len(rows))
		caller := api.GetCaller()
		if caller == nil {
			c.logger.Error("API caller is nil, cannot fall back to API")
			return nil
		}
		apiGroups, err := caller.GetGroupsWithTimeout(30)
		if err != nil {
			c.logger.Error("Failed to load groups from API", "error", err)
			return err
		}
		groups = apiGroups
	} else {
		groups = make([]api.Group, 0, len(rows))
		for _, row := range rows {
			groups = append(groups, api.Group{
				ID: row.ID,
			})
		}
	}

	// groups count
	send(groupsCountDesc,
		prometheus.MustNewConstMetric(
			groupsCountDesc.Desc,
			prometheus.GaugeValue,
			float64(len(groups)),
		))

	return nil
}
