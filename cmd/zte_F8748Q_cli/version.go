package main

import "runtime/debug"

var version string // set when building a release

func appVersion() string {
	if version != "" {
		return version
	}
	// Set by "go install ...@version".
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "unknown"
}
