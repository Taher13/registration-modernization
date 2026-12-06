package facade

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// Route modes.
const (
	ModeRails  = "rails"
	ModeShadow = "shadow"
	ModeGo     = "go"
)

// Routes is deploy/facade/routes.yaml. The file is re-read when it changes.
type Routes struct {
	path    string
	mu      sync.Mutex
	modTime time.Time
	cfg     routesFile
}

type routesFile struct {
	Default       string            `yaml:"default"`
	Jurisdictions map[string]string `yaml:"jurisdictions"`
}

// LoadRoutes reads the routes file.
func LoadRoutes(path string) (*Routes, error) {
	r := &Routes{path: path}
	if err := r.reload(); err != nil {
		return nil, err
	}
	return r, nil
}

// Mode returns the mode for a jurisdiction.
func (r *Routes) Mode(jurisdiction string) string {
	_ = r.reload()
	r.mu.Lock()
	defer r.mu.Unlock()
	if m, ok := r.cfg.Jurisdictions[strings.ToUpper(jurisdiction)]; ok {
		return m
	}
	return r.cfg.Default
}

// All returns the configured jurisdictions and their modes.
func (r *Routes) All() map[string]string {
	_ = r.reload()
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]string{}
	for k, v := range r.cfg.Jurisdictions {
		out[k] = v
	}
	return out
}

func (r *Routes) reload() error {
	info, err := os.Stat(r.path)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if info.ModTime().Equal(r.modTime) {
		return nil
	}
	raw, err := os.ReadFile(r.path)
	if err != nil {
		return err
	}
	var cfg routesFile
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return fmt.Errorf("routes: %w", err)
	}
	if cfg.Default == "" {
		cfg.Default = ModeRails
	}
	for j, m := range cfg.Jurisdictions {
		if m != ModeRails && m != ModeShadow && m != ModeGo {
			return fmt.Errorf("routes: %s has unknown mode %q", j, m)
		}
	}
	r.cfg, r.modTime = cfg, info.ModTime()
	return nil
}
