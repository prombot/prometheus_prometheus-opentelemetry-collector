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
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	yaceconfig "github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/config"
)

func TestDefaultConfig(t *testing.T) {
	t.Parallel()

	cfg := yaceconfig.DefaultConfig()
	if cfg.MetricsPerQuery <= 0 {
		t.Fatalf("MetricsPerQuery = %d, want > 0", cfg.MetricsPerQuery)
	}
	if cfg.TaggingAPIConcurrency <= 0 {
		t.Fatalf("TaggingAPIConcurrency = %d, want > 0", cfg.TaggingAPIConcurrency)
	}

	defaults := componentDefaults()

	expectedDefaults := map[string]interface{}{
		"scrape_config_file":      cfg.ScrapeConfigFile,
		"fips_enabled":            cfg.FIPSEnabled,
		"metrics_per_query":       cfg.MetricsPerQuery,
		"labels_snake_case":       cfg.LabelsSnakeCase,
		"tagging_api_concurrency": cfg.TaggingAPIConcurrency,
		"feature_flags":           cfg.FeatureFlags,
	}
	for key, want := range expectedDefaults {
		if got := defaults[key]; !reflect.DeepEqual(got, want) {
			t.Fatalf("defaults[%s] = %#v, want %#v", key, got, want)
		}
	}

	cloudwatchDefaults, ok := defaults["cloudwatch_concurrency"].(map[string]interface{})
	if !ok {
		t.Fatalf("defaults[cloudwatch_concurrency] has type %T, want map[string]interface{}", defaults["cloudwatch_concurrency"])
	}

	expectedCloudwatchDefaults := map[string]interface{}{
		"single_limit":          cfg.CloudwatchConcurrency.SingleLimit,
		"per_api_limit_enabled": cfg.CloudwatchConcurrency.PerAPILimitEnabled,
		"list_metrics":          cfg.CloudwatchConcurrency.ListMetrics,
		"get_metric_data":       cfg.CloudwatchConcurrency.GetMetricData,
		"get_metric_statistics": cfg.CloudwatchConcurrency.GetMetricStatistics,
	}
	for key, want := range expectedCloudwatchDefaults {
		if got := cloudwatchDefaults[key]; !reflect.DeepEqual(got, want) {
			t.Fatalf("cloudwatch defaults %s = %#v, want %#v", key, got, want)
		}
	}
}

func TestComponentDefaultsKeysMirrorYACEConfig(t *testing.T) {
	t.Parallel()

	defaults := componentDefaults()
	want := []string{
		"cloudwatch_concurrency",
		"feature_flags",
		"fips_enabled",
		"labels_snake_case",
		"metrics_per_query",
		"scrape_config_file",
		"tagging_api_concurrency",
	}
	if got := sortedKeys(defaults); !reflect.DeepEqual(got, want) {
		t.Fatalf("default keys = %#v, want %#v", got, want)
	}

	cloudwatchDefaults, ok := defaults["cloudwatch_concurrency"].(map[string]interface{})
	if !ok {
		t.Fatalf("defaults[cloudwatch_concurrency] has type %T, want map[string]interface{}", defaults["cloudwatch_concurrency"])
	}

	wantCloudwatch := []string{
		"get_metric_data",
		"get_metric_statistics",
		"list_metrics",
		"per_api_limit_enabled",
		"single_limit",
	}
	if got := sortedKeys(cloudwatchDefaults); !reflect.DeepEqual(got, wantCloudwatch) {
		t.Fatalf("cloudwatch default keys = %#v, want %#v", got, wantCloudwatch)
	}
}

func TestConfigValidateAndJobsConfig(t *testing.T) {
	t.Parallel()

	cfg := yaceconfig.DefaultConfig()
	cfg.ScrapeConfigFile = validScrapeConfigFile()
	cfg.FeatureFlags = []string{"always-return-info-metrics"}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	jobsCfg, err := jobsConfig(cfg, nil)
	if err != nil {
		t.Fatalf("jobsConfig() error = %v", err)
	}
	if jobsCfg.StsRegion != "eu-west-1" {
		t.Fatalf("jobsCfg.StsRegion = %q, want %q", jobsCfg.StsRegion, "eu-west-1")
	}
	if len(jobsCfg.DiscoveryJobs) != 1 {
		t.Fatalf("len(jobsCfg.DiscoveryJobs) = %d, want 1", len(jobsCfg.DiscoveryJobs))
	}
	if len(jobsCfg.DiscoveryJobs[0].Roles) != 1 {
		t.Fatalf("len(jobsCfg.DiscoveryJobs[0].Roles) = %d, want 1", len(jobsCfg.DiscoveryJobs[0].Roles))
	}
	if jobsCfg.DiscoveryJobs[0].Namespace != "AWS/S3" {
		t.Fatalf("jobsCfg.DiscoveryJobs[0].Namespace = %q, want %q", jobsCfg.DiscoveryJobs[0].Namespace, "AWS/S3")
	}
}

func TestConfigValidateErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  *yaceconfig.Config
	}{
		{
			name: "invalid metrics_per_query",
			cfg: func() *yaceconfig.Config {
				cfg := validConfig()
				cfg.MetricsPerQuery = 0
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

func TestJobsConfigErrors(t *testing.T) {
	t.Parallel()

	cfg := validConfig()
	cfg.ScrapeConfigFile = filepath.Join("testdata", "missing.yml")

	if _, err := jobsConfig(*cfg, nil); err == nil {
		t.Fatal("jobsConfig() error = nil, want non-nil")
	}
}

func TestDecodeConfig(t *testing.T) {
	t.Parallel()

	cfg, err := decodeConfig(map[string]interface{}{
		"scrape_config_file":      validScrapeConfigFile(),
		"fips_enabled":            true,
		"metrics_per_query":       42,
		"labels_snake_case":       true,
		"tagging_api_concurrency": 7,
		"feature_flags":           []interface{}{"always-return-info-metrics"},
		"cloudwatch_concurrency": map[string]interface{}{
			"single_limit":          17,
			"per_api_limit_enabled": true,
			"list_metrics":          11,
			"get_metric_data":       13,
			"get_metric_statistics": 15,
		},
	})
	if err != nil {
		t.Fatalf("decodeConfig() error = %v", err)
	}

	want := &yaceconfig.Config{
		ScrapeConfigFile:      validScrapeConfigFile(),
		MetricsPerQuery:       42,
		LabelsSnakeCase:       true,
		TaggingAPIConcurrency: 7,
		FeatureFlags:          []string{"always-return-info-metrics"},
		FIPSEnabled:           true,
		CloudwatchConcurrency: yaceconfig.CloudWatchConcurrencyConfig{
			SingleLimit:         17,
			PerAPILimitEnabled:  true,
			ListMetrics:         11,
			GetMetricData:       13,
			GetMetricStatistics: 15,
		},
	}

	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("decoded config = %#v, want %#v", cfg, want)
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
			name: "invalid int",
			raw: map[string]interface{}{
				"metrics_per_query": "nope",
			},
		},
		{
			name: "invalid string slice item",
			raw: map[string]interface{}{
				"feature_flags": []interface{}{"always-return-info-metrics", 1},
			},
		},
		{
			name: "invalid cloudwatch concurrency",
			raw: map[string]interface{}{
				"cloudwatch_concurrency": "nope",
			},
		},
		{
			name: "unknown cloudwatch concurrency field",
			raw: map[string]interface{}{
				"cloudwatch_concurrency": map[string]interface{}{
					"unknown": true,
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

func TestDecodeConfigDefaultsMatchYACEDefaultConfig(t *testing.T) {
	t.Parallel()

	got, err := decodeConfig(componentDefaults())
	if err != nil {
		t.Fatalf("decodeConfig(componentDefaults()) error = %v", err)
	}
	want := yaceconfig.DefaultConfig()
	if !reflect.DeepEqual(got, &want) {
		t.Fatalf("decodeConfig(componentDefaults()) = %#v, want %#v", got, &want)
	}
}

func validConfig() *yaceconfig.Config {
	cfg := yaceconfig.DefaultConfig()
	cfg.ScrapeConfigFile = validScrapeConfigFile()
	return &cfg
}

func validScrapeConfigFile() string {
	return filepath.Join("testdata", "sts_region.ok.yml")
}

func sortedKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
