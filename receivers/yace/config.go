// Copyright The Prometheus Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package otelcollector

import (
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/mitchellh/mapstructure"
	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/config"
	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/model"
	prombridge "github.com/prometheus/opentelemetry-collector-bridge"
)

func defaultComponentDefaults() map[string]interface{} {
	cfg := config.DefaultConfig()
	return map[string]interface{}{
		"fips_enabled":            cfg.FIPSEnabled,
		"metrics_per_query":       cfg.MetricsPerQuery,
		"labels_snake_case":       cfg.LabelsSnakeCase,
		"tagging_api_concurrency": cfg.TaggingAPIConcurrency,
		"feature_flags":           cfg.FeatureFlags,
		"cloudwatch_concurrency": map[string]interface{}{
			"single_limit":          cfg.CloudwatchConcurrency.SingleLimit,
			"per_api_limit_enabled": cfg.CloudwatchConcurrency.PerAPILimitEnabled,
			"list_metrics":          cfg.CloudwatchConcurrency.ListMetrics,
			"get_metric_data":       cfg.CloudwatchConcurrency.GetMetricData,
			"get_metric_statistics": cfg.CloudwatchConcurrency.GetMetricStatistics,
		},
	}
}

func jobsConfig(cfg config.Config, logger *slog.Logger) (model.JobsConfig, error) {
	if cfg.ScrapeConfigFile == "" {
		return model.JobsConfig{}, fmt.Errorf("scrape_config_file must not be empty")
	}
	if logger == nil {
		logger = discardLogger()
	}

	scrapeConf := config.ScrapeConf{}
	return scrapeConf.Load(cfg.ScrapeConfigFile, logger)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type configDecoder struct{}

var _ prombridge.ConfigDecoder = (configDecoder{})

func (configDecoder) DecodeConfig(raw map[string]interface{}) (prombridge.Config, error) {
	return decodeConfig(raw)
}

func decodeConfig(raw map[string]interface{}) (*config.Config, error) {
	cfg := config.DefaultConfig()
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		Result:      &cfg,
		ErrorUnused: true,
		MatchName: func(configKey, fieldName string) bool {
			return strings.EqualFold(strings.ReplaceAll(configKey, "_", ""), fieldName)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create YACE config decoder: %w", err)
	}
	if err := decoder.Decode(raw); err != nil {
		return nil, fmt.Errorf("failed to decode YACE receiver config: %w", err)
	}
	return &cfg, nil
}
