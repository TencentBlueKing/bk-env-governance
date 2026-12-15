// Package naming provides shared identifier validation rules.
package naming

import (
	"fmt"
	"regexp"
)

// ComponentInstancePattern is the instance-name rule shared by all component entry points.
// Hyphens are forbidden so names remain valid Go-template / depgraph variable namespaces
// ({{ .mysql_k8s.host }}), matching docs/services/04-component-service.md CMP-VAL-010.
const ComponentInstancePattern = `^[A-Za-z][A-Za-z0-9_]*$`

// TemplateNamePattern is the kebab-case rule for ComponentTemplate.name / apply componentRef.
const TemplateNamePattern = `^[a-z][a-z0-9-]{0,61}[a-z0-9]$`

// ProviderPattern is the ASCII provider identifier used in apply manifests.
const ProviderPattern = `^[A-Za-z][A-Za-z0-9_-]*$`

var (
	componentInstancePattern = regexp.MustCompile(ComponentInstancePattern)
	templateNamePattern      = regexp.MustCompile(TemplateNamePattern)
	providerPattern          = regexp.MustCompile(ProviderPattern)
)

// ValidateComponentInstanceName rejects names that cannot be used as template variable namespaces.
func ValidateComponentInstanceName(name string) error {
	if !componentInstancePattern.MatchString(name) {
		return fmt.Errorf(
			"name must start with a letter and contain only letters, digits, or underscores",
		)
	}
	return nil
}

// ValidateTemplateName rejects invalid ComponentTemplate.name / apply componentRef values.
func ValidateTemplateName(name string) error {
	if !templateNamePattern.MatchString(name) {
		return fmt.Errorf(
			"name must be 2-63 lowercase characters, start/end with a letter or digit, " +
				"and contain only lowercase letters, digits, or hyphens",
		)
	}
	return nil
}

// ValidateProvider rejects invalid apply provider identifiers.
func ValidateProvider(name string) error {
	if !providerPattern.MatchString(name) {
		return fmt.Errorf(
			"provider must start with a letter and contain only letters, digits, underscores, or hyphens",
		)
	}
	return nil
}
