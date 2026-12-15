package cli

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/spf13/cobra"

	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/protosrc"
)

func newUrlsParseCmd() *cobra.Command {
	var (
		source  string
		version string
		base    string
		ociHost string
		out     string
	)
	cmd := &cobra.Command{
		Use:   "urls-parse",
		Short: "Parse proto's built-in plugin locator table from a source tree into JSON",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if source == "" {
				cmd.Usage()
				return errors.New("--source is required")
			}
			set, err := protosrc.Parse(source, version, base, ociHost)
			if err != nil {
				return err
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if out != "" {
				f, err := os.Create(out)
				if err != nil {
					return err
				}
				defer f.Close()
				enc = json.NewEncoder(f)
				enc.SetIndent("", "  ")
			}
			return enc.Encode(set)
		},
	}
	cmd.Flags().StringVar(&source, "source", "", "path to an extracted proto source tree (required)")
	cmd.Flags().StringVar(&version, "version", "", "authoritative proto version (defaults to empty)")
	cmd.Flags().StringVar(&base, "source-base", "", "download URL base override")
	cmd.Flags().StringVar(&ociHost, "oci-host", "", "OCI host override")
	cmd.Flags().StringVar(&out, "out", "", "write JSON to file instead of stdout")
	return cmd
}
