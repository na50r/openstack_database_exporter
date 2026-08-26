package octavia

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	octaviadb "github.com/vexxhost/openstack_database_exporter/internal/db/octavia"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	amphoraStatusDesc = util.NewMetric(
		"amphora_status",
		Namespace,
		Subsystem,
		[]string{
			"id",
			"loadbalancer_id",
			"compute_id",
			"status",
			"role",
			"lb_network_ip",
			"ha_ip",
			"cert_expiration",
		},
		nil,
	)

	totalAmphoraeDesc = util.NewMetric(
		"total_amphorae",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	amphoraAllDescs = map[string]*util.Metric{
		amphoraStatusDesc.Key : amphoraStatusDesc,
		totalAmphoraeDesc.Key : totalAmphoraeDesc,
	}
)

type AmphoraCollector struct {
	db      *sql.DB
	queries *octaviadb.Queries
	logger  *slog.Logger
}

func NewAmphoraCollector(db *sql.DB, logger *slog.Logger) *AmphoraCollector {
	return &AmphoraCollector{
		db:      db,
		queries: octaviadb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "amphora",
		),
	}
}

func (c *AmphoraCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range amphoraAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *AmphoraCollector) Collect(ch chan<- prometheus.Metric) {
	if isDisabled(util.MapKeys(amphoraAllDescs)...) {
		return
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	amphorae, err := c.queries.GetAllAmphora(ctx)
	if err != nil {
		c.logger.Error("failed to query", "error", err)
		return
	}

	for _, amphora := range amphorae {
		certExp := ""
		if amphora.CertExpiration.Valid {
			certExp = amphora.CertExpiration.Time.Format(time.RFC3339)
		}

		send(amphoraStatusDesc,
			prometheus.MustNewConstMetric(
			amphoraStatusDesc.Desc,
			prometheus.GaugeValue,
			util.StatusToValue(amphora.Status, []string{
				"BOOTING",
				"ALLOCATED",
				"READY",
				"PENDING_CREATE",
				"PENDING_DELETE",
				"ERROR",
			}),
			amphora.ID,
			amphora.LoadBalancerID.String,
			amphora.ComputeID.String,
			amphora.Status,
			amphora.Role.String,
			amphora.LbNetworkIp.String,
			amphora.HaIp.String,
			certExp,
		))
	}

	send(totalAmphoraeDesc,
		prometheus.MustNewConstMetric(
		totalAmphoraeDesc.Desc,
		prometheus.GaugeValue,
		float64(len(amphorae)),
	))
}
