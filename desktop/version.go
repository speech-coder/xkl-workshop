package main

import (
	"fmt"
	"runtime"

	"github.com/speech-coder/xkl-workshop/api/brand"
)

// version is stamped at build time from the release's tag:
//
//	go build -ldflags "-X main.version=v0.1.0-alpha.1"
//
// A build with no stamp says "dev".
var version = "dev"

// versionLine is what -version prints: one line, the product, the version and what it runs on.
func versionLine() string {
	return fmt.Sprintf("%s %s (%s/%s)", brand.AppName, version, runtime.GOOS, runtime.GOARCH)
}
