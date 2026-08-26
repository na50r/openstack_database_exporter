package keystone

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/api"
	keystonedb "github.com/vexxhost/openstack_database_exporter/internal/db/keystone"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	domainsCountDesc = util.NewMetric(
		"domains",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	domainsInfoDesc = util.NewMetric(
		"domain_info",
		Namespace,
		Subsystem,
		[]string{
			"description",
			"enabled",
			"id",
			"name",
		},
		nil,
	)

	domainAllDescs = map[string]*util.Metric{
		domainsCountDesc.Key: domainsCountDesc,
		domainsInfoDesc.Key:  domainsInfoDesc,
	}
)

type DomainsCollector struct {
	db      *sql.DB
	queries *keystonedb.Queries
	logger  *slog.Logger
}

func NewDomainsCollector(db *sql.DB, logger *slog.Logger) *DomainsCollector {
	return &DomainsCollector{
		db:      db,
		queries: keystonedb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "domains",
		),
	}
}

func (c *DomainsCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range domainAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *DomainsCollector) Collect(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(domainAllDescs)...) {
		return nil
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	rows, err := c.queries.GetDomainMetrics(ctx)
	if err != nil {
		c.logger.Error("Failed to query domains", "error", err)
		return err
	}

	var domains []api.Domain
	if len(rows) < 5 {
		caller := api.GetCaller()
		if caller == nil {
			c.logger.Error("API caller is nil, cannot fall back to API")
			return err
		}
		apiDomains, err := caller.GetDomainsWithTimeout(30)
		if err != nil {
			c.logger.Error("Failed to load domains from API", "error", err)
			return err
		}
		domains = apiDomains
	} else {
		domains = make([]api.Domain, 0, len(rows))
		for _, row := range rows {
			domains = append(domains, api.Domain{
				ID:          row.ID,
				Description: row.Description,
				Enabled:     row.Enabled.Valid && row.Enabled.Bool,
				Name:        row.Name,
			})
		}
	}

	// domains count
	send(domainsCountDesc,
		prometheus.MustNewConstMetric(
			domainsCountDesc.Desc,
			prometheus.GaugeValue,
			float64(len(domains)),
		))

	// domain_info metrics
	for _, domain := range domains {
		enabled := "false"
		if domain.Enabled {
			enabled = "true"
		}

		send(domainsInfoDesc,
			prometheus.MustNewConstMetric(
				domainsInfoDesc.Desc,
				prometheus.GaugeValue,
				1,
				domain.Description,
				enabled,
				domain.ID,
				domain.Name,
			))
	}
	return nil

}
