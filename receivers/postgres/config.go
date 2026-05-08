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
	"slices"
	"time"

	"github.com/prometheus-community/postgres_exporter/config"
	prombridge "github.com/prometheus/opentelemetry-collector-bridge"
)

type Config struct {
	config.Config
}

var _ prombridge.Config = (*Config)(nil)

func defaultConfig() *Config {
	return &Config{Config: config.NewConfigWithDefaults()}
}

func defaultComponentDefaults() map[string]interface{} {
	cfg := defaultConfig()
	return map[string]interface{}{
		"data_source_names":        cfg.DataSourceNames,
		"disable_default_metrics":  cfg.DisableDefaultMetrics,
		"disable_settings_metrics": cfg.DisableSettingsMetrics,
		"metric_prefix":            cfg.MetricPrefix,
		"auth_config_file":         cfg.AuthConfigFile,
		"collectors":               cfg.Collectors,
		"stat_statements":          cfg.StatStatements,
		"collection_timeout":       cfg.CollectionTimeout.String(),
	}
}

func (c *Config) Validate() error {
	if c.MetricPrefix == "" {
		return fmt.Errorf("metric_prefix must not be empty")
	}

	_, err := c.collectionTimeout()
	return err
}

func (c *Config) collectionTimeout() (time.Duration, error) {
	if c.CollectionTimeout < time.Millisecond {
		return 0, fmt.Errorf("collection_timeout must be greater than or equal to 1ms")
	}
	return c.CollectionTimeout, nil
}

func (c *Config) config() (config.Config, error) {
	if _, err := c.collectionTimeout(); err != nil {
		return config.Config{}, err
	}

	return config.Config{
		DataSourceNames:        slices.Clone(c.DataSourceNames),
		DisableDefaultMetrics:  c.DisableDefaultMetrics,
		DisableSettingsMetrics: c.DisableSettingsMetrics,
		MetricPrefix:           c.MetricPrefix,
		AuthConfigFile:         c.AuthConfigFile,
		Collectors:             slices.Clone(c.Collectors),
		StatStatements: config.StatStatementsConfig{
			IncludeQuery:     c.StatStatements.IncludeQuery,
			QueryLength:      c.StatStatements.QueryLength,
			Limit:            c.StatStatements.Limit,
			ExcludeDatabases: slices.Clone(c.StatStatements.ExcludeDatabases),
			ExcludeUsers:     slices.Clone(c.StatStatements.ExcludeUsers),
		},
		CollectionTimeout: c.CollectionTimeout,
	}, nil
}

type configFieldDecoder struct {
	configKey string
	decode    func(*config.Config, interface{}) error
}

var configFieldDecoders = map[string]configFieldDecoder{
	"DataSourceNames": {
		configKey: "data_source_names",
		decode: func(cfg *config.Config, value interface{}) error {
			values, err := decodeStringSlice("data_source_names", value)
			if err != nil {
				return err
			}
			cfg.DataSourceNames = values
			return nil
		},
	},
	"DisableDefaultMetrics": {
		configKey: "disable_default_metrics",
		decode: func(cfg *config.Config, value interface{}) error {
			parsed, err := decodeBool("disable_default_metrics", value)
			if err != nil {
				return err
			}
			cfg.DisableDefaultMetrics = parsed
			return nil
		},
	},
	"DisableSettingsMetrics": {
		configKey: "disable_settings_metrics",
		decode: func(cfg *config.Config, value interface{}) error {
			parsed, err := decodeBool("disable_settings_metrics", value)
			if err != nil {
				return err
			}
			cfg.DisableSettingsMetrics = parsed
			return nil
		},
	},
	"MetricPrefix": {
		configKey: "metric_prefix",
		decode: func(cfg *config.Config, value interface{}) error {
			parsed, err := decodeString("metric_prefix", value)
			if err != nil {
				return err
			}
			cfg.MetricPrefix = parsed
			return nil
		},
	},
	"AuthConfigFile": {
		configKey: "auth_config_file",
		decode: func(cfg *config.Config, value interface{}) error {
			parsed, err := decodeString("auth_config_file", value)
			if err != nil {
				return err
			}
			cfg.AuthConfigFile = parsed
			return nil
		},
	},
	"Collectors": {
		configKey: "collectors",
		decode: func(cfg *config.Config, value interface{}) error {
			collectors, err := decodeCollectors("collectors", value)
			if err != nil {
				return err
			}
			cfg.Collectors = collectors
			return nil
		},
	},
	"StatStatements": {
		configKey: "stat_statements",
		decode: func(cfg *config.Config, value interface{}) error {
			statStatements, err := decodeStatStatements("stat_statements", value, cfg.StatStatements)
			if err != nil {
				return err
			}
			cfg.StatStatements = statStatements
			return nil
		},
	},
	"CollectionTimeout": {
		configKey: "collection_timeout",
		decode: func(cfg *config.Config, value interface{}) error {
			timeout, err := decodeDuration("collection_timeout", value)
			if err != nil {
				return err
			}
			cfg.CollectionTimeout = timeout
			return nil
		},
	},
}

func decodeConfig(raw map[string]interface{}) (*Config, error) {
	cfg := config.NewConfigWithDefaults()
	decodersByKey := make(map[string]configFieldDecoder, len(configFieldDecoders))
	for _, decoder := range configFieldDecoders {
		decodersByKey[decoder.configKey] = decoder
	}

	for key, value := range raw {
		decoder, ok := decodersByKey[key]
		if !ok {
			return nil, fmt.Errorf("unknown postgres exporter config field %q", key)
		}
		if err := decoder.decode(&cfg, value); err != nil {
			return nil, err
		}
	}

	return &Config{Config: cfg}, nil
}

func decodeString(key string, value interface{}) (string, error) {
	parsed, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string, got %T", key, value)
	}
	return parsed, nil
}

type configDecoder struct{}

func (configDecoder) DecodeConfig(raw map[string]interface{}) (prombridge.Config, error) {
	return decodeConfig(raw)
}

func decodeBool(key string, value interface{}) (bool, error) {
	parsed, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("%s must be a bool, got %T", key, value)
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

type collectorFieldDecoder struct {
	configKey string
	decode    func(*config.CollectorConfig, interface{}) error
}

var collectorFieldDecoders = map[string]collectorFieldDecoder{
	"Name": {
		configKey: "name",
		decode: func(cfg *config.CollectorConfig, value interface{}) error {
			parsed, err := decodeString("name", value)
			if err != nil {
				return err
			}
			cfg.Name = parsed
			return nil
		},
	},
	"DefaultEnabled": {
		configKey: "default_enabled",
		decode: func(cfg *config.CollectorConfig, value interface{}) error {
			parsed, err := decodeBool("default_enabled", value)
			if err != nil {
				return err
			}
			cfg.DefaultEnabled = parsed
			return nil
		},
	},
	"Enabled": {
		configKey: "enabled",
		decode: func(cfg *config.CollectorConfig, value interface{}) error {
			parsed, err := decodeBool("enabled", value)
			if err != nil {
				return err
			}
			cfg.Enabled = parsed
			return nil
		},
	},
}

func decodeCollectors(key string, value interface{}) ([]config.CollectorConfig, error) {
	if value == nil {
		return nil, nil
	}
	if parsed, ok := value.([]config.CollectorConfig); ok {
		return slices.Clone(parsed), nil
	}

	rawValues, ok := value.([]interface{})
	if !ok {
		return nil, fmt.Errorf("%s must be a collector config slice, got %T", key, value)
	}

	collectors := make([]config.CollectorConfig, 0, len(rawValues))
	for i, rawValue := range rawValues {
		collector, err := decodeCollectorConfig(fmt.Sprintf("%s[%d]", key, i), rawValue)
		if err != nil {
			return nil, err
		}
		collectors = append(collectors, collector)
	}
	return collectors, nil
}

func decodeCollectorConfig(key string, value interface{}) (config.CollectorConfig, error) {
	if parsed, ok := value.(config.CollectorConfig); ok {
		return parsed, nil
	}

	raw, ok := value.(map[string]interface{})
	if !ok {
		return config.CollectorConfig{}, fmt.Errorf("%s must be a collector config map, got %T", key, value)
	}

	decodersByKey := make(map[string]collectorFieldDecoder, len(collectorFieldDecoders))
	for _, decoder := range collectorFieldDecoders {
		decodersByKey[decoder.configKey] = decoder
	}

	var collector config.CollectorConfig
	for fieldKey, fieldValue := range raw {
		decoder, ok := decodersByKey[fieldKey]
		if !ok {
			return config.CollectorConfig{}, fmt.Errorf("unknown postgres collector config field %q", fieldKey)
		}
		if err := decoder.decode(&collector, fieldValue); err != nil {
			return config.CollectorConfig{}, fmt.Errorf("%s.%s: %w", key, fieldKey, err)
		}
	}
	return collector, nil
}

type statStatementsFieldDecoder struct {
	configKey string
	decode    func(*config.StatStatementsConfig, interface{}) error
}

var statStatementsFieldDecoders = map[string]statStatementsFieldDecoder{
	"IncludeQuery": {
		configKey: "include_query",
		decode: func(cfg *config.StatStatementsConfig, value interface{}) error {
			parsed, err := decodeBool("include_query", value)
			if err != nil {
				return err
			}
			cfg.IncludeQuery = parsed
			return nil
		},
	},
	"QueryLength": {
		configKey: "query_length",
		decode: func(cfg *config.StatStatementsConfig, value interface{}) error {
			parsed, err := decodeUint("query_length", value)
			if err != nil {
				return err
			}
			cfg.QueryLength = parsed
			return nil
		},
	},
	"Limit": {
		configKey: "limit",
		decode: func(cfg *config.StatStatementsConfig, value interface{}) error {
			parsed, err := decodeUint("limit", value)
			if err != nil {
				return err
			}
			cfg.Limit = parsed
			return nil
		},
	},
	"ExcludeDatabases": {
		configKey: "exclude_databases",
		decode: func(cfg *config.StatStatementsConfig, value interface{}) error {
			values, err := decodeStringSlice("exclude_databases", value)
			if err != nil {
				return err
			}
			cfg.ExcludeDatabases = values
			return nil
		},
	},
	"ExcludeUsers": {
		configKey: "exclude_users",
		decode: func(cfg *config.StatStatementsConfig, value interface{}) error {
			values, err := decodeStringSlice("exclude_users", value)
			if err != nil {
				return err
			}
			cfg.ExcludeUsers = values
			return nil
		},
	},
}

func decodeStatStatements(key string, value interface{}, base config.StatStatementsConfig) (config.StatStatementsConfig, error) {
	if parsed, ok := value.(config.StatStatementsConfig); ok {
		return config.StatStatementsConfig{
			IncludeQuery:     parsed.IncludeQuery,
			QueryLength:      parsed.QueryLength,
			Limit:            parsed.Limit,
			ExcludeDatabases: slices.Clone(parsed.ExcludeDatabases),
			ExcludeUsers:     slices.Clone(parsed.ExcludeUsers),
		}, nil
	}

	raw, ok := value.(map[string]interface{})
	if !ok {
		return config.StatStatementsConfig{}, fmt.Errorf("%s must be a stat statements config map, got %T", key, value)
	}

	decodersByKey := make(map[string]statStatementsFieldDecoder, len(statStatementsFieldDecoders))
	for _, decoder := range statStatementsFieldDecoders {
		decodersByKey[decoder.configKey] = decoder
	}

	statStatements := config.StatStatementsConfig{
		IncludeQuery:     base.IncludeQuery,
		QueryLength:      base.QueryLength,
		Limit:            base.Limit,
		ExcludeDatabases: slices.Clone(base.ExcludeDatabases),
		ExcludeUsers:     slices.Clone(base.ExcludeUsers),
	}
	for fieldKey, fieldValue := range raw {
		decoder, ok := decodersByKey[fieldKey]
		if !ok {
			return config.StatStatementsConfig{}, fmt.Errorf("unknown postgres stat statements config field %q", fieldKey)
		}
		if err := decoder.decode(&statStatements, fieldValue); err != nil {
			return config.StatStatementsConfig{}, fmt.Errorf("%s.%s: %w", key, fieldKey, err)
		}
	}
	return statStatements, nil
}

func decodeUint(key string, value interface{}) (uint, error) {
	switch raw := value.(type) {
	case uint:
		return raw, nil
	case int:
		if raw < 0 {
			return 0, fmt.Errorf("%s must be non-negative, got %d", key, raw)
		}
		return uint(raw), nil
	case int64:
		if raw < 0 {
			return 0, fmt.Errorf("%s must be non-negative, got %d", key, raw)
		}
		return uint(raw), nil
	case float64:
		if raw < 0 || raw != float64(uint(raw)) {
			return 0, fmt.Errorf("%s must be a non-negative integer, got %v", key, raw)
		}
		return uint(raw), nil
	default:
		return 0, fmt.Errorf("%s must be a uint, got %T", key, value)
	}
}

func decodeDuration(key string, value interface{}) (time.Duration, error) {
	if parsed, ok := value.(time.Duration); ok {
		return parsed, nil
	}

	raw, ok := value.(string)
	if !ok {
		return 0, fmt.Errorf("%s must be a duration string, got %T", key, value)
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid duration %q: %w", key, raw, err)
	}
	return parsed, nil
}
