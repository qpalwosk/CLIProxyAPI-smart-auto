package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
	"gopkg.in/yaml.v3"
)

// Ranking criteria. A policy compares candidates with these criteria in order
// and stops at the first one that differs.
const (
	byLowSticky     = "low-sticky"
	byResetSoon     = "reset-soon"
	byWeekLeft      = "week-left"
	byProviderOrder = "provider-order"
	byLite          = "lite"
	bySticky        = "sticky"
	byHealth        = "health"
)

var criteria = []string{byLowSticky, byResetSoon, byWeekLeft, byProviderOrder, byLite, bySticky, byHealth}

// presets are the built-in policies. balanced is the default and matches the
// behaviour before policies became configurable.
var presets = map[string][]string{
	"balanced":    {byLowSticky, byResetSoon, byWeekLeft, byLite, bySticky, byHealth},
	"sticky":      {bySticky, byResetSoon, byWeekLeft, byLite, byHealth},
	"reset-first": {byResetSoon, byLowSticky, byWeekLeft, byLite, bySticky, byHealth},
	"even":        {byWeekLeft, byLite, bySticky, byHealth},
	"preferred":   {byLowSticky, byProviderOrder, byResetSoon, byWeekLeft, byLite, bySticky, byHealth},
}

var presetNames = []string{"balanced", "sticky", "reset-first", "even", "preferred"}

type policy struct {
	name      string
	rank      []string
	order     []string
	exclude   map[string]bool
	reserve   float64
	shortLead time.Duration
	weekLead  time.Duration
}

func defaultPolicy() policy {
	return policy{name: "balanced", rank: presets["balanced"], reserve: .1, shortLead: 30 * time.Minute, weekLead: 6 * time.Hour}
}

// policyConfig is the plugins.configs.smart-auto section of config.yaml.
type policyConfig struct {
	Policy            string   `yaml:"policy"`
	Rank              []string `yaml:"rank"`
	ProviderOrder     []string `yaml:"provider-order"`
	ExcludeProviders  []string `yaml:"exclude-providers"`
	ReservePercent    *float64 `yaml:"reserve-percent"`
	ShortResetMinutes *int     `yaml:"short-reset-minutes"`
	WeekResetHours    *int     `yaml:"week-reset-hours"`
}

func parsePolicy(raw []byte) (policy, error) {
	p := defaultPolicy()
	var c policyConfig
	if err := yaml.Unmarshal(raw, &c); err != nil {
		return p, err
	}
	if c.Policy != "" {
		rank, ok := presets[c.Policy]
		if !ok {
			return p, fmt.Errorf("unknown policy %q, use one of %s", c.Policy, strings.Join(presetNames, ", "))
		}
		p.name, p.rank = c.Policy, rank
	}
	if len(c.Rank) > 0 {
		for _, v := range c.Rank {
			if !slices.Contains(criteria, v) {
				return p, fmt.Errorf("unknown rank criterion %q, use %s", v, strings.Join(criteria, ", "))
			}
		}
		p.name, p.rank = "custom", slices.Clone(c.Rank)
	}
	known := providers()
	for _, v := range append(slices.Clone(c.ProviderOrder), c.ExcludeProviders...) {
		if !slices.Contains(known, v) {
			return p, fmt.Errorf("unknown provider %q, use %s", v, strings.Join(known, ", "))
		}
	}
	p.order = slices.Clone(c.ProviderOrder)
	if slices.Contains(p.rank, byProviderOrder) && len(p.order) == 0 {
		return p, fmt.Errorf("%s needs provider-order", p.name)
	}
	if len(c.ExcludeProviders) > 0 {
		p.exclude = make(map[string]bool)
		for _, v := range c.ExcludeProviders {
			p.exclude[v] = true
		}
	}
	if v := c.ReservePercent; v != nil {
		if math.IsNaN(*v) || *v < 0 || *v > 50 {
			return p, fmt.Errorf("reserve-percent must be between 0 and 50")
		}
		p.reserve = *v / 100
	}
	if v := c.ShortResetMinutes; v != nil {
		if *v < 0 || *v > 300 {
			return p, fmt.Errorf("short-reset-minutes must be between 0 and 300")
		}
		p.shortLead = time.Duration(*v) * time.Minute
	}
	if v := c.WeekResetHours; v != nil {
		if *v < 0 || *v > 168 {
			return p, fmt.Errorf("week-reset-hours must be between 0 and 168")
		}
		p.weekLead = time.Duration(*v) * time.Hour
	}
	return p, nil
}

func providers() []string {
	var out []string
	for _, t := range pool {
		if !slices.Contains(out, t.provider) {
			out = append(out, t.provider)
		}
	}
	return out
}

// providerRank returns the position in provider-order. Unlisted providers
// share the last position.
func (p policy) providerRank(provider string) int {
	if i := slices.Index(p.order, provider); i >= 0 {
		return i
	}
	return len(p.order)
}

func (p policy) String() string {
	s := fmt.Sprintf("policy=%s rank=%s reserve=%g%% reset-soon=%s/%s", p.name, strings.Join(p.rank, ">"), p.reserve*100, p.shortLead, p.weekLead)
	if len(p.order) > 0 {
		s += " provider-order=" + strings.Join(p.order, ">")
	}
	if len(p.exclude) > 0 {
		var ex []string
		for _, v := range providers() {
			if p.exclude[v] {
				ex = append(ex, v)
			}
		}
		s += " exclude=" + strings.Join(ex, ",")
	}
	return s
}

func configFields() []api.ConfigField {
	return []api.ConfigField{
		{Name: "policy", Type: api.ConfigFieldTypeEnum, Default: "balanced", EnumValues: presetNames, Description: "Built-in routing policy for smart-auto."},
		{Name: "rank", Type: api.ConfigFieldTypeArray, Description: "Custom ranking order. Overrides policy. Criteria: " + strings.Join(criteria, ", ") + "."},
		{Name: "provider-order", Type: api.ConfigFieldTypeArray, Description: "Preferred providers for the provider-order criterion, for example claude, codex, antigravity."},
		{Name: "exclude-providers", Type: api.ConfigFieldTypeArray, Description: "Providers smart-auto never routes to."},
		{Name: "reserve-percent", Type: api.ConfigFieldTypeNumber, Default: 10, Description: "Skip a quota window below this percentage unless it resets soon or a Low turn keeps its model."},
		{Name: "short-reset-minutes", Type: api.ConfigFieldTypeInteger, Default: 30, Description: "A five-hour window counts as resetting soon within this many minutes."},
		{Name: "week-reset-hours", Type: api.ConfigFieldTypeInteger, Default: 6, Description: "A weekly window counts as resetting soon within this many hours."},
	}
}
