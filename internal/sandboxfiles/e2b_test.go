package sandboxfiles

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/extapi/e2b"
)

type fakeE2BSession struct {
	statFn     func(ctx context.Context, path, user string) (*e2b.FileInfo, error)
	listDirFn  func(ctx context.Context, path, user string) ([]e2b.FileInfo, error)
	downloadFn func(ctx context.Context, path, user string, dst io.Writer, maxBytes int64) error
	uploadFn   func(ctx context.Context, path, user string, src io.Reader, size int64) error
	runAsFn    func(ctx context.Context, user, cmd string, args []string, timeout time.Duration) (*e2b.RunResult, error)
}

func (f *fakeE2BSession) Stat(ctx context.Context, p, u string) (*e2b.FileInfo, error) {
	return f.statFn(ctx, p, u)
}

func (f *fakeE2BSession) ListDir(ctx context.Context, p, u string) ([]e2b.FileInfo, error) {
	return f.listDirFn(ctx, p, u)
}

func (f *fakeE2BSession) DownloadFile(ctx context.Context, p, u string, dst io.Writer, maxBytes int64) error {
	return f.downloadFn(ctx, p, u, dst, maxBytes)
}

func (f *fakeE2BSession) UploadFile(ctx context.Context, p, u string, src io.Reader, size int64) error {
	return f.uploadFn(ctx, p, u, src, size)
}

func (f *fakeE2BSession) RunAs(ctx context.Context, u, cmd string, args []string, timeout time.Duration) (*e2b.RunResult, error) {
	return f.runAsFn(ctx, u, cmd, args, timeout)
}

func TestRunViaE2B_List(t *testing.T) {
	ts := time.Unix(1796724000, 0).UTC()
	sess := &fakeE2BSession{
		listDirFn: func(_ context.Context, p, user string) ([]e2b.FileInfo, error) {
			assert.Equal(t, Root+"/logs", p)
			assert.Equal(t, "user00", user)
			return []e2b.FileInfo{
				{Name: ".bkenv-upload-tmp", Type: "FILE_TYPE_FILE", Size: 1, Mode: 0o600},
				{Name: "b.LOG", Type: "FILE_TYPE_FILE", Size: 20, Mode: 0o100644, ModifiedTime: ts},
				{Name: "a.log", Type: "FILE_TYPE_FILE", Size: 10, Mode: 0o640, ModifiedTime: ts},
				{Name: "sub", Type: "FILE_TYPE_DIRECTORY", Size: 4096, Mode: 0o755, ModifiedTime: ts},
				{Name: "link.log", Type: "FILE_TYPE_FILE", SymlinkTarget: "/etc/passwd", Size: 11, Mode: 0o777, ModifiedTime: ts},
			}, nil
		},
	}

	var out bytes.Buffer
	err := RunViaE2B(context.Background(), sess, Request{
		Operation: "list", Path: "logs", Search: ".log", Page: 1, PageSize: 2,
	}, nil, &out)
	require.NoError(t, err)

	var resp listResponse
	require.NoError(t, json.Unmarshal(out.Bytes(), &resp))
	assert.Equal(t, 3, resp.Total)
	assert.Equal(t, 1, resp.Page)
	assert.Equal(t, 2, resp.PageSize)
	require.Len(t, resp.Items, 2)
	assert.Equal(t, listItem{Name: "a.log", Type: "file", Size: 10, Mode: "0640", Mtime: ts.Unix()}, resp.Items[0])
	assert.Equal(t, listItem{Name: "b.LOG", Type: "file", Size: 20, Mode: "0644", Mtime: ts.Unix()}, resp.Items[1])

	t.Run("too many entries", func(t *testing.T) {
		huge := &fakeE2BSession{
			listDirFn: func(_ context.Context, _, _ string) ([]e2b.FileInfo, error) {
				return make([]e2b.FileInfo, maxListEntries+1), nil
			},
		}
		err := RunViaE2B(context.Background(), huge, Request{Operation: "list"}, nil, &bytes.Buffer{})
		require.ErrorIs(t, err, ErrTooLarge)
	})
}

func TestRunViaE2B_Preview(t *testing.T) {
	t.Run("truncated preview succeeds", func(t *testing.T) {
		prefix := bytes.Repeat([]byte("a"), MaxPreviewSize)
		sess := &fakeE2BSession{
			statFn: func(_ context.Context, p, user string) (*e2b.FileInfo, error) {
				assert.Equal(t, Root+"/big.log", p)
				assert.Equal(t, "user00", user)
				return &e2b.FileInfo{Name: "big.log", Type: "FILE_TYPE_FILE", Size: MaxPreviewSize + 100}, nil
			},
			downloadFn: func(_ context.Context, _, _ string, dst io.Writer, maxBytes int64) error {
				assert.Equal(t, int64(MaxPreviewSize), maxBytes)
				_, _ = dst.Write(prefix)
				return e2b.ErrFileTooLarge
			},
		}
		var out bytes.Buffer
		err := RunViaE2B(context.Background(), sess, Request{Operation: "preview", Path: "big.log"}, nil, &out)
		require.NoError(t, err)
		assert.Equal(t, MaxPreviewSize, out.Len())
	})

	t.Run("directory or symlink forbidden", func(t *testing.T) {
		for _, info := range []*e2b.FileInfo{
			{Name: "d", Type: "FILE_TYPE_DIRECTORY"},
			{Name: "l", Type: "FILE_TYPE_FILE", SymlinkTarget: "/etc/hosts"},
		} {
			sess := &fakeE2BSession{
				statFn: func(_ context.Context, _, _ string) (*e2b.FileInfo, error) { return info, nil },
			}
			err := RunViaE2B(context.Background(), sess, Request{Operation: "preview", Path: "x"}, nil, &bytes.Buffer{})
			require.ErrorIs(t, err, ErrForbidden)
		}
	})
}

func TestRunViaE2B_Download(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sess := &fakeE2BSession{
			statFn: func(_ context.Context, _, _ string) (*e2b.FileInfo, error) {
				return &e2b.FileInfo{Name: "a.txt", Type: "FILE_TYPE_FILE", Size: 5}, nil
			},
			downloadFn: func(_ context.Context, _, _ string, dst io.Writer, maxBytes int64) error {
				assert.Equal(t, int64(MaxFileSize), maxBytes)
				_, err := dst.Write([]byte("hello"))
				return err
			},
		}
		var out bytes.Buffer
		require.NoError(t, RunViaE2B(context.Background(), sess, Request{Operation: "download", Path: "a.txt"}, nil, &out))
		assert.Equal(t, "hello", out.String())
	})

	t.Run("exceeds max file size", func(t *testing.T) {
		sess := &fakeE2BSession{
			statFn: func(_ context.Context, _, _ string) (*e2b.FileInfo, error) {
				return &e2b.FileInfo{Name: "huge.bin", Type: "FILE_TYPE_FILE", Size: MaxFileSize + 1}, nil
			},
		}
		err := RunViaE2B(context.Background(), sess, Request{Operation: "download", Path: "huge.bin"}, nil, &bytes.Buffer{})
		require.ErrorIs(t, err, ErrTooLarge)
	})
}

func TestRunViaE2B_Upload(t *testing.T) {
	t.Run("create new file", func(t *testing.T) {
		var uploaded []byte
		sess := &fakeE2BSession{
			statFn: func(_ context.Context, _, _ string) (*e2b.FileInfo, error) {
				return nil, &e2b.RPCError{Code: "not_found", Message: "missing"}
			},
			uploadFn: func(_ context.Context, p, user string, src io.Reader, size int64) error {
				assert.Equal(t, Root+"/new.txt", p)
				assert.Equal(t, "user00", user)
				assert.Equal(t, int64(4), size)
				var err error
				uploaded, err = io.ReadAll(src)
				return err
			},
		}
		err := RunViaE2B(context.Background(), sess, Request{
			Operation: "upload", Path: "new.txt", Size: 4,
		}, bytes.NewReader([]byte("data")), nil)
		require.NoError(t, err)
		assert.Equal(t, []byte("data"), uploaded)
	})

	t.Run("conflict without overwrite", func(t *testing.T) {
		sess := &fakeE2BSession{
			statFn: func(_ context.Context, _, _ string) (*e2b.FileInfo, error) {
				return &e2b.FileInfo{Name: "exist.txt", Type: "FILE_TYPE_FILE", Size: 1}, nil
			},
		}
		err := RunViaE2B(context.Background(), sess, Request{
			Operation: "upload", Path: "exist.txt", Size: 4, Overwrite: false,
		}, bytes.NewReader([]byte("data")), nil)
		require.ErrorIs(t, err, ErrConflict)
	})

	t.Run("overwrite non-regular forbidden", func(t *testing.T) {
		sess := &fakeE2BSession{
			statFn: func(_ context.Context, _, _ string) (*e2b.FileInfo, error) {
				return &e2b.FileInfo{Name: "dir", Type: "FILE_TYPE_DIRECTORY"}, nil
			},
		}
		err := RunViaE2B(context.Background(), sess, Request{
			Operation: "upload", Path: "dir", Size: 4, Overwrite: true,
		}, bytes.NewReader([]byte("data")), nil)
		require.ErrorIs(t, err, ErrForbidden)
	})

	t.Run("body size mismatch returns ErrInvalid", func(t *testing.T) {
		sess := &fakeE2BSession{
			statFn: func(_ context.Context, _, _ string) (*e2b.FileInfo, error) {
				return nil, &e2b.RPCError{Code: "not_found"}
			},
			uploadFn: func(_ context.Context, _, _ string, src io.Reader, _ int64) error {
				_, err := io.ReadAll(src)
				return err
			},
		}
		err := RunViaE2B(context.Background(), sess, Request{
			Operation: "upload", Path: "a.txt", Size: 3,
		}, bytes.NewReader([]byte("too-long")), nil)
		require.ErrorIs(t, err, ErrInvalid)

		err = RunViaE2B(context.Background(), sess, Request{
			Operation: "upload", Path: "a.txt", Size: 5,
		}, bytes.NewReader([]byte("ab")), nil)
		require.ErrorIs(t, err, ErrInvalid)
	})
}

func TestRunViaE2B_Checksum(t *testing.T) {
	sess := &fakeE2BSession{
		statFn: func(_ context.Context, _, _ string) (*e2b.FileInfo, error) {
			return &e2b.FileInfo{Name: "a.txt", Type: "FILE_TYPE_FILE", Size: 3}, nil
		},
		runAsFn: func(_ context.Context, user, cmd string, args []string, _ time.Duration) (*e2b.RunResult, error) {
			assert.Equal(t, "user00", user)
			assert.Equal(t, "/usr/bin/md5sum", cmd)
			assert.Equal(t, []string{"--", Root + "/a.txt"}, args)
			return &e2b.RunResult{Stdout: "900150983cd24fb0d6963f7d28e17f72  /data/home/user00/a.txt\n", ExitCode: 0}, nil
		},
	}
	var out bytes.Buffer
	err := RunViaE2B(context.Background(), sess, Request{
		Operation: "checksum", Path: "a.txt", Algorithm: "md5",
	}, nil, &out)
	require.NoError(t, err)
	assert.JSONEq(t, `{"algorithm":"md5","digest":"900150983cd24fb0d6963f7d28e17f72"}`, out.String())
}

func TestRunViaE2B_SecurityAndErrorMapping(t *testing.T) {
	sess := &fakeE2BSession{}
	// 禁止访问临时上传前缀
	require.ErrorIs(t, RunViaE2B(context.Background(), sess, Request{
		Operation: "download", Path: ".bkenv-upload-123",
	}, nil, nil), ErrForbidden)
	// 禁止目录穿越
	require.ErrorIs(t, RunViaE2B(context.Background(), sess, Request{
		Operation: "download", Path: "../etc/passwd",
	}, nil, nil), ErrInvalid)
	// nil session
	require.ErrorIs(t, RunViaE2B(context.Background(), nil, Request{Operation: "list"}, nil, nil), ErrUnavailable)

	cases := []struct {
		in   error
		want error
	}{
		{&e2b.RPCError{Code: "not_found"}, ErrNotFound},
		{&e2b.RPCError{Code: "permission_denied"}, ErrForbidden},
		{&e2b.RPCError{Code: "invalid_argument"}, ErrInvalid},
		{&e2b.RPCError{Code: "internal"}, ErrUnavailable},
		{&e2b.HTTPError{StatusCode: http.StatusNotFound}, ErrNotFound},
		{&e2b.HTTPError{StatusCode: http.StatusForbidden}, ErrForbidden},
		{&e2b.HTTPError{StatusCode: http.StatusBadRequest}, ErrInvalid},
		{&e2b.HTTPError{StatusCode: http.StatusBadGateway}, ErrUnavailable},
		{errors.New("network reset"), ErrUnavailable},
	}
	for _, tc := range cases {
		assert.ErrorIs(t, mapE2BError(tc.in), tc.want)
	}
}
