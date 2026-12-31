package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ZhuYanTech/DeClaude-Science/internal/shell"
	"github.com/ZhuYanTech/DeClaude-Science/internal/workspace"
)

// Interactive browser acceptance. A private one-shot pipe hands the launch
// link directly to the test driver. No tokens appear in process args or logs.
func TestWorkspace(t *testing.T) {
	if os.Getenv("DCS_SMOKE") != "1" {
		t.Skip("run make smoke for interactive acceptance")
	}
	root, err := os.MkdirTemp("/private/tmp", "dcs-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprintln(w, `{"data":[{"id":"lab-alpha"},{"id":"lab-beta"}]}`)
		case "/v1/chat/completions":
			var input struct{ Model string }
			if json.NewDecoder(r.Body).Decode(&input) != nil || input.Model != "lab-alpha" && input.Model != "lab-beta" {
				http.Error(w, "unexpected model", 400)
				return
			}
			t.Logf("%s %s → %s", r.Method, r.URL.Path, input.Model)
			fmt.Fprintf(w, `{"id":"chatcmpl-local","object":"chat.completion","model":%q,"choices":[{"index":0,"message":{"role":"assistant","content":"Local model %s is connected."},"finish_reason":"stop"}],"usage":{"prompt_tokens":24,"completion_tokens":8}}`, input.Model, input.Model)
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()
	// The smoke server runs without the native event loop. Supply a
	// system locale independently of the browser and the real account.
	language := shell.ReadLanguage(workspace.Home(root), []string{os.Getenv("DCS_SMOKE_LANGUAGE")})
	link, stop, err := start(t.Context(), root, language, func(stage, step string, pct int) { t.Log(stage, step, pct) })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	listener, err := net.Listen("unix", filepath.Join(root, "open.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	t.Log("Ready", root, api.URL)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			fmt.Fprint(conn, link)
			conn.Close()
		}
	}()
	for {
		if _, err := os.Stat(filepath.Join(root, "done")); err == nil {
			return
		}
		select {
		case <-t.Context().Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}
