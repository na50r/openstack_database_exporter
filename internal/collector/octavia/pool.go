package octavia

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	octaviadb "github.com/vexxhost/openstack_database_exporter/internal/db/octavia"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	poolStatusDesc = util.NewMetric(
		"pool_status",
		Namespace,
		Subsystem,
		[]string{
			"id",
			"provisioning_status",
			"name",
			"loadbalancers",
			"protocol",
			"lb_algorithm",
			"operating_status",
			"project_id",
			"project",
		},
		nil,
	)

	totalPoolsDesc = util.NewMetric(
		"total_pools",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	poolAllDescs = map[string]*util.Metric{
		poolStatusDesc.Key: poolStatusDesc,
		totalPoolsDesc.Key: totalPoolsDesc,
	}
)

type PoolCollector struct {
	db              *sql.DB
	queries         *octaviadb.Queries
	logger          *slog.Logger
	projectResolver *project.Resolver
}

func NewPoolCollector(db *sql.DB, logger *slog.Logger, projectResolver *project.Resolver) *PoolCollector {
	return &PoolCollector{
		db:      db,
		queries: octaviadb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "pool",
		),
		projectResolver: projectResolver,
	}
}

func (c *PoolCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range poolAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *PoolCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(poolAllDescs)...) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	pools, err := c.queries.GetAllPools(ctx)
	if err != nil {
		c.logger.Error("failed to query", "error", err)
		return
	}

	for _, pool := range pools {
		projectName, _ := c.projectResolver.Resolve(pool.ProjectID.String)
		send(poolStatusDesc,
			prometheus.MustNewConstMetric(
				poolStatusDesc.Desc,
				prometheus.GaugeValue,
				util.StatusToValue(pool.ProvisioningStatus, []string{
					"ACTIVE",
					"ERROR",
					"PENDING_CREATE",
					"PENDING_UPDATE",
					"PENDING_DELETE",
				}),
				pool.ID,
				pool.ProvisioningStatus,
				pool.Name.String,
				pool.LoadBalancerID.String,
				pool.Protocol,
				pool.LbAlgorithm,
				pool.OperatingStatus,
				pool.ProjectID.String,
				projectName,
			))
	}

	send(totalPoolsDesc,
		prometheus.MustNewConstMetric(
			totalPoolsDesc.Desc,
			prometheus.GaugeValue,
			float64(len(pools)),
		))
}
