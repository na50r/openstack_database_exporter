package nova

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/spf13/cast"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	"github.com/vexxhost/openstack_database_exporter/internal/db/nova"
	novadb "github.com/vexxhost/openstack_database_exporter/internal/db/nova"
	"github.com/vexxhost/openstack_database_exporter/internal/db/nova_api"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	pciDevicesDesc = util.NewMetric(
		"pci_devices",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	pciDeviceDesc = util.NewMetric(
		"pci_device",
		Namespace,
		Subsystem,
		[]string{
			"id",
			"instance_uuid",
			"status",
			"hypervisor_hostname",
			"project_id",
			"alias_name",
			"numa_policy",
			"is_new",
			"dev_type",
			"project_name",
			"instance_name",
			"host",
			"flavor_id",
			"flavor",
			"flavor_gpu",
			"gpu_identifier",
		},
		nil,
	)

	pciMapping = util.NewMetric(
		"pci_mapping",
		Namespace,
		Subsystem,
		[]string{
			"gpu_identifier",
			"GPU",
		},
		nil,
	)

	pciDevicesAllDescs = map[string]*util.Metric{
		pciDeviceDesc.Key:  pciDeviceDesc,
		pciDevicesDesc.Key: pciDevicesDesc,
	}
)

type PCIDeviceCollector struct {
	logger          *slog.Logger
	novaDB          *novadb.Queries
	projectResolver *project.Resolver
	novaAPIDB       *nova_api.Queries
}

type PCIRequest struct {
	Count       int       `json:"count"`
	Spec        []PCISpec `json:"spec"`
	AliasName   string    `json:"alias_name"`
	IsNew       bool      `json:"is_new"`
	NUMAPolicy  string    `json:"numa_policy"`
	RequestID   string    `json:"request_id"`
	RequesterID string    `json:"requester_id"`
}

type PCISpec struct {
	VendorID  string `json:"vendor_id"`
	ProductID string `json:"product_id"`
	DevType   string `json:"dev_type"`
}

func NewPCIDeviceCollector(logger *slog.Logger, novaDB *nova.Queries, novaAPIDB *nova_api.Queries, projectResolver *project.Resolver) *PCIDeviceCollector {
	return &PCIDeviceCollector{
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "pci_devices",
		),
		novaDB:          novaDB,
		novaAPIDB:       novaAPIDB,
		projectResolver: projectResolver,
	}
}

func (c *PCIDeviceCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range pciDevicesAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

type GPUFlavor struct {
	FlavorId string
	Fname    string
	FGPU     string
}

func (c *PCIDeviceCollector) Collect(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(pciDevicesAllDescs)...) {
		return nil
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	allProjectIDs := make(map[string]string) // projectID -> projectName
	for pid, info := range c.projectResolver.AllProjects() {
		if _, exists := allProjectIDs[pid]; !exists {
			allProjectIDs[pid] = info.Name
		}
	}

	pciDs, err := c.novaDB.GetPCIDevices(ctx)
	if err != nil {
		c.logger.Error("failed to query", "error", err)
		return err
	}

	// Build flavor map: integer ID -> flavorid UUID
	flavors, err := c.novaAPIDB.GetGPUFlavors(ctx)
	if err != nil {
		return err
	}
	flavorMap := make(map[int32]GPUFlavor, len(flavors))
	for _, f := range flavors {
		if f.Gpu.Valid {
			flavorMap[f.ID] = GPUFlavor{FlavorId: f.Flavorid, Fname: f.Name, FGPU: f.Gpu.String}
		}
	}

	pciMap := make(map[string][]string)

	send(pciDevicesDesc,
		prometheus.MustNewConstMetric(
			pciDevicesDesc.Desc,
			prometheus.GaugeValue,
			cast.ToFloat64(len(pciDs)),
		))

	for _, pciD := range pciDs {
		var requests []PCIRequest

		aliasName := "unk"
		numaPolicy := "unk"
		isNew := "unk"
		devType := "unk"

		if pciD.PciRequests.Valid {
			err := json.Unmarshal([]byte(pciD.PciRequests.String), &requests)
			if err != nil {
				c.logger.Error("failed to deseriliaze PCI request", "error", err)
			}

			if len(requests) > 0 {
				aliasName = requests[0].AliasName
				numaPolicy = requests[0].NUMAPolicy
				isNew = cast.ToString(requests[0].IsNew)

				if len(requests[0].Spec) > 0 {
					devType = requests[0].Spec[0].DevType
				}
			}
		}

		// Map instance_type_id to flavorid UUID
		flavorID := ""
		flavorName := ""
		fGPU := ""
		if pciD.InstanceTypeID.Valid {
			if f, ok := flavorMap[pciD.InstanceTypeID.Int32]; ok {
				flavorID = f.FlavorId
				flavorName = f.Fname
				fGPU = f.FGPU
			}
		}

		ident := pciD.VendorID + ":" + pciD.ProductID
		exists := false
		for _, alias := range pciMap[ident] {
			if alias == aliasName {
				exists = true
				break
			}
		}

		if !exists {
			pciMap[ident] = append(pciMap[ident], aliasName)
		}

		send(pciDeviceDesc,
			prometheus.MustNewConstMetric(
				pciDeviceDesc.Desc,
				prometheus.GaugeValue,
				cast.ToFloat64(1),
				cast.ToString(pciD.ID),
				pciD.InstanceUuid.String,
				pciD.Status,
				pciD.HypervisorHostname.String,
				pciD.ProjectID.String,
				aliasName,
				numaPolicy,
				isNew,
				devType,
				allProjectIDs[pciD.ProjectID.String],
				pciD.InstanceName.String,
				pciD.Host.String,
				flavorID,
				flavorName,
				fGPU,
				ident,
			))
	}

	for key, value := range pciMap {
		send(pciMapping,
			prometheus.MustNewConstMetric(
				pciMapping.Desc,
				prometheus.GaugeValue,
				cast.ToFloat64(1),
				key,
				strings.Join(value, ","),
			))
	}

	return nil
}
