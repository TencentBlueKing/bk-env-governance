package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/sandboxfiles"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/e2b"
)

type stubE2BConnector struct {
	connectFn func(ctx context.Context, namespace, sandboxID string) (sandboxfiles.E2BSession, error)
}

func (s stubE2BConnector) ConnectSandboxInNamespace(
	ctx context.Context, namespace, sandboxID string,
) (sandboxfiles.E2BSession, error) {
	return s.connectFn(ctx, namespace, sandboxID)
}

type stubE2BSession struct {
	listEntries []e2b.FileInfo
}

func (s *stubE2BSession) Stat(context.Context, string, string) (*e2b.FileInfo, error) {
	return nil, errors.New("unused")
}

func (s *stubE2BSession) ListDir(context.Context, string, string) ([]e2b.FileInfo, error) {
	return s.listEntries, nil
}

func (s *stubE2BSession) DownloadFile(context.Context, string, string, io.Writer, int64) error {
	return errors.New("unused")
}

func (s *stubE2BSession) UploadFile(context.Context, string, string, io.Reader, int64) error {
	return errors.New("unused")
}

func (s *stubE2BSession) RunAs(context.Context, string, string, []string, time.Duration) (*e2b.RunResult, error) {
	return nil, errors.New("unused")
}

func TestSandboxFileRunner_E2B(t *testing.T) {
	var triedNS []string
	runner := buildSandboxFileRunner(
		stubE2BConnector{
			connectFn: func(_ context.Context, ns, id string) (sandboxfiles.E2BSession, error) {
				triedNS = append(triedNS, ns)
				assert.Equal(t, "sbx-app-0", id)
				return &stubE2BSession{
					listEntries: []e2b.FileInfo{{Name: "hello.txt", Type: "FILE_TYPE_FILE", Size: 5, Mode: 0o644}},
				}, nil
			},
		},
		zap.NewNop(),
	)

	target := &componentpb.ResolveInstanceFileTargetResponse{
		SpaceId: "space1", EnvironmentId: "env1", ComponentId: "cmp1", InstanceName: "sbx-app-0",
	}
	var out bytes.Buffer
	err := runner(context.Background(), target, sandboxfiles.Request{Operation: "list"}, nil, &out)
	require.NoError(t, err)
	assert.Equal(t, []string{"bkenv-sbx-space1"}, triedNS)
	assert.Contains(t, out.String(), `"hello.txt"`)
}

func TestSandboxFileRunner_Errors(t *testing.T) {
	target := &componentpb.ResolveInstanceFileTargetResponse{SpaceId: "space1", InstanceName: "sbx-none"}

	t.Run("not found returns ErrNotFound", func(t *testing.T) {
		runner := buildSandboxFileRunner(
			stubE2BConnector{
				connectFn: func(context.Context, string, string) (sandboxfiles.E2BSession, error) {
					return nil, e2b.ErrSandboxNotFound
				},
			},
			zap.NewNop(),
		)
		err := runner(context.Background(), target, sandboxfiles.Request{Operation: "list"}, nil, nil)
		require.ErrorIs(t, err, sandboxfiles.ErrNotFound)
	})

	t.Run("timeout propagates deadline exceeded", func(t *testing.T) {
		runner := buildSandboxFileRunner(
			stubE2BConnector{
				connectFn: func(context.Context, string, string) (sandboxfiles.E2BSession, error) {
					return nil, context.DeadlineExceeded
				},
			},
			zap.NewNop(),
		)
		err := runner(context.Background(), target, sandboxfiles.Request{Operation: "list"}, nil, nil)
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("other connect error returns ErrUnavailable", func(t *testing.T) {
		runner := buildSandboxFileRunner(
			stubE2BConnector{
				connectFn: func(context.Context, string, string) (sandboxfiles.E2BSession, error) {
					return nil, errors.New("dial refused")
				},
			},
			zap.NewNop(),
		)
		err := runner(context.Background(), target, sandboxfiles.Request{Operation: "list"}, nil, nil)
		require.ErrorIs(t, err, sandboxfiles.ErrUnavailable)
	})

	t.Run("unconfigured returns ErrUnavailable", func(t *testing.T) {
		runner := newSandboxFileRunner(config.SandboxFilesConfig{}, zap.NewNop())
		err := runner(context.Background(), target, sandboxfiles.Request{Operation: "list"}, nil, nil)
		require.ErrorIs(t, err, sandboxfiles.ErrUnavailable)
	})
}
