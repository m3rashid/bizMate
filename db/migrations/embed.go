// Package migrations embeds the goose migration files so the migrate command
// (and the Kubernetes migration Job) can run without the repository on disk.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
