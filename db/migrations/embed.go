// Package migrations embeds the goose files so the migrate command (and the k8s Job) run without the repository on disk.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
