package models

import (
	"context"
	"errors"
	"time"

	"github.com/ZhuYanTech/CS-Manager/internal/chatgpt"
	"github.com/ZhuYanTech/CS-Manager/internal/localmodel"
	"github.com/ZhuYanTech/CS-Manager/internal/magpie"
)

// Discovery is read-only. Results describe a local source, never a saved
// route. In particular a newly discovered address cannot inherit a key.
type sourceResult struct {
	Base    string          `json:"base,omitempty"`
	Version string          `json:"version,omitempty"`
	Catalog chatgpt.Catalog `json:"catalog"`
	MS      int64           `json:"ms"`
	Problem string          `json:"problem,omitempty"`
}

type sourceScan struct {
	ready   chan struct{}
	checked time.Time
	result  sourceResult
}

func providerModels(ctx context.Context, key localmodel.APIKey, base, protocol string) (chatgpt.Catalog, error) {
	ids, err := key.ProviderCatalog(ctx, base, protocol)
	var catalog chatgpt.Catalog
	for _, id := range ids {
		catalog.Models = append(catalog.Models, chatgpt.Model{ID: id})
	}
	return catalog, err
}

func detectSource(ctx context.Context, protocol string) (sourceResult, error) {
	var result sourceResult
	var err error
	switch protocol {
	case Magpie:
		gateway, probeErr := magpie.Discover(ctx)
		if probeErr != nil {
			return result, probeErr
		}
		result.Base, result.Version = gateway.Base, gateway.Version
		// Keep the verified endpoint even if its catalog needs a gateway key.
		result.Catalog, err = providerModels(ctx, localmodel.APIKey{}, gateway.Base, localmodel.OpenAI)
	case ChatGPT:
		result.Catalog, err = chatgpt.Discover(ctx, nil)
	default:
		err = errors.New("Unknown model source.")
	}
	return result, err
}

// StartDiscovery starts both lookups independently; neither gates Projects.
func (l *Library) StartDiscovery(ctx context.Context) {
	l.scan(ctx, Magpie, false)
	l.scan(ctx, ChatGPT, false)
}

// Concurrent page opens share any in-flight work. Time is measured from
// completion so even a slow Codex launch can be reused on the first open.
func (l *Library) scan(ctx context.Context, protocol string, refresh bool) *sourceScan {
	l.mu.Lock()
	defer l.mu.Unlock()
	if previous := l.scans[protocol]; previous != nil {
		ttl := time.Minute
		if previous.result.Problem != "" {
			ttl = 10 * time.Second
		}
		if previous.checked.IsZero() || !refresh && time.Since(previous.checked) < ttl {
			return previous
		}
	}
	current := &sourceScan{ready: make(chan struct{})}
	l.scans[protocol] = current
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 21*time.Second)
		defer cancel()
		started := time.Now()
		result, err := l.detect(ctx, protocol)
		if err != nil {
			result.Problem = err.Error()
		} else if len(result.Catalog.Models) == 0 {
			result.Problem = "No available models."
		}
		result.MS = max(1, time.Since(started).Milliseconds())
		l.mu.Lock()
		current.checked, current.result = time.Now(), result
		close(current.ready)
		l.mu.Unlock()
	}()
	return current
}
