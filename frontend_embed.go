package main

import (
	"embed"
	"io/fs"
)

//go:embed all:frontend
var frontendAssets embed.FS

//go:embed build/windows/icon.ico
var appIconBytes []byte

func embeddedFrontendFS() (fs.FS, error) {
	return fs.Sub(frontendAssets, "frontend")
}
