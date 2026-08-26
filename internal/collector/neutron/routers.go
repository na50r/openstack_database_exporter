package neutron

import (
	"context"
	"database/sql"
	"log/slog"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/spf13/cast"
	neutrondb "github.com/vexxhost/openstack_database_exporter/internal/db/neutron"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	haRouterAgentPortBindingDesc = util.NewMetric(
		"l3_agent_of_router",
		Namespace,
		Subsystem,
		[]string{
			"router_id",
			"l3_agent_id",
			"ha_state",
			"agent_alive",
			"agent_admin_up",
			"agent_host",
		},
		nil,
	)
)

type HARouterAgentPortBindingCollector struct {
	db      *sql.DB
	queries *neutrondb.Queries
	logger  *slog.Logger
}

func NewHARouterAgentPortBindingCollector(db *sql.DB, logger *slog.Logger) *HARouterAgentPortBindingCollector {
	return &HARouterAgentPortBindingCollector{
		db:      db,
		queries: neutrondb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "ha_router_agent_port_bindings",
		),
	}
}

func (c *HARouterAgentPortBindingCollector) Describe(ch chan<- *prometheus.Desc) {
	if !isDisabled(haRouterAgentPortBindingDesc.Key) {
		ch <- haRouterAgentPortBindingDesc.Desc
	}
}

func (c *HARouterAgentPortBindingCollector) Collect(ch chan<- prometheus.Metric) {
	ctx := context.Background()

	bindings, err := c.queries.GetHARouterAgentPortBindingsWithAgents(ctx)
	if err != nil {
		c.logger.Error("failed to query", "error", err)
		return
	}

	for _, binding := range bindings {
		if !binding.L3AgentID.Valid {
			continue
		}

		alive := time.Since(binding.AgentHeartbeatTimestamp.Time).Seconds() < 75

		ch <- prometheus.MustNewConstMetric(
			haRouterAgentPortBindingDesc.Desc,
			prometheus.GaugeValue,
			cast.ToFloat64(alive),
			binding.RouterID,
			binding.L3AgentID.String,
			string(binding.State.HaRouterAgentPortBindingsState),
			strconv.FormatBool(alive),
			strconv.FormatBool(binding.AgentAdminStateUp.Bool),
			binding.AgentHost.String,
		)
	}
}
