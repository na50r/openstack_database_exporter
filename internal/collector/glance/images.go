package glance

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vexxhost/openstack_database_exporter/internal/collector/project"
	glancedb "github.com/vexxhost/openstack_database_exporter/internal/db/glance"
	"github.com/vexxhost/openstack_database_exporter/internal/util"
)

var (
	imagesUpDesc = util.NewMetric(
		"up",
		Namespace,
		Subsystem,
		nil,
		nil,
	)

	imagesBytesDesc = util.NewMetric(
		"image_bytes",
		Namespace,
		Subsystem,
		[]string{
			"id",
			"name",
			"tenant_id",
			"tenant",
		},
		nil,
	)

	imageCreatedAtDesc = util.NewMetric(
		"image_created_at",
		Namespace,
		Subsystem,
		[]string{
			"id",
			"name",
			"tenant_id",
			"tenant",
			"visibility",
			"hidden",
			"status",
		},
		nil,
	)

	imagesDesc = util.NewMetric(
		"images",
		Namespace,
		Subsystem,
		[]string{
			"hidden",
		},
		nil,
	)

	imageDescs = map[string]*util.Metric{
		imagesUpDesc.Key:       imagesUpDesc,
		imageCreatedAtDesc.Key: imageCreatedAtDesc,
		imagesDesc.Key:         imagesDesc,
		imagesBytesDesc.Key:    imagesBytesDesc,
	}
)

type ImagesCollector struct {
	db              *sql.DB
	queries         *glancedb.Queries
	logger          *slog.Logger
	projectResolver *project.Resolver
}

func NewImagesCollector(db *sql.DB, logger *slog.Logger, projectResolver *project.Resolver) *ImagesCollector {
	return &ImagesCollector{
		db:      db,
		queries: glancedb.New(db),
		logger: logger.With(
			"namespace", Namespace,
			"subsystem", Subsystem,
			"collector", "images",
		),
		projectResolver: projectResolver,
	}
}

func (c *ImagesCollector) Describe(ch chan<- *prometheus.Desc) {
	for key, desc := range imageDescs {
		if !isDisabled(key) {
			ch <- desc.Desc
		}
	}
}

func (c *ImagesCollector) Collect(ch chan<- prometheus.Metric) {
	ctx := context.Background()
	if isDisabled(util.MapKeys(imageDescs)...) {
		return
	}
	send := util.NewSender(ch, c.logger, isDisabled)

	images, err := c.queries.GetAllImages(ctx)
	if err != nil {
		send(imagesUpDesc, prometheus.MustNewConstMetric(imagesUpDesc.Desc, prometheus.GaugeValue, 0))
		c.logger.Error("failed to query", "error", err)
		return
	}

	hiddenCount := 0
	for _, image := range images {
		sizeBytes := float64(0)
		if image.Size.Valid {
			sizeBytes = float64(image.Size.Int64)
		}

		projectName, _ := c.projectResolver.Resolve(image.Owner.String)

		send(imagesBytesDesc, prometheus.MustNewConstMetric(
			imagesBytesDesc.Desc,
			prometheus.GaugeValue,
			sizeBytes,
			image.ID,
			image.Name.String,
			image.Owner.String,
			projectName,
		))

		// Convert boolean to string for hidden label
		hiddenStr := "false"
		if image.OsHidden {
			hiddenStr = "true"
			hiddenCount += 1
		}

		send(imageCreatedAtDesc, prometheus.MustNewConstMetric(
			imageCreatedAtDesc.Desc,
			prometheus.GaugeValue,
			float64(image.CreatedAt.Unix()),
			image.ID,
			image.Name.String,
			image.Owner.String,
			projectName,
			string(image.Visibility),
			hiddenStr,
			string(image.Status),
		))
	}

	send(imagesDesc, prometheus.MustNewConstMetric(
		imagesDesc.Desc,
		prometheus.GaugeValue,
		float64(len(images))-float64(hiddenCount),
		"false",
	))

	send(imagesDesc, prometheus.MustNewConstMetric(
		imagesDesc.Desc,
		prometheus.GaugeValue,
		float64(hiddenCount),
		"true",
	))

	send(imagesUpDesc, prometheus.MustNewConstMetric(imagesUpDesc.Desc, prometheus.GaugeValue, 1))

}
