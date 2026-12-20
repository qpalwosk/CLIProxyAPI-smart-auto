package geminiweb

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionIsolation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	r := httptest.NewRequest("POST", "/v1/responses", nil)
	r.Header.Set("Authorization", "Bearer private")
	if path, err := binding(home, r); err != nil || path != "" {
		t.Fatal(path, err)
	}
	if !strings.Contains(ask(r, "/status"), "單次") {
		t.Fatal("missing session")
	}
	r.Header.Set("Session_id", "session-a")
	path, err := binding(home, r)
	if err != nil || strings.Contains(filepath.Base(path), "private") {
		t.Fatal(err)
	}
	const id = "0123456789abcdef"
	if err := saveChat(path, id); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Stat(path); err != nil || f.Mode().Perm() != 0600 {
		t.Fatal(err)
	}
	if got, err := loadChat(path); err != nil || got != id {
		t.Fatal(got, err)
	}
	r.Header.Set("Thread-Id", "session-b")
	if !strings.Contains(ask(r, "/status"), "尚未") {
		t.Fatal("shared across sessions")
	}
	r.Header.Del("Thread-Id")
	r.Header.Set("Authorization", "Bearer other")
	if !strings.Contains(ask(r, "/status"), "尚未") {
		t.Fatal("shared across credentials")
	}
	r.Header.Set("Authorization", "Bearer private")
	if !strings.Contains(ask(r, "/status"), "已綁定") {
		t.Fatal("binding missing")
	}
	if err := saveChat(path, "../../bad"); err == nil {
		t.Fatal("accepted invalid id")
	}
	if err := os.WriteFile(path, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ask(r, "test"), "未送出") {
		t.Fatal("bad binding not rejected")
	}
	if !strings.Contains(ask(r, "/reset"), "已解除") || !strings.Contains(ask(r, "/status"), "尚未") {
		t.Fatal("reset failed")
	}
}

func TestAppThreadBinding(t *testing.T) {
	if _, err := os.Stat("/usr/bin/sqlite3"); err != nil {
		t.Skip("requires SQLite CLI")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".t3", "userdata")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/v1/responses", nil)
	const first = "11111111-1111-1111-1111-111111111111"
	const second = "22222222-2222-2222-2222-222222222222"
	const app = "33333333-3333-3333-3333-333333333333"
	r.Header.Set("Thread-Id", first)
	path, err := binding(home, r)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveChat(path, "0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/usr/bin/sqlite3", "-init", "/dev/null", filepath.Join(dir, "statev2.sqlite"), `CREATE TABLE orchestration_v2_projection_provider_threads(thread_id,driver,payload_json);
 INSERT INTO orchestration_v2_projection_provider_threads VALUES ('`+app+`','codex','{"nativeThreadRef":{"nativeId":"`+first+`"}}'),('`+app+`','codex','{"nativeThreadRef":{"nativeId":"`+second+`"}}');`)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	for _, sid := range []string{first, second} {
		r.Header.Set("Thread-Id", sid)
		p, err := binding(home, r)
		if err != nil || p == path {
			t.Fatal("failed to resolve app thread", err)
		}
		if id, err := loadChat(p); err != nil || id != "0123456789abcdef" {
			t.Fatal("missing migrated chat", err)
		}
	}
}
