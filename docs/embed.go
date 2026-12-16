package docs

import "embed"

// FS embeds all single-source Markdown documentation files in docs/ at build time.
//
//go:embed *.md
var FS embed.FS
