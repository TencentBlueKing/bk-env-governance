// Package variable provides package functionality.
package variable

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderer_EmptyTemplate(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	result, err := r.Render("", map[string]string{"VAR": "value"}, nil, nil)

	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Empty(t, result.Rendered)
	assert.Empty(t, result.MissingVars)
	assert.Empty(t, result.UsedVars)
}

func TestRenderer_NonExistentVariable(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	// Template references MISSING_VAR which is not in vars - should get empty string and MissingVars populated
	result, err := r.Render("hello {{ .MISSING_VAR }} world", map[string]string{"OTHER": "x"}, nil, nil)

	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "hello  world", result.Rendered)
	assert.Contains(t, result.MissingVars, "MISSING_VAR")
	assert.Contains(t, result.UsedVars, "MISSING_VAR")
}

func TestRenderer_NestedTemplateVariable(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	// VAR1's value contains literal "{{ .VAR2 }}" - Go template does NOT re-parse variable values
	// So output will be the literal string, not recursively evaluated
	vars := map[string]string{
		"VAR1": "prefix-{{ .VAR2 }}-suffix",
		"VAR2": "nested",
	}
	result, err := r.Render("result: {{ .VAR1 }}", vars, nil, nil)

	require.NoError(t, err)
	assert.NotNil(t, result)
	// VAR1 is substituted with its value; the {{ .VAR2 }} inside is NOT evaluated (it's literal text)
	assert.Equal(t, "result: prefix-{{ .VAR2 }}-suffix", result.Rendered)
	assert.Empty(t, result.MissingVars)
	assert.Contains(t, result.UsedVars, "VAR1")
}

func TestRenderer_SpecialCharacters_DollarBraces(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	// ${} is literal in Go template, not variable substitution
	result, err := r.Render("config: ${NOT_GO_TEMPLATE} and {{ .VAR }}", map[string]string{"VAR": "value"}, nil, nil)

	require.NoError(t, err)
	assert.Equal(t, "config: ${NOT_GO_TEMPLATE} and value", result.Rendered)
}

func TestRenderer_SpecialCharacters_Newline(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	result, err := r.Render("line1\n{{ .VAR }}\nline3", map[string]string{"VAR": "line2"}, nil, nil)

	require.NoError(t, err)
	assert.Equal(t, "line1\nline2\nline3", result.Rendered)
}

func TestRenderer_SpecialCharacters_Quotes(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	result, err := r.Render(`"{{ .VAR }}"`, map[string]string{"VAR": `hello "world"`}, nil, nil)

	require.NoError(t, err)
	assert.Equal(t, `"hello "world""`, result.Rendered)
}

func TestRenderer_LargeTemplate_Performance(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	// Build a template with many variable references to verify performance
	parts := make([]string, 100)
	for i := 0; i < 100; i++ {
		parts[i] = "{{ .V }}"
	}
	tmpl := strings.Join(parts, "-")
	vars := map[string]string{"V": "x"}

	result, err := r.Render(tmpl, vars, nil, nil)

	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, strings.Repeat("x-", 99)+"x", result.Rendered)
}

func TestRenderer_TemplateSyntaxError_UnclosedAction(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	_, err := r.Render("hello {{ .VAR ", map[string]string{"VAR": "x"}, nil, nil)

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrTemplateSyntaxError)
}

func TestRenderer_TemplateSyntaxError_InvalidIdentifier(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	// {{ .1INVALID }} - identifier cannot start with number in Go template
	_, err := r.Render("{{ .1INVALID }}", map[string]string{}, nil, nil)

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrTemplateSyntaxError)
}

func TestRenderer_ValidateTemplate_Valid(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	err := r.ValidateTemplate("{{ .VAR }}")

	require.NoError(t, err)
}

func TestRenderer_ValidateTemplate_Invalid(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	err := r.ValidateTemplate("{{ .VAR ")

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrTemplateSyntaxError)
}

func TestRenderer_ValidateTemplate_DangerousFunctionsBlocked(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	tests := []string{
		`{{ env "HOME" }}`,
		`{{ expandEnv "$HOME" }}`,
		`{{ expandenv "$HOME" }}`,
		`{{ getHostByName "localhost" }}`,
	}

	for _, tmpl := range tests {
		err := r.ValidateTemplate(tmpl)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrTemplateSyntaxError)
	}
}

func TestRenderer_ValidateTemplate_FunctionCallAllowed(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	err := r.ValidateTemplate(`{{ .VAR | upper }}`)

	require.NoError(t, err)
}

func TestRenderer_ExtraVarsOverride(t *testing.T) {
	t.Parallel()

	r := NewRenderer()

	vars := map[string]string{"KEY": "from-vars"}
	extra := map[string]string{"KEY": "from-extra"}

	result, err := r.Render("{{ .KEY }}", vars, extra, nil)

	require.NoError(t, err)
	assert.Equal(t, "from-extra", result.Rendered)
}

func TestRenderer_Render_MasksSecretBeforeFunctionExecution(t *testing.T) {
	t.Parallel()

	r := NewRenderer()
	secret := "top-secret"

	res, err := r.Render(`{{ .SEC | b64enc }}`, map[string]string{"SEC": secret}, nil, map[string]bool{"SEC": true})

	require.NoError(t, err)
	assert.Equal(t, "KioqKioq", res.Rendered)
	assert.NotContains(t, res.Rendered, secret)
}
