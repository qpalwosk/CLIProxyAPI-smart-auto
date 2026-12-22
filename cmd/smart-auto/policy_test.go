package main

import (
	"strings"
	"testing"
	"time"

	"github.com/MoeForge/moego/json"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func TestParsePolicy(t *testing.T) {
	p, err := parsePolicy(nil)
	if err != nil || p.name != "balanced" || p.reserve != .1 || p.shortLead != 30*time.Minute || p.weekLead != 6*time.Hour {
		t.Fatalf("default %v %v", p, err)
	}
	p, err = parsePolicy([]byte("enabled: true\npolicy: preferred\nprovider-order: [claude, codex]\nexclude-providers: [antigravity]\nreserve-percent: 5\nshort-reset-minutes: 45\nweek-reset-hours: 12\n"))
	if err != nil || p.name != "preferred" || p.providerRank("claude") != 0 || p.providerRank("antigravity") != 2 || !p.exclude["antigravity"] || p.reserve != .05 || p.shortLead != 45*time.Minute || p.weekLead != 12*time.Hour {
		t.Fatalf("preferred %v %v", p, err)
	}
	p, err = parsePolicy([]byte("policy: even\nrank: [reset-soon, health]\n"))
	if err != nil || p.name != "custom" || strings.Join(p.rank, ",") != "reset-soon,health" {
		t.Fatalf("custom %v %v", p, err)
	}
	for _, bad := range []string{"policy: fastest", "rank: [cheap]", "provider-order: [openai]", "exclude-providers: [x]", "reserve-percent: 80", "reserve-percent: .nan", "short-reset-minutes: -1", "week-reset-hours: 200", "policy: [x", "policy: preferred", "rank: [provider-order]"} {
		if _, err := parsePolicy([]byte(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestConfigureKeepsPreviousPolicy(t *testing.T) {
	r := newRouter()
	r.configure([]byte("policy: sticky"))
	r.configure([]byte("policy: typo"))
	if r.policy.name != "sticky" {
		t.Fatal(r.policy)
	}
}

func TestLifecycleAppliesPolicy(t *testing.T) {
	r := newRouter()
	raw, _ := json.Marshal(map[string][]byte{"config_yaml": []byte("enabled: true\npolicy: even\n")})
	out, err := applyLifecycle(r, raw)
	if err != nil || r.policy.name != "even" || !strings.Contains(string(out), "reserve-percent") || !strings.Contains(string(out), `"Version":"1.6.0"`) {
		t.Fatalf("%s %v %v", out, err, r.policy)
	}
}

// Same quota state, different policies. Codex has 50% of its five-hour window
// and the most weekly quota, Claude was used last, and the Gemini weekly
// window resets in 5 hours.
func TestPoliciesChooseDifferently(t *testing.T) {
	now := time.Now()
	panel := map[string]windows{
		"codex":       {short: reading(.5, now.Add(3*time.Hour), now), week: reading(.76, now.Add(151*time.Hour), now)},
		"claude":      {short: reading(.97, now.Add(293*time.Minute), now), week: reading(.47, now.Add(75*time.Hour), now)},
		"antigravity": {short: reading(1, now.Add(298*time.Minute), now), week: reading(.13, now.Add(5*time.Hour), now)},
	}
	const dev, quick = "實作功能", "what is HTTP?"
	for _, tc := range []struct{ config, previous, input, want string }{
		// The README policy table. Every row starts after an Opus turn.
		{"", "claude-opus-5-6", dev, "gemini-4-neon-xhigh(medium)"},
		{"", "claude-opus-5-6", quick, "claude-opus-5-6(low)"},
		{"policy: reset-first", "claude-opus-5-6", dev, "gemini-4-neon-xhigh(medium)"},
		{"policy: reset-first", "claude-opus-5-6", quick, "gemini-4-neon-xhigh(low)"},
		{"policy: sticky", "claude-opus-5-6", dev, "claude-opus-5-6(medium)"},
		{"policy: sticky", "claude-opus-5-6", quick, "claude-opus-5-6(low)"},
		{"policy: even", "claude-opus-5-6", dev, "gpt-6.3-astra(medium)"},
		{"policy: even", "claude-opus-5-6", quick, "gpt-6.3-astra(low)"},
		{"policy: preferred\nprovider-order: [claude]", "claude-opus-5-6", dev, "claude-opus-5-6(medium)"},
		{"policy: preferred\nprovider-order: [claude]", "claude-opus-5-6", quick, "claude-opus-5-6(low)"},
		// Extra settings.
		{"policy: preferred\nprovider-order: [claude]", "", dev, "claude-opus-5-6(medium)"},
		{"exclude-providers: [antigravity]", "", dev, "gpt-6.3-astra(medium)"},
		{"rank: [week-left]\nexclude-providers: [codex]", "", dev, "claude-opus-5-6(medium)"},
	} {
		c, f := fixture()
		r := newRouter()
		r.configure([]byte(tc.config))
		sid := tc.config + tc.previous + tc.input
		if tc.previous != "" {
			only := append([]api.HostAuthFileEntry(nil), f...)
			for i := range only {
				only[i].Disabled = only[i].ID != tc.previous
			}
			r.choose(request(`{"input":"what is DNS?"}`, sid), c, only)
		}
		for _, v := range c {
			r.limits[v.AuthIndex] = panel[v.Provider]
		}
		if got := r.choose(request(`{"input":"`+tc.input+`"}`, sid), c, f).TargetModel; got != tc.want {
			t.Errorf("%q %s: got %s want %s", tc.config, tc.input, got, tc.want)
		}
	}
}

func TestReservePercent(t *testing.T) {
	now := time.Now()
	for config, want := range map[string]string{"policy: even": "claude-opus-5-6(medium)", "policy: even\nreserve-percent: 5": "gpt-6.3-astra(medium)"} {
		c, f := fixture()
		r := newRouter()
		r.configure([]byte(config + "\nexclude-providers: [antigravity]"))
		for _, v := range c {
			if v.Provider == "codex" {
				r.limits[v.AuthIndex] = windows{short: reading(.09, now.Add(72*time.Minute), now), week: reading(.76, time.Time{}, now)}
			} else {
				r.limits[v.AuthIndex] = windows{week: reading(.47, time.Time{}, now)}
			}
		}
		if got := r.choose(request(`{"input":"實作功能"}`, config), c, f).TargetModel; got != want {
			t.Errorf("%q got %s want %s", config, got, want)
		}
	}
}
