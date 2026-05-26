// Package variable provides package functionality.
package variable

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"gopkg.in/yaml.v3"
)

// ImportFormat represents the format of import/export data.
type ImportFormat string

const (
	// FormatJSON uses JSON for import and export payloads.
	FormatJSON ImportFormat = "json"
	// FormatYAML uses YAML for import and export payloads.
	FormatYAML ImportFormat = "yaml"
	// FormatEnv uses KEY=VALUE lines for import and export payloads.
	FormatEnv ImportFormat = "env"
)

// ExportVariable represents a variable for export.
type ExportVariable struct {
	Key         string `json:"key" yaml:"key"`
	Value       string `json:"value,omitempty" yaml:"value,omitempty"`
	Type        string `json:"type" yaml:"type"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	IsEncrypted bool   `json:"is_encrypted,omitempty" yaml:"is_encrypted,omitempty"`
}

// ExportData represents the exported variables data.
type ExportData struct {
	Variables []ExportVariable `json:"variables" yaml:"variables"`
}

// ImportResult represents the result of a single variable import.
type ImportResult struct {
	Key          string
	Action       string // created, updated, skipped, failed
	ErrorMessage string
}

// Importer handles variable import/export operations.
type Importer struct{}

// NewImporter creates a new importer.
func NewImporter() *Importer {
	return &Importer{}
}

// Export exports variables to the specified format.
func (i *Importer) Export(variables []*model.Variable, format ImportFormat, includeSecrets bool) (string, error) {
	exportData := ExportData{
		Variables: make([]ExportVariable, 0, len(variables)),
	}

	for _, v := range variables {
		exportVar := ExportVariable{
			Key:         v.Key,
			Type:        v.Type,
			Description: v.Description,
			IsEncrypted: v.IsEncrypted,
		}

		// Handle secret values
		if v.IsEncrypted || v.Type == model.VariableTypeSecret {
			if includeSecrets {
				exportVar.Value = crypto.MaskSecret(v.Value)
			}
			// If not including secrets, omit the value
		} else {
			exportVar.Value = v.Value
		}

		exportData.Variables = append(exportData.Variables, exportVar)
	}

	switch format {
	case FormatJSON:
		return i.exportJSON(exportData)
	case FormatYAML:
		return i.exportYAML(exportData)
	case FormatEnv:
		return i.exportEnv(exportData)
	default:
		return i.exportJSON(exportData)
	}
}

// ParseImport parses import content and returns variables to import.
func (i *Importer) ParseImport(content string, format ImportFormat) ([]ExportVariable, error) {
	switch format {
	case FormatJSON:
		return i.parseJSON(content)
	case FormatYAML:
		return i.parseYAML(content)
	case FormatEnv:
		return i.parseEnv(content)
	default:
		return i.parseJSON(content)
	}
}

// exportJSON exports variables to JSON format.
func (i *Importer) exportJSON(data ExportData) (string, error) {
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	return string(b), nil
}

// exportYAML exports variables to YAML format.
func (i *Importer) exportYAML(data ExportData) (string, error) {
	b, err := yaml.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	return string(b), nil
}

// exportEnv exports variables to ENV format.
func (i *Importer) exportEnv(data ExportData) (string, error) {
	var lines []string
	for _, v := range data.Variables {
		// Skip encrypted values in env format
		if v.IsEncrypted || v.Type == model.VariableTypeSecret {
			lines = append(lines, fmt.Sprintf("# %s (secret, value omitted)", v.Key))
			continue
		}

		// Handle values with special characters
		value := v.Value
		if strings.ContainsAny(value, " \t\n\"'\\") {
			// Quote the value
			value = fmt.Sprintf("%q", value)
		}

		line := fmt.Sprintf("%s=%s", v.Key, value)
		if v.Description != "" {
			lines = append(lines, fmt.Sprintf("# %s", v.Description))
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), nil
}

// parseJSON parses JSON format import content.
func (i *Importer) parseJSON(content string) ([]ExportVariable, error) {
	var data ExportData
	if err := json.Unmarshal([]byte(content), &data); err != nil {
		// Try parsing as simple key-value map
		var simpleMap map[string]string
		if err2 := json.Unmarshal([]byte(content), &simpleMap); err2 == nil {
			return i.convertMapToVariables(simpleMap), nil
		}
		return nil, fmt.Errorf("%w: %v", ErrImportFormatError, err)
	}
	return data.Variables, nil
}

// parseYAML parses YAML format import content.
func (i *Importer) parseYAML(content string) ([]ExportVariable, error) {
	var data ExportData
	if err := yaml.Unmarshal([]byte(content), &data); err != nil {
		// Try parsing as simple key-value map
		var simpleMap map[string]string
		if err2 := yaml.Unmarshal([]byte(content), &simpleMap); err2 == nil {
			return i.convertMapToVariables(simpleMap), nil
		}
		return nil, fmt.Errorf("%w: %v", ErrImportFormatError, err)
	}
	return data.Variables, nil
}

// parseEnv parses ENV format import content.
func (i *Importer) parseEnv(content string) ([]ExportVariable, error) {
	var variables []ExportVariable

	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Parse KEY=VALUE format
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		// Remove quotes if present
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}

		variables = append(variables, ExportVariable{
			Key:   key,
			Value: value,
			Type:  model.VariableTypePlain,
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrImportFormatError, err)
	}

	return variables, nil
}

// convertMapToVariables converts a simple map to export variables.
func (i *Importer) convertMapToVariables(m map[string]string) []ExportVariable {
	var variables []ExportVariable
	for k, v := range m {
		variables = append(variables, ExportVariable{
			Key:   k,
			Value: v,
			Type:  model.VariableTypePlain,
		})
	}
	return variables
}

// DetermineFormat determines the import format from content.
func DetermineFormat(content string) ImportFormat {
	content = strings.TrimSpace(content)

	// Check for JSON
	if strings.HasPrefix(content, "{") || strings.HasPrefix(content, "[") {
		return FormatJSON
	}

	// Check for YAML (has "variables:" or indentation)
	if strings.HasPrefix(content, "variables:") ||
		strings.Contains(content, "\n  ") ||
		strings.Contains(content, "\n- ") {
		return FormatYAML
	}

	// Default to ENV format
	return FormatEnv
}
