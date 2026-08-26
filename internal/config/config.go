package config

import (
	"fmt"
	"log/slog"
	"regexp"
	"time"
)

type CompiledPatterns struct {
	patterns []*regexp.Regexp
}

func NewCompiledPatterns(rawPatterns []string) (*CompiledPatterns, error) {
	cp := &CompiledPatterns{
		patterns: make([]*regexp.Regexp, 0, len(rawPatterns)),
	}
	for _, p := range rawPatterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("Invalid disabled metric pattern %q: %w", p, err)
		}
		cp.patterns = append(cp.patterns, re)
	}
	return cp, nil
}

func (cp *CompiledPatterns) Matches(metric string) bool {
	for _, re := range cp.patterns {
		if re.MatchString(metric) {
			return true
		}
	}
	return false
}

type Config struct {
	Cinder                     CinderConfig
	Neutron                    NeutronConfig
	Nova                       NovaConfig
	DisabledPatterns           *CompiledPatterns
	DisableDuplicatePrevention bool
	DynamicQueries             bool
}

type CinderConfig struct {
	DefaultGigabytesQuotas int32
	ConnectionString       string
}

type NovaConfig struct {
	CoresQuota                    int32
	FixedIPQuota                  int32
	FloatingIPQuota               int32
	InjectedFileContentBytesQuota int32
	InjectedFilePathBytesQuota    int32
	InjectedFilesQuota            int32
	InstancesQuota                int32
	KeypairsQuota                 int32
	MetadataItemsQuota            int32
	RamQuota                      int32
	SecurityGroupRulesQuota       int32
	SecurityGroupsQuota           int32
	ServerGroupMembersQuota       int32
	ServerGroupsQuota             int32
	cachedQuotas                  map[string]float64
	InstancesLimits               int32
	CoresLimits                   int32
	RamLimits                     int32
	cachedLimits                  map[string]float64
	ServiceDownTime               time.Duration
}

type NeutronConfig struct {
	FloatingIPQuotas         int32
	NetworkQuotas            int32
	PortQuotas               int32
	RbacPolicyQuotas         int32
	RouterQuotas             int32
	SecurityGroupQuotas      int32
	SecurityGroupRulesQuotas int32
	SubnetQuotas             int32
	SubnetpoolQuotas         int32
	cachedQuotas             map[string]int32
	ConnectionString         string
}

// Package level config
var PConfig Config

func SetDynamicQueries(logger *slog.Logger, keystoneUrl string, value bool) {
	if keystoneUrl == "" {
		logger.Warn("Cannot set dynamic queries if no keystone URL is provided")
		PConfig.DynamicQueries = false
	} else {
		PConfig.DynamicQueries = value
		logger.Info("Dynamic queries", "enabled", value)
	}
}

func SetDisabledMetrics(metricNames []string) error {
	var err error
	PConfig.DisabledPatterns, err = NewCompiledPatterns(metricNames)
	if err != nil {
		return err
	}
	return nil
}

func SetCinderConnectionString(value string) {
	PConfig.Cinder.ConnectionString = value
}

func SetNeutronConnectionString(value string) {
	PConfig.Neutron.ConnectionString = value
}

func SetCinderDefaultGigabytesQuotas(value int32) {
	PConfig.Cinder.DefaultGigabytesQuotas = value
}

func SetNeutronFloatingIPQuotas(value int32) {
	PConfig.Neutron.FloatingIPQuotas = value
}

func SetNeutronNetworkQuotas(value int32) {
	PConfig.Neutron.NetworkQuotas = value
}

func SetNeutronPortQuotas(value int32) {
	PConfig.Neutron.PortQuotas = value
}

func SetNeutronRbacPolicyQuotas(value int32) {
	PConfig.Neutron.RbacPolicyQuotas = value
}

func SetNeutronRouterQuotas(value int32) {
	PConfig.Neutron.RouterQuotas = value
}

func SetNeutronSecurityGroupQuotas(value int32) {
	PConfig.Neutron.SecurityGroupQuotas = value
}

func SetNeutronSecurityGroupRulesQuotas(value int32) {
	PConfig.Neutron.SecurityGroupRulesQuotas = value
}

func SetNeutronSubnetQuotas(value int32) {
	PConfig.Neutron.SubnetQuotas = value
}

func SetNeutronSubnetpoolQuotas(value int32) {
	PConfig.Neutron.SubnetpoolQuotas = value
}

func SetNovaCoresQuota(value int) {
	PConfig.Nova.CoresQuota = int32(value)
}

func SetNovaFixedIPQuota(value int) {
	PConfig.Nova.FixedIPQuota = int32(value)
}

func SetNovaFloatingIPQuota(value int) {
	PConfig.Nova.FloatingIPQuota = int32(value)
}

func SetNovaInjectedFileContentBytesQuota(value int) {
	PConfig.Nova.InjectedFileContentBytesQuota = int32(value)
}

func SetNovaInjectedFilePathBytesQuota(value int) {
	PConfig.Nova.InjectedFilePathBytesQuota = int32(value)
}

func SetNovaInjectedFilesQuota(value int) {
	PConfig.Nova.InjectedFilesQuota = int32(value)
}

func SetNovaInstancesQuota(value int) {
	PConfig.Nova.InstancesQuota = int32(value)
}

func SetNovaKeypairsQuota(value int) {
	PConfig.Nova.KeypairsQuota = int32(value)
}

func SetNovaMetadataItemsQuota(value int) {
	PConfig.Nova.MetadataItemsQuota = int32(value)
}

func SetNovaRamQuota(value int) {
	PConfig.Nova.RamQuota = int32(value)
}

func SetNovaSecurityGroupRulesQuota(value int) {
	PConfig.Nova.SecurityGroupRulesQuota = int32(value)
}

func SetNovaSecurityGroupsQuota(value int) {
	PConfig.Nova.SecurityGroupsQuota = int32(value)
}

func SetNovaServerGroupMembersQuota(value int) {
	PConfig.Nova.ServerGroupMembersQuota = int32(value)
}

func SetNovaServerGroupsQuota(value int) {
	PConfig.Nova.ServerGroupsQuota = int32(value)
}

func SetNovaRamLimits(value int) {
	PConfig.Nova.RamLimits = int32(value)
}

func SetNovaInstancesLimits(value int) {
	PConfig.Nova.InstancesLimits = int32(value)
}

func SetNovaCoresLimits(value int) {
	PConfig.Nova.CoresLimits = int32(value)
}

func SetDisableDuplicatePrevention(value bool) {
	PConfig.DisableDuplicatePrevention = value
}

func SetNovaServiceDownTime(value time.Duration) {
	PConfig.Nova.ServiceDownTime = value
}

func (c *Config) IsDisabled(component string) func(metrics ...string) bool {
	return func(metrics ...string) bool {
		if c.DisabledPatterns == nil {
			return false
		}
		for _, metric := range metrics {
			if !c.DisabledPatterns.Matches(fmt.Sprintf("%s_%s", component, metric)) {
				return false
			}
		}
		return true
	}
}

func (c *NeutronConfig) GetNeutronDefaultQuotas() map[string]int32 {
	if c.cachedQuotas == nil {
		c.cachedQuotas = map[string]int32{
			"floatingip":          c.FloatingIPQuotas,
			"network":             c.NetworkQuotas,
			"port":                c.PortQuotas,
			"rbac_policy":         c.RbacPolicyQuotas,
			"router":              c.RouterQuotas,
			"security_group":      c.SecurityGroupQuotas,
			"security_group_rule": c.SecurityGroupRulesQuotas,
			"subnet":              c.SubnetQuotas,
			"subnetpool":          c.SubnetpoolQuotas,
		}
	}
	return c.cachedQuotas
}

func (c *NovaConfig) GetNovaDefaultQuotas() map[string]float64 {
	if c.cachedQuotas == nil {
		c.cachedQuotas = map[string]float64{
			"cores":                       float64(c.CoresQuota),
			"fixed_ips":                   float64(c.FixedIPQuota),
			"floating_ips":                float64(c.FloatingIPQuota),
			"injected_file_content_bytes": float64(c.InjectedFileContentBytesQuota),
			"injected_file_path_bytes":    float64(c.InjectedFilePathBytesQuota),
			"injected_files":              float64(c.InjectedFilesQuota),
			"instances":                   float64(c.InstancesQuota),
			"key_pairs":                   float64(c.KeypairsQuota),
			"metadata_items":              float64(c.MetadataItemsQuota),
			"ram":                         float64(c.RamQuota),
			"security_group_rules":        float64(c.SecurityGroupRulesQuota),
			"security_groups":             float64(c.SecurityGroupsQuota),
			"server_group_members":        float64(c.ServerGroupMembersQuota),
			"server_groups":               float64(c.ServerGroupsQuota),
		}
	}
	return c.cachedQuotas
}

func (c *NovaConfig) GetNovaDefaultLimits() map[string]float64 {
	if c.cachedLimits == nil {
		c.cachedLimits = map[string]float64{
			"instances": float64(c.InstancesLimits),
			"cores":     float64(c.CoresLimits),
			"ram":       float64(c.RamLimits),
		}

	}
	return c.cachedLimits
}
