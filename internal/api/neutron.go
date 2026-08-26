package api

import (
	"time"

	"github.com/gophercloud/gophercloud/openstack/networking/v2/extensions/agents"
)

type Agent struct {
	State      int
	Id         string
	Host       string
	Binary     string
	AdminState string
	Zone       string
	Service    string
}

func (c *Caller) GetAgents() ([]Agent, error) {
	if c.NeutronClient == nil {
		return []Agent{}, nil
	}

	allPagesAgents, err := agents.List(c.NeutronClient, agents.ListOpts{}).AllPages()
	if err != nil {
		c.logger.Error("Failed to get agents", "error", err)
		return nil, err
	}

	allAgents, err := agents.ExtractAgents(allPagesAgents)
	if err != nil {
		c.logger.Error("Failed to extract agents", "error", err)
		return nil, err
	}

	//c.logger.Info("Got agents", "agents", len(allAgents))
	myAgents := make([]Agent, 0, len(allAgents))

	for _, agent := range allAgents {
		state := 0
		if agent.Alive {
			state = 1
		}

		adminState := "down"
		if agent.AdminStateUp {
			adminState = "up"
		}

		myAgent := Agent{
			State:      state,
			Id:         agent.ID,
			Zone:       agent.AvailabilityZone,
			Host:       agent.Host,
			Binary:     agent.Binary,
			AdminState: adminState,
		}

		myAgents = append(myAgents, myAgent)
	}

	return myAgents, nil
}

func (c *Caller) GetAgentsWithTimeout(seconds int) ([]Agent, error) {
	done := make(chan struct{})
	var agents []Agent
	var err error

	go func() {
		agents, err = c.GetAgents()
		close(done)
	}()

	select {
	case <-done:
		return agents, err
	case <-time.After(time.Second * time.Duration(seconds)):
		c.logger.Warn("GetAgents timed out")
		return []Agent{}, nil
	}
}
