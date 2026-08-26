package nova

import (
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	novadb "github.com/vexxhost/openstack_database_exporter/internal/db/nova"
	novaapidb "github.com/vexxhost/openstack_database_exporter/internal/db/nova_api"
	placementdb "github.com/vexxhost/openstack_database_exporter/internal/db/placement"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	novaUpDesc = util.NewMetric(
		"up",
		Namespace,
		Subsystem,
		nil,
		nil,
	)
)

type ComputeCollector struct {
	novaDB                *sql.DB
	novaApiDB             *sql.DB
	logger                *slog.Logger
	servicesCollector     *ServicesCollector
	flavorsCollector      *FlavorsCollector
	quotasCollector       *QuotasCollector
	limitsCollector       *LimitsCollector
	computeNodesCollector *ComputeNodesCollector
	serverCollector       *ServerCollector
	pciDeviceCollector    *PCIDeviceCollector
}

func NewComputeCollector(novaDB, novaApiDB *sql.DB, placementDB *placementdb.Queries, projectResolver *project.Resolver, logger *slog.Logger) *ComputeCollector {
	novaQueries := novadb.New(novaDB)
	novaApiQueries := novaapidb.New(novaApiDB)

	return &ComputeCollector{
		novaDB:                novaDB,
		novaApiDB:             novaApiDB,
		logger:                logger,
		servicesCollector:     NewServicesCollector(logger, novaQueries, novaApiQueries),
		flavorsCollector:      NewFlavorsCollector(logger, novaQueries, novaApiQueries),
		quotasCollector:       NewQuotasCollector(logger, novaQueries, novaApiQueries, placementDB, projectResolver),
		limitsCollector:       NewLimitsCollector(logger, novaQueries, novaApiQueries, placementDB, projectResolver),
		computeNodesCollector: NewComputeNodesCollector(logger, novaQueries, novaApiQueries),
		serverCollector:       NewServerCollector(logger, novaQueries, novaApiQueries, projectResolver),
		pciDeviceCollector:    NewPCIDeviceCollector(logger, novaQueries, novaApiQueries, projectResolver),
	}
}

func (c *ComputeCollector) Describe(ch chan<- *prometheus.Desc) {
	if !isDisabled(novaUpDesc.Key) {
		ch <- novaUpDesc.Desc
	}
	c.servicesCollector.Describe(ch)
	c.flavorsCollector.Describe(ch)
	c.quotasCollector.Describe(ch)
	c.limitsCollector.Describe(ch)
	c.computeNodesCollector.Describe(ch)
	c.serverCollector.Describe(ch)
	c.pciDeviceCollector.Describe(ch)
}

func (c *ComputeCollector) Collect(ch chan<- prometheus.Metric) {
	// Track if any sub-collector fails
	var hasError bool

	// Collect metrics from all sub-collectors
	if err := c.servicesCollector.Collect(ch); err != nil {
		c.logger.Error("Services collector failed", "error", err)
		hasError = true
	}

	if err := c.flavorsCollector.Collect(ch); err != nil {
		c.logger.Error("Flavors collector failed", "error", err)
		hasError = true
	}

	if err := c.quotasCollector.Collect(ch); err != nil {
		c.logger.Error("Quotas collector failed", "error", err)
		hasError = true
	}

	if err := c.limitsCollector.Collect(ch); err != nil {
		c.logger.Error("Limits collector failed", "error", err)
		hasError = true
	}

	if err := c.computeNodesCollector.Collect(ch); err != nil {
		c.logger.Error("Compute nodes collector failed", "error", err)
		hasError = true
	}

	if err := c.serverCollector.Collect(ch); err != nil {
		c.logger.Error("Server collector failed", "error", err)
		hasError = true
	}

	if err := c.pciDeviceCollector.Collect(ch); err != nil {
		c.logger.Error("PCI device collector failed", "error", err)
		hasError = true
	}

	// Emit single up metric based on overall success/failure
	upValue := float64(1)
	if hasError {
		upValue = 0
	}
	send := util.NewSender(ch, c.logger, isDisabled)
	send(novaUpDesc, prometheus.MustNewConstMetric(
		novaUpDesc.Desc,
		prometheus.GaugeValue,
		upValue,
	))
}
