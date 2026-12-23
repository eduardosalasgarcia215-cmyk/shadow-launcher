// Package catalog incrusta el catálogo de optimización por defecto.
package catalog

import _ "embed"

//go:embed catalog.json
var Default []byte
