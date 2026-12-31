package models

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ZhuYanTech/DeClaude-Science/internal/privatefile"
)

const (
	OpenAI    = "OpenAI Chat Completions"
	Responses = "OpenAI Responses"
	Anthropic = "Anthropic Messages"
	Bearer    = "Bearer"
	XAPIKey   = "x-api-key"
)

type APIKey struct{ Mode, Value string }
type Model struct {
	ID            string
	Default       bool
	Efforts       []string
	DefaultEffort string
}
type Catalog struct {
	Models []Model
	Plan   string
	Limits []usageLimit
}
type usageLimit struct {
	Minutes, UsedPercent int
	ResetsAt             int64
}

func ValidID(id string) bool {
	return len(id) > 0 && len(id) <= 256 && strings.IndexFunc(id, func(r rune) bool { return r < 33 || r > 126 }) < 0
}

func baseURL(raw string, gateway bool) (string, error) {
	invalid := errors.New("Enter an HTTPS or loopback base URL without an endpoint, credentials or query parameters.")
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(u.Path, "\\ \t\n") || strings.Contains(u.Path, "..") {
		return "", invalid
	}
	if strings.EqualFold(u.Hostname(), "localhost") {
		port := u.Port()
		u.Host = "127.0.0.1"
		if port != "" {
			u.Host += ":" + port
		}
	}
	loopback := net.ParseIP(u.Hostname()).IsLoopback()
	if gateway && !loopback || (u.Scheme != "https" && !(loopback && u.Scheme == "http")) {
		return "", invalid
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if u.Path == "" {
		u.Path = "/v1"
	}
	if gateway && u.Path != "/v1" {
		return "", invalid
	}
	for _, ending := range []string{"/models", "/messages", "/responses", "/completions"} {
		if strings.HasSuffix(u.Path, ending) {
			return "", invalid
		}
	}
	return u.String(), nil
}

var remote = &http.Client{Transport: &http.Transport{MaxResponseHeaderBytes: 64 << 10, IdleConnTimeout: time.Minute, ResponseHeaderTimeout: 3 * time.Minute}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (key APIKey) call(ctx context.Context, protocol, address string, payload []byte) (*http.Response, error) {
	method := "GET"
	if payload != nil {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("Invalid service URL.")
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if protocol == Anthropic {
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	if key.Value != "" {
		if key.Mode == XAPIKey || key.Mode == "" && protocol == Anthropic {
			req.Header.Set("x-api-key", key.Value)
		} else {
			req.Header.Set("Authorization", "Bearer "+key.Value)
		}
	}
	resp, err := remote.Do(req)
	if err != nil {
		return nil, errors.New("Could not reach the model service. Check the URL and your connection.")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, errors.New("Model service error: " + http.StatusText(resp.StatusCode) + ". Check the URL, authentication and parameters.")
	}
	return resp, nil
}

func (key APIKey) ProviderCatalog(ctx context.Context, base, protocol string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	resp, err := key.call(ctx, protocol, base+"/models", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var payload struct{ Data []struct{ ID string } }
	if json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload) != nil {
		return nil, errors.New("The model catalog has an invalid format.")
	}
	ids := []string{}
	known := map[string]bool{}
	for _, item := range payload.Data {
		if ValidID(item.ID) && !known[item.ID] {
			ids = append(ids, item.ID)
			known[item.ID] = true
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("The model catalog is empty.")
	}
	return ids, nil
}

type gatewayInfo struct {
	Base, Version string
	Messages      bool
}

func findGateway(ctx context.Context) (gatewayInfo, error) {
	hint := os.Getenv("MAGPIE_ADDR")
	if hint == "" {
		home, _ := os.UserHomeDir()
		config, _ := os.UserConfigDir()
		for _, dir := range []string{filepath.Join(home, ".config"), config} {
			if b, err := privatefile.Read(filepath.Join(dir, "magpie/gateway.json"), 16384); err == nil {
				var g struct {
					Addr       string
					TLS, HTTPS bool
				}
				if json.Unmarshal(b, &g) == nil && g.Addr != "" {
					hint = g.Addr
					if g.TLS || g.HTTPS {
						hint = "https://" + hint
					}
					break
				}
			}
		}
	}
	if hint == "" {
		hint = "127.0.0.1:3425"
	}
	if host, port, err := net.SplitHostPort(hint); err == nil && (host == "" || host == "0.0.0.0" || host == "::") {
		hint = net.JoinHostPort("127.0.0.1", port)
	}
	return verifyGateway(ctx, hint)
}

func verifyGateway(ctx context.Context, address string) (gatewayInfo, error) {
	var result gatewayInfo
	base, err := baseURL(address, true)
	if err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	res, err := (APIKey{}).call(ctx, "", strings.TrimSuffix(base, "v1"), nil)
	if err != nil {
		return result, err
	}
	defer res.Body.Close()
	var meta struct {
		Name, Version string
		APIs          []string
	}
	if json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&meta) != nil || meta.Name != "magpie" || !ValidID(meta.Version) ||
		!slices.Contains(meta.APIs, "/v1/messages") && !slices.Contains(meta.APIs, "/v1/chat/completions") {
		return result, errors.New("Could not find a local Magpie service.")
	}
	return gatewayInfo{Base: base, Version: meta.Version, Messages: slices.Contains(meta.APIs, "/v1/messages")}, nil
}
