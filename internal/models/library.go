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

	"github.com/ZhuYanTech/CS-Manager/internal/localmodel"
	"github.com/ZhuYanTech/CS-Manager/internal/ownedfile"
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
	raw, err := ownedfile.Read(l.file, maxConfig, true)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil || json.Unmarshal(raw, &l.items) != nil || l.items == nil {
		return nil, errors.New("无法读取模型配置，请检查 declaude-models.json 及其权限")
	}
	seen := map[string]bool{}
	for _, p := range l.items {
		n, err := p.normalize()
		if err != nil || n != p || seen[p.ID] || !strings.HasPrefix(p.ID, "dcs-") || !localmodel.ValidID(p.ID) {
			return nil, errors.New("模型配置无效，请检查 declaude-models.json")
		}
		seen[p.ID] = true
	}
	return l, nil
}

func (p Profile) normalize() (Profile, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Model = strings.TrimSpace(p.Model)
	if !localmodel.ValidID(p.Model) || len(p.Name) > 120 || strings.ContainsAny(p.Name, "\r\n\t") {
		return p, errors.New("请确认配置名称和模型 ID")
	}
	if p.Protocol == ChatGPT {
		if p.Base != "" || p.Auth != "" || p.KeyRequired || p.Effort != "" && (len(p.Effort) > 32 || !localmodel.ValidID(p.Effort)) {
			return p, errors.New("ChatGPT 配置无效")
		}
		return p, nil
	}
	if p.Effort != "" || p.Auth != "" && p.Auth != localmodel.Bearer && p.Auth != localmodel.XAPIKey {
		return p, errors.New("请检查认证方式或推理强度")
	}
	var err error
	switch p.Protocol {
	case Magpie:
		p.Base, err = localmodel.BaseURL(p.Base)
	case localmodel.OpenAI, localmodel.Responses, localmodel.Anthropic:
		p.Base, err = localmodel.ProviderBaseURL(p.Base)
	default:
		err = errors.New("请选择有效的接口协议")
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
		return errors.New("找不到配置，请刷新后再试")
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
				return errors.New("此模型配置已存在")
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
		return errors.New("无效的配置操作")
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
		return errors.New("密钥格式无效")
	}
	for _, v := range []string{p.Name, p.Base, p.Model, p.Effort} {
		if strings.Contains(v, key) {
			return errors.New("密钥不得出现在公开配置中")
		}
	}
	return nil
}

func (l *Library) persist(next []Profile) error {
	data, err := json.Marshal(next)
	if err != nil || len(data) > maxConfig {
		return errors.New("模型配置过大")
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
