package neutron

import (
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	"github.com/vexxhost/openstack_database_exporter/internal/config"
	"github.com/vexxhost/openstack_database_exporter/internal/db"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

const (
	Namespace = "openstack"
	Subsystem = "neutron"
)

var isDisabled = config.PConfig.IsDisabled(Subsystem)

func RegisterCollectors(registry *prometheus.Registry, databaseURL string, projectResolver *project.Resolver, logger *slog.Logger) {
	if databaseURL == "" {
		logger.Info("Collector not loaded", "service", "neutron", "reason", "database URL not configured")
		return
	}

	conn, err := db.Connect(databaseURL)
	if err != nil && !isDisabled("up") {
		logger.Error("Failed to connect to database", "service", "neutron", "error", err)
		registry.MustRegister(util.NewDownCollector(Namespace, Subsystem))
		return
	}
	registry.MustRegister(NewHARouterAgentPortBindingCollector(conn, logger))
	registry.MustRegister(NewFloatingIPCollector(conn, logger, projectResolver))
	registry.MustRegister(NewNetworkCollector(conn, logger, projectResolver))
	registry.MustRegister(NewPortCollector(conn, logger))
	registry.MustRegister(NewRouterCollector(conn, logger, projectResolver))
	registry.MustRegister(NewSecurityGroupCollector(conn, logger))
	registry.MustRegister(NewSubnetCollector(conn, logger, projectResolver))
	registry.MustRegister(NewQuotaCollector(conn, logger, projectResolver))
	registry.MustRegister(NewAgentsCollector(conn, logger))
	logger.Info("Registered collectors", "service", "neutron")
}
