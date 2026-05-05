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
	"fmt"

	"github.com/prometheus-community/postgres_exporter/config"
	"github.com/prometheus/client_golang/prometheus"
	prombridge "github.com/prometheus/opentelemetry-collector-bridge"
	"go.opentelemetry.io/collector/receiver"
)

type lifecycleManager struct {
	configure func(config.Config) error
}

func newLifecycleManager() *lifecycleManager {
	return &lifecycleManager{
		configure: func(config.Config) error {
			return nil
		},
	}
}

func (m *lifecycleManager) Start(_ context.Context, _ receiver.Settings, exporterConfig prombridge.Config) (*prometheus.Registry, error) {
	cfg, ok := exporterConfig.(*Config)
	if !ok {
		return nil, fmt.Errorf("invalid exporter config type: %T", exporterConfig)
	}

	runtimeCfg, err := cfg.runtimeConfig()
	if err != nil {
		return nil, err
	}

	if err := m.configure(runtimeCfg); err != nil {
		return nil, fmt.Errorf("failed to configure postgres exporter: %w", err)
	}

	// Metric generation is intentionally postponed until postgres_exporter exposes
	// the remaining collector pieces as embeddable APIs.
	return prometheus.NewRegistry(), nil
}

func (m *lifecycleManager) Shutdown(context.Context) error {
	return nil
}
