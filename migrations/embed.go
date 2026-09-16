// Package migrations embeds the SQL schema applied at startup.
package migrations

import _ "embed"

// InitialSchema contains the initial, idempotent database schema.
//
//go:embed 000001_init.sql
var InitialSchema string
