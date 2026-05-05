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
		"collector_names":          cfg.CollectorNames,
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

func (c *Config) runtimeConfig() (config.Config, error) {
	if _, err := c.collectionTimeout(); err != nil {
		return config.Config{}, err
	}

	return config.Config{
		DataSourceNames:        slices.Clone(c.DataSourceNames),
		DisableDefaultMetrics:  c.DisableDefaultMetrics,
		DisableSettingsMetrics: c.DisableSettingsMetrics,
		MetricPrefix:           c.MetricPrefix,
		AuthConfigFile:         c.AuthConfigFile,
		CollectorNames:         slices.Clone(c.CollectorNames),
		CollectionTimeout:      c.CollectionTimeout,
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
	"CollectorNames": {
		configKey: "collector_names",
		decode: func(cfg *config.Config, value interface{}) error {
			values, err := decodeStringSlice("collector_names", value)
			if err != nil {
				return err
			}
			cfg.CollectorNames = values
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

type configUnmarshaler struct{}

func (configUnmarshaler) GetConfigStruct() prombridge.Config {
	return defaultConfig()
}

func (configUnmarshaler) DecodeConfig(raw map[string]interface{}) (prombridge.Config, error) {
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
