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
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/prometheus-community/postgres_exporter/config"
	prombridge "github.com/prometheus/opentelemetry-collector-bridge"
	"go.opentelemetry.io/collector/receiver/receivertest"
)

func TestLifecycleManagerStart(t *testing.T) {
	t.Parallel()

	cfg := &Config{
		Config: config.Config{
			DataSourceNames:        []string{"postgres://example/db"},
			DisableDefaultMetrics:  true,
			DisableSettingsMetrics: true,
			MetricPrefix:           "custom",
			AuthConfigFile:         "auth.yml",
			CollectorNames:         []string{"stat_database"},
			CollectionTimeout:      2 * time.Second,
		},
	}

	var got config.Config
	mgr := newLifecycleManager()
	mgr.configure = func(cfg config.Config) error {
		got = cfg
		return nil
	}

	reg, err := mgr.Start(context.Background(), receivertest.NewNopSettings(receiverType), cfg)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if reg == nil {
		t.Fatal("Start() returned nil registry")
	}

	want := config.Config{
		DataSourceNames:        []string{"postgres://example/db"},
		DisableDefaultMetrics:  true,
		DisableSettingsMetrics: true,
		MetricPrefix:           "custom",
		AuthConfigFile:         "auth.yml",
		CollectorNames:         []string{"stat_database"},
		CollectionTimeout:      2 * time.Second,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("runtime config = %#v, want %#v", got, want)
	}

	metricFamilies, err := reg.Gather()
	if err != nil {
		t.Fatalf("Gather() error = %v", err)
	}
	if len(metricFamilies) != 0 {
		t.Fatalf("Gather() returned %d metric families, want 0 while metric generation is postponed", len(metricFamilies))
	}
}

func TestLifecycleManagerStartRejectsInvalidConfigType(t *testing.T) {
	t.Parallel()

	_, err := newLifecycleManager().Start(context.Background(), receivertest.NewNopSettings(receiverType), fakeConfig{})
	if err == nil {
		t.Fatal("Start() error = nil, want non-nil")
	}
}

func TestLifecycleManagerStartReturnsConfigureError(t *testing.T) {
	t.Parallel()

	want := errors.New("configure failed")
	mgr := newLifecycleManager()
	mgr.configure = func(config.Config) error {
		return want
	}

	_, err := mgr.Start(context.Background(), receivertest.NewNopSettings(receiverType), defaultConfig())
	if !errors.Is(err, want) {
		t.Fatalf("Start() error = %v, want wrapping %v", err, want)
	}
}

func TestLifecycleManagerShutdown(t *testing.T) {
	t.Parallel()

	if err := newLifecycleManager().Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
}

type fakeConfig struct{}

func (fakeConfig) Validate() error {
	return nil
}

var _ prombridge.Config = fakeConfig{}
