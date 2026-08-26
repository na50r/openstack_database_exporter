package cinder

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	cinderdb "github.com/vexxhost/openstack_database_exporter/internal/db/cinder"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	agentStateDesc = util.NewMetric(
		"agent_state",
		Namespace,
		Subsystem,
		[]string{
			"uuid",
			"hostname",
			"service",
			"adminState",
			"zone",
			"disabledReason",
		},
		nil,
	)
)

type AgentsCollector struct {
	db      *sql.DB
	queries *cinderdb.Queries
	logger  *slog.Logger
}

func NewAgentsCollector(db *sql.DB, logger *slog.Logger) *AgentsCollector {
	return &AgentsCollector{
		db:      db,
		queries: cinderdb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "agents",
		),
	}
}

func (c *AgentsCollector) Describe(ch chan<- *prometheus.Desc) {
	if !isDisabled(agentStateDesc.Key) {
		ch <- agentStateDesc.Desc
	}
}

func (c *AgentsCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(agentStateDesc.Key) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)
	services, err := c.queries.GetAllServices(ctx)
	if err != nil {
		c.logger.Error("failed to query", "error", err)
		return
	}

	for _, service := range services {
		send(agentStateDesc, prometheus.MustNewConstMetric(
			agentStateDesc.Desc,
			prometheus.GaugeValue,
			float64(service.State),
			service.Uuid.String,
			service.Host.String,
			service.Service.String,
			service.AdminState,
			service.Zone.String,
			service.DisabledReason.String,
		))
	}
}
