// Package web embeds the single-page frontend into the binary.
package web

import _ "embed"

//go:embed index.html
var Page []byte

//go:embed sw.js
var SW []byte

//go:embed manifest.webmanifest
var Manifest []byte

//go:embed icon-192.svg
var Icon []byte
