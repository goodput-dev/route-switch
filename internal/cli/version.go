package cli

import "runtime/debug"

// version is set at build time with
// -ldflags "-X github.com/goodput-dev/route-switch/internal/cli.version=v0.1.0".
// When it is not set (go install, go build), the module version from the
// build info is used instead.
var version = ""

func resolveVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "dev"
}

func init() {
	rootCmd.Version = resolveVersion()
}
