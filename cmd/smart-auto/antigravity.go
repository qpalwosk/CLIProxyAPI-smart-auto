package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moego/json"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const weekly = "gemini-weekly"
const fiveHour = "gemini-5h"

func (r *router) recordAG(index string, raw []byte, now time.Time) bool {
	var report struct {
		Status  string
		Command struct {
			Name string
			Data struct {
				Groups []struct {
					Buckets []struct {
						ID    string
						Left  *float64 `json:"remaining_fraction"`
						Reset string   `json:"reset_time"`
					}
				}
			}
		}
	}
	if json.Unmarshal(raw, &report) != nil || report.Status != "SUCCESS" || report.Command.Name != "usage" {
		return false
	}
	updated := false
	r.Lock()
	defer r.Unlock()
	for _, group := range report.Command.Data.Groups {
		for _, b := range group.Buckets {
			if (b.ID != weekly && b.ID != fiveHour) || b.Left == nil || *b.Left < 0 || *b.Left > 1 {
				continue
			}
			var reset time.Time
			if b.Reset != "" {
				var err error
				reset, err = time.Parse(time.RFC3339, b.Reset)
				if err != nil || !reset.After(now) {
					continue
				}
			}
			w := r.limits[index]
			q := reading(*b.Left, reset, now)
			if b.ID == weekly {
				w.week = q
			} else {
				w.short = q
			}
			r.limits[index] = w
			updated = true
			log.Printf("smart-auto quota source=agy window=%s left=%.2f%%", b.ID, *b.Left*100)
		}
	}
	return updated
}

func agAccount(status string) string {
	_, rest, ok := strings.Cut(strings.TrimSpace(status), "Signed in as ")
	if !ok {
		return ""
	}
	email, _, _ := strings.Cut(rest, " ")
	if !strings.Contains(email, "@") {
		return ""
	}
	return email
}

func refreshQuotas(parent context.Context) {
	data, err := callHost(pluginabi.MethodHostAuthList, struct{}{})
	var list struct{ Files []api.HostAuthFileEntry }
	if err != nil || json.Unmarshal(data, &list) != nil {
		log.Print("smart-auto quota auth list unavailable")
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	path := filepath.Join(home, ".local/bin/agy")
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	run := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Dir = home
		cmd.WaitDelay = time.Second
		return cmd.CombinedOutput()
	}
	status, err := run("login", "--status")
	email := agAccount(string(status))
	if err != nil || email == "" {
		log.Print("smart-auto quota agy login unavailable")
		return
	}
	for _, f := range list.Files {
		if f.Provider != "antigravity" || f.Disabled || f.Status == "disabled" || f.AuthIndex == "" || !strings.EqualFold(email, f.Email) {
			continue
		}
		cmd := exec.CommandContext(ctx, path, "usage", "--json")
		cmd.Dir = home
		cmd.WaitDelay = time.Second
		raw, err := cmd.Output()
		if err != nil || !state.recordAG(f.AuthIndex, raw, time.Now()) {
			log.Print("smart-auto quota agy usage unavailable")
		}
		return
	}
	log.Print("smart-auto quota no matching agy account")
}

type quotaWorker struct {
	sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

var polling quotaWorker

func (w *quotaWorker) start(interval time.Duration, refresh func(context.Context)) {
	w.Lock()
	defer w.Unlock()
	if w.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	w.done = make(chan struct{})
	go func() {
		defer close(w.done)

		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				refresh(ctx)
				timer.Reset(interval)
			}
		}
	}()
}

func (w *quotaWorker) stop() {
	w.Lock()
	defer w.Unlock()
	if w.cancel != nil {
		w.cancel()
		<-w.done
		w.cancel = nil
	}
}
