// Package web contiene la interfaz.
package web

import "embed"

//go:embed index.html style.css app.js
var FS embed.FS
