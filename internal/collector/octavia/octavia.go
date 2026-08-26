package octavia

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
	Subsystem = "loadbalancer"
)

var isDisabled = config.PConfig.IsDisabled(Subsystem)

func RegisterCollectors(registry *prometheus.Registry, databaseURL string, logger *slog.Logger, projectResolver *project.Resolver) {
	if databaseURL == "" {
		logger.Info("Collector not loaded", "service", "octavia", "reason", "database URL not configured")
		return
	}

	conn, err := db.Connect(databaseURL)
	if err != nil {
		logger.Error("Failed to connect to database", "service", "octavia", "error", err)
		registry.MustRegister(util.NewDownCollector(Namespace, Subsystem))
		return
	}

	registry.MustRegister(NewAmphoraCollector(conn, logger))
	registry.MustRegister(NewLoadBalancerCollector(conn, logger, projectResolver))
	registry.MustRegister(NewPoolCollector(conn, logger, projectResolver))

	logger.Info("Registered collectors", "service", "octavia")
}
