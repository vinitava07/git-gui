package main

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var baseVersion string

func appVersion() string {
	return strings.TrimSpace(baseVersion)
}
