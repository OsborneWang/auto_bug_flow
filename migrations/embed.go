// Package migrations embeds the SQL schema migrations for BugFlow.
package migrations

import "embed"

// FS contains all numbered migration SQL files.
//
//go:embed *.sql
var FS embed.FS
