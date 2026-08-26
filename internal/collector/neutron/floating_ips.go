package neutron

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	neutrondb "github.com/vexxhost/openstack_database_exporter/internal/db/neutron"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	floatingIPDesc = util.NewMetric(
		"floating_ip",
		Namespace,
		Subsystem,
		[]string{
			"floating_ip_address",
			"floating_network_id",
			"id",
			"project_id",
			"project",
			"router_id",
			"status",
		},
		nil,
	)

	floatingIPsDesc = util.NewMetric(
		"floating_ips",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	floatingIPsAssociatedNotActiveDesc = util.NewMetric(
		"floating_ips_associated_not_active",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	floatingIPAllDescs = map[string]*util.Metric{
		floatingIPDesc.Key:                     floatingIPDesc,
		floatingIPsDesc.Key:                    floatingIPsDesc,
		floatingIPsAssociatedNotActiveDesc.Key: floatingIPsAssociatedNotActiveDesc,
	}
)

type FloatingIPCollector struct {
	db             *sql.DB
	queries        *neutrondb.Queries
	logger         *slog.Logger
	projectResover *project.Resolver
}

func NewFloatingIPCollector(db *sql.DB, logger *slog.Logger, projectResolver *project.Resolver) *FloatingIPCollector {
	return &FloatingIPCollector{
		db:      db,
		queries: neutrondb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "floating_ips",
		),
		projectResover: projectResolver,
	}
}

func (c *FloatingIPCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range floatingIPAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *FloatingIPCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(floatingIPAllDescs)...) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	fips, err := c.queries.GetFloatingIPs(ctx)
	if err != nil {
		c.logger.Error("failed to query floating IPs", "error", err)
		return
	}


	associatedNotActive := 0
	for _, fip := range fips {
		projectName, _ := c.projectResover.Resolve(fip.ProjectID.String)
		send(floatingIPDesc,
			prometheus.MustNewConstMetric(
				floatingIPDesc.Desc,
				prometheus.GaugeValue,
				1,
				fip.FloatingIpAddress,
				fip.FloatingNetworkID,
				fip.ID,
				fip.ProjectID.String,
				projectName,
				fip.RouterID.String,
				fip.Status.String,
			))

		if fip.RouterID.Valid && fip.RouterID.String != "" && fip.Status.String != "ACTIVE" {
			associatedNotActive++
		}
	}

	send(floatingIPsDesc, prometheus.MustNewConstMetric(floatingIPsDesc.Desc, prometheus.GaugeValue, float64(len(fips))))
	send(floatingIPsAssociatedNotActiveDesc, prometheus.MustNewConstMetric(floatingIPsAssociatedNotActiveDesc.Desc, prometheus.GaugeValue, float64(associatedNotActive)))
}
