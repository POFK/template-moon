// Command moonrepo-plugins-sync mirrors proto tool plugins (.wasm) to an
// S3-compatible bucket for air-gapped CI. See internal/cli for usage.
package main

import (
	"fmt"
	"os"

	"github.com/POFK/template-moon/scripts/moonrepo-plugins-sync/internal/cli"
)

func main() {
	if err := cli.NewRoot().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
