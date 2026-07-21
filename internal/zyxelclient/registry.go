package zyxelclient

import (
	"fmt"
	"sync"
)

// Registry maps configured device names (from the provider's `device {}`
// blocks) to Clients for talking to each one. It is built once in the
// provider's Configure() and shared with every resource/data source via
// req.ProviderData, so resources address a switch with a plain device name
// string rather than repeating connection details.
type Registry struct {
	mu      sync.Mutex
	configs map[string]DeviceConfig
	clients map[string]*Client
}

// NewRegistry builds a Registry from the parsed device configs. Device
// names must be unique; duplicates are a configuration error the caller
// should have already validated before calling this.
func NewRegistry(devices []DeviceConfig) *Registry {
	configs := make(map[string]DeviceConfig, len(devices))
	for _, d := range devices {
		configs[d.Name] = d
	}
	return &Registry{
		configs: configs,
		clients: make(map[string]*Client),
	}
}

// Get returns the Client for the named device, constructing and caching it
// on first use. Returns an error if no device with that name was configured
// on the provider.
func (r *Registry) Get(name string) (*Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if c, ok := r.clients[name]; ok {
		return c, nil
	}

	cfg, ok := r.configs[name]
	if !ok {
		return nil, fmt.Errorf("no device named %q configured on the zyxel provider (check the provider's device {} blocks)", name)
	}

	c := NewClient(cfg)
	r.clients[name] = c
	return c, nil
}
