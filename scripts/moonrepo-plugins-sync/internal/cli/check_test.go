package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/protosrc"
)

func writePrototools(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".prototools")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckPrototoolsFixBlock(t *testing.T) {
	path := writePrototools(t, `[plugins.tools]
go = "https://mirror.example/gh/moonrepo/plugins/releases/download/go_tool-v0.9.9/go_tool.wasm"
bun = "https://mirror.example/gh/moonrepo/plugins/releases/download/bun_tool-v0.17.1/bun_tool.wasm"
`)
	byPlugin := map[string]protosrc.Entry{
		"go_tool":  {Plugin: "go_tool", Version: "0.17.0"},
		"bun_tool": {Plugin: "bun_tool", Version: "0.17.0"},
	}
	override := map[string]string{"bun": "0.17.1"}
	issues, fixes := checkPrototools(path, byPlugin, override)
	if len(issues) != 1 || issues[0] != "go: .prototools=0.9.9 proto=0.17.0" {
		t.Errorf("issues = %v", issues)
	}
	wantBun := `bun = "https://mirror.example/gh/moonrepo/plugins/releases/download/bun_tool-v0.17.1/bun_tool.wasm"`
	wantGo := `go = "https://mirror.example/gh/moonrepo/plugins/releases/download/go_tool-v0.17.0/go_tool.wasm"`
	if len(fixes) != 2 || fixes[0] != wantBun || fixes[1] != wantGo {
		t.Errorf("fixes = %v", fixes)
	}
}

func TestCheckPrototoolsOverrideDrift(t *testing.T) {
	path := writePrototools(t, `[plugins.tools]
bun = "https://mirror.example/gh/moonrepo/plugins/releases/download/bun_tool-v0.16.1/bun_tool.wasm"
`)
	byPlugin := map[string]protosrc.Entry{
		"bun_tool": {Plugin: "bun_tool", Version: "0.17.0"},
	}
	override := map[string]string{"bun": "0.17.1"}
	issues, fixes := checkPrototools(path, byPlugin, override)
	if len(issues) != 1 || issues[0] != "bun: .prototools=0.16.1 expected=0.17.1" {
		t.Errorf("issues = %v", issues)
	}
	wantBun := `bun = "https://mirror.example/gh/moonrepo/plugins/releases/download/bun_tool-v0.17.1/bun_tool.wasm"`
	if len(fixes) != 1 || fixes[0] != wantBun {
		t.Errorf("fixes = %v", fixes)
	}
}
