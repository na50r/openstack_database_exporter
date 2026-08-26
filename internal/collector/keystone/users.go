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
	usersCountDesc = util.NewMetric(
		"users",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	userAllDescs = map[string]*util.Metric{
		usersCountDesc.Key: usersCountDesc,
	}
)

type UsersCollector struct {
	db      *sql.DB
	queries *keystonedb.Queries
	logger  *slog.Logger
}

func NewUsersCollector(db *sql.DB, logger *slog.Logger) *UsersCollector {
	return &UsersCollector{
		db:      db,
		queries: keystonedb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "users",
		),
	}
}

func (c *UsersCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range userAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *UsersCollector) Collect(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(userAllDescs)...) {
		return nil
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	rows, err := c.queries.GetUserMetrics(ctx)
	if err != nil {
		c.logger.Error("Failed to query projects", "error", err)
		return err
	}

	var users []api.User
	if len(rows) < 2 {
		c.logger.Debug("Too few users from DB, falling back to API", "count", len(rows))
		caller := api.GetCaller()
		if caller == nil {
			c.logger.Error("API caller is nil, cannot fall back to API")
			return nil
		}
		apiUsers, err := caller.GetUsersWithTimeout(30)
		if err != nil {
			c.logger.Error("Failed to load users from API", "error", err)
			return err
		}
		users = apiUsers
	} else {
		users = make([]api.User, 0, len(rows))
		for _, row := range rows {
			users = append(users, api.User{
				ID: row.ID,
			})
		}
	}
	send(usersCountDesc,
		prometheus.MustNewConstMetric(
			usersCountDesc.Desc,
			prometheus.GaugeValue,
			float64(len(users)),
		))
	return nil
}
