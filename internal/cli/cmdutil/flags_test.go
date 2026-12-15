// Package cmdutil provides package functionality.
package cmdutil

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOptionalStringFlag(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().String("status", "", "")

	assert.Nil(t, OptionalStringFlag(cmd, "status"))

	require.NoError(t, cmd.Flags().Set("status", "running"))
	got := OptionalStringFlag(cmd, "status")
	require.NotNil(t, got)
	assert.Equal(t, "running", *got)
}

func TestAddPaginationFlags(t *testing.T) {
	cmd := &cobra.Command{}
	AddPaginationFlags(cmd)

	page := cmd.Flags().Lookup("page")
	require.NotNil(t, page)
	assert.Equal(t, "1", page.DefValue)

	pageSize := cmd.Flags().Lookup("page-size")
	require.NotNil(t, pageSize)
	assert.Equal(t, "20", pageSize.DefValue)
}

func TestGetPagination_Defaults(t *testing.T) {
	cmd := &cobra.Command{}
	AddPaginationFlags(cmd)

	pg := GetPagination(cmd)
	assert.Nil(t, pg.Page)
	assert.Nil(t, pg.PageSize)
}

func TestGetPagination_CustomValues(t *testing.T) {
	cmd := &cobra.Command{}
	AddPaginationFlags(cmd)
	require.NoError(t, cmd.Flags().Set("page", "3"))
	require.NoError(t, cmd.Flags().Set("page-size", "50"))

	pg := GetPagination(cmd)
	require.NotNil(t, pg.Page)
	assert.Equal(t, int32(3), *pg.Page)
	require.NotNil(t, pg.PageSize)
	assert.Equal(t, int32(50), *pg.PageSize)
}

func TestConfirmDelete_Force(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().BoolP("yes", "y", false, "")
	require.NoError(t, cmd.Flags().Set("yes", "true"))

	assert.True(t, ConfirmDelete(cmd, "space", "my-space"))
}

func TestConfirmDelete_Confirm(t *testing.T) {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	cmd.SetIn(strings.NewReader("y\n"))
	cmd.Flags().BoolP("yes", "y", false, "")

	assert.True(t, ConfirmDelete(cmd, "space", "my-space"))
	assert.Contains(t, buf.String(), "Are you sure")
}

func TestConfirmDelete_Abort(t *testing.T) {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	cmd.SetIn(strings.NewReader("n\n"))
	cmd.Flags().BoolP("yes", "y", false, "")

	assert.False(t, ConfirmDelete(cmd, "space", "my-space"))
	assert.Contains(t, buf.String(), "Aborted")
}
