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
	"log/slog"
	"sync"

	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/promutil"
	"github.com/prometheus/client_golang/prometheus"
)

// yaceScrapeCollector adapts YACE's embedding API to Prometheus' pull
// model. The bridge gathers the registry on its scrape_interval, and this
// collector uses that gather as the signal to perform one YACE scrape.
//
// Prometheus collectors cannot return errors, so scrape failures are logged and
// result in no generated CloudWatch metrics for that gather.
type yaceScrapeCollector struct {
	ctx     context.Context
	logger  *slog.Logger
	scraper yaceScraper
	factory cachedClientFactory
	mu      sync.Mutex
}

func newYACEScrapeCollector(ctx context.Context, logger *slog.Logger, scraper yaceScraper, factory cachedClientFactory) *yaceScrapeCollector {
	return &yaceScrapeCollector{
		ctx:     ctx,
		logger:  logger,
		scraper: scraper,
		factory: factory,
	}
}

func (c *yaceScrapeCollector) Describe(chan<- *prometheus.Desc) {}

func (c *yaceScrapeCollector) Collect(ch chan<- prometheus.Metric) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.factory.Refresh()
	defer c.factory.Clear()

	metrics, err := c.scraper.Scrape(c.ctx)
	if err != nil {
		c.logger.Error("YACE scrape failed", "err", err)
		return
	}

	promutil.NewPrometheusCollector(metrics).Collect(ch)
}
