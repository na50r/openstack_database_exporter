package api

import (
	"strings"
	"time"

	"github.com/gophercloud/gophercloud/openstack/identity/v3/domains"
	"github.com/gophercloud/gophercloud/openstack/identity/v3/groups"
	"github.com/gophercloud/gophercloud/openstack/identity/v3/projects"
	"github.com/gophercloud/gophercloud/openstack/identity/v3/regions"
	"github.com/gophercloud/gophercloud/openstack/identity/v3/users"
)

type ProjectInfo struct {
	Description string
	DomainID    string
	Enabled     bool
	Id          string
	IsDomain    bool
	Name        string
	ParentId    string
	Tags        string
}

type User struct {
	ID               string
	Enabled          bool
	DomainID         string
	DefaultProjectID string
}

type Domain struct {
	ID          string
	Description string
	Enabled     bool
	Name        string
}

type Region struct {
	ID               string
	Enabled          bool
	DomainID         string
	DefaultProjectID string
	Description      string
	ParentID         string
}

type Group struct {
	ID          string
	DomainID    string
	Name        string
	Description string
}

func (c *Caller) GetProjectInfo() ([]ProjectInfo, error) {
	if c == nil || c.KeystoneClient == nil {
		return []ProjectInfo{}, nil
	}

	var allProjects []projects.Project
	allPagesProject, err := projects.List(c.KeystoneClient, projects.ListOpts{DomainID: "Default"}).AllPages()
	if err != nil {
		c.logger.Error("Keystone Project List call failed", "error", err)
		return []ProjectInfo{}, err
	}
	allProjects, err = projects.ExtractProjects(allPagesProject)
	c.logger.Debug("Api Call Keystone", "size", len(allProjects))
	if err != nil {
		c.logger.Error("Keystone Extract Projects failed", "error", err)
		return []ProjectInfo{}, err
	}
	_projectInfo := make([]ProjectInfo, 0, len(allProjects))
	for _, project := range allProjects {
		_project := ProjectInfo{
			Description: project.Description,
			DomainID:    project.DomainID,
			Enabled:     project.Enabled,
			Id:          project.ID,
			IsDomain:    project.IsDomain,
			Name:        project.Name,
			ParentId:    project.ParentID,
			Tags:        strings.Join(project.Tags, ","),
		}
		_projectInfo = append(_projectInfo, _project)
	}
	return _projectInfo, nil
}

func (c *Caller) GetUsers() ([]User, error) {
	var allUsers []users.User
	allPagesUser, err := users.List(c.KeystoneClient, users.ListOpts{DomainID: "Default"}).AllPages()
	if err != nil {
		return []User{}, err
	}

	allUsers, err = users.ExtractUsers(allPagesUser)
	if err != nil {
		return []User{}, err
	}
	users := make([]User, 0, len(allUsers))
	for _, user := range allUsers {
		_user := User{
			DomainID:         user.DomainID,
			ID:               user.ID,
			Enabled:          user.Enabled,
			DefaultProjectID: user.DefaultProjectID,
		}
		users = append(users, _user)
	}
	return users, nil
}

func (c *Caller) GetDomains() ([]Domain, error) {
	if c.KeystoneClient == nil {
		c.logger.Debug("Keystone client not set")
		return []Domain{}, nil
	}

	allPages, err := domains.List(c.KeystoneClient, domains.ListOpts{}).AllPages()
	if err != nil {
		c.logger.Error("Keystone Domain List call failed", "error", err)
		return []Domain{}, err
	}

	allDomains, err := domains.ExtractDomains(allPages)
	if err != nil {
		c.logger.Error("Keystone Extract Domains failed", "error", err)
		return []Domain{}, err
	}

	result := make([]Domain, 0, len(allDomains))
	for _, domain := range allDomains {
		result = append(result, Domain{
			ID:          domain.ID,
			Description: domain.Description,
			Enabled:     domain.Enabled,
			Name:        domain.Name,
		})
	}
	return result, nil
}

func (c *Caller) GetRegions() ([]Region, error) {
	if c.KeystoneClient == nil {
		c.logger.Debug("Keystone client not set")
		return []Region{}, nil
	}

	allPages, err := regions.List(c.KeystoneClient, regions.ListOpts{}).AllPages()
	if err != nil {
		c.logger.Error("Keystone Region List call failed", "error", err)
		return []Region{}, err
	}

	allRegions, err := regions.ExtractRegions(allPages)
	if err != nil {
		c.logger.Error("Keystone Extract Regions failed", "error", err)
		return []Region{}, err
	}

	result := make([]Region, 0, len(allRegions))
	for _, region := range allRegions {
		result = append(result, Region{
			ID:          region.ID,
			Description: region.Description,
			ParentID:    region.ParentRegionID,
		})
	}
	return result, nil
}

func (c *Caller) GetGroups() ([]Group, error) {
	if c.KeystoneClient == nil {
		c.logger.Debug("Keystone client not set")
		return []Group{}, nil
	}

	allPages, err := groups.List(c.KeystoneClient, groups.ListOpts{}).AllPages()
	if err != nil {
		c.logger.Error("Keystone Group List call failed", "error", err)
		return []Group{}, err
	}

	allGroups, err := groups.ExtractGroups(allPages)
	if err != nil {
		c.logger.Error("Keystone Extract Groups failed", "error", err)
		return []Group{}, err
	}

	result := make([]Group, 0, len(allGroups))
	for _, group := range allGroups {
		result = append(result, Group{
			ID:          group.ID,
			DomainID:    group.DomainID,
			Name:        group.Name,
			Description: group.Description,
		})
	}
	return result, nil
}

func (c *Caller) GetProjectInfoWithTimeout(seconds int) ([]ProjectInfo, error) {
	done := make(chan struct{})
	var projectInfo []ProjectInfo
	var err error

	go func() {
		projectInfo, err = c.GetProjectInfo()
		close(done)
	}()

	select {
	case <-done:
		return projectInfo, err
	case <-time.After(time.Second * time.Duration(seconds)):
		c.logger.Warn("GetProjectInfo timed out")
		return []ProjectInfo{}, nil
	}
}

func (c *Caller) GetUsersWithTimeout(seconds int) ([]User, error) {
	done := make(chan struct{})
	var users []User
	var err error

	go func() {
		users, err = c.GetUsers()
		close(done)
	}()

	select {
	case <-done:
		return users, err
	case <-time.After(time.Second * time.Duration(seconds)):
		c.logger.Warn("GetUsers timed out")
		return []User{}, nil
	}
}

func (c *Caller) GetDomainsWithTimeout(seconds int) ([]Domain, error) {
	done := make(chan struct{})
	var result []Domain
	var err error

	go func() {
		result, err = c.GetDomains()
		close(done)
	}()

	select {
	case <-done:
		return result, err
	case <-time.After(time.Second * time.Duration(seconds)):
		c.logger.Warn("GetDomains timed out")
		return []Domain{}, nil
	}
}

func (c *Caller) GetRegionsWithTimeout(seconds int) ([]Region, error) {
	done := make(chan struct{})
	var result []Region
	var err error

	go func() {
		result, err = c.GetRegions()
		close(done)
	}()

	select {
	case <-done:
		return result, err
	case <-time.After(time.Second * time.Duration(seconds)):
		c.logger.Warn("GetRegions timed out")
		return []Region{}, nil
	}
}

func (c *Caller) GetGroupsWithTimeout(seconds int) ([]Group, error) {
	done := make(chan struct{})
	var result []Group
	var err error

	go func() {
		result, err = c.GetGroups()
		close(done)
	}()

	select {
	case <-done:
		return result, err
	case <-time.After(time.Second * time.Duration(seconds)):
		c.logger.Warn("GetGroups timed out")
		return []Group{}, nil
	}
}
