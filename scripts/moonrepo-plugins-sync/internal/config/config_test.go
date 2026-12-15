package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	cfg := Defaults()
	if cfg.ProtoVersion != "0.64.0" {
		t.Errorf("ProtoVersion = %q, want 0.64.0", cfg.ProtoVersion)
	}
	if cfg.S3.Bucket != "moon-ci-env" || cfg.S3.Prefix != "moonrepo-plugins" {
		t.Errorf("S3 defaults = %+v", cfg.S3)
	}
	if len(cfg.Plugins) != 5 {
		t.Errorf("len(Plugins) = %d, want 5", len(cfg.Plugins))
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate on defaults: %v", err)
	}
}

func TestLoadMergesFileOverDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	content := `
proto_version = "9.9.9"

[s3]
endpoint = "https://s3.example"
bucket   = "mybucket"

[[plugin]]
tool    = "python"
plugin  = "python_tool"
version = "1.2.3"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProtoVersion != "9.9.9" {
		t.Errorf("ProtoVersion = %q, want 9.9.9", cfg.ProtoVersion)
	}
	if cfg.S3.Endpoint != "https://s3.example" || cfg.S3.Bucket != "mybucket" {
		t.Errorf("S3 = %+v", cfg.S3)
	}
	if cfg.S3.Prefix != "moonrepo-plugins" {
		t.Errorf("Prefix should keep default, got %q", cfg.S3.Prefix)
	}
	if len(cfg.Plugins) != 1 || cfg.Plugins[0].Tool != "python" {
		t.Errorf("Plugins should be replaced by config, got %+v", cfg.Plugins)
	}
}

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "absent.toml"))
	if err != nil {
		t.Fatalf("Load on missing file should not error: %v", err)
	}
	if len(cfg.Plugins) != 5 {
		t.Errorf("len(Plugins) = %d, want 5 (defaults)", len(cfg.Plugins))
	}
}

func TestEnvOverridesS3(t *testing.T) {
	t.Setenv("S3_ENDPOINT", "https://env-s3")
	t.Setenv("S3_BUCKET", "envbucket")
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.S3.Endpoint != "https://env-s3" || cfg.S3.Bucket != "envbucket" {
		t.Errorf("env override failed: %+v", cfg.S3)
	}
	if cfg.S3.Prefix != "moonrepo-plugins" {
		t.Errorf("Prefix should keep default, got %q", cfg.S3.Prefix)
	}
}

func TestSelect(t *testing.T) {
	cfg := Defaults()

	sel, err := cfg.Select([]string{"python", "go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(sel) != 2 {
		t.Errorf("Select returned %d plugins, want 2", len(sel))
	}

	if _, err := cfg.Select([]string{"java"}); err == nil || !strings.Contains(err.Error(), "java") {
		t.Errorf("Select with unknown tool should error naming it, got err=%v", err)
	}
	all, err := cfg.Select(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 5 {
		t.Errorf("Select(nil) should return all 5, got %d", len(all))
	}
}

func TestValidateRejectsDuplicates(t *testing.T) {
	cfg := Defaults()
	cfg.Plugins = append(cfg.Plugins, Plugin{Tool: "go", Plugin: "go_tool", Version: "9.9.9"})
	if err := cfg.Validate(); err == nil {
		t.Error("Validate should reject duplicate tools")
	}
}

func TestValidateUploadRequiresEndpointAndKeys(t *testing.T) {
	cfg := Defaults()
	if err := cfg.ValidateUpload(Env{}); err == nil {
		t.Error("ValidateUpload should fail without endpoint and keys")
	}
	cfg.S3.Endpoint = "https://s3.example"
	if err := cfg.ValidateUpload(Env{}); err == nil {
		t.Error("ValidateUpload should fail without keys")
	}
	if err := cfg.ValidateUpload(Env{AccessKeyID: "ak", SecretAccessKey: "sk"}); err != nil {
		t.Errorf("ValidateUpload should pass with endpoint + keys: %v", err)
	}
}
func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := "# comment\nAWS_ACCESS_KEY_ID=file-key\nAWS_SECRET_ACCESS_KEY=\"quoted\"\nEMPTY_VAL=\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	// An existing environment variable wins over the file.
	t.Setenv("AWS_ACCESS_KEY_ID", "preset")
	// Ensure the secret is absent so the file can set it.
	if old, ok := os.LookupEnv("AWS_SECRET_ACCESS_KEY"); ok {
		t.Cleanup(func() { _ = os.Setenv("AWS_SECRET_ACCESS_KEY", old) })
		_ = os.Unsetenv("AWS_SECRET_ACCESS_KEY")
	} else {
		t.Cleanup(func() { _ = os.Unsetenv("AWS_SECRET_ACCESS_KEY") })
	}
	t.Cleanup(func() { _ = os.Unsetenv("EMPTY_VAL") })

	if err := LoadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("AWS_ACCESS_KEY_ID"); got != "preset" {
		t.Errorf("existing var overridden: %q", got)
	}
	if got := os.Getenv("AWS_SECRET_ACCESS_KEY"); got != "quoted" {
		t.Errorf("quotes not stripped / not set: %q", got)
	}
	if v, ok := os.LookupEnv("EMPTY_VAL"); !ok || v != "" {
		t.Errorf("EMPTY_VAL should be set to empty, got %q ok=%v", v, ok)
	}
}

func TestLoadDotEnvNoop(t *testing.T) {
	if err := LoadDotEnv(""); err != nil {
		t.Errorf("empty path should be a no-op: %v", err)
	}
	if err := LoadDotEnv(filepath.Join(t.TempDir(), "absent.env")); err != nil {
		t.Errorf("missing file should be a no-op: %v", err)
	}
}
