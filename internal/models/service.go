package models

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/ZhuYanTech/CS-Manager/internal/chatgpt"
	"github.com/ZhuYanTech/CS-Manager/internal/desktop"
	"github.com/ZhuYanTech/CS-Manager/internal/localmodel"
	"github.com/ZhuYanTech/CS-Manager/internal/magpie"
)

// Handler is bound only to macworkspace's private Unix socket.
func (l *Library) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /settings", l.settings)
	mux.HandleFunc("GET /v1/models", l.catalog)
	mux.HandleFunc("POST /v1/messages", l.messages)
	mux.HandleFunc("POST /v1/messages/count_tokens", l.messages)
	return mux
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func (l *Library) settings(w http.ResponseWriter, r *http.Request) {
	var c command
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		reply(w, 400, map[string]string{"detail": "Invalid model settings."})
		return
	}
	var err error
	var result any
	switch c.Action {
	case "source", "discover":
		if c.Profile.Protocol != ChatGPT && c.Profile.Protocol != Magpie {
			err = errors.New("Unknown model source.")
			break
		}
		scan := l.scan(r.Context(), c.Profile.Protocol, c.Action == "discover")
		select {
		case <-scan.ready:
			result = scan.result
		case <-r.Context().Done():
			return
		}
	case "test":
		result, err = l.probe(r.Context(), c)
	case "list":
	case "prefer", "save", "delete":
		err = l.change(c)
	default:
		err = errors.New("Unknown settings action.")
	}
	if err != nil {
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			err = errors.New("Could not save model settings. Check disk space and permissions.")
		}
		reply(w, 400, map[string]string{"detail": err.Error()})
		return
	}
	if result == nil {
		l.mu.RLock()
		defer l.mu.RUnlock()
		type public struct {
			Profile
			HasKey bool `json:"hasKey"`
		}
		items := make([]public, 0, len(l.items))
		for _, p := range l.items {
			items = append(items, public{p, l.keys[p.ID] != ""})
		}
		result = map[string]any{"items": items}
	}
	reply(w, 200, result)
}

func (l *Library) probe(ctx context.Context, c command) (any, error) {
	start := time.Now()
	p := c.Profile
	if p.Model == "" {
		p.Model = "catalog"
	}
	var err error
	p, err = p.normalize()
	if err != nil {
		return nil, err
	}
	prev, k, _ := l.lookup(p.ID)
	c.Profile = p
	key := c.secret(prev, k)
	if err = checkKey(p, key); err != nil {
		return nil, err
	}
	var catalog chatgpt.Catalog
	if p.Protocol == ChatGPT {
		catalog, err = chatgpt.Discover(ctx, nil)
	} else {
		var protocol string
		var credential localmodel.APIKey
		protocol, credential, err = resolve(ctx, p, key)
		if err != nil {
			return nil, err
		}
		catalog, err = providerModels(ctx, credential, p.Base, protocol)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"catalog": catalog, "ms": max(1, time.Since(start).Milliseconds())}, nil
}

func resolve(ctx context.Context, p Profile, key string) (string, localmodel.APIKey, error) {
	protocol := p.Protocol
	credential := localmodel.APIKey{Value: key, Mode: p.Auth}
	if protocol == Magpie {
		g, err := magpie.Verify(ctx, p.Base)
		if err != nil {
			return "", credential, err
		}
		if credential.Mode == "" {
			credential.Mode = localmodel.Bearer
		}
		protocol = localmodel.OpenAI
		if g.Messages {
			protocol = localmodel.Anthropic
		}
	}
	return protocol, credential, nil
}

func (l *Library) catalog(w http.ResponseWriter, r *http.Request) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	type row struct {
		ID    string `json:"id"`
		Label string `json:"display_name"`
	}
	// Prepare validates its stable bootstrap ID on every new build. The
	// adapter hides this row when any real route has been configured.
	rows := []row{{Unconfigured, "Configure a model in Settings"}}
	for _, p := range l.items {
		name := p.Name
		if name == "" {
			name = p.Model
		}
		rows = append(rows, row{p.ID, name})
	}
	reply(w, 200, map[string]any{"data": rows, "has_more": false})
}

func (l *Library) messages(w http.ResponseWriter, r *http.Request) {
	fail := func(message string) {
		reply(w, 400, map[string]any{"type": "error", "error": map[string]string{"type": "invalid_request_error", "message": message}})
	}
	p, key, ok := l.lookup(r.Header.Get("X-DeClaude-Route"))
	if !ok {
		fail("Choose a model in Settings → Model.")
		return
	}
	if p.KeyRequired && key == "" {
		fail("Re-enter the API key in Settings → Model.")
		return
	}
	protocol, credential, err := resolve(r.Context(), p, key)
	if err != nil {
		fail("Magpie is unavailable. Check Settings → Model.")
		return
	}
	var complete func(context.Context, string, []localmodel.Message, []byte) (string, error)
	if p.Protocol == ChatGPT {
		complete = func(ctx context.Context, model string, history []localmodel.Message, tools []byte) (string, error) {
			return desktop.CompleteSubscription(ctx, model, p.Effort, history, tools)
		}
	}
	credential.ServeMessages(w, r, p.Base, protocol, []string{p.Model}, complete)
}
