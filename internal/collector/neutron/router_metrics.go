package neutron

import (
	"context"
	"database/sql"
	"log/slog"
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	neutrondb "github.com/vexxhost/openstack_database_exporter/internal/db/neutron"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	routerDesc = util.NewMetric(
		"router",
		Namespace,
		Subsystem,
		[]string{
			"admin_state_up",
			"external_network_id",
			"id",
			"name",
			"project_id",
			"project",
			"status",
		},
		nil,
	)

	routersDesc = util.NewMetric(
		"routers",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	routersNotActiveDesc = util.NewMetric(
		"routers_not_active",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	routerAllDescs = map[string]*util.Metric{
		routerDesc.Key : routerDesc,
		routersDesc.Key : routersDesc,
		routersNotActiveDesc.Key : routersNotActiveDesc,
	}
)

type RouterCollector struct {
	db              *sql.DB
	queries         *neutrondb.Queries
	logger          *slog.Logger
	projectResolver *project.Resolver
}

func NewRouterCollector(db *sql.DB, logger *slog.Logger, projectResolver *project.Resolver) *RouterCollector {
	return &RouterCollector{
		db:      db,
		queries: neutrondb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "routers",
		),
		projectResolver: projectResolver,
	}
}

func (c *RouterCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range routerAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *RouterCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(routerAllDescs)...) {
		return
	}

	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	routers, err := c.queries.GetRouters(ctx)
	if err != nil {
		c.logger.Error("failed to query routers", "error", err)
		return
	}

	notActive := 0
	for _, r := range routers {
		projectName, _ := c.projectResolver.Resolve(r.ProjectID.String)
		send(routerDesc,
			prometheus.MustNewConstMetric(
			routerDesc.Desc,
			prometheus.GaugeValue,
			1,
			strconv.FormatBool(r.AdminStateUp.Bool),
			r.ExternalNetworkID,
			r.ID,
			r.Name.String,
			r.ProjectID.String,
			projectName,
			r.Status.String,
		))

		if r.Status.String != "ACTIVE" {
			notActive++
		}
	}

	send(routersDesc, prometheus.MustNewConstMetric(routersDesc.Desc, prometheus.GaugeValue, float64(len(routers))))
	send(routersNotActiveDesc, prometheus.MustNewConstMetric(routersNotActiveDesc.Desc, prometheus.GaugeValue, float64(notActive)))
}
