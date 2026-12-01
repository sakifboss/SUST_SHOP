// Package migrations embeds the SQL migration files so the binaries can
// apply them without needing the files on disk.
package migrations

import "embed"

// FS holds every *.sql migration in this directory (goose format).
//
//go:embed *.sql
var FS embed.FS
