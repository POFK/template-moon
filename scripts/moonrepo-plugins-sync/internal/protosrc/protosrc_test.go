package protosrc

import (
	"os"
	"path/filepath"
	"testing"
)

const fixtureConfig = `
fn main() {
    if !tools.contains_key("go") && is_tool_allowed("go") {
        tools.insert(
            Id::raw("go"),
            find_debug_locator_with_fallback("go_tool", "0.17.0"),
        );
    }
    for id in ["java", "jdk"] {
        if !tools.contains_key(id) && is_tool_allowed(id) {
            tools.insert(
                Id::raw(id),
                find_debug_locator_with_fallback("java_tool", "0.2.0"),
            );
        }
    }
    if !backends.contains_key("asdf") && is_backend_allowed("asdf") {
        backends.insert(
            Id::raw("asdf"),
            find_debug_locator_with_fallback("asdf_backend", "0.4.0"),
        );
    }
}
`

func writeFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	core := filepath.Join(root, "crates", "core", "src")
	if err := os.MkdirAll(core, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(core, "config.rs"), []byte(fixtureConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(root, "crates", "core")
	if err := os.WriteFile(filepath.Join(pkg, "Cargo.toml"), []byte("[package]\nversion = \"9.9.9\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestParse(t *testing.T) {
	root := writeFixture(t)
	set, err := Parse(root, "0.64.0", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if set.Version != "0.64.0" || set.CrateVersion != "9.9.9" {
		t.Errorf("versions = %q / %q", set.Version, set.CrateVersion)
	}
	if len(set.Tools) != 2 || set.Tools[0].Tool != "go" || set.Tools[0].Plugin != "go_tool" || set.Tools[0].Version != "0.17.0" {
		t.Errorf("tools = %+v", set.Tools)
	}
	if len(set.Tools) < 2 || set.Tools[1].Plugin != "java_tool" || set.Tools[1].Tool != "" || set.Tools[1].Version != "0.2.0" {
		t.Errorf("var-id tool = %+v", set.Tools)
	}
	if want := "https://github.com/moonrepo/plugins/releases/download/go_tool-v0.17.0/go_tool.wasm"; set.Tools[0].URL != want {
		t.Errorf("url = %q", set.Tools[0].URL)
	}
	if want := "registry://ghcr.io/moonrepo/go_tool:0.17.0"; set.Tools[0].OCI != want {
		t.Errorf("oci = %q", set.Tools[0].OCI)
	}
	if len(set.Backends) != 1 || set.Backends[0].Tool != "asdf" {
		t.Errorf("backends = %+v", set.Backends)
	}
}

func TestParsePatternDrift(t *testing.T) {
	root := t.TempDir()
	core := filepath.Join(root, "crates", "core", "src")
	if err := os.MkdirAll(core, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(core, "config.rs"), []byte("// locators renamed upstream\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(root, "0.64.0", "", ""); err == nil {
		t.Error("expected error on pattern drift")
	}
}
