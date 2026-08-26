package nova

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	"github.com/vexxhost/openstack_database_exporter/internal/db/nova"
	"github.com/vexxhost/openstack_database_exporter/internal/db/nova_api"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	// Known server statuses from the original openstack-exporter: 
	// https://github.com/openstack-exporter/openstack-exporter/blob/0281440e0b6b64b5f0ea5d258d4f0e20ff919174/exporters/nova.go#L30-L52
	knownServerStatusesMap = map[string]int{
		"ACTIVE":            0,
		"BUILD":             1,  // The server has not finished the original build process.
		"BUILD(spawning)":   2,  // The server has not finished the original build process but networking works (HP Cloud specific)
		"DELETED":           3,  // The server is deleted.
		"ERROR":             4,  // The server is in error.
		"HARD_REBOOT":       5,  // The server is hard rebooting.
		"PASSWORD":          6,  // The password is being reset on the server.
		"REBOOT":            7,  // The server is in a soft reboot state.
		"REBUILD":           8,  // The server is currently being rebuilt from an image.
		"RESCUE":            9,  // The server is in rescue mode.
		"RESIZE":            10, // Server is performing the differential copy of data that changed during its initial copy.
		"SHUTOFF":           11, // The virtual machine (VM) was powered down by the user, but not through the OpenStack Compute API.
		"SUSPENDED":         12, // The server is suspended, either by request or necessity.
		"UNKNOWN":           13, // The state of the server is unknown. Contact your cloud provider.
		"VERIFY_RESIZE":     14, // System is awaiting confirmation that the server is operational after a move or resize.
		"MIGRATING":         15, // The server is migrating. This is caused by a live migration (moving a server that is active) action.
		"PAUSED":            16, // The server is paused.
		"REVERT_RESIZE":     17, // The resize or migration of a server failed for some reason. The destination server is being cleaned up and the original source server is restarting.
		"SHELVED":           18, // The server is in shelved state. Depends on the shelve offload time, the server will be automatically shelved off loaded.
		"SHELVED_OFFLOADED": 19, // The shelved server is offloaded (removed from the compute host) and it needs unshelved action to be used again.
		"SOFT_DELETED":      20, // The server is marked as deleted but will remain in the cloud for some configurable amount of time.
	}

	// vmStateToAPIStatus maps Nova DB vm_state values to API-level status names.
	// This replicates the _STATE_MAP from nova/api/openstack/common.py.
	// When task_state is set, taskStateOverrides provides additional mappings.
	vmStateToAPIStatus = map[string]string{
		"active":            "ACTIVE",
		"building":          "BUILD",
		"stopped":           "SHUTOFF",
		"resized":           "VERIFY_RESIZE",
		"paused":            "PAUSED",
		"suspended":         "SUSPENDED",
		"rescued":           "RESCUE",
		"error":             "ERROR",
		"deleted":           "DELETED",
		"soft-delete":       "SOFT_DELETED",
		"shelved":           "SHELVED",
		"shelved_offloaded": "SHELVED_OFFLOADED",
	}

	// taskStateOverrides maps (vm_state, task_state) pairs to API status overrides.
	// Keyed by vm_state, then by task_state.
	taskStateOverrides = map[string]map[string]string{
		"active": {
			"shelving":                      "SHELVED",
			"shelving_image_pending_upload": "SHELVED",
			"shelving_image_uploading":      "SHELVED",
			"shelving_offloading":           "SHELVED",
			"rebuilding":                    "REBUILD",
			"rebuild_block_device_mapping":  "REBUILD",
			"rebuild_spawning":              "REBUILD",
			"migrating":                     "MIGRATING",
			"resize_prep":                   "RESIZE",
			"resize_migrating":              "RESIZE",
			"resize_migrated":               "RESIZE",
			"resize_finish":                 "RESIZE",
		},
		"stopped": {
			"resize_prep":                  "RESIZE",
			"resize_migrating":             "RESIZE",
			"resize_migrated":              "RESIZE",
			"resize_finish":                "RESIZE",
			"rebuilding":                   "REBUILD",
			"rebuild_block_device_mapping": "REBUILD",
			"rebuild_spawning":             "REBUILD",
		},
		"resized": {
			"resize_reverting": "REVERT_RESIZE",
		},
		"paused": {
			"migrating": "MIGRATING",
		},
	}
)

// ServerCollector collects metrics about Nova servers (instances)
type ServerCollector struct {
	logger          *slog.Logger
	novaDB          *nova.Queries
	novaAPIDB       *nova_api.Queries
	serverMetrics   map[string]*util.Metric
	projectResolver *project.Resolver
}

// NewServerCollector creates a new server collector
func NewServerCollector(logger *slog.Logger, novaDB *nova.Queries, novaAPIDB *nova_api.Queries, projectResolver *project.Resolver) *ServerCollector {
	return &ServerCollector{
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "server",
		),
		projectResolver: projectResolver,
		novaDB:          novaDB,
		novaAPIDB:       novaAPIDB,
		serverMetrics: map[string]*util.Metric{
			"server_local_gb": util.NewMetric(
				"server_local_gb",
				Namespace,
				Subsystem,
				[]string{"id", "name", "tenant_id", "tenant"},
				nil,
			),
			"server_status": util.NewMetric(
				"server_status",
				Namespace,
				Subsystem,
				[]string{"address_ipv4", "address_ipv6", "availability_zone", "flavor_id", "flavor", "host_id", "hypervisor_hostname", "id", "instance_libvirt", "name", "status", "tenant_id", "tenant", "user_id", "uuid"},
				nil,
			),
			"total_vms": util.NewMetric(
				"total_vms",
				Namespace,
				Subsystem,
				nil,
				nil,
			),
			"availability_zones": util.NewMetric(
				"availability_zones",
				Namespace,
				Subsystem,
				nil,
				nil,
			),
			"server_vcpus": util.NewMetric(
				"server_vcpus",
				Namespace,
				Subsystem,
				[]string{"tenant_id", "tenant", "host_id", "hypervisor_hostname", "id", "user_id", "name", "status"},
				nil,
			),
			"server_memory_mb": util.NewMetric(
				"server_memory_mb",
				Namespace,
				Subsystem,
				[]string{"tenant_id", "tenant", "host_id", "hypervisor_hostname", "id", "user_id", "name", "status"},
				nil,
			),
		},
	}
}

// Describe implements the prometheus.Collector interface
func (c *ServerCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, desc := range c.serverMetrics {
		ch <- desc.Desc
	}
}

// Collect implements the prometheus.Collector interface
func (c *ServerCollector) Collect(ch chan<- prometheus.Metric) error {
	return c.collectServerMetrics(ch)
}

func (c *ServerCollector) collectServerMetrics(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(c.serverMetrics)...) {
		return nil
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	instances, err := c.novaDB.GetInstances(ctx)
	if err != nil {
		return err
	}

	// Build flavor map: integer ID -> flavorid UUID
	flavors, err := c.novaAPIDB.GetFlavors(ctx)
	if err != nil {
		return err
	}
	flavorIDMap := make(map[int32]string, len(flavors))
	flavorNameMap := make(map[int32]string, len(flavors))

	for _, f := range flavors {
		flavorIDMap[f.ID] = f.Flavorid
		flavorNameMap[f.ID] = f.Name
	}

	// Count total VMs and availability zones
	totalVMs := len(instances)
	azSet := make(map[string]bool)

	for _, instance := range instances {
		if instance.AvailabilityZone.Valid && instance.AvailabilityZone.String != "" {
			azSet[instance.AvailabilityZone.String] = true
		}
		projectName, _ := c.projectResolver.Resolve(instance.ProjectID.String)

		// Server local GB - using root_gb from instance
		send(c.serverMetrics["server_local_gb"],
			prometheus.MustNewConstMetric(
				c.serverMetrics["server_local_gb"].Desc,
				prometheus.GaugeValue,
				float64(instance.RootGb.Int32),
				instance.Uuid,
				instance.DisplayName.String,
				instance.ProjectID.String,
				projectName,
			))

		// Server status - detailed instance information using proper status mapping
		// Translate vm_state (+task_state) to API-level status name
		apiStatus := resolveServerStatus(instance.VmState.String, instance.TaskState.String)
		statusValue := float64(mapServerStatus(apiStatus))

		// Build instance name for libvirt
		instanceLibvirt := fmt.Sprintf("instance-%08x", instance.ID)

		// Compute host_id as SHA-224(project_id + host) to match API behavior
		hostID := ""
		if instance.ProjectID.Valid && instance.Host.Valid {
			hash := sha256.Sum224([]byte(instance.ProjectID.String + instance.Host.String))
			hostID = fmt.Sprintf("%x", hash)
		}

		// Map instance_type_id to flavorid UUID
		flavorID := ""
		flavorName := ""
		if instance.InstanceTypeID.Valid {
			if fid, ok := flavorIDMap[instance.InstanceTypeID.Int32]; ok {
				flavorID = fid
			}
			if fn, ok := flavorNameMap[instance.InstanceTypeID.Int32]; ok {
				flavorName = fn
			}
		}

		send(c.serverMetrics["server_status"],
			prometheus.MustNewConstMetric(
				c.serverMetrics["server_status"].Desc,
				prometheus.GaugeValue,
				statusValue,
				"", // address_ipv4 - would need separate query for fixed IPs
				"", // address_ipv6 - would need separate query for fixed IPs
				instance.AvailabilityZone.String,
				flavorID,
				flavorName,
				hostID,
				instance.Node.String, // hypervisor_hostname same as host in simple setups
				instance.Uuid,
				instanceLibvirt,
				instance.DisplayName.String,
				apiStatus,
				instance.ProjectID.String,
				projectName,
				instance.UserID.String,
				instance.Uuid,
			))

		send(c.serverMetrics["server_vcpus"],
			prometheus.MustNewConstMetric(
				c.serverMetrics["server_vcpus"].Desc,
				prometheus.GaugeValue,
				float64(instance.Vcpus.Int32),
				instance.ProjectID.String,
				projectName,
				hostID,
				instance.Node.String,
				instance.Uuid,
				instance.UserID.String,
				instance.DisplayName.String,
				apiStatus,
			))

		send(c.serverMetrics["server_memory_mb"],
			prometheus.MustNewConstMetric(
				c.serverMetrics["server_memory_mb"].Desc,
				prometheus.GaugeValue,
				float64(instance.MemoryMb.Int32),
				instance.ProjectID.String,
				projectName,
				hostID,
				instance.Node.String,
				instance.Uuid,
				instance.UserID.String,
				instance.DisplayName.String,
				apiStatus,
			))
	}

	// Emit total VMs count
	send(c.serverMetrics["total_vms"],
		prometheus.MustNewConstMetric(
			c.serverMetrics["total_vms"].Desc,
			prometheus.GaugeValue,
			float64(totalVMs),
		))

	// Emit availability zones count
	send(c.serverMetrics["availability_zones"],
		prometheus.MustNewConstMetric(
			c.serverMetrics["availability_zones"].Desc,
			prometheus.GaugeValue,
			float64(len(azSet)),
		))

	return nil
}

func mapServerStatus(status string) int {
	if v, ok := knownServerStatusesMap[status]; ok {
		return v
	}
	return -1
}

// resolveServerStatus translates a Nova DB vm_state (+ optional task_state)
// into the API-level status string, matching nova/api/openstack/common.py _STATE_MAP.
func resolveServerStatus(vmState, taskState string) string {
	// Check for task_state override first
	if taskState != "" {
		if overrides, ok := taskStateOverrides[vmState]; ok {
			if status, ok := overrides[taskState]; ok {
				return status
			}
		}
	}

	// Fall back to the default vm_state mapping
	if status, ok := vmStateToAPIStatus[vmState]; ok {
		return status
	}

	// Unknown vm_state — return uppercased as last resort
	return strings.ToUpper(vmState)
}
