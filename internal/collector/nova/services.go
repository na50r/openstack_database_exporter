package nova

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/config"
	novadb "github.com/vexxhost/openstack_database_exporter/internal/db/nova"
	novaapidb "github.com/vexxhost/openstack_database_exporter/internal/db/nova_api"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

func nullStringToString(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

var (
	// Agent state metrics - matches original openstack-exporter
	agentStateDesc = util.NewMetric(
		"agent_state",
		Namespace,
		Subsystem,
		[]string{"adminState", "disabledReason", "hostname", "id", "service", "zone"},
		nil,
	)

	agentStateAllDescs = map[string]*util.Metric{
		agentStateDesc.Key: agentStateDesc,
	}
)

type ServicesCollector struct {
	logger    *slog.Logger
	novaDB    *novadb.Queries
	novaAPIDB *novaapidb.Queries
}

func computeAgentState(logger *slog.Logger, lastSeenUp, createdAt time.Time, createdAtValid, lastSeenUpValid bool, forcedDown bool, serviceDownTime time.Duration) float64 {
	if !createdAtValid {
		logger.Warn("Nova service table has faulty values.")
		return 0
	}
	if forcedDown {
		return 0
	}
	heartbeat := createdAt
	if lastSeenUpValid {
		heartbeat = lastSeenUp
	}
	elapsed := time.Since(heartbeat)
	if elapsed < 0 {
		elapsed = -elapsed
	}
	if elapsed <= serviceDownTime {
		return 1
	}
	return 0
}

func NewServicesCollector(logger *slog.Logger, novaDB *novadb.Queries, novaAPIDB *novaapidb.Queries) *ServicesCollector {
	return &ServicesCollector{
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "services",
		),
		novaDB:    novaDB,
		novaAPIDB: novaAPIDB,
	}
}

func (c *ServicesCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range agentStateAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *ServicesCollector) Collect(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(agentStateAllDescs)...) {
		return nil
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	services, err := c.novaDB.GetServices(ctx)
	if err != nil {
		return fmt.Errorf("failed to get services: %w", err)
	}

	// Emit per-service agent state metrics matching original exporter
	for _, service := range services {
		// Determine admin state and disabled reason
		adminState := "enabled"
		disabledReason := ""

		if service.Disabled.Valid && service.Disabled.Bool {
			adminState = "disabled"
			if service.DisabledReason.Valid {
				disabledReason = service.DisabledReason.String
			}
		}

		// Determine zone based on service binary (matching original logic)
		// Only nova-compute gets zone="nova", all others get zone="internal"
		zone := "internal"
		if service.Binary.Valid && service.Binary.String == "nova-compute" {
			zone = "nova"
		}

		// Based on: https://github.com/openstack/nova/blob/9fbcf558d43b2a61ad31723aa8e6d06f186226ec/nova/servicegroup/drivers/db.py#L57
		// Default service down time is 60s
		agentValue := computeAgentState(c.logger, 
			service.LastSeenUp.Time, 
			service.CreatedAt.Time, 
			service.CreatedAt.Valid, 
			service.LastSeenUp.Valid, 
			service.ForcedDown.Valid && service.ForcedDown.Bool, 
			config.PConfig.Nova.ServiceDownTime)

		send(agentStateDesc,
			prometheus.MustNewConstMetric(
				agentStateDesc.Desc,
				prometheus.GaugeValue,
				agentValue,
				adminState,
				disabledReason,
				nullStringToString(service.Host),
				nullStringToString(service.Uuid),
				nullStringToString(service.Binary),
				zone,
			))
	}

	return nil
}
