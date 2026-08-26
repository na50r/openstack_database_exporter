package project

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/vexxhost/openstack_database_exporter/internal/api"

	keystonedb "github.com/vexxhost/openstack_database_exporter/internal/db/keystone"
)

const defaultTTL = 5 * time.Minute

// Info holds resolved project name and domain ID.
type Info struct {
	Name     string
	DomainID string
}

// Resolver resolves project IDs to names and domain IDs via keystone DB.
// It caches the mapping and refreshes it periodically based on a TTL.
type Resolver struct {
	logger     *slog.Logger
	keystoneDB *keystonedb.Queries
	ttl        time.Duration

	mu       sync.RWMutex
	projects map[string]Info
	lastLoad time.Time
}

// NewResolver creates a resolver that fetches projects from keystone and
// caches them for the given TTL. If keystoneDB is nil, the resolver returns
// project IDs as-is. A zero TTL uses the default (5 minutes).
func NewResolver(logger *slog.Logger, keystoneDB *keystonedb.Queries, ttl time.Duration) *Resolver {
	if ttl == 0 {
		ttl = defaultTTL
	}

	r := &Resolver{
		logger:     logger,
		keystoneDB: keystoneDB,
		ttl:        ttl,
		projects:   make(map[string]Info),
	}

	if keystoneDB == nil {
		logger.Warn("Keystone database not available, tenant labels will use project IDs")
		return r
	}

	r.refresh()
	return r
}

// refresh reloads the project mapping from keystone.
func (r *Resolver) refresh() {
	if r.keystoneDB == nil {
		return
	}

	rows, err := r.keystoneDB.GetProjectMetrics(context.Background())
	if err != nil {
		r.logger.Error("Failed to load projects from keystone", "error", err)
		return
	}

	var projects []api.ProjectInfo
	if len(rows) < 2 {
		r.logger.Debug("Too few projects from DB, falling back to API", "count", len(rows))
		caller := api.GetCaller()
		apiProjects, err := caller.GetProjectInfoWithTimeout(30)
		if err != nil {
			r.logger.Error("Failed to load projects from API", "error", err)
			return
		}
		projects = apiProjects
		r.logger.Debug("API project count", "count", len(apiProjects))

	} else {
		projects = make([]api.ProjectInfo, 0, len(rows))
		for _, row := range rows {
			projects = append(projects, api.ProjectInfo{
				Id:          row.ID,
				Name:        row.Name,
				Description: row.Description,
				Enabled:     row.Enabled.Bool,
				DomainID:    row.DomainID,
				ParentId:    row.ParentID,
				IsDomain:    row.IsDomain,
			})
		}
	}

	newMap := make(map[string]Info, len(projects))
	for _, p := range projects {
		newMap[p.Id] = Info{
			Name:     p.Name,
			DomainID: p.DomainID,
		}
	}

	r.mu.Lock()
	r.projects = newMap
	r.lastLoad = time.Now()
	r.mu.Unlock()

	if len(newMap) == 0 {
		r.logger.Warn("No project mappings loaded from keystone", "count", 0)
	}
}

// ensureFresh triggers a refresh if the cached data is older than the TTL.
func (r *Resolver) ensureFresh() {
	r.mu.RLock()
	stale := time.Since(r.lastLoad) > r.ttl
	r.mu.RUnlock()

	if stale {
		r.refresh()
	}
}

// Resolve returns the project name and domain_id for a given project ID.
// Falls back to the project ID itself if not found.
func (r *Resolver) Resolve(projectID string) (name, domainID string) {
	r.ensureFresh()

	r.mu.RLock()
	defer r.mu.RUnlock()

	if info, ok := r.projects[projectID]; ok {
		return info.Name, info.DomainID
	}
	return projectID, ""
}

// AllProjects returns a snapshot of all cached project IDs and their info.
func (r *Resolver) AllProjects() map[string]Info {
	r.ensureFresh()

	r.mu.RLock()
	defer r.mu.RUnlock()

	// Return a copy to avoid data races
	result := make(map[string]Info, len(r.projects))
	for k, v := range r.projects {
		result[k] = v
	}
	return result
}

// AllProjectsIds returns a snapshot of all cached project IDs.
func (r *Resolver) AllProjectsIds() []string {
	r.ensureFresh()

	r.mu.RLock()
	defer r.mu.RUnlock()

	ids := make([]string, 0, len(r.projects))
	for id := range r.projects {
		ids = append(ids, id)
	}

	return ids
}
