package models

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func openLibrary(t *testing.T, dir string) *Library {
	t.Helper()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func settings(t *testing.T, l *Library, c command, code int) string {
	t.Helper()
	raw, _ := json.Marshal(c)
	w := httptest.NewRecorder()
	l.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/settings", bytes.NewReader(raw)))
	if w.Code != code {
		t.Fatalf("%s: %d %s", c.Action, w.Code, w.Body.String())
	}
	if c.Key != "" && strings.Contains(w.Body.String(), c.Key) {
		t.Fatal("credential in response")
	}
	return w.Body.String()
}

func send(l *Library, id, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(body))
	r.Header.Set("X-DeClaude-Route", id)
	r.Header.Set("Cookie", "private=test")
	l.Handler().ServeHTTP(w, r)
	return w
}

func TestLifecycle(t *testing.T) {
	dir := t.TempDir()
	l := openLibrary(t, dir)
	first := Profile{Protocol: OpenAI, Name: "A", Base: "http://localhost:8123", Model: "same"}
	const secret = "temporary-test-value"
	// clearKey discards an earlier credential. A freshly typed one must win.
	settings(t, l, command{Action: "save", Profile: first, Key: secret, ClearKey: true}, 200)
	if l.items[0].Base != "http://127.0.0.1:8123/v1" || !l.items[0].KeyRequired {
		t.Fatal("normalization")
	}
	a := l.items[0]
	if l.keys[a.ID] != secret {
		t.Fatal("key lost")
	}
	first.Name = "duplicate"
	settings(t, l, command{Action: "save", Profile: first}, 400)
	a.Name = "renamed"
	settings(t, l, command{Action: "save", Profile: a}, 200)
	if l.items[0].ID != a.ID || l.keys[a.ID] != secret {
		t.Fatal("rename replaced route or key")
	}
	first.Base = "https://example.org/openai"
	settings(t, l, command{Action: "save", Profile: first}, 200)
	b := l.items[1]
	settings(t, l, command{Action: "prefer", Profile: b}, 200)
	if l.items[0].ID != b.ID || b.ID == a.ID {
		t.Fatal("provider identity or preference")
	}
	raw, err := os.ReadFile(l.file)
	if err != nil || bytes.Contains(raw, []byte(secret)) {
		t.Fatal("unsafe settings file")
	}
	if info, err := os.Stat(l.file); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("unsafe permissions")
	}
	reloaded := openLibrary(t, dir)
	if reloaded.items[0] != b || len(reloaded.keys) > 0 || !reloaded.items[1].KeyRequired {
		t.Fatal("bad restart")
	}
	if w := send(reloaded, a.ID, "{}"); w.Code != 400 || !strings.Contains(w.Body.String(), "Re-enter") {
		t.Fatal(w.Body)
	}
	a.Base = "https://another.example.org"
	oldID := a.ID
	settings(t, l, command{Action: "save", Profile: a}, 200)
	if l.items[1].ID == oldID || len(l.keys) != 0 {
		t.Fatal("key or route survived endpoint change")
	}
	if w := send(l, oldID, "{}"); w.Code != 400 {
		t.Fatal("old session silently rerouted")
	}
	settings(t, l, command{Action: "delete", Profile: b}, 200)
	settings(t, l, command{Action: "delete", Profile: b}, 400)
	settings(t, l, command{Action: "delete", Profile: l.items[0]}, 200)
	if got := settings(t, openLibrary(t, dir), command{Action: "list"}, 200); !strings.Contains(got, `"items":[]`) {
		t.Fatal(got)
	}
}

func TestRejectUnsafeConfiguration(t *testing.T) {
	dir := t.TempDir()
	l := openLibrary(t, dir)
	for _, base := range []string{"http://example.org", "https://user@example.org", "https://example.org/?key=value", "https://example.org/v1/messages"} {
		settings(t, l, command{Action: "save", Profile: Profile{Protocol: OpenAI, Model: "test", Base: base}}, 400)
	}
	settings(t, l, command{Action: "save", Profile: Profile{Protocol: Magpie, Model: "test", Base: "https://example.org"}}, 400)
	settings(t, l, command{Action: "save", Profile: Profile{Protocol: ChatGPT, Model: "test", Effort: "high"}, Key: "bogus-secret"}, 400)
	if err := os.Symlink(filepath.Join(dir, "missing"), l.file); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("followed a symlink")
	}
}

func TestProtocols(t *testing.T) {
	const chatReply = `{"choices":[{"message":{"role":"assistant","content":"connected"},"finish_reason":"stop"}]}`
	const key = "session-test-value"
	for _, tc := range []struct{ protocol, path, header, answer string }{
		{OpenAI, "/v1/chat/completions", "Authorization", chatReply},
		{Responses, "/v1/responses", "Authorization", `{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"connected"}]}]}`},
		{Anthropic, "/v1/messages", "x-api-key", `{"type":"message","role":"assistant","content":[{"type":"text","text":"connected"}]}`},
		{Magpie, "/v1/chat/completions", "Authorization", chatReply},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			var listings, calls atomic.Int32
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/" && tc.protocol == Magpie {
					if r.Header.Get("Authorization") != "" {
						t.Error("credential in gateway discovery")
					}
					fmt.Fprint(w, `{"name":"magpie","version":"1.0.0","apis":["/v1/chat/completions"]}`)
					return
				}
				want := key
				if tc.header == "Authorization" {
					want = "Bearer " + key
				}
				if r.Header.Get(tc.header) != want || r.Header.Get("Cookie") != "" || r.Header.Get("X-DeClaude-Route") != "" {
					t.Error("unexpected headers")
				}
				if r.URL.Path == "/v1/models" && r.Method == "GET" {
					listings.Add(1)
					fmt.Fprint(w, `{"data":[{"id":"research-model"}]}`)
					return
				}
				calls.Add(1)
				raw, _ := io.ReadAll(r.Body)
				if r.URL.Path != tc.path || r.Method != "POST" || !bytes.Contains(raw, []byte(`"model":"research-model"`)) || !bytes.Contains(raw, []byte("lookup")) {
					t.Error("incorrect request")
				}
				hosted := bytes.Contains(raw, []byte("web_search_20250305"))
				if hosted != (tc.protocol == Anthropic) {
					t.Error("wrong hosted tool handling")
				}
				fmt.Fprint(w, tc.answer)
			}))
			defer api.Close()
			l := openLibrary(t, t.TempDir())
			p := Profile{Base: api.URL, Protocol: tc.protocol, Model: "research-model"}
			response := settings(t, l, command{Action: "test", Profile: p, Key: key}, 200)
			if !strings.Contains(response, p.Model) || listings.Load() != 1 || calls.Load() != 0 {
				t.Fatal("invalid probe")
			}
			settings(t, l, command{Action: "save", Profile: p, Key: key}, 200)
			id := l.items[0].ID
			const request = `{"model":"research-model","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"web_search_20250305","name":"web_search"},{"name":"lookup","input_schema":{"type":"object"}}],"tool_choice":{"type":"auto"}}`
			if w := send(l, id, request); w.Code != 200 || !strings.Contains(w.Body.String(), "connected") {
				t.Fatal(w.Code, w.Body)
			}
			if w := send(l, id, strings.Replace(request, "research-model", "other", 1)); w.Code != 400 {
				t.Fatal("accepted foreign model")
			}
			if tc.protocol != Anthropic {
				required := strings.Replace(request, `"type":"auto"`, `"type":"tool","name":"web_search"`, 1)
				if w := send(l, id, required); w.Code != 400 {
					t.Fatal("accepted required hosted tool")
				}
			}
			if calls.Load() != 1 {
				t.Fatalf("sent %d calls", calls.Load())
			}
		})
	}
}

func TestToolRoundTrip(t *testing.T) {
	var in object
	if err := json.Unmarshal([]byte(`{"system":"brief","messages":[{"role":"assistant","content":[{"type":"tool_use","id":"call-1","name":"lookup","input":{"q":"test"}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"call-1","content":"done"}]}]}`), &in); err != nil {
		t.Fatal(err)
	}
	for _, responses := range []bool{false, true} {
		rows, err := conversation(in, responses)
		if err != nil || len(rows) != 3 {
			t.Fatal(rows, err)
		}
		if responses && (rows[2]["type"] != "function_call_output" || rows[2]["call_id"] != "call-1") || !responses && (rows[2]["role"] != "tool" || rows[2]["tool_call_id"] != "call-1") {
			t.Fatal(rows)
		}
	}
	var output object
	if err := json.Unmarshal([]byte(`{"output":[{"type":"function_call","name":"summarize","arguments":"{}","call_id":"call-2"}]}`), &output); err != nil {
		t.Fatal(err)
	}
	blocks, _, err := convertReply(output, object{})
	if err != nil || len(blocks) != 1 || blocks[0]["id"] != "call-2" {
		t.Fatal(blocks, err)
	}
	w := httptest.NewRecorder()
	emit(w, "local", blocks, "tool_use", object{}, true)
	for _, part := range []string{"event: message_start", "event: content_block_start", "input_json_delta", "call-2", "event: message_stop"} {
		if !strings.Contains(w.Body.String(), part) {
			t.Fatal(part)
		}
	}
}
