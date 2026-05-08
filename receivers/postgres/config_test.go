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
	"reflect"
	"testing"
	"time"

	"github.com/prometheus-community/postgres_exporter/config"
)

func TestDefaultConfig(t *testing.T) {
	t.Parallel()

	cfg := defaultConfig()
	if cfg.MetricPrefix != config.DefaultMetricPrefix {
		t.Fatalf("MetricPrefix = %q, want %q", cfg.MetricPrefix, config.DefaultMetricPrefix)
	}
	if cfg.AuthConfigFile != config.DefaultAuthConfigFile {
		t.Fatalf("AuthConfigFile = %q, want %q", cfg.AuthConfigFile, config.DefaultAuthConfigFile)
	}
	if cfg.CollectionTimeout != config.DefaultCollectionTimeout {
		t.Fatalf("CollectionTimeout = %v, want %v", cfg.CollectionTimeout, config.DefaultCollectionTimeout)
	}

	defaults := defaultComponentDefaults()
	expectedDefaults := map[string]interface{}{
		"data_source_names":        []string(nil),
		"disable_default_metrics":  false,
		"disable_settings_metrics": false,
		"metric_prefix":            config.DefaultMetricPrefix,
		"auth_config_file":         config.DefaultAuthConfigFile,
		"collectors":               cfg.Collectors,
		"stat_statements":          cfg.StatStatements,
		"collection_timeout":       config.DefaultCollectionTimeout.String(),
	}
	for key, want := range expectedDefaults {
		if got := defaults[key]; !reflect.DeepEqual(got, want) {
			t.Fatalf("defaults[%s] = %#v, want %#v", key, got, want)
		}
	}
}

func TestConfigValidate(t *testing.T) {
	t.Parallel()

	if err := defaultConfig().Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestConfigValidateErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  *Config
	}{
		{
			name: "empty metric prefix",
			cfg: func() *Config {
				cfg := defaultConfig()
				cfg.MetricPrefix = ""
				return cfg
			}(),
		},
		{
			name: "too small collection timeout",
			cfg: func() *Config {
				cfg := defaultConfig()
				cfg.CollectionTimeout = 500 * time.Microsecond
				return cfg
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.cfg.Validate(); err == nil {
				t.Fatal("Validate() error = nil, want non-nil")
			}
		})
	}
}

func TestDecodeConfig(t *testing.T) {
	t.Parallel()

	cfg, err := decodeConfig(map[string]interface{}{
		"data_source_names":        []interface{}{"postgres://example/db"},
		"disable_default_metrics":  true,
		"disable_settings_metrics": true,
		"metric_prefix":            "custom",
		"auth_config_file":         "auth.yml",
		"collectors": []interface{}{
			map[string]interface{}{
				"name":            "stat_database",
				"default_enabled": true,
				"enabled":         false,
			},
			map[string]interface{}{
				"name":    "locks",
				"enabled": true,
			},
		},
		"stat_statements": map[string]interface{}{
			"include_query":     true,
			"query_length":      256,
			"limit":             50,
			"exclude_databases": []interface{}{"template0"},
			"exclude_users":     []interface{}{"postgres"},
		},
		"collection_timeout": "2s",
	})
	if err != nil {
		t.Fatalf("decodeConfig() error = %v", err)
	}

	want := config.Config{
		DataSourceNames:        []string{"postgres://example/db"},
		DisableDefaultMetrics:  true,
		DisableSettingsMetrics: true,
		MetricPrefix:           "custom",
		AuthConfigFile:         "auth.yml",
		Collectors: []config.CollectorConfig{
			{Name: "stat_database", DefaultEnabled: true, Enabled: false},
			{Name: "locks", Enabled: true},
		},
		StatStatements: config.StatStatementsConfig{
			IncludeQuery:     true,
			QueryLength:      256,
			Limit:            50,
			ExcludeDatabases: []string{"template0"},
			ExcludeUsers:     []string{"postgres"},
		},
		CollectionTimeout: 2 * time.Second,
	}
	if !reflect.DeepEqual(cfg.Config, want) {
		t.Fatalf("decoded config = %#v, want %#v", cfg.Config, want)
	}
}

func TestDecodeConfigPreservesStatStatementDefaults(t *testing.T) {
	t.Parallel()

	cfg, err := decodeConfig(map[string]interface{}{
		"stat_statements": map[string]interface{}{
			"include_query": true,
		},
	})
	if err != nil {
		t.Fatalf("decodeConfig() error = %v", err)
	}

	defaults := config.NewConfigWithDefaults()
	if !cfg.StatStatements.IncludeQuery {
		t.Fatal("StatStatements.IncludeQuery = false, want true")
	}
	if cfg.StatStatements.QueryLength != defaults.StatStatements.QueryLength {
		t.Fatalf("StatStatements.QueryLength = %d, want %d", cfg.StatStatements.QueryLength, defaults.StatStatements.QueryLength)
	}
	if cfg.StatStatements.Limit != defaults.StatStatements.Limit {
		t.Fatalf("StatStatements.Limit = %d, want %d", cfg.StatStatements.Limit, defaults.StatStatements.Limit)
	}
}

func TestDecodeConfigErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  map[string]interface{}
	}{
		{
			name: "unknown field",
			raw: map[string]interface{}{
				"unknown": true,
			},
		},
		{
			name: "invalid duration",
			raw: map[string]interface{}{
				"collection_timeout": "nope",
			},
		},
		{
			name: "invalid collector config item",
			raw: map[string]interface{}{
				"collectors": []interface{}{"stat_database"},
			},
		},
		{
			name: "invalid stat statements value",
			raw: map[string]interface{}{
				"stat_statements": map[string]interface{}{
					"query_length": -1,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := decodeConfig(tt.raw); err == nil {
				t.Fatal("decodeConfig() error = nil, want non-nil")
			}
		})
	}
}

// TestConfigDecoderCoversAllPostgresConfigFields verifies that the receiver decoder covers all
// postgres_exporter config fields.
// The main goal here is to capture upstream config changes.
func TestConfigDecoderCoversAllPostgresConfigFields(t *testing.T) {
	t.Parallel()

	configType := reflect.TypeOf(config.Config{})
	for i := range configType.NumField() {
		field := configType.Field(i)
		if field.PkgPath != "" {
			continue
		}
		if _, ok := configFieldDecoders[field.Name]; !ok {
			t.Fatalf("postgres_exporter config field %s is not covered by the receiver decoder", field.Name)
		}
	}

	for fieldName := range configFieldDecoders {
		if _, ok := configType.FieldByName(fieldName); !ok {
			t.Fatalf("receiver decoder covers unknown postgres_exporter config field %s", fieldName)
		}
	}
}

func TestConfigDecoderCoversAllPostgresCollectorConfigFields(t *testing.T) {
	t.Parallel()

	configType := reflect.TypeOf(config.CollectorConfig{})
	for i := range configType.NumField() {
		field := configType.Field(i)
		if field.PkgPath != "" {
			continue
		}
		if _, ok := collectorFieldDecoders[field.Name]; !ok {
			t.Fatalf("postgres_exporter collector config field %s is not covered by the receiver decoder", field.Name)
		}
	}

	for fieldName := range collectorFieldDecoders {
		if _, ok := configType.FieldByName(fieldName); !ok {
			t.Fatalf("receiver decoder covers unknown postgres_exporter collector config field %s", fieldName)
		}
	}
}

func TestConfigDecoderCoversAllPostgresStatStatementsConfigFields(t *testing.T) {
	t.Parallel()

	configType := reflect.TypeOf(config.StatStatementsConfig{})
	for i := range configType.NumField() {
		field := configType.Field(i)
		if field.PkgPath != "" {
			continue
		}
		if _, ok := statStatementsFieldDecoders[field.Name]; !ok {
			t.Fatalf("postgres_exporter stat statements config field %s is not covered by the receiver decoder", field.Name)
		}
	}

	for fieldName := range statStatementsFieldDecoders {
		if _, ok := configType.FieldByName(fieldName); !ok {
			t.Fatalf("receiver decoder covers unknown postgres_exporter stat statements config field %s", fieldName)
		}
	}
}

func TestRuntimeConfig(t *testing.T) {
	t.Parallel()

	cfg := &Config{
		Config: config.Config{
			DataSourceNames:        []string{"postgres://example/db"},
			DisableDefaultMetrics:  true,
			DisableSettingsMetrics: true,
			MetricPrefix:           "custom",
			AuthConfigFile:         "auth.yml",
			Collectors: []config.CollectorConfig{
				{Name: "stat_database", DefaultEnabled: true, Enabled: false},
				{Name: "locks", Enabled: true},
			},
			StatStatements: config.StatStatementsConfig{
				IncludeQuery:     true,
				QueryLength:      256,
				Limit:            50,
				ExcludeDatabases: []string{"template0"},
				ExcludeUsers:     []string{"postgres"},
			},
			CollectionTimeout: 2 * time.Second,
		},
	}

	got, err := cfg.config()
	if err != nil {
		t.Fatalf("runtimeConfig() error = %v", err)
	}

	if !reflect.DeepEqual(got.DataSourceNames, cfg.DataSourceNames) {
		t.Fatalf("DataSourceNames = %#v, want %#v", got.DataSourceNames, cfg.DataSourceNames)
	}
	if got.DisableDefaultMetrics != cfg.DisableDefaultMetrics {
		t.Fatalf("DisableDefaultMetrics = %v, want %v", got.DisableDefaultMetrics, cfg.DisableDefaultMetrics)
	}
	if got.DisableSettingsMetrics != cfg.DisableSettingsMetrics {
		t.Fatalf("DisableSettingsMetrics = %v, want %v", got.DisableSettingsMetrics, cfg.DisableSettingsMetrics)
	}
	if got.MetricPrefix != cfg.MetricPrefix {
		t.Fatalf("MetricPrefix = %q, want %q", got.MetricPrefix, cfg.MetricPrefix)
	}
	if got.AuthConfigFile != cfg.AuthConfigFile {
		t.Fatalf("AuthConfigFile = %q, want %q", got.AuthConfigFile, cfg.AuthConfigFile)
	}
	if !reflect.DeepEqual(got.Collectors, cfg.Collectors) {
		t.Fatalf("Collectors = %#v, want %#v", got.Collectors, cfg.Collectors)
	}
	if !reflect.DeepEqual(got.StatStatements, cfg.StatStatements) {
		t.Fatalf("StatStatements = %#v, want %#v", got.StatStatements, cfg.StatStatements)
	}
	if got.CollectionTimeout != 2*time.Second {
		t.Fatalf("CollectionTimeout = %v, want %v", got.CollectionTimeout, 2*time.Second)
	}

	cfg.DataSourceNames[0] = "changed"
	cfg.Collectors[0].Name = "changed"
	cfg.StatStatements.ExcludeDatabases[0] = "changed"
	if got.DataSourceNames[0] != "postgres://example/db" {
		t.Fatalf("runtime config DataSourceNames changed after source mutation: %#v", got.DataSourceNames)
	}
	if got.Collectors[0].Name != "stat_database" {
		t.Fatalf("runtime config Collectors changed after source mutation: %#v", got.Collectors)
	}
	if got.StatStatements.ExcludeDatabases[0] != "template0" {
		t.Fatalf("runtime config StatStatements changed after source mutation: %#v", got.StatStatements)
	}
}
