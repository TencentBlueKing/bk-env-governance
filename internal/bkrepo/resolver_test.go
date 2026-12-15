package bkrepo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

func TestResolverResolveDownloadsAndBuildsManifest(t *testing.T) {
	archive := mustTgz(t, map[string]string{
		"tables/Item.proto": "<proto>",
		"tables/Player.xml": "<xml>",
	})
	packageSHA := sha256Hex(archive)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/generic/bkenv/custom/tcaplus/639/main/1.0.0/schema.tgz", r.URL.Path)
		assert.Equal(t, "true", r.URL.Query().Get("download"))
		username, password, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, "repo-user", username)
		assert.Equal(t, "repo-token", password)
		w.Header().Set("X-Checksum-Sha256", packageSHA)
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	resolver := newTestResolver(t, server.URL)
	manifest, err := resolver.Resolve(context.Background(), ResolveRequest{
		BkBizID: 639,
		Source: SchemaSource{
			Branch:   "main",
			Version:  "1.0.0",
			Artifact: "schema.tgz",
		},
		WorkDir: filepath.Join(t.TempDir(), "resolve"),
	})
	require.NoError(t, err)

	assert.Equal(t, "/tcaplus/639/main/1.0.0/schema.tgz", manifest.FullPath)
	assert.Equal(t, packageSHA, manifest.PackageSHA256)
	require.Len(t, manifest.Tables, 2)
	assert.Equal(t, "Item", manifest.Tables[0].Name)
	assert.Equal(t, "proto", manifest.Tables[0].Format)
	assert.Equal(t, "tables/Item.proto", manifest.Tables[0].SourceFile)
	assert.Equal(t, "Player", manifest.Tables[1].Name)
	assert.Equal(t, "xml", manifest.Tables[1].Format)
	assert.NotEmpty(t, manifest.ManifestHash)
	for _, table := range manifest.Tables {
		_, statErr := os.Stat(table.LocalPath)
		assert.NoError(t, statErr)
	}
}

func TestResolverRejectsInvalidSegmentsAndExtension(t *testing.T) {
	serverCalled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serverCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	resolver := newTestResolver(t, server.URL)
	_, err := resolver.Resolve(context.Background(), ResolveRequest{
		BkBizID: 639,
		Source: SchemaSource{
			Branch:   "main/evil",
			Version:  "1.0.0",
			Artifact: "schema.tgz",
		},
		WorkDir: t.TempDir(),
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidPath)
	assert.False(t, serverCalled)

	_, err = resolver.Resolve(context.Background(), ResolveRequest{
		BkBizID: 639,
		Source: SchemaSource{
			Branch:   "main",
			Version:  "1.0.0",
			Artifact: "schema.txt",
		},
		WorkDir: t.TempDir(),
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidPath)
}

func TestResolverRejectsChecksumMismatch(t *testing.T) {
	archive := mustTgz(t, map[string]string{"tables/Player.xml": "<xml>"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Checksum-Sha256", "bad-checksum")
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	resolver := newTestResolver(t, server.URL)
	_, err := resolver.Resolve(context.Background(), ResolveRequest{
		BkBizID: 639,
		Source: SchemaSource{
			Branch:   "main",
			Version:  "1.0.0",
			Artifact: "schema.tgz",
		},
		WorkDir: t.TempDir(),
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrChecksumMismatch)
}

func TestResolverRejectsUnsafeArchiveEntry(t *testing.T) {
	archive := mustTgz(t, map[string]string{"../evil.xml": "<xml>"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Checksum-Sha256", sha256Hex(archive))
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	resolver := newTestResolver(t, server.URL)
	_, err := resolver.Resolve(context.Background(), ResolveRequest{
		BkBizID: 639,
		Source: SchemaSource{
			Branch:   "main",
			Version:  "1.0.0",
			Artifact: "schema.tgz",
		},
		WorkDir: t.TempDir(),
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrUnsafeArchive)
}

func TestResolverRejectsArchiveWithoutTables(t *testing.T) {
	archive := mustTgz(t, map[string]string{"tcaplus.manifest.json": "{}"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Checksum-Sha256", sha256Hex(archive))
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	resolver := newTestResolver(t, server.URL)
	_, err := resolver.Resolve(context.Background(), ResolveRequest{
		BkBizID: 639,
		Source: SchemaSource{
			Branch:   "main",
			Version:  "1.0.0",
			Artifact: "schema.tgz",
		},
		WorkDir: t.TempDir(),
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNoTables))
}

func newTestResolver(t *testing.T, apiURL string) *Resolver {
	t.Helper()
	resolver, err := NewResolver(Config{
		APIURL:             apiURL,
		Username:           "repo-user",
		Token:              "repo-token",
		Project:            "bkenv",
		Repo:               "custom",
		TopPrefix:          "tcaplus",
		SegmentPattern:     "^[a-zA-Z0-9._-]{1,64}$",
		AllowedExtensions:  []string{".tgz", ".tar.gz", ".zip"},
		MaxPackageSize:     1024 * 1024,
		MaxFileCount:       1000,
		MaxSingleFileSize:  1024 * 1024,
		DownloadTimeout:    time.Second,
		InsecureSkipVerify: false,
	}, zaptest.NewLogger(t))
	require.NoError(t, err)
	return resolver
}

func mustTgz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		require.NoError(t, tw.WriteHeader(&tar.Header{
			Name: name,
			Mode: 0o644,
			Size: int64(len(content)),
		}))
		_, err := io.WriteString(tw, content)
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

func sha256Hex(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
