package cli

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/spf13/cobra"

	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/config"
	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/protosrc"
)

// urlVersionRe pulls plugin name + version out of a .prototools mirror URL
// such as .../go_tool-v0.17.0/go_tool.wasm.
var urlVersionRe = regexp.MustCompile(`([^/]+)-v([0-9][0-9.]*)/[^/]+\.wasm$`)

// versionRe rewrites the -v<version> segment of a plugin download URL.
var versionRe = regexp.MustCompile(`-v[0-9][0-9.]*`)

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
			override := cfg.Check.AllowOverride
			var issues []string
			if cfg.ProtoVersion != "" && version != "" && cfg.ProtoVersion != version {
				issues = append(issues, fmt.Sprintf("proto_version: config=%s source=%s", cfg.ProtoVersion, version))
			}
			for _, p := range cfg.Plugins {
				if expected, over := override[p.Tool]; over {
					if p.Version != expected {
						issues = append(issues, fmt.Sprintf("%s: config=%s expected=%s", p.Tool, p.Version, expected))
					}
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
			var fixes []string
			if prototools != "" {
				var ptIssues []string
				ptIssues, fixes = checkPrototools(prototools, byPlugin, override)
				issues = append(issues, ptIssues...)
			}
			if len(issues) > 0 {
				if len(fixes) > 0 {
					fmt.Println("\ncorrected [plugins.tools] for .prototools:")
					fmt.Println("[plugins.tools]")
					for _, f := range fixes {
						fmt.Println(f)
					}
				}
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

// checkPrototools compares [plugins.tools] mirror URLs against the parsed
// set. It returns drift issues plus corrected `tool = "url"` lines for the
// checkPrototools compares [plugins.tools] mirror URLs against the parsed
// set. It returns drift issues plus corrected `tool = "url"` lines for the
// fix block: allow-override tools are compared against their expected
// version and every mirror base is preserved verbatim.
func checkPrototools(path string, byPlugin map[string]protosrc.Entry, override map[string]string) ([]string, []string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return []string{fmt.Sprintf("read %s: %v", path, err)}, nil
	}
	var parsed struct {
		Plugins struct {
			Tools map[string]string `toml:"tools"`
		} `toml:"plugins"`
	}
	if _, err := toml.Decode(string(data), &parsed); err != nil {
		return []string{fmt.Sprintf("parse %s: %v", path, err)}, nil
	}
	var issues, fixes []string
	tools := make([]string, 0, len(parsed.Plugins.Tools))
	for tool := range parsed.Plugins.Tools {
		tools = append(tools, tool)
	}
	sort.Strings(tools)
	for _, tool := range tools {
		url := parsed.Plugins.Tools[tool]
		m := urlVersionRe.FindStringSubmatch(url)
		if m == nil {
			issues = append(issues, fmt.Sprintf("%s: url %s does not match <plugin>-v<version>/<file>.wasm", tool, url))
			fixes = append(fixes, fmt.Sprintf("%s = %q", tool, url))
			continue
		}
		if expected, over := override[tool]; over {
			if m[2] != expected {
				issues = append(issues, fmt.Sprintf("%s: .prototools=%s expected=%s", tool, m[2], expected))
			}
			fixes = append(fixes, fmt.Sprintf("%s = %q", tool, versionRe.ReplaceAllString(url, "-v"+expected)))
			continue
		}
		e, ok := byPlugin[m[1]]
		if !ok {
			issues = append(issues, fmt.Sprintf("%s: plugin %s missing from proto table", tool, m[1]))
			fixes = append(fixes, fmt.Sprintf("%s = %q", tool, url))
			continue
		}
		if e.Version != m[2] {
			issues = append(issues, fmt.Sprintf("%s: .prototools=%s proto=%s", tool, m[2], e.Version))
		}
		fixes = append(fixes, fmt.Sprintf("%s = %q", tool, versionRe.ReplaceAllString(url, "-v"+e.Version)))
	}
	return issues, fixes
}
