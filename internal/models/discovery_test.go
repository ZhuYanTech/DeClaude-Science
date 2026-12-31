package models

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func sourceStatus(t *testing.T, l *Library, action, name string) sourceResult {
	t.Helper()
	body := settings(t, l, command{Action: action, Profile: Profile{Protocol: name}}, http.StatusOK)
	var result sourceResult
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

// A delayed subscription must not block either a local gateway or Projects.
// The first settings requests should reuse the work that began at startup.
func TestStartupDiscovery(t *testing.T) {
	l := openLibrary(t, t.TempDir())
	started := make(chan string, 4)
	release := make(chan struct{})
	var calls atomic.Int32
	l.detect = func(ctx context.Context, name string) (sourceResult, error) {
		calls.Add(1)
		started <- name
		if name == ChatGPT {
			select {
			case <-release:
			case <-ctx.Done():
				return sourceResult{}, ctx.Err()
			}
		}
		return sourceResult{Catalog: Catalog{Models: []Model{{ID: name + "-one"}}}}, nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	l.StartDiscovery(ctx)
	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case name := <-started:
			seen[name] = true
		case <-ctx.Done():
			t.Fatal("both scans must start before settings open")
		}
	}
	if !seen[Magpie] || !seen[ChatGPT] {
		t.Fatal(seen)
	}
	if got := sourceStatus(t, l, "source", Magpie); got.Problem != "" || got.Catalog.Models[0].ID != "Magpie-one" || ctx.Err() != nil {
		t.Fatalf("gateway waited for subscription: %+v", got)
	}
	if a, b := l.scan(ctx, ChatGPT, false), l.scan(ctx, ChatGPT, true); a != b {
		t.Fatal("duplicate pending subscription scan")
	}
	close(release)
	if got := sourceStatus(t, l, "source", ChatGPT); got.Problem != "" || len(got.Catalog.Models) != 1 {
		t.Fatal(got)
	}
	if calls.Load() != 2 {
		t.Fatal("duplicate initial scans")
	}
	if _, err := os.Stat(l.file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("auto-saved a model")
	}
	if got := sourceStatus(t, l, "discover", ChatGPT); got.Problem != "" || calls.Load() != 3 {
		t.Fatal("manual refresh not honored")
	}
	l.mu.Lock()
	l.scans[Magpie].checked = time.Now().Add(-2 * time.Minute)
	l.mu.Unlock()
	sourceStatus(t, l, "source", Magpie)
	if calls.Load() != 4 {
		t.Fatal("stale cache not refreshed")
	}
	settings(t, l, command{Action: "source", Profile: Profile{Protocol: "custom"}}, 400)
}

func TestAnonymousGatewayDiscovery(t *testing.T) {
	var checks, catalogs atomic.Int32
	var denied atomic.Bool
	denied.Store(true)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("x-api-key") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected credentials or method")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/":
			checks.Add(1)
			fmt.Fprint(w, `{"name":"magpie","version":"1.0.0","apis":["/v1/chat/completions","/v1/messages"]}`)
		case "/v1/models":
			catalogs.Add(1)
			if denied.Load() {
				w.WriteHeader(401)
				return
			}
			fmt.Fprint(w, `{"data":[{"id":"radio"},{"id":"optical"}]}`)
		default:
			t.Errorf("unexpected inference call: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer api.Close()
	t.Setenv("MAGPIE_ADDR", api.URL)
	l := openLibrary(t, t.TempDir())
	saved := Profile{Protocol: ChatGPT, Model: "saved", Effort: "medium"}
	settings(t, l, command{Action: "save", Profile: saved}, 200)
	settings(t, l, command{Action: "save", Profile: Profile{Protocol: Magpie, Base: api.URL, Model: "other"}, Key: "session-test-value"}, 200)
	original := l.items[0]
	before, err := os.ReadFile(l.file)
	if err != nil {
		t.Fatal(err)
	}
	l.detect = func(ctx context.Context, name string) (sourceResult, error) {
		if name == ChatGPT {
			return sourceResult{}, errors.New("offline")
		}
		return detectSource(ctx, name)
	}
	l.StartDiscovery(t.Context())
	if got := sourceStatus(t, l, "source", ChatGPT); got.Problem != "offline" {
		t.Fatal(got)
	}
	if got := sourceStatus(t, l, "source", Magpie); got.Base != api.URL+"/v1" || got.Version != "1.0.0" || got.Problem == "" || len(got.Catalog.Models) > 0 {
		t.Fatal("missing authenticated gateway fallback", got)
	}
	denied.Store(false)
	result := sourceStatus(t, l, "discover", Magpie)
	if result.Problem != "" || len(result.Catalog.Models) != 2 || checks.Load() != 2 || catalogs.Load() != 2 {
		t.Fatal(result)
	}
	after, err := os.ReadFile(l.file)
	if err != nil || !bytes.Equal(before, after) || l.items[0] != original {
		t.Fatal("detection changed a saved preference")
	}
	settings(t, l, command{Action: "save", Prefer: true, Profile: Profile{Protocol: Magpie, Base: result.Base, Model: result.Catalog.Models[0].ID}}, 200)
	if l.items[0].Model != "radio" || l.items[1] != original || l.items[0].KeyRequired {
		t.Fatal("explicit preference was not isolated")
	}
}

func TestCustomModelDuringDiscoveryAndOutage(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"connected"},"finish_reason":"stop"}]}`)
	}))
	defer api.Close()

	l := openLibrary(t, t.TempDir())
	release := make(chan struct{})
	started := make(chan string, 2)
	l.detect = func(ctx context.Context, name string) (sourceResult, error) {
		started <- name
		select {
		case <-release:
			return sourceResult{}, errors.New("offline")
		case <-ctx.Done():
			return sourceResult{}, ctx.Err()
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	l.StartDiscovery(ctx)
	for range 2 {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("discovery blocked startup")
		}
	}
	settings(t, l, command{Action: "save", Profile: Profile{Base: api.URL, Protocol: OpenAI, Model: "local"}}, 200)
	id := l.items[0].ID
	check := func() {
		t.Helper()
		w := send(l, id, `{"model":"local","messages":[{"role":"user","content":"hi"}]}`)
		if ctx.Err() != nil || w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("connected")) {
			t.Fatalf("custom model unavailable: %v %s", ctx.Err(), w.Body)
		}
	}
	check()
	close(release)
	for _, name := range []string{Magpie, ChatGPT} {
		if got := sourceStatus(t, l, "source", name); got.Problem != "offline" {
			t.Fatal(got)
		}
	}
	check()
}
