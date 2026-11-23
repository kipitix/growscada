package devicesim

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/kipitix/growscada/internal/devicelink"
)

// Config defaults.
const (
	DefaultServer   = "http://localhost:9090"
	DefaultControl  = ":9191"
	DefaultInterval = time.Second
)

// DefaultQuality is the quality of tags that set none.
var DefaultQuality = devicelink.QualityGood

// Config is the simulator's YAML config: one virtual Device.
type Config struct {
	// Server is the GrowSCADA REST API URL.
	Server string `yaml:"server"`
	// Token is the Device Token the Gateway acts with (gsc_dev_…); required.
	// It names the Device and so the project: the simulator never names the
	// project itself.
	Token string `yaml:"token"`
	// Environment is the name or ID of the Environment the Gateway serves;
	// required. The Device's connection parameters and the Tags it supplies
	// come from it.
	Environment string `yaml:"environment"`
	// Control is the listen address of the control API.
	Control string `yaml:"control"`
	// Autostart starts generating right away; otherwise on POST /control/device/start.
	Autostart *bool `yaml:"autostart"`
	// DefaultInterval is the write interval of tags that set none.
	DefaultInterval *Duration   `yaml:"defaultInterval"`
	Tags            []TagConfig `yaml:"tags"`
}

// TagConfig is one simulated tag.
type TagConfig struct {
	// Tag is the tag's name, unique in the project.
	Tag      string             `yaml:"tag" json:"tag"`
	Interval *Duration          `yaml:"interval" json:"interval,omitempty"`
	Quality  devicelink.Quality `yaml:"quality" json:"-"`
	Pattern  PatternSpec        `yaml:"pattern" json:"pattern"`
}

// ParseDeviceConfig parses the protocol configuration delivered by the
// Runtime node. Quality is deliberately absent: it belongs to the Gateway's
// local policy, not to the simulation protocol.
func ParseDeviceConfig(raw []byte) ([]TagConfig, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}")
	}
	var document struct {
		Tags []TagConfig `json:"tags"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&document); err != nil {
		return nil, fmt.Errorf("cannot decode simulation device config: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("cannot decode simulation device config: trailing data")
		}
		return nil, fmt.Errorf("cannot decode simulation device config: %w", err)
	}
	seen := make(map[string]struct{}, len(document.Tags))
	for i := range document.Tags {
		tag := &document.Tags[i]
		if tag.Tag == "" {
			return nil, fmt.Errorf("tags[%d]: tag is required", i)
		}
		if _, ok := seen[tag.Tag]; ok {
			return nil, fmt.Errorf("tags[%d]: tag %q is listed twice", i, tag.Tag)
		}
		seen[tag.Tag] = struct{}{}
		if tag.Interval != nil && tag.Interval.D <= 0 {
			return nil, fmt.Errorf("tag %q: interval must be positive", tag.Tag)
		}
		if err := tag.Pattern.Validate(); err != nil {
			return nil, fmt.Errorf("tag %q: %w", tag.Tag, err)
		}
	}
	return document.Tags, nil
}

// ReadConfig parses and validates a config; unknown fields are errors.
// Defaults are filled in.
func ReadConfig(r io.Reader) (Config, error) {
	cfg, err := ParseConfig(r)
	if err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// ParseConfig parses a config and fills in the defaults, without validating it:
// for a caller that overrides fields — the command's flags, a secret from the
// environment — before Validate. Unknown fields are errors.
func ParseConfig(r io.Reader) (Config, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		if errors.Is(err, io.EOF) {
			return Config{}, errors.New("config is empty")
		}
		return Config{}, err
	}
	cfg.applyDefaults()
	return cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Server == "" {
		c.Server = DefaultServer
	}
	if c.Control == "" {
		c.Control = DefaultControl
	}
	if c.Autostart == nil {
		autostart := true
		c.Autostart = &autostart
	}
	if c.DefaultInterval == nil {
		c.DefaultInterval = &Duration{D: DefaultInterval}
	}
	for i := range c.Tags {
		t := &c.Tags[i]
		if t.Interval == nil {
			t.Interval = c.DefaultInterval
		}
		if !t.Quality.IsValid() { // not set: an empty one fails to parse
			t.Quality = DefaultQuality
		}
	}
}

// Validate checks the config after defaults are filled in. The tag types are
// not known yet: the pattern/type compatibility is checked when the Device's
// configuration is read from the server.
func (c Config) Validate() error {
	if c.Token == "" {
		return errors.New("token (the Device Token) is required")
	}
	if c.Environment == "" {
		return errors.New("environment (the Environment name or ID) is required")
	}
	if c.DefaultInterval.D <= 0 {
		return errors.New("defaultInterval must be positive")
	}
	if len(c.Tags) == 0 {
		return errors.New("tags: at least one tag is required")
	}
	seen := make(map[string]bool, len(c.Tags))
	for i, t := range c.Tags {
		if t.Tag == "" {
			return fmt.Errorf("tags[%d]: tag (the tag name) is required", i)
		}
		if seen[t.Tag] {
			return fmt.Errorf("tags[%d]: tag %q is listed twice", i, t.Tag)
		}
		seen[t.Tag] = true
		if t.Interval.D <= 0 {
			return fmt.Errorf("tag %q: interval must be positive", t.Tag)
		}
		if !t.Quality.IsValid() {
			return fmt.Errorf("tag %q: quality is required", t.Tag)
		}
		if err := t.Pattern.Validate(); err != nil {
			return fmt.Errorf("tag %q: %w", t.Tag, err)
		}
	}
	return nil
}
