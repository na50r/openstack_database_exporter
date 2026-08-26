package api

import (
	"errors"
	"log/slog"

	"github.com/gophercloud/gophercloud"
	"github.com/gophercloud/utils/openstack/clientconfig"
)

type Caller struct {
	logger        *slog.Logger
	NeutronClient *gophercloud.ServiceClient
	CinderClient  *gophercloud.ServiceClient
	KeystoneClient *gophercloud.ServiceClient
}

func NewCaller(logger *slog.Logger, serviceNames []string, cloud, endpointType string) (*Caller, error) {
	opts := clientconfig.ClientOpts{Cloud: cloud}
	config, err := clientconfig.GetCloudFromYAML(&opts)
	if err != nil {
		serviceNames = []string{}
		return nil, err
	}

	transport, err := SetupTLSAndTransport(config, logger)

	var caller = Caller{logger: logger}
	for _, name := range serviceNames {
		logger.Debug("Setting client", "client", name)
		client, err := NewServiceClient(name, &opts, transport, endpointType, logger)
		if err != nil {
			logger.Error("Failed to create service client", "error", err, "service", name)
		} else {
			caller.SetClient(name, client)
		}
	}
	return &caller, nil
}

func (c *Caller) SetClient(serviceName string, client *gophercloud.ServiceClient) {
	if serviceName == "network" {
		c.NeutronClient = client
	}

	if serviceName == "volume" || serviceName == "blockstorage" {
		c.CinderClient = client
	}
	if serviceName == "identity" {
		c.KeystoneClient = client
	}
}

var packageCaller *Caller

func Init(logger *slog.Logger, serviceNames []string, cloud, endpointType string) error {
	var err error
	if packageCaller != nil {
		return errors.New("Caller already initialized")
	}

	packageCaller, err = NewCaller(logger, serviceNames, cloud, endpointType)
	if err != nil {
		logger.Error("Failed to initialize caller", "error", err)
		return err
	}
	return nil
}

func GetCaller() *Caller {
	return packageCaller
}
