// Package config loads the orchestrator's YAML configuration.
//
// Zen of Go, item 11: configuration is a serializable object, not a pile of
// globals. Everything here is passed explicitly to whatever needs it, so a
// test can construct one without touching the filesystem.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// Service is one registered DSP service. Per W22 it carries an endpoint and
// nothing else: what a service can DO is discovered by calling its
// /capabilities, never declared here. A registry that hardcodes schemas
// describes the service it was written against rather than the one running,
// and the two drift in silence.
type Service struct {
	Name    string `yaml:"name"`
	BaseURL string `yaml:"base_url"`
	Health  string `yaml:"health"`
}

type Config struct {
	Listen string `yaml:"listen"`

	// Corpus is the directory holding waveforms and their sidecars. W10: a
	// corpus is a folder of files, the way linguists already keep them.
	Corpus string `yaml:"corpus"`

	Services []Service `yaml:"services"`

	// How often to re-ask each service what it can do. A service that gains
	// an analyzer becomes usable without restarting this one.
	CapabilitiesRefresh time.Duration `yaml:"capabilities_refresh"`

	// Timeout for a single call to a DSP service.
	ServiceTimeout time.Duration `yaml:"service_timeout"`

	Log Log `yaml:"log"`
}

// Log configures per-request logging only. It does not gate startup messages:
// those are logged at every level, because a log whose first lines are missing
// cannot be interpreted at all. See package logging for the rule.
type Log struct {
	// info, warn or error. Empty means the default, and XKL_LOG_LEVEL
	// overrides whatever is here.
	Level string `yaml:"level"`

	// Zero means the package default. Both are here rather than hardcoded
	// because what counts as slow differs between a laptop and a deployment,
	// and a threshold you cannot move is one people stop trusting.
	Slow       time.Duration `yaml:"slow"`
	LargeBytes int64         `yaml:"large_bytes"`
}

func Default() Config {
	return Config{
		Listen:              ":8080",
		Corpus:              "corpus",
		CapabilitiesRefresh: 60 * time.Second,
		ServiceTimeout:      30 * time.Second,
	}
}

// Validate reports every problem it finds rather than the first, because a
// half-corrected config file costs another restart to discover the next fault.
func (c Config) Validate() error {
	var problems []string

	if c.Listen == "" {
		problems = append(problems, "listen is empty")
	}
	if c.Corpus == "" {
		problems = append(problems, "corpus is empty")
	}
	seen := map[string]bool{}
	for i, s := range c.Services {
		switch {
		case s.Name == "":
			problems = append(problems, fmt.Sprintf("services[%d]: name is empty", i))
		case s.BaseURL == "":
			problems = append(problems, fmt.Sprintf("services[%d] %q: base_url is empty", i, s.Name))
		case seen[s.Name]:
			problems = append(problems, fmt.Sprintf("services[%d]: duplicate name %q", i, s.Name))
		}
		seen[s.Name] = true
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid configuration: %v", problems)
	}
	return nil
}

// Load reads a YAML file. The path is a parameter rather than a constant:
// xkl-ws hardcodes "config/config.yaml" relative to the working directory,
// which quietly makes the working directory part of the deployment contract.
func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg := Default()
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}

	// A relative corpus path resolves against the CONFIG FILE's directory, not
	// the working directory. Otherwise `-config` only appears to free the
	// caller from where it stands: the flag would work from anywhere while the
	// corpus silently would not, which is the same trap in a less obvious
	// place.
	if !filepath.IsAbs(cfg.Corpus) {
		cfg.Corpus = filepath.Join(filepath.Dir(path), cfg.Corpus)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
	}
	return cfg, nil
}
