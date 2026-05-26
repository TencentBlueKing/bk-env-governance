// Package common provides package functionality.
package common

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCountriesCount(t *testing.T) {
	c := Countries()
	require.Len(t, c, 58)
	require.Equal(t, int32(0), c[0].ID)
	require.Equal(t, int32(57), c[57].ID)
}

func TestProvincesChina(t *testing.T) {
	p := Provinces(1)
	require.Len(t, p, 33)
	require.Equal(t, "默认", p[0].Name)
}

func TestProvincesNonChina(t *testing.T) {
	p := Provinces(2)
	require.Len(t, p, 1)
	require.Equal(t, int32(0), p[0].ID)
	require.Equal(t, "默认", p[0].Name)
}

func TestISPsCount(t *testing.T) {
	x := ISPs()
	require.Len(t, x, 38)
	require.Equal(t, int32(37), x[37].ID)
}
