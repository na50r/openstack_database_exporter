package api

import (
	"time"

	"github.com/gophercloud/gophercloud/openstack/blockstorage/extensions/schedulerstats"
)

type PoolCapacity struct {
	TotalCapacityGB   float64
	FreeCapacityGB    float64
	Name              string
	VolumeBackendName string
	VendorName        string
}

func (c *Caller) GetPoolCapacities() ([]PoolCapacity, error) {
	if c.CinderClient == nil {
		return []PoolCapacity{}, nil
	}

	listOpts := schedulerstats.ListOpts{
		Detail: true,
	}

	allPages, err := schedulerstats.List(c.CinderClient, listOpts).AllPages()
	if err != nil {
		return nil, err
	}

	allStats, err := schedulerstats.ExtractStoragePools(allPages)
	if err != nil {
		return nil, err
	}

	myPoolCaps := make([]PoolCapacity, 0, len(allStats))

	for _, stat := range allStats {
		myPoolCap := PoolCapacity{
			FreeCapacityGB:    float64(stat.Capabilities.FreeCapacityGB),
			TotalCapacityGB:   float64(stat.Capabilities.TotalCapacityGB),
			Name:              stat.Name,
			VolumeBackendName: stat.Capabilities.VolumeBackendName,
			VendorName:        stat.Capabilities.VendorName,
		}
		myPoolCaps = append(myPoolCaps, myPoolCap)
	}
	return myPoolCaps, nil
}

func (c *Caller) GetPoolCapacitiesWithTimeout(seconds int) ([]PoolCapacity, error) {
	done := make(chan struct{})
	var poolCaps []PoolCapacity
	var err error

	go func() {
		poolCaps, err = c.GetPoolCapacities()
		close(done)
	}()

	select {
	case <-done:
		return poolCaps, err
	case <-time.After(time.Second * time.Duration(seconds)):
		c.logger.Warn("GetAgents timed out")
		return []PoolCapacity{}, nil
	}
}
