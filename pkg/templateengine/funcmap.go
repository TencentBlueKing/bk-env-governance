package templateengine

import (
	"text/template"

	"github.com/go-sprout/sprout/sprigin"
)

var blockedTemplateFuncs = []string{
	"env",
	"expandEnv",
	"expandenv",
	"getHostByName",
}

// SafeFuncMap returns the template functions that may be exposed to user-controlled templates.
// It removes functions that can read process environment variables or trigger external name resolution.
func SafeFuncMap() template.FuncMap {
	funcMap := sprigin.FuncMap()
	for _, name := range blockedTemplateFuncs {
		delete(funcMap, name)
	}
	return funcMap
}
