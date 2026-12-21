package main

import (
	"context"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/MoeForge/moego/json"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const (
	claudeUsageURL = "https://api.anthropic.com/api/oauth/usage"
	codexUsageURL  = "https://chatgpt.com/backend-api/wham/usage"
)

type claudeUsageWindow struct {
	Utilization        *float64 `json:"utilization"`
	UtilizationPrecise *float64 `json:"utilization_precise"`
	ResetsAt           *string  `json:"resets_at"`
}

type claudeUsageResponse struct {
	FiveHour *claudeUsageWindow `json:"five_hour"`
	SevenDay *claudeUsageWindow `json:"seven_day"`
}

func (r *router) recordClaudeUsage(index string, raw []byte, now time.Time) bool {
	var report claudeUsageResponse
	if json.Unmarshal(raw, &report) != nil {
		return false
	}
	updated := false
	r.Lock()
	defer r.Unlock()
	w := r.limits[index]
	apply := func(label string, src *claudeUsageWindow, dst *quota) {
		if src == nil {
			return
		}
		var usedPtr *float64
		if src.UtilizationPrecise != nil {
			usedPtr = src.UtilizationPrecise
		} else if src.Utilization != nil {
			usedPtr = src.Utilization
		}
		if usedPtr == nil || math.IsNaN(*usedPtr) || *usedPtr < 0 || *usedPtr > 100 {
			return
		}
		var reset time.Time
		if src.ResetsAt != nil && *src.ResetsAt != "" {
			parsed, err := time.Parse(time.RFC3339, *src.ResetsAt)
			if err != nil || !parsed.After(now) {
				return
			}
			reset = parsed
		}
		left := (100 - *usedPtr) / 100
		*dst = reading(left, reset, now)
		updated = true
		log.Printf("smart-auto quota source=claude window=%s left=%.2f%%", label, left*100)
	}
	apply("claude-5h", report.FiveHour, &w.short)
	apply("claude-weekly", report.SevenDay, &w.week)
	if updated {
		r.limits[index] = w
	}
	return updated
}

type codexUsageWindow struct {
	UsedPercent        *float64 `json:"used_percent"`
	LimitWindowSeconds int64    `json:"limit_window_seconds"`
	ResetAfterSeconds  int64    `json:"reset_after_seconds"`
	ResetAt            int64    `json:"reset_at"`
}

type codexUsageResponse struct {
	RateLimit *struct {
		PrimaryWindow   *codexUsageWindow `json:"primary_window"`
		SecondaryWindow *codexUsageWindow `json:"secondary_window"`
	} `json:"rate_limit"`
}

func (r *router) recordCodexUsage(index string, raw []byte, now time.Time) bool {
	var report codexUsageResponse
	if json.Unmarshal(raw, &report) != nil || report.RateLimit == nil {
		return false
	}
	updated := false
	r.Lock()
	defer r.Unlock()
	w := r.limits[index]
	apply := func(src *codexUsageWindow, defaultWeekly bool) {
		if src == nil || src.UsedPercent == nil {
			return
		}
		used := *src.UsedPercent
		if math.IsNaN(used) || used < 0 || used > 100 {
			return
		}
		weekly := defaultWeekly
		switch src.LimitWindowSeconds {
		case 18000:
			weekly = false
		case 604800:
			weekly = true
		case 0:
		default:
			return
		}
		var reset time.Time
		if src.ResetAt > 0 {
			reset = time.Unix(src.ResetAt, 0)
		} else if src.ResetAfterSeconds > 0 && src.ResetAfterSeconds <= 604800 {
			reset = now.Add(time.Duration(src.ResetAfterSeconds) * time.Second)
		}
		if !reset.IsZero() && !reset.After(now) {
			return
		}
		left := (100 - used) / 100
		q := reading(left, reset, now)
		label := "codex-5h"
		if weekly {
			w.week = q
			label = "codex-weekly"
		} else {
			w.short = q
		}
		updated = true
		log.Printf("smart-auto quota source=codex window=%s left=%.2f%%", label, left*100)
	}
	apply(report.RateLimit.PrimaryWindow, false)
	apply(report.RateLimit.SecondaryWindow, true)
	if updated {
		r.limits[index] = w
	}
	return updated
}

func fetchQuotaJSON(ctx context.Context, url string, headers map[string]string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, http.ErrNotSupported
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

func refreshProviderQuotas(parent context.Context, files []api.HostAuthFileEntry) {
	var wg sync.WaitGroup
	for _, f := range files {
		if f.Disabled || f.Status == "disabled" || f.AuthIndex == "" || f.Path == "" {
			continue
		}
		if f.Provider != "claude" && f.Provider != "codex" {
			continue
		}
		f := f
		wg.Add(1)
		go func() {
			defer wg.Done()
			data, err := os.ReadFile(f.Path)
			if err != nil {
				log.Printf("smart-auto quota %s auth file unreadable", f.Provider)
				return
			}
			var cred struct {
				AccessToken string `json:"access_token"`
				AccountID   string `json:"account_id"`
			}
			if json.Unmarshal(data, &cred) != nil || cred.AccessToken == "" {
				log.Printf("smart-auto quota %s access token unavailable", f.Provider)
				return
			}
			switch f.Provider {
			case "claude":
				raw, err := fetchQuotaJSON(parent, claudeUsageURL, map[string]string{
					"Authorization":  "Bearer " + cred.AccessToken,
					"anthropic-beta": "oauth-2025-04-20",
					"User-Agent":     "claude-code/2.1.0",
					"Accept":         "application/json",
				})
				if err != nil || !state.recordClaudeUsage(f.AuthIndex, raw, time.Now()) {
					log.Print("smart-auto quota claude usage unavailable")
				}
			case "codex":
				raw, err := fetchQuotaJSON(parent, codexUsageURL, map[string]string{
					"Authorization":      "Bearer " + cred.AccessToken,
					"ChatGPT-Account-Id": cred.AccountID,
					"User-Agent":         "codex-cli/0.1.0",
					"Accept":             "application/json",
				})
				if err != nil || !state.recordCodexUsage(f.AuthIndex, raw, time.Now()) {
					log.Print("smart-auto quota codex usage unavailable")
				}
			}
		}()
	}
	wg.Wait()
}
