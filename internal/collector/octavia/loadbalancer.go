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
	loadBalancerStatusDesc = util.NewMetric(
		"loadbalancer_status",
		Namespace,
		Subsystem,
		[]string{
			"id",
			"name",
			"project_id",
			"project",
			"operating_status",
			"provisioning_status",
			"provider",
			"vip_address",
		},
		nil,
	)

	totalLoadBalancersDesc = util.NewMetric(
		"total_loadbalancers",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	upDesc = util.NewMetric(
		"up",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	loadbalancerAllDescs = map[string]*util.Metric{
		loadBalancerStatusDesc.Key: loadBalancerStatusDesc,
		totalLoadBalancersDesc.Key: totalLoadBalancersDesc,
		upDesc.Key:                 upDesc,
	}
)

type LoadBalancerCollector struct {
	db              *sql.DB
	queries         *octaviadb.Queries
	logger          *slog.Logger
	projectResolver *project.Resolver
}

func NewLoadBalancerCollector(db *sql.DB, logger *slog.Logger, projectResolver *project.Resolver) *LoadBalancerCollector {
	return &LoadBalancerCollector{
		db:      db,
		queries: octaviadb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "loadbalancer",
		),
		projectResolver: projectResolver,
	}
}

func (c *LoadBalancerCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range loadbalancerAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *LoadBalancerCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(loadbalancerAllDescs)...) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	loadBalancers, err := c.queries.GetAllLoadBalancersWithVip(ctx)
	if err != nil {
		send(upDesc, prometheus.MustNewConstMetric(upDesc.Desc, prometheus.GaugeValue, 0))
		c.logger.Error("failed to query", "error", err)
		return
	}

	for _, lb := range loadBalancers {
		projectName, _ := c.projectResolver.Resolve(lb.ProjectID.String)
		send(loadBalancerStatusDesc,
			prometheus.MustNewConstMetric(
				loadBalancerStatusDesc.Desc,
				prometheus.GaugeValue,
				util.StatusToValue(lb.OperatingStatus, []string{
					"ONLINE",
					"DRAINING",
					"OFFLINE",
					"ERROR",
					"NO_MONITOR",
				}),
				lb.ID,
				lb.Name.String,
				lb.ProjectID.String,
				projectName,
				lb.OperatingStatus,
				lb.ProvisioningStatus,
				lb.Provider.String,
				lb.VipAddress.String,
			))
	}

	send(totalLoadBalancersDesc,
		prometheus.MustNewConstMetric(
			totalLoadBalancersDesc.Desc,
			prometheus.GaugeValue,
			float64(len(loadBalancers)),
		))

	send(upDesc, prometheus.MustNewConstMetric(upDesc.Desc, prometheus.GaugeValue, 1))
}
