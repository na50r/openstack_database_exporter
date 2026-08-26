package main

import (
	"net/http"
	"os"

	"github.com/alecthomas/kingpin/v2"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/common/promslog"
	"github.com/prometheus/common/promslog/flag"
	"github.com/prometheus/common/version"
	"github.com/prometheus/exporter-toolkit/web"
	webflag "github.com/prometheus/exporter-toolkit/web/kingpinflag"

	"github.com/vexxhost/openstack_database_exporter/internal/api"
	"github.com/vexxhost/openstack_database_exporter/internal/config"

	"github.com/vexxhost/openstack_database_exporter/internal/collector"
)

var DEFAULT_OS_CLIENT_CONFIG = "/etc/openstack/clouds.yaml"

var (
	metricsPath = kingpin.Flag(
		"web.telemetry-path",
		"Path under which to expose metrics.",
	).Default("/metrics").String()
	toolkitFlags = webflag.AddFlags(kingpin.CommandLine, ":9180")

	// Database connection flags
	cinderDatabaseURL = kingpin.Flag(
		"cinder.database-url",
		"Cinder database connection URL (oslo.db format)",
	).Envar("CINDER_DATABASE_URL").String()
	glanceDatabaseURL = kingpin.Flag(
		"glance.database-url",
		"Glance database connection URL (oslo.db format)",
	).Envar("GLANCE_DATABASE_URL").String()
	heatDatabaseURL = kingpin.Flag(
		"heat.database-url",
		"Heat database connection URL (oslo.db format)",
	).Envar("HEAT_DATABASE_URL").String()
	ironicDatabaseURL = kingpin.Flag(
		"ironic.database-url",
		"Ironic database connection URL (oslo.db format)",
	).Envar("IRONIC_DATABASE_URL").String()
	keystoneDatabaseURL = kingpin.Flag(
		"keystone.database-url",
		"Keystone database connection URL (oslo.db format)",
	).Envar("KEYSTONE_DATABASE_URL").String()
	magnumDatabaseURL = kingpin.Flag(
		"magnum.database-url",
		"Magnum database connection URL (oslo.db format)",
	).Envar("MAGNUM_DATABASE_URL").String()
	manilaDatabaseURL = kingpin.Flag(
		"manila.database-url",
		"Manila database connection URL (oslo.db format)",
	).Envar("MANILA_DATABASE_URL").String()
	neutronDatabaseURL = kingpin.Flag(
		"neutron.database-url",
		"Neutron database connection URL (oslo.db format)",
	).Envar("NEUTRON_DATABASE_URL").String()
	octaviaDatabaseURL = kingpin.Flag(
		"octavia.database-url",
		"Octavia database connection URL (oslo.db format)",
	).Envar("OCTAVIA_DATABASE_URL").String()
	placementDatabaseURL = kingpin.Flag(
		"placement.database-url",
		"Placement database connection URL (oslo.db format)",
	).Envar("PLACEMENT_DATABASE_URL").String()
	novaDatabaseURL = kingpin.Flag(
		"nova.database-url",
		"Nova database connection URL (oslo.db format)",
	).Envar("NOVA_DATABASE_URL").String()
	novaAPIDatabaseURL = kingpin.Flag(
		"nova-api.database-url",
		"Nova API database connection URL (oslo.db format)",
	).Envar("NOVA_API_DATABASE_URL").String()
	projectCacheTTL = kingpin.Flag(
		"project-cache-ttl",
		"TTL for the keystone project name cache (default 5m).",
	).Default("5m").Envar("PROJECT_CACHE_TTL").Duration()

	// API flags
	endPointType = kingpin.Flag(
		"endpointType",
		"openstack endpoint type to use (i.e. public, internal, admin)",
	).Default("public").String()

	osClientConfig = kingpin.Flag(
		"os-client-config",
		"Path to the cloud configuration file",
	).Default(DEFAULT_OS_CLIENT_CONFIG).String()

	cloud = kingpin.Flag(
		"cloud",
		"name or id of the cloud to gather metrics from",
	).Default("default").String()

	serviceNames = kingpin.Flag(
		"services",
		"names of services for which API should be used, (i.e --services network --services volume)",
	).Default("network").Strings()

	// Config flags
	cinderDefaultGigabytesQuotas = kingpin.Flag(
		"cinder.default-gigabytes-quotas",
		"Default in 1000",
	).Default("1000").Int32()

	neutronFloatingIPQuotas = kingpin.Flag(
		"neutron.default-floatingip-quotas",
		"Default floating IP quota",
	).Default("10").Int32()

	neutronNetworkQuotas = kingpin.Flag(
		"neutron.default-network-quotas",
		"Default network quota",
	).Default("10").Int32()

	neutronPortQuotas = kingpin.Flag(
		"neutron.default-port-quotas",
		"Default port quota",
	).Default("100").Int32()

	neutronRbacPolicyQuotas = kingpin.Flag(
		"neutron.default-rbac-policy-quotas",
		"Default RBAC policy quota",
	).Default("10").Int32()

	neutronRouterQuotas = kingpin.Flag(
		"neutron.default-router-quotas",
		"Default router quota",
	).Default("3").Int32()

	neutronSecurityGroupQuotas = kingpin.Flag(
		"neutron.default-security-group-quotas",
		"Default security group quota",
	).Default("20").Int32()

	neutronSecurityGroupRulesQuotas = kingpin.Flag(
		"neutron.default-security-group-rules-quotas",
		"Default security group rules quota",
	).Default("200").Int32()

	neutronSubnetQuotas = kingpin.Flag(
		"neutron.default-subnet-quotas",
		"Default subnet quota",
	).Default("20").Int32()

	neutronSubnetpoolQuotas = kingpin.Flag(
		"neutron.default-subnetpool-quotas",
		"Default subnetpool quota (-1 means unlimited)",
	).Default("-1").Int32()
	novaCoresQuota = kingpin.Flag(
		"nova.default-cores-quota",
		"Default cores quota",
	).Default("20").Int()

	novaFixedIPQuota = kingpin.Flag(
		"nova.default-fixed-ips-quota",
		"Default fixed IP quota (-1 means unlimited)",
	).Default("0").Int()

	novaFloatingIPQuota = kingpin.Flag(
		"nova.default-floating-ips-quota",
		"Default floating IP quota (-1 means unlimited)",
	).Default("0").Int()

	novaInjectedFileContentBytesQuota = kingpin.Flag(
		"nova.default-injected-file-content-bytes-quota",
		"Default injected file content bytes quota",
	).Default("0").Int()

	novaInjectedFilePathBytesQuota = kingpin.Flag(
		"nova.default-injected-file-path-bytes-quota",
		"Default injected file path bytes quota",
	).Default("0").Int()

	novaInjectedFilesQuota = kingpin.Flag(
		"nova.default-injected-files-quota",
		"Default injected files quota",
	).Default("0").Int()

	novaInstancesQuota = kingpin.Flag(
		"nova.default-instances-quota",
		"Default instances quota",
	).Default("10").Int()

	novaKeypairsQuota = kingpin.Flag(
		"nova.default-keypairs-quota",
		"Default keypairs quota",
	).Default("100").Int()

	novaMetadataItemsQuota = kingpin.Flag(
		"nova.default-metadata-items-quota",
		"Default metadata items quota",
	).Default("128").Int()

	novaRamQuota = kingpin.Flag(
		"nova.default-ram-quota",
		"Default RAM quota (MB)",
	).Default("81920").Int()

	novaSecurityGroupRulesQuota = kingpin.Flag(
		"nova.default-security-group-rules-quota",
		"Default security group rules quota (-1 means unlimited)",
	).Default("0").Int()

	novaSecurityGroupsQuota = kingpin.Flag(
		"nova.default-security-groups-quota",
		"Default security groups quota",
	).Default("10").Int()

	novaServerGroupMembersQuota = kingpin.Flag(
		"nova.default-server-group-members-quota",
		"Default server group members quota",
	).Default("10").Int()

	novaServerGroupsQuota = kingpin.Flag(
		"nova.default-server-groups-quota",
		"Default server groups quota",
	).Default("10").Int()

	novaRamLimits = kingpin.Flag(
		"nova.default-ram-limits",
		"Default RAM limits (MB)",
	).Default("81920").Int()

	novaCoresLimit = kingpin.Flag(
		"nova.default-cores-limits",
		"Default cores limits",
	).Default("20").Int()

	novaInstancesLimit = kingpin.Flag(
		"nova.default-instances-limits",
		"Default instances limit",
	).Default("10").Int()

	disabledMetrics = kingpin.Flag("disable-metric",
		"multiple --disable-metric can be specified in the format: service-metric (i.e: cinder_volume_gb)").
		Default("dummy").Short('d').Strings()

	disableDuplicatePrevention = kingpin.Flag(
		"disable-duplicate-prevention",
		"Disables duplicate prevention for the sake of performance & memory (Warning: Can lead to crashes if exporter is exposed to duplicate metrics)",
	).Bool()
	dynamicQueries = kingpin.Flag(
		"dynamic-queries",
		"Enables dynamic queries, useful for cases where the db provides too much information and we want to filter the SQL query based on known information. Currently only implemented for cinder quotas, retrieves only quotas from known projects",
	).Bool()
	novaServiceDownTime = kingpin.Flag(
		"nova.service-down-time",
		"Default 60s, only useful for cases where nova.CONF.servicegroup_driver=db (default) is used. May not report correct information in other cases!",
	).Default("60s").Duration()
)

func main() {

	promslogConfig := &promslog.Config{}
	flag.AddFlags(kingpin.CommandLine, promslogConfig)

	kingpin.Version(version.Print("openstack_database_exporter"))
	kingpin.HelpFlag.Short('h')
	kingpin.Parse()

	logger := promslog.New(promslogConfig)

	logger.Info("Starting openstack_database_exporter", "version", version.Info())
	logger.Info("Build context", "build_context", version.BuildContext())

	// Client config for API access
	if *osClientConfig != DEFAULT_OS_CLIENT_CONFIG {
		logger.Debug("Setting Env var OS_CLIENT_CONFIG_FILE", "os_client_config_file", *osClientConfig)
		os.Setenv("OS_CLIENT_CONFIG_FILE", *osClientConfig)
	}

	// Non-breaking change
	hasIdentity := false
	for _, s := range *serviceNames {
		if s == "identity" {
			hasIdentity = true
			break
		}
	}
	if !hasIdentity {
		*serviceNames = append(*serviceNames, "identity")
	}

	api.Init(logger, *serviceNames, *cloud, *endPointType)
	reg := collector.NewRegistry(collector.Config{
		CinderDatabaseURL:    *cinderDatabaseURL,
		GlanceDatabaseURL:    *glanceDatabaseURL,
		HeatDatabaseURL:      *heatDatabaseURL,
		IronicDatabaseURL:    *ironicDatabaseURL,
		KeystoneDatabaseURL:  *keystoneDatabaseURL,
		MagnumDatabaseURL:    *magnumDatabaseURL,
		ManilaDatabaseURL:    *manilaDatabaseURL,
		NeutronDatabaseURL:   *neutronDatabaseURL,
		OctaviaDatabaseURL:   *octaviaDatabaseURL,
		PlacementDatabaseURL: *placementDatabaseURL,
		NovaDatabaseURL:      *novaDatabaseURL,
		NovaAPIDatabaseURL:   *novaAPIDatabaseURL,
		ProjectCacheTTL:      *projectCacheTTL,
	}, logger)

	if _, err := os.Stat(*osClientConfig); err != nil {
		logger.Error("Could not read config file, using only db exporter", "error", err)
	}

	for _, s := range *serviceNames {
		logger.Debug(s)
	}

	// Set config values
	config.SetCinderConnectionString(*cinderDatabaseURL)
	config.SetNeutronConnectionString(*neutronDatabaseURL)

	config.SetCinderDefaultGigabytesQuotas(*cinderDefaultGigabytesQuotas)

	config.SetNeutronFloatingIPQuotas(*neutronFloatingIPQuotas)
	config.SetNeutronNetworkQuotas(*neutronNetworkQuotas)
	config.SetNeutronPortQuotas(*neutronPortQuotas)
	config.SetNeutronRbacPolicyQuotas(*neutronRbacPolicyQuotas)
	config.SetNeutronRouterQuotas(*neutronRbacPolicyQuotas)
	config.SetNeutronRouterQuotas(*neutronRouterQuotas)
	config.SetNeutronSecurityGroupQuotas(*neutronSecurityGroupQuotas)
	config.SetNeutronSecurityGroupRulesQuotas(*neutronSecurityGroupRulesQuotas)
	config.SetNeutronSubnetQuotas(*neutronSubnetQuotas)
	config.SetNeutronSubnetpoolQuotas(*neutronSubnetpoolQuotas)

	config.SetNovaCoresQuota(*novaCoresQuota)
	config.SetNovaFixedIPQuota(*novaFixedIPQuota)
	config.SetNovaFloatingIPQuota(*novaFloatingIPQuota)
	config.SetNovaInjectedFileContentBytesQuota(*novaInjectedFileContentBytesQuota)
	config.SetNovaInjectedFilePathBytesQuota(*novaInjectedFilePathBytesQuota)
	config.SetNovaInjectedFilesQuota(*novaInjectedFilesQuota)
	config.SetNovaInstancesQuota(*novaInstancesQuota)
	config.SetNovaKeypairsQuota(*novaKeypairsQuota)
	config.SetNovaMetadataItemsQuota(*novaMetadataItemsQuota)
	config.SetNovaRamQuota(*novaRamQuota)
	config.SetNovaSecurityGroupRulesQuota(*novaSecurityGroupRulesQuota)
	config.SetNovaSecurityGroupsQuota(*novaSecurityGroupsQuota)
	config.SetNovaServerGroupMembersQuota(*novaServerGroupMembersQuota)
	config.SetNovaServerGroupsQuota(*novaServerGroupsQuota)
	config.SetNovaRamLimits(*novaRamLimits)
	config.SetNovaCoresLimits(*novaCoresLimit)
	config.SetNovaInstancesLimits(*novaInstancesLimit)
	config.SetDisableDuplicatePrevention(*disableDuplicatePrevention)
	config.SetDynamicQueries(logger, *keystoneDatabaseURL, *dynamicQueries)
	config.SetNovaServiceDownTime(*novaServiceDownTime)
	err := config.SetDisabledMetrics(*disabledMetrics)
	if err != nil {
		logger.Error("Failed to parse disabled patterns", "error", err)
	}

	var disabledMetrics_ = *disabledMetrics
	if disabledMetrics_[0] != "dummy" {
		logger.Info("List of disabled metrics", "metrics", *disabledMetrics)
	}

	http.Handle(*metricsPath, promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	if *metricsPath != "/" && *metricsPath != "" {
		landingPage, err := web.NewLandingPage(web.LandingConfig{
			Name:        "OpenStack Database Exporter",
			Description: "Prometheus Exporter for OpenStack Databases",
			Version:     version.Info(),
			Profiling:   "false",
			Links: []web.LandingLinks{
				{Address: *metricsPath, Text: "Metrics"},
			},
		})
		if err != nil {
			logger.Error("failed to create landing page", "err", err)
			os.Exit(1)
		}
		http.Handle("/", landingPage)
	}

	srv := &http.Server{}
	if err := web.ListenAndServe(srv, toolkitFlags, logger); err != nil {
		logger.Error("Error starting HTTP server", "err", err)
		os.Exit(1)
	}
}
