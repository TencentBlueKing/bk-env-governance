// Package variable provides package functionality.
package variable

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"text/template"

	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/templateengine"
)

// varRefPattern matches variable references in templates: {{ .VAR_NAME }}
var varRefPattern = regexp.MustCompile(`\{\{\s*\.([a-zA-Z_][a-zA-Z0-9_]*)\s*\}\}`)

// RenderResult contains the result of template rendering.
type RenderResult struct {
	Rendered    string
	MissingVars []string
	UsedVars    []string
}

// Renderer handles Go template rendering with variables.
type Renderer struct{}

// NewRenderer creates a new template renderer.
func NewRenderer() *Renderer {
	return &Renderer{}
}

// Render renders a template with the given variables.
// It supports Go text/template syntax: {{ .VAR_NAME }}
func (r *Renderer) Render(
	templateStr string,
	vars map[string]string,
	extraVars map[string]string,
	encryptedKeys map[string]bool,
) (*RenderResult, error) {
	result := &RenderResult{
		MissingVars: []string{},
		UsedVars:    []string{},
	}

	// Merge variables, extra vars take priority
	mergedVars := make(map[string]interface{})
	for k, v := range vars {
		mergedVars[k] = v
	}
	for k, v := range extraVars {
		mergedVars[k] = v
	}

	// For public rendering, secrets should never enter template execution in plaintext.
	for varName, isEncrypted := range encryptedKeys {
		if !isEncrypted {
			continue
		}
		val, ok := vars[varName]
		if !ok || val == "" || val == crypto.MaskSecret(val) {
			continue
		}
		if current, exists := mergedVars[varName]; exists && current == val {
			mergedVars[varName] = crypto.MaskSecret(val)
		}
	}

	// Extract variable references from template
	usedVars := extractVarReferences(templateStr)
	result.UsedVars = usedVars

	// Find missing variables
	for _, varName := range usedVars {
		if _, exists := mergedVars[varName]; !exists {
			result.MissingVars = append(result.MissingVars, varName)
		}
	}

	// Add default empty values for missing vars to avoid template errors
	for _, missing := range result.MissingVars {
		mergedVars[missing] = ""
	}

	// Create template with Sprout/Sprig functions (100+ built-in functions)
	tmpl, err := template.New("render").Funcs(templateengine.SafeFuncMap()).Parse(templateStr)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrTemplateSyntaxError, err)
	}

	// Execute template
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, mergedVars); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRenderFailed, err)
	}

	rendered := buf.String()

	// Mask encrypted values in the rendered output
	for varName, isEncrypted := range encryptedKeys {
		if isEncrypted {
			if val, ok := vars[varName]; ok && val != "" && val != crypto.MaskSecret(val) {
				// Replace the actual secret value with masked version
				rendered = strings.ReplaceAll(rendered, val, crypto.MaskSecret(val))
			}
		}
	}

	result.Rendered = rendered
	return result, nil
}

// RenderWithoutMasking renders a template without masking secret values.
// This is used for internal operations where actual values are needed.
func (r *Renderer) RenderWithoutMasking(
	templateStr string,
	vars map[string]string,
	extraVars map[string]string,
) (*RenderResult, error) {
	result := &RenderResult{
		MissingVars: []string{},
		UsedVars:    []string{},
	}

	// Merge variables, extra vars take priority
	mergedVars := make(map[string]interface{})
	for k, v := range vars {
		mergedVars[k] = v
	}
	for k, v := range extraVars {
		mergedVars[k] = v
	}

	// Extract variable references from template
	usedVars := extractVarReferences(templateStr)
	result.UsedVars = usedVars

	// Find missing variables
	for _, varName := range usedVars {
		if _, exists := mergedVars[varName]; !exists {
			result.MissingVars = append(result.MissingVars, varName)
		}
	}

	// Add default empty values for missing vars to avoid template errors
	for _, missing := range result.MissingVars {
		mergedVars[missing] = ""
	}

	// Create template with Sprout/Sprig functions (100+ built-in functions)
	tmpl, err := template.New("render").Funcs(templateengine.SafeFuncMap()).Parse(templateStr)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrTemplateSyntaxError, err)
	}

	// Execute template
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, mergedVars); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRenderFailed, err)
	}

	result.Rendered = buf.String()
	return result, nil
}

// ValidateTemplate validates a template syntax without executing it.
func (r *Renderer) ValidateTemplate(templateStr string) error {
	_, err := template.New("validate").Funcs(templateengine.SafeFuncMap()).Parse(templateStr)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTemplateSyntaxError, err)
	}
	return nil
}

// extractVarReferences extracts all variable names referenced in a template.
func extractVarReferences(templateStr string) []string {
	matches := varRefPattern.FindAllStringSubmatch(templateStr, -1)
	seen := make(map[string]bool)
	var result []string

	for _, match := range matches {
		if len(match) > 1 {
			varName := match[1]
			if !seen[varName] {
				seen[varName] = true
				result = append(result, varName)
			}
		}
	}

	return result
}
