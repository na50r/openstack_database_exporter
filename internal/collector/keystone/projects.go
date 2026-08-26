package keystone

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/api"
	keystonedb "github.com/vexxhost/openstack_database_exporter/internal/db/keystone"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	projectsCountDesc = util.NewMetric(
		"projects",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	projectsInfoDesc = util.NewMetric(
		"project_info",
		Namespace,
		Subsystem,
		[]string{
			"description",
			"domain_id",
			"enabled",
			"id",
			"is_domain",
			"name",
			"parent_id",
			"tags",
		},
		nil,
	)

	projectAllDescs = map[string]*util.Metric{
		projectsCountDesc.Key: projectsCountDesc,
		projectsInfoDesc.Key:  projectsInfoDesc,
	}
)

type ProjectsCollector struct {
	db      *sql.DB
	queries *keystonedb.Queries
	logger  *slog.Logger
}

func NewProjectsCollector(db *sql.DB, logger *slog.Logger) *ProjectsCollector {
	return &ProjectsCollector{
		db:      db,
		queries: keystonedb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "projects",
		),
	}
}

func (c *ProjectsCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range projectAllDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *ProjectsCollector) Collect(ch chan<- prometheus.Metric) error {
	if isDisabled(util.MapKeys(projectAllDescs)...) {
		return nil
	}
	ctx := context.Background()
	send := util.NewSender(ch, c.logger, isDisabled)

	rows, err := c.queries.GetProjectMetrics(ctx)
	c.logger.Debug("Keystone project metrics", "size", len(rows))
	if err != nil {
		c.logger.Error("Failed to query projects", "error", err)
		return err
	}

	var projects []api.ProjectInfo

	if len(rows) < 2 {
		c.logger.Debug("Too few projects from DB, falling back to API", "count", len(rows))
		caller := api.GetCaller()
		if caller == nil {
			c.logger.Error("API caller is nil, cannot fall back to API")
			return nil
		}
		apiProjects, err := caller.GetProjectInfoWithTimeout(30)
		if err != nil {
			c.logger.Error("Failed to load projects from API", "error", err)
			return err
		}
		projects = apiProjects
	} else {
		projects = make([]api.ProjectInfo, 0, len(rows))
		for _, row := range rows {
			projects = append(projects, api.ProjectInfo{
				Id:          row.ID,
				Name:        row.Name,
				Description: row.Description,
				Enabled:     row.Enabled.Valid && row.Enabled.Bool,
				DomainID:    row.DomainID,
				ParentId:    row.ParentID,
				IsDomain:    row.IsDomain,
			})
		}
	}

	// projects count
	send(projectsCountDesc,
		prometheus.MustNewConstMetric(
			projectsCountDesc.Desc,
			prometheus.GaugeValue,
			float64(len(projects)),
		))

	// project_info metrics
	for _, project := range projects {
		enabled := "false"
		if project.Enabled {
			enabled = "true"
		}

		isDomain := "false"
		if project.IsDomain {
			isDomain = "true"
		}

		send(projectsInfoDesc,
			prometheus.MustNewConstMetric(
				projectsInfoDesc.Desc,
				prometheus.GaugeValue,
				1,
				project.Description,
				project.DomainID,
				enabled,
				project.Id,
				isDomain,
				project.Name,
				project.ParentId,
				project.Tags,
			))
	}
	return nil
}
