// Package config loads and validates the tool configuration.
//
// Precedence: built-in defaults < config file < environment variables.
// Secrets (AWS keys) are read from the environment only and never stored in
// the config file; the S3 endpoint/bucket/prefix live in the config file and
// may be overridden by S3_ENDPOINT / S3_BUCKET / S3_PREFIX.
package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	defaultBucket = "moon-ci-env"
	defaultPrefix = "moonrepo-plugins"
	defaultSource = "https://github.com/moonrepo/plugins/releases/download"
	defaultRegion = "us-east-1"
)

// Plugin is one tool plugin to mirror. SHA256 is optional; when set, every
// download is verified against it (a mismatch means the upstream release
// changed or the mirror is corrupted).
type Plugin struct {
	Tool    string `toml:"tool"`
	Plugin  string `toml:"plugin"`
	Version string `toml:"version"`
	SHA256  string `toml:"sha256"`
}

// S3 holds the non-secret destination settings.
type S3 struct {
	Endpoint string `toml:"endpoint"`
	Bucket   string `toml:"bucket"`
	Prefix   string `toml:"prefix"`
}

// Source holds the non-secret origin settings.
type Source struct {
	Base string `toml:"base"`
}

// Check tunes the check subcommand.
type Check struct {
	AllowOverride map[string]string `toml:"allow_override"`
}

// Config is the fully resolved configuration.
type Config struct {
	ProtoVersion string   `toml:"proto_version"`
	S3           S3       `toml:"s3"`
	Source       Source   `toml:"source"`
	Plugins      []Plugin `toml:"plugin"`
	Check        Check    `toml:"check"`
}

// Env holds secret settings read from the environment only.
type Env struct {
	AccessKeyID     string
	SecretAccessKey string
	Region          string
}

// DefaultPlugins mirrors the built-in plugin versions of proto 0.64.0
// (crates/core/src/config.rs, find_debug_locator_with_fallback). The SHA256
// values are the authoritative digests of the released .wasm files; the
// upstream .sha256 sidecars are systematically stale and must not be trusted
// (see README).
func DefaultPlugins() []Plugin {
	return []Plugin{
		{Tool: "go", Plugin: "go_tool", Version: "0.17.0", SHA256: "49cda718ddfd11ec287e1de8cf7a3ed967de6f004d13d71828aa2e280cd0c735"},
		{Tool: "node", Plugin: "node_tool", Version: "0.18.0", SHA256: "8679eb75e64245fbbe5c8aae1e899957bfef2640a8af4889a4b075c34a51ff40"},
		{Tool: "python", Plugin: "python_tool", Version: "0.16.0", SHA256: "376afe1fbdfe71d974624d294bdba7b2876ff5b4f83e4ce4198f4563b0f16b4b"},
		{Tool: "rust", Plugin: "rust_tool", Version: "0.14.0", SHA256: "b1245b836eec3d7f5d227005d4d13a5fe8aedcc54a541fad3bb101f7ccdf5868"},
		{Tool: "moon", Plugin: "moon_tool", Version: "0.5.0", SHA256: "05469ea30d91e3fc50854108632ee0c573ff84195f5a4b2e9329261f83f2205d"},
	}
}

// Defaults returns the built-in configuration used when no config file is
// present.
func Defaults() Config {
	return Config{
		ProtoVersion: "0.64.0",
		S3:           S3{Bucket: defaultBucket, Prefix: defaultPrefix},
		Source:       Source{Base: defaultSource},
		Plugins:      DefaultPlugins(),
	}
}

// Load reads the config file at path (when it exists), fills unset fields with
// built-in defaults, then applies environment overrides. An empty path skips
// the file entirely.
func Load(path string) (*Config, error) {
	cfg := Defaults()
	if path != "" {
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			var parsed Config
			if err := toml.Unmarshal(data, &parsed); err != nil {
				return nil, fmt.Errorf("parse config %s: %w", path, err)
			}
			merge(&cfg, parsed)
		case os.IsNotExist(err):
			// No config file: built-in defaults apply.
		default:
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
	}
	applyEnv(&cfg)
	return &cfg, nil
}

// merge overwrites non-zero fields of base with those of parsed.
func merge(base *Config, parsed Config) {
	if parsed.ProtoVersion != "" {
		base.ProtoVersion = parsed.ProtoVersion
	}
	if parsed.S3.Endpoint != "" {
		base.S3.Endpoint = parsed.S3.Endpoint
	}
	if parsed.S3.Bucket != "" {
		base.S3.Bucket = parsed.S3.Bucket
	}
	if parsed.S3.Prefix != "" {
		base.S3.Prefix = parsed.S3.Prefix
	}
	if parsed.Source.Base != "" {
		base.Source.Base = parsed.Source.Base
	}
	if len(parsed.Plugins) > 0 {
		base.Plugins = parsed.Plugins
	}
	if len(parsed.Check.AllowOverride) > 0 {
		base.Check.AllowOverride = parsed.Check.AllowOverride
	}
}

// applyEnv overrides S3 settings from the environment.
func applyEnv(cfg *Config) {
	if v := strings.TrimSpace(os.Getenv("S3_ENDPOINT")); v != "" {
		cfg.S3.Endpoint = v
	}
	if v := strings.TrimSpace(os.Getenv("S3_BUCKET")); v != "" {
		cfg.S3.Bucket = v
	}
	if v := strings.TrimSpace(os.Getenv("S3_PREFIX")); v != "" {
		cfg.S3.Prefix = v
	}
}

// LoadEnv reads secret settings from the environment.
func LoadEnv() Env {
	return Env{
		AccessKeyID:     firstNonEmpty("AWS_ACCESS_KEY_ID", "AWS_ACCESS_KEY"),
		SecretAccessKey: firstNonEmpty("AWS_SECRET_ACCESS_KEY", "AWS_SECRET_KEY"),
		Region:          firstNonEmptyDefault("AWS_REGION", "AWS_DEFAULT_REGION", defaultRegion),
	}
}

func firstNonEmpty(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func firstNonEmptyDefault(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return keys[len(keys)-1]
}

// Validate checks internal consistency of the plugin list.
func (c *Config) Validate() error {
	if len(c.Plugins) == 0 {
		return fmt.Errorf("no plugins configured")
	}
	seen := make(map[string]bool, len(c.Plugins))
	for i, p := range c.Plugins {
		if p.Tool == "" || p.Plugin == "" || p.Version == "" {
			return fmt.Errorf("plugin[%d]: tool, plugin and version are all required", i)
		}
		if seen[p.Tool] {
			return fmt.Errorf("plugin[%d]: duplicate tool %q", i, p.Tool)
		}
		seen[p.Tool] = true
	}
	return nil
}

// ValidateUpload checks that the destination is fully configured for uploads.
func (c *Config) ValidateUpload(env Env) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if c.S3.Endpoint == "" {
		return fmt.Errorf("S3 endpoint is required for upload (set [s3].endpoint or S3_ENDPOINT)")
	}
	if env.AccessKeyID == "" || env.SecretAccessKey == "" {
		return fmt.Errorf("AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are required for upload")
	}
	return nil
}

// Select returns the plugins whose tool matches one of tools; an empty tools
// slice selects all. It returns an error naming any requested tool that is
// not configured.
func (c *Config) Select(tools []string) ([]Plugin, error) {
	if len(tools) == 0 {
		if err := c.Validate(); err != nil {
			return nil, err
		}
		return c.Plugins, nil
	}
	known := make(map[string]Plugin, len(c.Plugins))
	for _, p := range c.Plugins {
		known[p.Tool] = p
	}
	var (
		out     []Plugin
		unknown []string
	)
	for _, t := range tools {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if p, ok := known[t]; ok {
			out = append(out, p)
		} else {
			unknown = append(unknown, t)
		}
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("unknown tool(s): %s (configured: %s)",
			strings.Join(unknown, ", "), c.toolNames())
	}
	return out, nil
}

func (c *Config) toolNames() string {
	names := make([]string, 0, len(c.Plugins))
	for _, p := range c.Plugins {
		names = append(names, p.Tool)
	}
	return strings.Join(names, ", ")
}

// LoadDotEnv loads KEY=VALUE lines from path into the process environment
// without overriding variables that are already set. An empty or missing path
// is a no-op. Quotes around values are stripped; blank lines and # comments
// are skipped.
func LoadDotEnv(path string) error {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read env file %s: %w", path, err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return fmt.Errorf("set %s: %w", key, err)
			}
		}
	}
	return nil
}
