package server

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jymchng/onlybash/internal/api"
	"github.com/jymchng/onlybash/internal/model"
)

// modelCatalogTTL bounds how long a provider's live model list is reused.
const modelCatalogTTL = 10 * time.Minute

// providerSet builds and caches one model.Provider per provider name, so an
// agent may run on any configured provider, not only the server default.
type providerSet struct {
	srv *Server

	mu        sync.Mutex
	providers map[string]model.Provider
	lists     map[string]cachedList
}

type cachedList struct {
	models []string
	err    error
	at     time.Time
}

func newProviderSet(s *Server) *providerSet {
	return &providerSet{srv: s, providers: map[string]model.Provider{}, lists: map[string]cachedList{}}
}

// forAgent returns the provider an agent runs on: its own Provider when it
// names one other than the server default, else the server default.
func (p *providerSet) forAgent(name string) (model.Provider, error) {
	cfg := p.srv.Config
	if name == "" || cfg == nil || name == cfg.Provider {
		if p.srv.Provider == nil {
			return nil, fmt.Errorf("no model provider configured")
		}
		return p.srv.Provider, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if prov, ok := p.providers[name]; ok {
		return prov, nil
	}
	pc, err := cfg.ProviderConfigFor(name, "")
	if err != nil {
		return nil, err
	}
	prov, err := model.NewFromConfig(pc)
	if err != nil {
		return nil, fmt.Errorf("provider %s: %w", name, err)
	}
	p.providers[name] = prov
	return prov, nil
}

// Catalog lists every provider with its models: the live list when the
// provider answers, else the registry's curated ids. Unconfigured hosted
// providers are listed without a fetch so the picker can say what to set.
func (p *providerSet) Catalog(ctx context.Context) api.ModelCatalog {
	cfg := p.srv.Config
	out := api.ModelCatalog{}
	if cfg == nil {
		return out
	}
	out.Provider, out.Model = cfg.Provider, cfg.Model
	names := cfg.ProviderNames()
	entries := make([]api.ProviderModels, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func(i int, name string) {
			defer wg.Done()
			entries[i] = p.entry(ctx, name)
		}(i, name)
	}
	wg.Wait()
	out.Providers = entries
	return out
}

func (p *providerSet) entry(ctx context.Context, name string) api.ProviderModels {
	cfg := p.srv.Config
	key, ps, _ := cfg.LookupProvider(name)
	e := api.ProviderModels{
		Name: key, Title: firstNonEmpty(ps.Title, key), Active: key == cfg.Provider,
		Local: ps.Local, DefaultModel: ps.Model, KeyEnv: ps.APIKeyEnv, Auth: ps.Auth,
		Configured: cfg.Configured(key),
	}
	if e.Active && cfg.Model != "" {
		e.DefaultModel = cfg.Model
	}
	if e.Configured && ps.Discover() {
		pc, err := cfg.ProviderConfigFor(key, "")
		if err == nil {
			var models []string
			if models, err = p.list(ctx, key, pc); err == nil && len(models) > 0 {
				e.Models, e.Source = models, "live"
			}
		}
		if err != nil {
			e.Error = err.Error()
			if ps.Local {
				// A local server that does not answer is not usable now.
				e.Configured = false
			}
		}
	}
	if len(e.Models) == 0 && len(ps.Models) > 0 {
		e.Models, e.Source = append([]string(nil), ps.Models...), "settings"
	}
	if e.DefaultModel != "" && !contains(e.Models, e.DefaultModel) {
		e.Models = append([]string{e.DefaultModel}, e.Models...)
	}
	if e.Models == nil {
		e.Models = []string{}
	}
	return e
}

func (p *providerSet) list(ctx context.Context, name string, pc model.ProviderConfig) ([]string, error) {
	p.mu.Lock()
	c, ok := p.lists[name]
	p.mu.Unlock()
	if ok && time.Since(c.at) < modelCatalogTTL {
		return c.models, c.err
	}
	lctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	models, err := model.ListModels(lctx, pc)
	p.mu.Lock()
	p.lists[name] = cachedList{models: models, err: err, at: time.Now()}
	p.mu.Unlock()
	return models, err
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// providerFor returns the provider for an agent's provider name.
func (s *Server) providerFor(name string) (model.Provider, error) {
	if s.providers == nil {
		if s.Provider == nil {
			return nil, fmt.Errorf("no model provider configured")
		}
		return s.Provider, nil
	}
	return s.providers.forAgent(name)
}

// DefaultModel is the model a new agent on provider gets when it names none:
// the configured default, else the first model the provider's catalogue
// lists (the ChatGPT backend's list depends on the plan, so no fixed default
// is right for every account).
func (p *providerSet) DefaultModel(ctx context.Context, provider string) string {
	cfg := p.srv.Config
	if cfg == nil {
		return ""
	}
	key, ps, ok := cfg.LookupProvider(provider)
	if provider == "" {
		key, ps, ok = cfg.LookupProvider(cfg.Provider)
	}
	if !ok {
		return ""
	}
	if key == cfg.Provider && cfg.Model != "" {
		return cfg.Model
	}
	if ps.Model != "" {
		return ps.Model
	}
	if ps.Discover() && cfg.Configured(key) {
		if pc, err := cfg.ProviderConfigFor(key, ""); err == nil {
			if ids, err := p.list(ctx, key, pc); err == nil && len(ids) > 0 {
				return ids[0]
			}
		}
	}
	if len(ps.Models) > 0 {
		return ps.Models[0]
	}
	return ""
}
