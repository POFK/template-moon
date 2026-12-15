// Package cli implements the moonrepo-plugins-sync command-line interface.
package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/checksum"
	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/config"
	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/fetch"
	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/s3store"
)

const defaultTimeout = 5 * time.Minute

// configTemplate is the config.toml written by the init command; it is also
// the shipped config.toml (keep both in sync).
const configTemplate = `# moonrepo-plugins-sync configuration
#
# Plugin versions mirror the set built into proto 0.64.0 (see README). The
# sha256 values are the authoritative digests of the released .wasm files —
# the upstream .sha256 sidecars are systematically stale and must not be used.
#
# Secrets (AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY) are read from the
# environment only and are never stored in this file.

proto_version = "0.64.0"

[s3]
# Endpoint may also be set via S3_ENDPOINT; required for upload.
endpoint = ""
bucket   = "moon-ci-env"
prefix   = "moonrepo-plugins"

[source]
base = "https://github.com/moonrepo/plugins/releases/download"

[[plugin]]
tool    = "go"
plugin  = "go_tool"
version = "0.17.0"
sha256  = "49cda718ddfd11ec287e1de8cf7a3ed967de6f004d13d71828aa2e280cd0c735"

[[plugin]]
tool    = "node"
plugin  = "node_tool"
version = "0.18.0"
sha256  = "8679eb75e64245fbbe5c8aae1e899957bfef2640a8af4889a4b075c34a51ff40"

[[plugin]]
tool    = "python"
plugin  = "python_tool"
version = "0.16.0"
sha256  = "376afe1fbdfe71d974624d294bdba7b2876ff5b4f83e4ce4198f4563b0f16b4b"

[[plugin]]
tool    = "rust"
plugin  = "rust_tool"
version = "0.14.0"
sha256  = "b1245b836eec3d7f5d227005d4d13a5fe8aedcc54a541fad3bb101f7ccdf5868"

[[plugin]]
tool    = "moon"
plugin  = "moon_tool"
version = "0.5.0"
sha256  = "05469ea30d91e3fc50854108632ee0c573ff84195f5a4b2e9329261f83f2205d"
`

// Global flag state (bound in NewRoot).
var (
	flagConfig  string
	flagEnvFile string
	flagTimeout time.Duration
	flagTools   []string
	flagDryRun  bool
	flagCache   string
	flagS3      bool
)

// NewRoot builds the root command with all subcommands.
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "moonrepo-plugins-sync",
		Short: "Mirror proto tool plugins (.wasm) to an S3 bucket for air-gapped CI",
		Long: `moonrepo-plugins-sync downloads the proto tool plugins (.wasm) that proto
loads through OCI registry:// locators (which url-rewrites cannot intercept),
verifies them, and mirrors them to an S3 bucket so air-gapped CI can load them
through [plugins.tools] https:// locators — the only locator form that
url-rewrites and offline mode honour.

Plugin versions default to the set built into proto 0.64.0; override them in
the config file. Secrets (AWS keys) come from the environment only.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&flagConfig, "config", "config.toml", "config file path (built-in defaults are used if it does not exist)")
	root.PersistentFlags().DurationVar(&flagTimeout, "timeout", defaultTimeout, "overall operation timeout")
	root.PersistentFlags().StringVar(&flagEnvFile, "env-file", "", "path to a .env file (default: auto-detect ./.env, then the config file's directory)")
	root.AddCommand(
		newInitCmd(),
		newListCmd(),
		newValidateCmd(),
		newDownloadCmd(),
		newUploadCmd(),
		newChecksumCmd(),
		newSyncCmd(),
		newUrlsParseCmd(),
		newCheckCmd(),
	)
	return root
}

// result is one prepared plugin artifact (bytes retained for upload).
type result struct {
	plugin config.Plugin
	data   []byte
	sha256 string
	size   int
	path   string // empty when not written to a cache dir
}

// run loads config + env, applies the timeout, and invokes fn.
func run(fn func(ctx context.Context, cfg *config.Config, env config.Env) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), flagTimeout)
	defer cancel()
	cfg, err := config.Load(flagConfig)
	if err != nil {
		return err
	}
	if err := config.LoadDotEnv(resolveEnvFile()); err != nil {
		return err
	}
	return fn(ctx, cfg, config.LoadEnv())
}

// resolveEnvFile determines which .env file to load: the explicit --env-file,
// else the nearest .env walking up from the working directory, else .env next
// to the config file.
func resolveEnvFile() string {
	if flagEnvFile != "" {
		return flagEnvFile
	}
	if dir, err := os.Getwd(); err == nil {
		for {
			candidate := filepath.Join(dir, ".env")
			if _, err := os.Stat(candidate); err == nil {
				return candidate
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	candidate := filepath.Join(filepath.Dir(flagConfig), ".env")
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	return ""
}

// selectPlugins resolves the --tool filter against the configured plugins.
func selectPlugins(cfg *config.Config) ([]config.Plugin, error) {
	return cfg.Select(flagTools)
}

// urlStore builds a store purely for URL formatting (no credentials needed).
func urlStore(cfg *config.Config) *s3store.Store {
	return s3store.New(cfg.S3.Endpoint, cfg.S3.Bucket, cfg.S3.Prefix, "", "", "")
}

// prepare fetches every plugin, verifies it against the configured sha256
// (when present), and optionally writes it into cacheDir.
func prepare(ctx context.Context, cfg *config.Config, plugins []config.Plugin, cacheDir string) ([]result, error) {
	f := fetch.New(cfg.Source.Base)
	out := make([]result, 0, len(plugins))
	for _, p := range plugins {
		fmt.Fprintf(os.Stderr, "downloading %s v%s from %s ...\n", p.Tool, p.Version, cfg.Source.Base)
		data, err := f.Download(ctx, p.Plugin, p.Version)
		if err != nil {
			return nil, err
		}
		digest := checksum.Hex(data)
		if p.SHA256 != "" && digest != strings.ToLower(p.SHA256) {
			return nil, fmt.Errorf("%s v%s: sha256 mismatch (config %s, downloaded %s); upstream release changed or mirror corrupted",
				p.Tool, p.Version, p.SHA256, digest)
		}
		res := result{plugin: p, data: data, sha256: digest, size: len(data)}
		if cacheDir != "" {
			if err := os.MkdirAll(cacheDir, 0o755); err != nil {
				return nil, fmt.Errorf("create cache dir: %w", err)
			}
			path := filepath.Join(cacheDir, fmt.Sprintf("%s-v%s.wasm", p.Plugin, p.Version))
			if err := os.WriteFile(path, data, 0o644); err != nil {
				return nil, fmt.Errorf("write %s: %w", path, err)
			}
			res.path = path
		}
		out = append(out, res)
	}
	return out, nil
}

// uploadAll uploads each result to S3 with read-back verification.
func uploadAll(ctx context.Context, cmd *cobra.Command, cfg *config.Config, env config.Env, results []result) error {
	store := s3store.New(cfg.S3.Endpoint, cfg.S3.Bucket, cfg.S3.Prefix, env.Region, env.AccessKeyID, env.SecretAccessKey)
	for _, r := range results {
		key := store.ObjectKey(r.plugin.Plugin, r.plugin.Version)
		fmt.Fprintf(cmd.OutOrStdout(), "uploading %s v%s -> %s\n", r.plugin.Tool, r.plugin.Version, key)
		if err := store.Put(ctx, key, r.data); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "  ok %s\n", store.PublicURL(r.plugin.Plugin, r.plugin.Version))
	}
	return nil
}

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Write a default config.toml",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if _, err := os.Stat(flagConfig); err == nil {
				return fmt.Errorf("%s already exists (refusing to overwrite); remove it first", flagConfig)
			}
			if err := os.WriteFile(flagConfig, []byte(configTemplate), 0o644); err != nil {
				return fmt.Errorf("write %s: %w", flagConfig, err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", flagConfig)
			return nil
		},
	}
}

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List configured plugins, versions and target URLs",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(func(_ context.Context, cfg *config.Config, _ config.Env) error {
				plugins, err := selectPlugins(cfg)
				if err != nil {
					return err
				}
				store := urlStore(cfg)
				w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
				fmt.Fprintln(w, "TOOL\tPLUGIN\tVERSION\tSHA256\tS3 URL")
				for _, p := range plugins {
					sha := p.SHA256
					if sha == "" {
						sha = "-"
					} else if len(sha) > 12 {
						sha = sha[:12] + "…"
					}
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", p.Tool, p.Plugin, p.Version, sha,
						store.PublicURL(p.Plugin, p.Version))
				}
				return w.Flush()
			})
		},
	}
}

func newValidateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Check config and environment without network access",
		RunE: func(_ *cobra.Command, _ []string) error {
			return run(func(_ context.Context, cfg *config.Config, env config.Env) error {
				if err := cfg.Validate(); err != nil {
					return err
				}
				fmt.Println("config: OK")
				if cfg.S3.Endpoint == "" || env.AccessKeyID == "" || env.SecretAccessKey == "" {
					fmt.Println("upload: not ready (set the S3 endpoint + AWS keys to enable upload)")
					return nil
				}
				if err := cfg.ValidateUpload(env); err != nil {
					return err
				}
				fmt.Println("upload: ready")
				return nil
			})
		},
	}
}

func newDownloadCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "download",
		Short: "Download and verify plugin .wasm files",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(func(ctx context.Context, cfg *config.Config, _ config.Env) error {
				plugins, err := selectPlugins(cfg)
				if err != nil {
					return err
				}
				if flagDryRun {
					return printPlan(cmd, cfg, plugins, "download")
				}
				results, err := prepare(ctx, cfg, plugins, flagCache)
				if err != nil {
					return err
				}
				return printResults(cmd, results, flagCache != "")
			})
		},
	}
	bindCommon(cmd)
	cmd.Flags().StringVar(&flagCache, "cache-dir", "", "write verified .wasm files to this directory")
	return cmd
}

func newUploadCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "upload",
		Short: "Upload plugin .wasm files to S3 (with read-back verification)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(func(ctx context.Context, cfg *config.Config, env config.Env) error {
				if err := cfg.ValidateUpload(env); err != nil {
					return err
				}
				plugins, err := selectPlugins(cfg)
				if err != nil {
					return err
				}
				if flagDryRun {
					return printPlan(cmd, cfg, plugins, "upload")
				}
				results, err := prepare(ctx, cfg, plugins, "")
				if err != nil {
					return err
				}
				return uploadAll(ctx, cmd, cfg, env, results)
			})
		},
	}
	bindCommon(cmd)
	return cmd
}

func newChecksumCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "checksum",
		Short: "Compute plugin sha256 values; with --s3 verify the mirror matches",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(func(ctx context.Context, cfg *config.Config, env config.Env) error {
				plugins, err := selectPlugins(cfg)
				if err != nil {
					return err
				}
				if flagDryRun {
					return printPlan(cmd, cfg, plugins, "checksum")
				}
				if flagS3 {
					// Verify the S3 mirror against the authoritative config digest.
					// No upstream download: the config pins the sha256, so this is a
					// fast local-S3 check that never touches GitHub.
					store := s3store.New(cfg.S3.Endpoint, cfg.S3.Bucket, cfg.S3.Prefix, env.Region, env.AccessKeyID, env.SecretAccessKey)
					w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
					fmt.Fprintln(w, "TOOL\tVERSION\tSHA256\tS3")
					var problems []string
					for _, p := range plugins {
						fmt.Fprintf(os.Stderr, "checking %s v%s on S3 ...\n", p.Tool, p.Version)
						got, err := store.Get(ctx, store.ObjectKey(p.Plugin, p.Version))
						match := "ok"
						switch {
						case err != nil:
							match = "MISSING"
							problems = append(problems, fmt.Sprintf("%s: missing on S3", p.Tool))
						case checksum.Hex(got) != strings.ToLower(p.SHA256):
							match = "MISMATCH"
							problems = append(problems, fmt.Sprintf("%s: S3 content differs from config digest", p.Tool))
						}
						fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.Tool, p.Version, p.SHA256, match)
					}
					if err := w.Flush(); err != nil {
						return err
					}
					if len(problems) > 0 {
						return fmt.Errorf("checksum verification failed: %s", strings.Join(problems, "; "))
					}
					return nil
				}

				// No --s3: download from upstream and confirm the config digest
				// still matches the released artifact.
				results, err := prepare(ctx, cfg, plugins, "")
				if err != nil {
					return err
				}
				w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
				fmt.Fprintln(w, "TOOL\tVERSION\tSHA256\tBYTES")
				for _, r := range results {
					fmt.Fprintf(w, "%s\t%s\t%s\t%d\n", r.plugin.Tool, r.plugin.Version, r.sha256, r.size)
				}
				return w.Flush()
			})
		},
	}
	bindCommon(cmd)
	cmd.Flags().BoolVar(&flagS3, "s3", false, "verify the S3 mirror matches the configured sha256 (local check, no upstream download)")
	return cmd
}

func newSyncCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Download, verify and upload in one step",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(func(ctx context.Context, cfg *config.Config, env config.Env) error {
				if err := cfg.ValidateUpload(env); err != nil {
					return err
				}
				plugins, err := selectPlugins(cfg)
				if err != nil {
					return err
				}
				if flagDryRun {
					return printPlan(cmd, cfg, plugins, "sync")
				}
				results, err := prepare(ctx, cfg, plugins, flagCache)
				if err != nil {
					return err
				}
				return uploadAll(ctx, cmd, cfg, env, results)
			})
		},
	}
	bindCommon(cmd)
	cmd.Flags().StringVar(&flagCache, "cache-dir", "", "also write verified .wasm files to this directory")
	return cmd
}

// bindCommon registers the flags shared by the network commands.
func bindCommon(cmd *cobra.Command) {
	cmd.Flags().StringSliceVar(&flagTools, "tool", nil, "only process these tools (repeatable or comma-separated)")
	cmd.Flags().BoolVar(&flagDryRun, "dry-run", false, "print the plan without network access")
}

func printPlan(cmd *cobra.Command, cfg *config.Config, plugins []config.Plugin, action string) error {
	store := urlStore(cfg)
	fmt.Fprintf(cmd.OutOrStdout(), "[%s] proto %s, %d plugin(s), source %s\n",
		action, cfg.ProtoVersion, len(plugins), cfg.Source.Base)
	for _, p := range plugins {
		fmt.Fprintf(cmd.OutOrStdout(), "  %s %s -> %s\n", p.Tool, p.Version,
			store.PublicURL(p.Plugin, p.Version))
	}
	return nil
}

func printResults(cmd *cobra.Command, results []result, showPath bool) error {
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
	if showPath {
		fmt.Fprintln(w, "TOOL\tVERSION\tBYTES\tSHA256\tPATH")
	} else {
		fmt.Fprintln(w, "TOOL\tVERSION\tBYTES\tSHA256")
	}
	for _, r := range results {
		if showPath {
			fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\n", r.plugin.Tool, r.plugin.Version, r.size, r.sha256, r.path)
		} else {
			fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", r.plugin.Tool, r.plugin.Version, r.size, r.sha256)
		}
	}
	return w.Flush()
}
