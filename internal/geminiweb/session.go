package geminiweb

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MoeForge/moego/regexp"
)

var chatPattern = regexp.MustCompile(`^[a-f0-9]{16}$`)
var threadPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

// A T3 thread can span multiple native Codex sessions. Read only the matching ID.
func appThread(ctx context.Context, home, native string) (string, error) {
	db := filepath.Join(home, ".t3", "userdata", "statev2.sqlite")
	if !threadPattern.MatchString(native) {
		return "", nil
	}
	if _, err := os.Stat(db); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/sqlite3", "-init", "/dev/null", "-readonly", db)
	cmd.Stdin = strings.NewReader(`.timeout 1000
SELECT DISTINCT thread_id FROM orchestration_v2_projection_provider_threads
WHERE driver='codex' AND json_extract(payload_json,'$.nativeThreadRef.nativeId')='` + native + `' LIMIT 2;
`)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(string(out))
	if id != "" && !threadPattern.MatchString(id) {
		return "", errors.New("ambiguous T3 thread")
	}
	return id, nil
}

func sessionID(h http.Header) string {
	for _, name := range []string{"Thread-Id", "Session_id", "Session-Id", "X-Session-ID", "X-Codex-Session-Id", "X-Claude-Code-Session-Id"} {
		if v := strings.TrimSpace(h.Get(name)); v != "" {
			return v
		}
	}
	return ""
}

func sessionPath(home string, r *http.Request, scope, id string) string {
	q := r.URL.Query()
	auth := strings.Join([]string{r.Header.Get("Authorization"), r.Header.Get("X-Api-Key"), r.Header.Get("X-Goog-Api-Key"), q.Get("key"), q.Get("auth_token")}, "\x00")
	// Preserve existing shared bindings and keep the dedicated profile separate.
	if browserMode() == "isolated" {
		scope = "isolated-" + scope
	}
	key := sha256.Sum256([]byte(auth + "\x00" + scope + "\x00" + id))
	return filepath.Join(home, "Library", "Application Support", "CLIProxyAPI", "gemini-sessions", fmt.Sprintf("%x", key))
}

// The caller holds slot across lookup, browser submission and persistence.
func binding(home string, r *http.Request) (string, error) {
	sid := sessionID(r.Header)
	if sid == "" {
		return "", nil
	}
	native := sessionPath(home, r, "native", sid)
	id, err := appThread(r.Context(), home, sid)
	if err != nil {
		return "", err
	}
	if id == "" {
		return native, nil
	}
	path := sessionPath(home, r, "t3", id)
	// The first request may precede T3 recording its native thread.
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err = os.Rename(native, path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return path, nil
}

func loadChat(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !chatPattern.Match(data) {
		return "", errors.New("invalid chat ID")
	}
	return string(data), nil
}
func saveChat(path, id string) error {
	if !chatPattern.MatchString(id) {
		return errors.New("invalid chat ID")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(id)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
