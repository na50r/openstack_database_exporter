package neutron

import (
	"context"
	"database/sql"
	"log/slog"
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	neutrondb "github.com/vexxhost/openstack_database_exporter/internal/db/neutron"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	portDesc = util.NewMetric(
		"port",
		Namespace,
		Subsystem,
		[]string{
			"admin_state_up",
			"binding_vif_type",
			"device_owner",
			"fixed_ips",
			"mac_address",
			"network_id",
			"status",
			"uuid",
		},
		nil,
	)

	portsDesc = util.NewMetric(
		"ports",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	portsLBNotActiveDesc = util.NewMetric(
		"ports_lb_not_active",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	portsNoIPsDesc = util.NewMetric(
		"ports_no_ips",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	portAllDescs = map[string]*util.Metric{
		portDesc.Key:             portDesc,
		portsDesc.Key:            portsDesc,
		portsLBNotActiveDesc.Key: portsLBNotActiveDesc,
		portsNoIPsDesc.Key:       portsNoIPsDesc,
	}
)

type PortCollector struct {
	db      *sql.DB
	queries *neutrondb.Queries
	logger  *slog.Logger
}

func NewPortCollector(db *sql.DB, logger *slog.Logger) *PortCollector {
	return &PortCollector{
		db:      db,
		queries: neutrondb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "ports",
		),
	}
}

func (c *PortCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range portAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *PortCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(portAllDescs)...) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	ports, err := c.queries.GetPorts(ctx)
	if err != nil {
		c.logger.Error("failed to query ports", "error", err)
		return
	}

	lbNotActive := 0
	noIPs := 0
	for _, p := range ports {
		fixedIPs := dbString(p.FixedIps)

		send(portDesc,
			prometheus.MustNewConstMetric(
				portDesc.Desc,
				prometheus.GaugeValue,
				1,
				strconv.FormatBool(p.AdminStateUp),
				p.BindingVifType.String,
				p.DeviceOwner,
				fixedIPs,
				p.MacAddress,
				p.NetworkID,
				p.Status,
				p.ID,
			))

		if p.DeviceOwner == "neutron:LOADBALANCERV2" && p.Status != "ACTIVE" {
			lbNotActive++
		}
		if fixedIPs == "" && p.IpAllocation.String != "none" {
			noIPs++
		}
	}

	send(portsDesc, prometheus.MustNewConstMetric(portsDesc.Desc, prometheus.GaugeValue, float64(len(ports))))
	send(portsLBNotActiveDesc, prometheus.MustNewConstMetric(portsLBNotActiveDesc.Desc, prometheus.GaugeValue, float64(lbNotActive)))
	send(portsNoIPsDesc, prometheus.MustNewConstMetric(portsNoIPsDesc.Desc, prometheus.GaugeValue, float64(noIPs)))
}
