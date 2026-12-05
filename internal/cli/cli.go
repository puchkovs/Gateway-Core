// Package cli implements the offline operator commands.
package cli

import (
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/puchkovs/gateway-core/internal/config"
)

var Version = "development"

const help = `Gateway Core (F3 development)
Usage:
  gatewaycore version
  gatewaycore config validate --config PATH
  gatewaycore help
  gatewaycore --help
GC_CONFIG supplies the config path when --config is absent.
Validation is offline; execution readiness and secret resolution are not checked.
`

func Run(args []string, getenv func(string) string, out, stderr io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "help" || args[0] == "--help")) {
		fmt.Fprint(out, help)
		return 0
	}
	if len(args) == 1 && args[0] == "version" {
		revision := "unknown"
		dirty := "unknown"
		if b, ok := debug.ReadBuildInfo(); ok {
			for _, s := range b.Settings {
				if s.Key == "vcs.revision" {
					revision = s.Value
				}
				if s.Key == "vcs.modified" {
					dirty = s.Value
				}
			}
		}
		fmt.Fprintf(out, "gatewaycore %s config_schema=%d go=%s revision=%s modified=%s\n", Version, config.SchemaVersion, runtime.Version(), revision, dirty)
		return 0
	}
	if len(args) >= 2 && args[0] == "config" && args[1] == "validate" {
		path := ""
		explicit := false
		for i := 2; i < len(args); i++ {
			a := args[i]
			if explicit {
				fmt.Fprintln(stderr, "configuration: invalid_arguments")
				return 2
			}
			if a == "--config" {
				i++
				if i >= len(args) {
					fmt.Fprintln(stderr, "configuration: missing_path")
					return 2
				}
				path = args[i]
				explicit = true
			} else if strings.HasPrefix(a, "--config=") {
				path = strings.TrimPrefix(a, "--config=")
				explicit = true
			} else {
				fmt.Fprintln(stderr, "configuration: invalid_arguments")
				return 2
			}
		}
		if !explicit {
			path = getenv("GC_CONFIG")
		}
		if path == "" {
			fmt.Fprintln(stderr, "configuration: missing_path")
			return 2
		}
		if _, err := config.Load(path); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		fmt.Fprintln(out, "configuration valid (offline configuration; runtime connectivity and secrets unchecked)")
		return 0
	}
	fmt.Fprintln(stderr, "unknown command; use gatewaycore help")
	return 2
}
