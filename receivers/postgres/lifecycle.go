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
	"io"
	"log/slog"

	"github.com/prometheus-community/postgres_exporter/config"
	"github.com/prometheus-community/postgres_exporter/postgresmetrics"
	"github.com/prometheus/client_golang/prometheus"
	prombridge "github.com/prometheus/opentelemetry-collector-bridge"
	"go.opentelemetry.io/collector/receiver"
	"go.uber.org/zap/exp/zapslog"
)

type collectorSetCloser interface {
	io.Closer
}

type registryFactoryFunc func(config.Config, *slog.Logger) (*prometheus.Registry, collectorSetCloser, error)

type lifecycleManager struct {
	registryFactory   registryFactoryFunc
	loggerForSettings func(receiver.Settings) *slog.Logger
	collectorSet      collectorSetCloser
}

func newLifecycleManager() *lifecycleManager {
	return &lifecycleManager{
		registryFactory: func(cfg config.Config, logger *slog.Logger) (*prometheus.Registry, collectorSetCloser, error) {
			return postgresmetrics.NewRegistry(cfg, logger)
		},
		loggerForSettings: collectorSlogLogger,
	}
}

func (m *lifecycleManager) Start(_ context.Context, set receiver.Settings, exporterConfig prombridge.Config) (*prometheus.Registry, error) {
	cfg, ok := exporterConfig.(*Config)
	if !ok {
		return nil, fmt.Errorf("invalid exporter config type: %T", exporterConfig)
	}

	runtimeCfg, err := cfg.config()
	if err != nil {
		return nil, err
	}

	registry, collectorSet, err := m.registryFactory(runtimeCfg, m.loggerForSettings(set))
	if err != nil {
		return nil, fmt.Errorf("failed to create postgres metrics registry: %w", err)
	}

	m.collectorSet = collectorSet
	return registry, nil
}

func (m *lifecycleManager) Shutdown(context.Context) error {
	if m.collectorSet == nil {
		return nil
	}
	collectorSet := m.collectorSet
	m.collectorSet = nil
	return collectorSet.Close()
}

func collectorSlogLogger(set receiver.Settings) *slog.Logger {
	if set.Logger == nil {
		return slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	return slog.New(zapslog.NewHandler(set.Logger.Core()))
}
