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
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/prometheus-community/postgres_exporter/config"
	"github.com/prometheus/client_golang/prometheus"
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
			Collectors: []config.CollectorConfig{{
				Name:    "stat_database",
				Enabled: true,
			}},
			CollectionTimeout: 2 * time.Second,
		},
	}

	var got config.Config
	collectorSet := &fakeCollectorSet{}
	wantRegistry := prometheus.NewRegistry()
	mgr := newLifecycleManager()
	mgr.registryFactory = func(cfg config.Config, _ *slog.Logger) (*prometheus.Registry, collectorSetCloser, error) {
		got = cfg
		return wantRegistry, collectorSet, nil
	}

	reg, err := mgr.Start(context.Background(), receivertest.NewNopSettings(receiverType), cfg)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if reg == nil {
		t.Fatal("Start() returned nil registry")
	}
	if reg != wantRegistry {
		t.Fatal("Start() returned unexpected registry")
	}

	want := config.Config{
		DataSourceNames:        []string{"postgres://example/db"},
		DisableDefaultMetrics:  true,
		DisableSettingsMetrics: true,
		MetricPrefix:           "custom",
		AuthConfigFile:         "auth.yml",
		Collectors: []config.CollectorConfig{{
			Name:    "stat_database",
			Enabled: true,
		}},
		CollectionTimeout: 2 * time.Second,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("runtime config = %#v, want %#v", got, want)
	}
}

func TestLifecycleManagerStartRejectsInvalidConfigType(t *testing.T) {
	t.Parallel()

	_, err := newLifecycleManager().Start(context.Background(), receivertest.NewNopSettings(receiverType), fakeConfig{})
	if err == nil {
		t.Fatal("Start() error = nil, want non-nil")
	}
}

func TestLifecycleManagerStartReturnsRegistryFactoryError(t *testing.T) {
	t.Parallel()

	want := errors.New("registry failed")
	mgr := newLifecycleManager()
	mgr.registryFactory = func(config.Config, *slog.Logger) (*prometheus.Registry, collectorSetCloser, error) {
		return nil, nil, want
	}

	_, err := mgr.Start(context.Background(), receivertest.NewNopSettings(receiverType), defaultConfig())
	if !errors.Is(err, want) {
		t.Fatalf("Start() error = %v, want wrapping %v", err, want)
	}
}

func TestLifecycleManagerShutdown(t *testing.T) {
	t.Parallel()

	mgr := newLifecycleManager()
	collectorSet := &fakeCollectorSet{}
	mgr.collectorSet = collectorSet

	if err := mgr.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
	if collectorSet.closeCalls != 1 {
		t.Fatalf("collectorSet close calls = %d, want 1", collectorSet.closeCalls)
	}
	if err := mgr.Shutdown(context.Background()); err != nil {
		t.Fatalf("second Shutdown() error = %v", err)
	}
	if collectorSet.closeCalls != 1 {
		t.Fatalf("collectorSet close calls after second shutdown = %d, want 1", collectorSet.closeCalls)
	}
}

type fakeCollectorSet struct {
	closeCalls int
}

func (s *fakeCollectorSet) Close() error {
	s.closeCalls++
	return nil
}

type fakeConfig struct{}

func (fakeConfig) Validate() error {
	return nil
}

var _ prombridge.Config = fakeConfig{}
