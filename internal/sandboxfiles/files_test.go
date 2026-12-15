package sandboxfiles

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidate(t *testing.T) {
	for _, path := range []string{"..", "a/../b", "/etc", "dir//file", "a\x00b", "a\\b"} {
		require.ErrorIs(t, Validate(Request{Operation: "download", Path: path}), ErrInvalid, path)
	}
	for _, q := range []Request{
		{Operation: "download"}, {Operation: "list", Page: -1}, {Operation: "list", PageSize: 101},
		{Operation: "list", Search: "\x00"}, {Operation: "delete", Path: "a"},
		{Operation: "upload", Path: "a", Size: -1}, {Operation: "checksum", Path: "a", Algorithm: "sha1"},
	} {
		require.ErrorIs(t, Validate(q), ErrInvalid)
	}
	require.ErrorIs(t, Validate(Request{Operation: "upload", Path: "a", Size: MaxFileSize + 1}), ErrTooLarge)
	for _, q := range []Request{
		{Operation: "list"},
		{Operation: "upload", Path: "a", Size: MaxFileSize},
		{Operation: "checksum", Path: "a", Algorithm: "sha256"},
		{Operation: "preview", Path: "a"},
	} {
		require.NoError(t, Validate(q))
	}
}
