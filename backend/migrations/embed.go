package migrations

import "embed"

// FS holds all immutable, versioned SQL migration files embedded at build time.
//
//go:embed *.up.sql
var FS embed.FS
