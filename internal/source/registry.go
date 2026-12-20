package source

import (
	"fmt"
	"sync"
)

type Config struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Dialect        string `json:"dialect,omitempty"`
	ReadOnly       bool   `json:"read_only"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	MaxRows        int    `json:"max_rows"`
	Enabled        bool   `json:"enabled"`
	CredentialRef  string `json:"credential_ref,omitempty"`
	DSN            string `json:"-"`
}

type Registry struct {
	mu      sync.RWMutex
	sources map[string]Config
}

func NewRegistry() *Registry {
	return &Registry{sources: make(map[string]Config)}
}

func (r *Registry) Register(cfg Config) error {
	if cfg.ID == "" {
		return fmt.Errorf("source ID is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sources[cfg.ID] = cfg
	return nil
}

func (r *Registry) Get(id string) (Config, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cfg, ok := r.sources[id]
	return cfg, ok
}

func (r *Registry) List() []Config {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]Config, 0, len(r.sources))
	for _, cfg := range r.sources {
		result = append(result, cfg)
	}
	return result
}
