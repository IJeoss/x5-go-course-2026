package usersdb

import "embed"

//go:embed migrations/*.sql
var MigrationsFS embed.FS
