package cli

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/spf13/cobra"

	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/config"
	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/protosrc"
)

// urlVersionRe pulls plugin name + version out of a .prototools mirror URL
// such as .../go_tool-v0.17.0/go_tool.wasm.
var urlVersionRe = regexp.MustCompile(`([^/]+)-v([0-9][0-9.]*)/[^/]+\.wasm$`)

func newCheckCmd() *cobra.Command {
	var (
		source     string
		version    string
		prototools string
	)
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Verify config.toml and .prototools match the proto source plugin set",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if source == "" {
				cmd.Usage()
				return errors.New("--source is required")
			}
			set, err := protosrc.Parse(source, version, "", "")
			if err != nil {
				return err
			}
			cfg, err := config.Load(flagConfig)
			if err != nil {
				return err
			}
			byPlugin := map[string]protosrc.Entry{}
			for _, e := range append(append([]protosrc.Entry{}, set.Tools...), set.Backends...) {
				byPlugin[e.Plugin] = e
			}
			allowed := map[string]bool{}
			for _, t := range cfg.Check.AllowOverride {
				allowed[t] = true
			}
			var issues []string
			if cfg.ProtoVersion != "" && version != "" && cfg.ProtoVersion != version {
				issues = append(issues, fmt.Sprintf("proto_version: config=%s source=%s", cfg.ProtoVersion, version))
			}
			for _, p := range cfg.Plugins {
				if allowed[p.Tool] {
					continue
				}
				e, ok := byPlugin[p.Plugin]
				if !ok {
					issues = append(issues, fmt.Sprintf("config plugin %s missing from proto table", p.Plugin))
					continue
				}
				if e.Version != p.Version {
					issues = append(issues, fmt.Sprintf("%s: config=%s proto=%s", p.Tool, p.Version, e.Version))
				}
			}
			if prototools != "" {
				issues = append(issues, checkPrototools(prototools, byPlugin, allowed)...)
			}
			if len(issues) > 0 {
				return fmt.Errorf("plugin set drift:\n  - %s", strings.Join(issues, "\n  - "))
			}
			fmt.Printf("plugin set ok: %d tools, %d backends (proto %s)\n", len(set.Tools), len(set.Backends), set.Version)
			return nil
		},
	}
	cmd.Flags().StringVar(&source, "source", "", "path to an extracted proto source tree (required)")
	cmd.Flags().StringVar(&version, "version", "", "authoritative proto version")
	cmd.Flags().StringVar(&prototools, "prototools", ".prototools", "path to .prototools (empty skips)")
	return cmd
}

// checkPrototools compares [plugins.tools] mirror URLs against the parsed set.
func checkPrototools(path string, byPlugin map[string]protosrc.Entry, allowed map[string]bool) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("read %s: %v", path, err)}
	}
	var parsed struct {
		Plugins struct {
			Tools map[string]string `toml:"tools"`
		} `toml:"plugins"`
	}
	if _, err := toml.Decode(string(data), &parsed); err != nil {
		return []string{fmt.Sprintf("parse %s: %v", path, err)}
	}
	var issues []string
	for tool, url := range parsed.Plugins.Tools {
		if allowed[tool] {
			continue
		}
		m := urlVersionRe.FindStringSubmatch(url)
		if m == nil {
			issues = append(issues, fmt.Sprintf("%s: url %s does not match <plugin>-v<version>/<file>.wasm", tool, url))
			continue
		}
		e, ok := byPlugin[m[1]]
		if !ok {
			issues = append(issues, fmt.Sprintf("%s: plugin %s missing from proto table", tool, m[1]))
			continue
		}
		if e.Version != m[2] {
			issues = append(issues, fmt.Sprintf("%s: .prototools=%s proto=%s", tool, m[2], e.Version))
		}
	}
	return issues
}
