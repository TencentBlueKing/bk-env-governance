package iam

import "embed"

//go:embed migrate/*.up.json
var migrationFS embed.FS
