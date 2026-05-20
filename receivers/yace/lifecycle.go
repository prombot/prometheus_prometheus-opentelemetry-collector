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
	"log/slog"

	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/clients"
	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/config"
	yacemetrics "github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/metrics"
	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/model"
	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/promutil"
	"github.com/prometheus/client_golang/prometheus"
	prombridge "github.com/prometheus/opentelemetry-collector-bridge"
	"go.opentelemetry.io/collector/receiver"
	"go.uber.org/zap/exp/zapslog"
)

type cachedClientFactory interface {
	clients.Factory
	Refresh()
	Clear()
}

type yaceScraper interface {
	RegisterCollectors(*prometheus.Registry) error
	Scrape(context.Context) ([]*promutil.PrometheusMetric, error)
}

type lifecycleManager struct {
	newClientFactory func(*slog.Logger, model.JobsConfig, bool) (cachedClientFactory, error)
	newScraper       func(*slog.Logger, config.Config, model.JobsConfig, clients.Factory) (yaceScraper, error)

	cancel        context.CancelFunc
	clientFactory cachedClientFactory
}

var _ prombridge.ExporterLifecycleManager = (*lifecycleManager)(nil)

func newLifecycleManager() *lifecycleManager {
	return &lifecycleManager{
		newClientFactory: func(logger *slog.Logger, jobsCfg model.JobsConfig, fips bool) (cachedClientFactory, error) {
			return clients.NewFactory(logger, jobsCfg, fips)
		},
		newScraper: func(logger *slog.Logger, cfg config.Config, jobsCfg model.JobsConfig, factory clients.Factory) (yaceScraper, error) {
			return yacemetrics.NewScraper(logger, cfg, jobsCfg, factory)
		},
	}
}

func (m *lifecycleManager) Start(ctx context.Context, set receiver.Settings, exporterConfig prombridge.Config) (*prometheus.Registry, error) {
	cfg, ok := exporterConfig.(*config.Config)
	if !ok {
		return nil, fmt.Errorf("invalid exporter config type: %T", exporterConfig)
	}

	logger := loggerFromSettings(set)

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid YACE runtime config: %w", err)
	}

	jobsCfg, err := jobsConfig(*cfg, logger)
	if err != nil {
		return nil, err
	}

	factory, err := m.newClientFactory(logger, jobsCfg, cfg.FIPSEnabled)
	if err != nil {
		return nil, fmt.Errorf("failed to construct aws client factory: %w", err)
	}

	scraper, err := m.newScraper(logger, *cfg, jobsCfg, factory)
	if err != nil {
		return nil, fmt.Errorf("failed to create YACE scraper: %w", err)
	}

	runCtx, cancel := context.WithCancel(context.Background())

	registry := prometheus.NewRegistry()
	if err := scraper.RegisterCollectors(registry); err != nil {
		cancel()
		return nil, fmt.Errorf("failed to register YACE scrape collectors: %w", err)
	}
	if err := registry.Register(newYACEScrapeCollector(runCtx, logger, scraper, factory)); err != nil {
		cancel()
		return nil, fmt.Errorf("failed to register yace collector: %w", err)
	}

	if m.cancel != nil {
		m.cancel()
	}
	if m.clientFactory != nil {
		m.clientFactory.Clear()
	}
	m.cancel = cancel
	m.clientFactory = factory

	return registry, nil
}

func (m *lifecycleManager) Shutdown(_ context.Context) error {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	if m.clientFactory != nil {
		m.clientFactory.Clear()
		m.clientFactory = nil
	}
	return nil
}

func loggerFromSettings(set receiver.Settings) *slog.Logger {
	if set.Logger == nil {
		return discardLogger()
	}
	return slog.New(zapslog.NewHandler(set.Logger.Core()))
}
