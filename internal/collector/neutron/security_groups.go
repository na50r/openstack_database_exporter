package neutron

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	neutrondb "github.com/vexxhost/openstack_database_exporter/internal/db/neutron"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	securityGroupsDesc = util.NewMetric(
		"security_groups",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	securityGroupsAllDescs = map[string]*util.Metric{
		securityGroupsDesc.Key: securityGroupsDesc,
	}
)

type SecurityGroupCollector struct {
	db      *sql.DB
	queries *neutrondb.Queries
	logger  *slog.Logger
}

func NewSecurityGroupCollector(db *sql.DB, logger *slog.Logger) *SecurityGroupCollector {
	return &SecurityGroupCollector{
		db:      db,
		queries: neutrondb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "security_groups",
		),
	}
}

func (c *SecurityGroupCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range securityGroupsAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *SecurityGroupCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(securityGroupsAllDescs)...) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	count, err := c.queries.GetSecurityGroupCount(ctx)
	if err != nil {
		c.logger.Error("failed to query security group count", "error", err)
		return
	}

	send(securityGroupsDesc, prometheus.MustNewConstMetric(securityGroupsDesc.Desc, prometheus.GaugeValue, float64(count)))
}
