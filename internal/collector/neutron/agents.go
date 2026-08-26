package neutron

import (
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/api"
	neutrondb "github.com/vexxhost/openstack_database_exporter/internal/db/neutron"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	agentStateDesc = util.NewMetric(
		"agent_state",
		Namespace,
		Subsystem,
		[]string{
			"id",
			"hostname",
			"service",
			"adminState",
			"availability_zone",
		},
		nil,
	)
	agentAllDescs = map[string]*util.Metric{
		"agent_state": agentStateDesc,
	}
)

type AgentsCollector struct {
	db      *sql.DB
	queries *neutrondb.Queries
	logger  *slog.Logger
}

func NewAgentsCollector(db *sql.DB, logger *slog.Logger) *AgentsCollector {
	return &AgentsCollector{
		db:      db,
		queries: neutrondb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "agents",
		),
	}
}

func (c *AgentsCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range agentAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *AgentsCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(agentAllDescs)...) {
		return
	}
	send := util.NewSender(ch, c.logger, isDisabled)

	caller := api.GetCaller()
	var agents []api.Agent
	var err error
	if caller != nil {
		agents, err = caller.GetAgentsWithTimeout(30)
		if err != nil {
			c.logger.Error("failed to call agents endpoint")
			agents = []api.Agent{}
		}
	} else {
		agents = []api.Agent{}
	}
	
	for _, agent := range agents {
		send(agentStateDesc,
			prometheus.MustNewConstMetric(
				agentStateDesc.Desc,
				prometheus.GaugeValue,
				float64(agent.State),
				agent.Id,
				agent.Host,
				agent.Binary,
				agent.AdminState,
				agent.Zone,
			))
	}
}
