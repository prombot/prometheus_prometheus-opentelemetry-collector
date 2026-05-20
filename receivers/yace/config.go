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
	"io"
	"log/slog"
	"reflect"
	"strings"
	"time"
	"unicode"

	"github.com/mitchellh/mapstructure"
	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/config"
	"github.com/prometheus-community/yet-another-cloudwatch-exporter/pkg/model"
	prombridge "github.com/prometheus/opentelemetry-collector-bridge"
)

func componentDefaults() map[string]interface{} {
	cfg := config.DefaultConfig()
	return defaultsMap(reflect.ValueOf(cfg))
}

func defaultsMap(rv reflect.Value) map[string]interface{} {
	out := map[string]interface{}{}
	rt := rv.Type()
	for i := range rt.NumField() {
		field := rt.Field(i)
		value := rv.Field(i)
		if !value.CanInterface() {
			continue
		}

		out[snakeCase(field.Name)] = defaultValue(value)
	}
	return out
}

func defaultValue(value reflect.Value) interface{} {
	if value.Type() == reflect.TypeOf(time.Duration(0)) {
		return value.Interface().(time.Duration).String()
	}
	if value.Kind() == reflect.Struct {
		return defaultsMap(value)
	}
	return value.Interface()
}

func snakeCase(name string) string {
	runes := []rune(name)
	var out []rune
	for i, r := range runes {
		if i == 0 {
			out = append(out, unicode.ToLower(r))
			continue
		}

		prev := runes[i-1]
		if unicode.IsUpper(r) {
			if unicode.IsLower(prev) || unicode.IsDigit(prev) {
				out = append(out, '_')
			} else if unicode.IsUpper(prev) {
				next := rune(0)
				if i+1 < len(runes) {
					next = runes[i+1]
				}
				if next != 0 && unicode.IsLower(next) {
					prevPrev := rune(0)
					if i >= 2 {
						prevPrev = runes[i-2]
					}
					if unicode.IsUpper(prevPrev) {
						out = append(out, '_')
					}
				}
			}
		}
		out = append(out, unicode.ToLower(r))
	}
	return string(out)
}

func jobsConfig(cfg config.Config, logger *slog.Logger) (model.JobsConfig, error) {
	if cfg.ScrapeConfigFile == "" {
		return model.JobsConfig{}, fmt.Errorf("scrape_config_file must not be empty")
	}
	if logger == nil {
		logger = discardLogger()
	}

	scrapeConf := config.ScrapeConf{}
	return scrapeConf.Load(cfg.ScrapeConfigFile, logger)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type configDecoder struct{}

var _ prombridge.ConfigDecoder = (configDecoder{})

func (configDecoder) DecodeConfig(raw map[string]interface{}) (prombridge.Config, error) {
	return decodeConfig(raw)
}

func decodeConfig(raw map[string]interface{}) (*config.Config, error) {
	cfg := config.DefaultConfig()
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		Result:      &cfg,
		ErrorUnused: true,
		MatchName: func(configKey, fieldName string) bool {
			return strings.EqualFold(strings.ReplaceAll(configKey, "_", ""), fieldName)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create YACE config decoder: %w", err)
	}
	if err := decoder.Decode(raw); err != nil {
		return nil, fmt.Errorf("failed to decode YACE receiver config: %w", err)
	}
	return &cfg, nil
}
