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
	"slices"
	"time"

	exporter "github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg"
	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/clients/cloudwatch"
	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/config"
	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/model"
	prombridge "github.com/prometheus/opentelemetry-collector-bridge"
)

const defaultAWSScrapeInterval = "60s"

// Config maps OTel receiver configuration into YACE's runtime configuration.
type Config struct {
	ConfigFile        string
	FIPSEnabled       bool
	AWSScrapeInterval string
	config.Config
}

var _ prombridge.Config = (*Config)(nil)

func defaultConfig() *Config {
	return &Config{
		AWSScrapeInterval: defaultAWSScrapeInterval,
		Config:            config.DefaultConfig(),
	}
}

func defaultComponentDefaults() map[string]interface{} {
	cfg := defaultConfig()
	return map[string]interface{}{
		"fips_enabled":            cfg.FIPSEnabled,
		"aws_scrape_interval":     cfg.AWSScrapeInterval,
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

func (c *Config) Validate() error {
	if c.ConfigFile == "" {
		return fmt.Errorf("config_file must not be empty")
	}
	if _, err := c.awsScrapeInterval(); err != nil {
		return err
	}
	if _, err := c.exporterOptions(); err != nil {
		return err
	}
	_, err := c.jobsConfig(discardLogger())
	return err
}

func (c *Config) jobsConfig(logger *slog.Logger) (model.JobsConfig, error) {
	if c.ConfigFile == "" {
		return model.JobsConfig{}, fmt.Errorf("config_file must not be empty")
	}
	if logger == nil {
		logger = discardLogger()
	}

	scrapeConf := config.AWScrapeConfig{}
	return scrapeConf.Load(c.ConfigFile, logger)
}

func (c *Config) exporterOptions() ([]exporter.OptionsFunc, error) {
	return exporter.ConfigOptions(c.Config)
}

func (c *Config) awsScrapeInterval() (time.Duration, error) {
	raw := c.AWSScrapeInterval
	if raw == "" {
		raw = defaultAWSScrapeInterval
	}

	interval, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("aws_scrape_interval: invalid duration %q: %w", raw, err)
	}
	if interval <= 0 {
		return 0, fmt.Errorf("aws_scrape_interval must be greater than 0")
	}
	return interval, nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type configDecoder struct{}

func (configDecoder) DecodeConfig(raw map[string]interface{}) (prombridge.Config, error) {
	return decodeConfig(raw)
}

type configFieldDecoder struct {
	configKey string
	decode    func(*Config, interface{}) error
}

var configFieldDecoders = map[string]configFieldDecoder{
	"MetricsPerQuery": {
		configKey: "metrics_per_query",
		decode: func(cfg *Config, value interface{}) error {
			parsed, err := decodeInt("metrics_per_query", value)
			if err != nil {
				return err
			}
			cfg.MetricsPerQuery = parsed
			return nil
		},
	},
	"LabelsSnakeCase": {
		configKey: "labels_snake_case",
		decode: func(cfg *Config, value interface{}) error {
			parsed, err := decodeBool("labels_snake_case", value)
			if err != nil {
				return err
			}
			cfg.LabelsSnakeCase = parsed
			return nil
		},
	},
	"TaggingAPIConcurrency": {
		configKey: "tagging_api_concurrency",
		decode: func(cfg *Config, value interface{}) error {
			parsed, err := decodeInt("tagging_api_concurrency", value)
			if err != nil {
				return err
			}
			cfg.TaggingAPIConcurrency = parsed
			return nil
		},
	},
	"FeatureFlags": {
		configKey: "feature_flags",
		decode: func(cfg *Config, value interface{}) error {
			parsed, err := decodeStringSlice("feature_flags", value)
			if err != nil {
				return err
			}
			cfg.FeatureFlags = parsed
			return nil
		},
	},
	"CloudwatchConcurrency": {
		configKey: "cloudwatch_concurrency",
		decode: func(cfg *Config, value interface{}) error {
			parsed, err := decodeCloudwatchConcurrency(value)
			if err != nil {
				return err
			}
			cfg.CloudwatchConcurrency = parsed
			return nil
		},
	},
}

var receiverFieldDecoders = map[string]func(*Config, interface{}) error{
	"config_file": func(cfg *Config, value interface{}) error {
		parsed, err := decodeString("config_file", value)
		if err != nil {
			return err
		}
		cfg.ConfigFile = parsed
		return nil
	},
	"fips_enabled": func(cfg *Config, value interface{}) error {
		parsed, err := decodeBool("fips_enabled", value)
		if err != nil {
			return err
		}
		cfg.FIPSEnabled = parsed
		return nil
	},
	"aws_scrape_interval": func(cfg *Config, value interface{}) error {
		parsed, err := decodeString("aws_scrape_interval", value)
		if err != nil {
			return err
		}
		cfg.AWSScrapeInterval = parsed
		return nil
	},
}

type concurrencyFieldDecoder struct {
	configKey string
	decode    func(*cloudwatch.ConcurrencyConfig, interface{}) error
}

var concurrencyFieldDecoders = map[string]concurrencyFieldDecoder{
	"PerAPILimitEnabled": {
		configKey: "per_api_limit_enabled",
		decode: func(cfg *cloudwatch.ConcurrencyConfig, value interface{}) error {
			parsed, err := decodeBool("per_api_limit_enabled", value)
			if err != nil {
				return err
			}
			cfg.PerAPILimitEnabled = parsed
			return nil
		},
	},
	"SingleLimit": {
		configKey: "single_limit",
		decode: func(cfg *cloudwatch.ConcurrencyConfig, value interface{}) error {
			parsed, err := decodeInt("single_limit", value)
			if err != nil {
				return err
			}
			cfg.SingleLimit = parsed
			return nil
		},
	},
	"ListMetrics": {
		configKey: "list_metrics",
		decode: func(cfg *cloudwatch.ConcurrencyConfig, value interface{}) error {
			parsed, err := decodeInt("list_metrics", value)
			if err != nil {
				return err
			}
			cfg.ListMetrics = parsed
			return nil
		},
	},
	"GetMetricData": {
		configKey: "get_metric_data",
		decode: func(cfg *cloudwatch.ConcurrencyConfig, value interface{}) error {
			parsed, err := decodeInt("get_metric_data", value)
			if err != nil {
				return err
			}
			cfg.GetMetricData = parsed
			return nil
		},
	},
	"GetMetricStatistics": {
		configKey: "get_metric_statistics",
		decode: func(cfg *cloudwatch.ConcurrencyConfig, value interface{}) error {
			parsed, err := decodeInt("get_metric_statistics", value)
			if err != nil {
				return err
			}
			cfg.GetMetricStatistics = parsed
			return nil
		},
	},
}

func decodeConfig(raw map[string]interface{}) (*Config, error) {
	cfg := defaultConfig()
	decodersByKey := make(map[string]func(*Config, interface{}) error, len(configFieldDecoders)+len(receiverFieldDecoders))
	for key, decoder := range receiverFieldDecoders {
		decodersByKey[key] = decoder
	}
	for _, decoder := range configFieldDecoders {
		decodersByKey[decoder.configKey] = decoder.decode
	}

	for key, value := range raw {
		decoder, ok := decodersByKey[key]
		if !ok {
			return nil, fmt.Errorf("unknown YACE receiver config field %q", key)
		}
		if err := decoder(cfg, value); err != nil {
			return nil, err
		}
	}

	return cfg, nil
}

func decodeCloudwatchConcurrency(value interface{}) (cloudwatch.ConcurrencyConfig, error) {
	cfg := config.DefaultCloudwatchConcurrency
	raw, ok := value.(map[string]interface{})
	if !ok {
		return cloudwatch.ConcurrencyConfig{}, fmt.Errorf("cloudwatch_concurrency must be a map, got %T", value)
	}

	decodersByKey := make(map[string]concurrencyFieldDecoder, len(concurrencyFieldDecoders))
	for _, decoder := range concurrencyFieldDecoders {
		decodersByKey[decoder.configKey] = decoder
	}

	for key, value := range raw {
		decoder, ok := decodersByKey[key]
		if !ok {
			return cloudwatch.ConcurrencyConfig{}, fmt.Errorf("unknown cloudwatch_concurrency field %q", key)
		}
		if err := decoder.decode(&cfg, value); err != nil {
			return cloudwatch.ConcurrencyConfig{}, err
		}
	}

	return cfg, nil
}

func decodeString(key string, value interface{}) (string, error) {
	parsed, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string, got %T", key, value)
	}
	return parsed, nil
}

func decodeBool(key string, value interface{}) (bool, error) {
	parsed, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("%s must be a bool, got %T", key, value)
	}
	return parsed, nil
}

func decodeInt(key string, value interface{}) (int, error) {
	parsed, ok := value.(int)
	if !ok {
		return 0, fmt.Errorf("%s must be an int, got %T", key, value)
	}
	return parsed, nil
}

func decodeStringSlice(key string, value interface{}) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	if parsed, ok := value.([]string); ok {
		return slices.Clone(parsed), nil
	}

	rawValues, ok := value.([]interface{})
	if !ok {
		return nil, fmt.Errorf("%s must be a string slice, got %T", key, value)
	}

	parsed := make([]string, 0, len(rawValues))
	for i, rawValue := range rawValues {
		value, ok := rawValue.(string)
		if !ok {
			return nil, fmt.Errorf("%s[%d] must be a string, got %T", key, i, rawValue)
		}
		parsed = append(parsed, value)
	}
	return parsed, nil
}
