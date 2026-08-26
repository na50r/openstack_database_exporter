package neutron

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	neutrondb "github.com/vexxhost/openstack_database_exporter/internal/db/neutron"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	networkDesc = util.NewMetric(
		"network",
		Namespace,
		Subsystem,
		[]string{
			"id",
			"is_external",
			"is_shared",
			"name",
			"provider_network_type",
			"provider_physical_network",
			"provider_segmentation_id",
			"status",
			"subnets",
			"tags",
			"tenant_id",
			"tenant",
		},
		nil,
	)

	networksDesc = util.NewMetric(
		"networks",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	neutronUp = util.NewMetric(
		"up",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	networkAllDescs = map[string]*util.Metric{
		networkDesc.Key:  networkDesc,
		networksDesc.Key: networksDesc,
		neutronUp.Key:    neutronUp,
	}
)

type NetworkCollector struct {
	db              *sql.DB
	queries         *neutrondb.Queries
	logger          *slog.Logger
	projectResolver *project.Resolver
}

func NewNetworkCollector(db *sql.DB, logger *slog.Logger, projectResolver *project.Resolver) *NetworkCollector {
	return &NetworkCollector{
		db:      db,
		queries: neutrondb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "networks",
		),
		projectResolver: projectResolver,
	}
}

func (c *NetworkCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range networkAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *NetworkCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(networkAllDescs)...) {
		return
	}

	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	networks, err := c.queries.GetNetworks(ctx)
	if err != nil {
		c.logger.Error("failed to query networks", "error", err)
		return
	}

	for _, n := range networks {
		projectName, _ := c.projectResolver.Resolve(n.ProjectID.String)
		send(networkDesc,
			prometheus.MustNewConstMetric(
				networkDesc.Desc,
				prometheus.GaugeValue,
				0,
				n.ID,
				strconv.FormatBool(n.IsExternal == 1),
				strconv.FormatBool(n.IsShared == 1),
				n.Name.String,
				n.ProviderNetworkType.String,
				n.ProviderPhysicalNetwork.String,
				dbString(n.ProviderSegmentationID),
				n.Status.String,
				dbString(n.Subnets),
				dbString(n.Tags),
				n.ProjectID.String,
				projectName,
			))
	}

	send(networksDesc, prometheus.MustNewConstMetric(networksDesc.Desc, prometheus.GaugeValue, float64(len(networks))))
	send(neutronUp, prometheus.MustNewConstMetric(neutronUp.Desc, prometheus.GaugeValue, 1))
}

// dbString converts a sqlc interface{} value (from COALESCE/GROUP_CONCAT) to string.
// MySQL driver returns []byte for CHAR/VARCHAR columns scanned into interface{}.
func dbString(v interface{}) string {
	if v == nil {
		return ""
	}
	switch s := v.(type) {
	case []byte:
		return string(s)
	case string:
		return s
	default:
		return fmt.Sprintf("%v", v)
	}
}
