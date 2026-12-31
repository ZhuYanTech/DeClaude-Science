// Package models owns the DeClaude workspace's model library and session keys.
package models

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/ZhuYanTech/DeClaude-Science/internal/privatefile"
)

const (
	ChatGPT      = "ChatGPT"
	Magpie       = "Magpie"
	Unconfigured = "declaude-unconfigured"
	maxConfig    = 1 << 20
)

// ID identifies one local route, even if two providers use the same model name.
// The first route is preferred. Keys are deliberately absent from this struct.
type Profile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Protocol    string `json:"protocol"`
	Base        string `json:"base"`
	Model       string `json:"model"`
	Effort      string `json:"effort"`
	Auth        string `json:"auth"`
	KeyRequired bool   `json:"keyRequired"`
}

type Library struct {
	mu     sync.RWMutex
	file   string
	items  []Profile
	keys   map[string]string
	scans  map[string]*sourceScan
	detect func(context.Context, string) (sourceResult, error)
}

func Open(home string) (*Library, error) {
	l := &Library{
		file:  filepath.Join(home, "declaude-models.json"),
		items: []Profile{}, keys: make(map[string]string),
		scans: make(map[string]*sourceScan), detect: detectSource,
	}
	raw, err := privatefile.Read(l.file, maxConfig)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil || json.Unmarshal(raw, &l.items) != nil || l.items == nil {
		return nil, errors.New("Could not read model settings. Check declaude-models.json and its permissions.")
	}
	seen := map[string]bool{}
	for _, p := range l.items {
		n, err := p.normalize()
		if err != nil || n != p || seen[p.ID] || !strings.HasPrefix(p.ID, "dcs-") || !ValidID(p.ID) {
			return nil, errors.New("Invalid model settings. Check declaude-models.json.")
		}
		seen[p.ID] = true
	}
	return l, nil
}

func (p Profile) normalize() (Profile, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Model = strings.TrimSpace(p.Model)
	if !ValidID(p.Model) || len(p.Name) > 120 || strings.ContainsAny(p.Name, "\r\n\t") {
		return p, errors.New("Check the profile name and model ID.")
	}
	if p.Protocol == ChatGPT {
		if p.Base != "" || p.Auth != "" || p.KeyRequired || p.Effort != "" && (len(p.Effort) > 32 || !ValidID(p.Effort)) {
			return p, errors.New("Invalid ChatGPT settings.")
		}
		return p, nil
	}
	if p.Effort != "" || p.Auth != "" && p.Auth != Bearer && p.Auth != XAPIKey {
		return p, errors.New("Check the authentication method and reasoning effort.")
	}
	var err error
	switch p.Protocol {
	case Magpie:
		p.Base, err = baseURL(p.Base, true)
	case OpenAI, Responses, Anthropic:
		p.Base, err = baseURL(p.Base, false)
	default:
		err = errors.New("Choose a valid API type.")
	}
	return p, err
}

func (p Profile) sameEndpoint(q Profile) bool {
	return p.Base == q.Base && p.Protocol == q.Protocol && p.Auth == q.Auth
}
func (p Profile) sameRoute(q Profile) bool {
	return p.sameEndpoint(q) && p.Model == q.Model && p.Effort == q.Effort
}

func (l *Library) lookup(id string) (Profile, string, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	for _, p := range l.items {
		if p.ID == id {
			return p, l.keys[id], true
		}
	}
	return Profile{}, "", false
}

type command struct {
	Action   string  `json:"action"`
	Prefer   bool    `json:"prefer"`
	Profile  Profile `json:"profile"`
	Key      string  `json:"key"`
	ClearKey bool    `json:"clearKey"`
}

func (c command) secret(prev Profile, key string) string {
	if c.ClearKey || c.Key != "" || c.Profile.ID == "" || !prev.sameEndpoint(c.Profile) {
		return c.Key
	}
	return key
}

func (l *Library) change(c command) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := slices.Clone(l.items)
	p := c.Profile
	idx := slices.IndexFunc(next, func(a Profile) bool { return a.ID == p.ID })
	if idx < 0 && (c.Action != "save" || p.ID != "") {
		return errors.New("Model profile not found. Refresh and retry.")
	}
	previous, key := Profile{}, ""
	if idx >= 0 {
		previous = next[idx]
		key = l.keys[previous.ID]
	}
	switch c.Action {
	case "delete":
		next = slices.Delete(next, idx, idx+1)
	case "prefer":
		copy(next[1:idx+1], next[:idx])
		next[0] = previous
	case "save":
		p.KeyRequired = false
		var err error
		p, err = p.normalize()
		if err != nil {
			return err
		}
		c.Profile = p
		key = c.secret(previous, key)
		if err = checkKey(p, key); err != nil {
			return err
		}
		p.KeyRequired = key != "" || previous.KeyRequired && previous.sameEndpoint(p) && !c.ClearKey
		for i, a := range next {
			if i != idx && p.sameRoute(a) {
				return errors.New("This model profile already exists.")
			}
		}
		if !previous.sameRoute(p) {
			p.ID = "dcs-" + rand.Text()
		}
		if idx < 0 && c.Prefer {
			next = slices.Insert(next, 0, p)
		} else if idx < 0 {
			next = append(next, p)
		} else {
			next[idx] = p
		}
	default:
		return errors.New("Invalid model settings action.")
	}
	if err := l.persist(next); err != nil {
		return err
	}
	l.items = next
	if c.Action != "prefer" {
		delete(l.keys, previous.ID)
	}
	if c.Action == "save" && key != "" {
		l.keys[p.ID] = key
	}
	return nil
}

func checkKey(p Profile, key string) error {
	if key == "" {
		return nil
	}
	if p.Protocol == ChatGPT || len(key) > 4096 || strings.IndexFunc(key, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return errors.New("Invalid API key format.")
	}
	for _, v := range []string{p.Name, p.Base, p.Model, p.Effort} {
		if strings.Contains(v, key) {
			return errors.New("Remove the API key from public settings fields.")
		}
	}
	return nil
}

func (l *Library) persist(next []Profile) error {
	data, err := json.Marshal(next)
	if err != nil || len(data) > maxConfig {
		return errors.New("Model settings exceed the size limit.")
	}
	f, err := os.CreateTemp(filepath.Dir(l.file), ".models-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), l.file)
}
