package main

import (
	"encoding/json"
	"os"
	"runtime"
)

// Set together by the controlled release builder. Ordinary builds make no clean-tree claim.
var (
	buildVersion = "dev"
	buildCommit  = "unknown"
	buildTime    = "unknown"
)

func printVersion() {
	controlled := buildCommit != "unknown"
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{
		"version": buildVersion, "commit": buildCommit, "timestamp": buildTime,
		"target": runtime.GOOS + "-" + runtime.GOARCH, "clean": controlled, "preview": controlled,
	}); err != nil {
		cliFailure("cannot write version", 1)
	}
}
