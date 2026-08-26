package util

import (
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/vexxhost/openstack_database_exporter/internal/config"
)

func StatusToValue(status string, statuses []string) float64 {
	for idx, s := range statuses {
		if status == s {
			return float64(idx)
		}
	}

	return -1
}

type Metric struct {
	*prometheus.Desc
	Key string
}

func NewMetric(key, Namespace, Subsystem string, variableLabels []string, constLabels prometheus.Labels) *Metric {
	return &Metric{
		Desc: prometheus.NewDesc(
			prometheus.BuildFQName(Namespace, Subsystem, key),
			key, variableLabels, constLabels,
		),
		Key: key,
	}
}

func MapKeys(m map[string]*Metric) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func isDuplicate(seen map[string]struct{}, pm prometheus.Metric, logger *slog.Logger) bool {
	var d dto.Metric
	if err := pm.Write(&d); err != nil {
		// write failure to dto treated as duplicate
		logger.Error("failed to write metric", "error", err)
		return true
	}
	key := pm.Desc().String() + d.String()
	if _, dup := seen[key]; dup {
		logger.Warn("dropping duplicate metric", "metric", key)
		return true
	}
	seen[key] = struct{}{}
	return false
}

type SendFunc func(m *Metric, pm prometheus.Metric)

// Deals with Duplicates
// Deals with disabled metrics
// In case we want to undo a feature; we just create a new sender, less refactoring
func NewSender(ch chan<- prometheus.Metric, logger *slog.Logger, isDisabled func(key ...string) bool) SendFunc {
	seen := make(map[string]struct{})

	return func(m *Metric, pm prometheus.Metric) {
		// noop if diabled
		if isDisabled(m.Key) {
			return
		}
		if !config.PConfig.DisableDuplicatePrevention {
			if isDuplicate(seen, pm, logger) {
				return
			}
		}
		ch <- pm
	}
}
