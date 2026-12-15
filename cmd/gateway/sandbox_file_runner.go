package main

import (
	"context"
	"errors"
	"io"
	"strings"

	"go.uber.org/zap"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/sandbox"
	"github.com/Tencent/bk-env-governance/internal/sandboxfiles"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/e2b"
)

type e2bConnector interface {
	ConnectSandboxInNamespace(ctx context.Context, namespace, sandboxID string) (sandboxfiles.E2BSession, error)
}

type e2bClientAdapter struct {
	client *e2b.Client
}

func (a e2bClientAdapter) ConnectSandboxInNamespace(
	ctx context.Context, namespace, sandboxID string,
) (sandboxfiles.E2BSession, error) {
	return a.client.ConnectSandboxInNamespace(ctx, namespace, sandboxID)
}

func newSandboxFileRunner(settings config.SandboxFilesConfig, logger *zap.Logger) fileRunner {
	if logger == nil {
		logger = zap.NewNop()
	}

	var e2bConn e2bConnector
	if settings.E2B.Enabled() {
		client, err := e2b.New(e2b.Config{
			APIURL:     strings.TrimSpace(settings.E2B.APIURL),
			SandboxURL: strings.TrimSpace(settings.E2B.SandboxURL),
			APIKey:     strings.TrimSpace(settings.E2B.APIKey),
			Logger:     logger,
		})
		if err != nil {
			logger.Error("无法初始化沙箱文件 E2B 客户端", zap.Error(err))
		} else {
			e2bConn = e2bClientAdapter{client: client}
		}
	}

	return buildSandboxFileRunner(e2bConn, logger)
}

func buildSandboxFileRunner(e2bConn e2bConnector, logger *zap.Logger) fileRunner {
	if logger == nil {
		logger = zap.NewNop()
	}
	if e2bConn == nil {
		return func(
			context.Context, *componentpb.ResolveInstanceFileTargetResponse, sandboxfiles.Request, io.Reader, io.Writer,
		) error {
			return sandboxfiles.ErrUnavailable
		}
	}
	return func(
		ctx context.Context, target *componentpb.ResolveInstanceFileTargetResponse,
		req sandboxfiles.Request, in io.Reader, out io.Writer,
	) error {
		ns, err := sandbox.NamespaceForSpace(target.GetSpaceId())
		if err != nil {
			return sandboxfiles.ErrInvalid
		}
		instance := target.GetInstanceName()
		sess, err := e2bConn.ConnectSandboxInNamespace(ctx, ns, instance)
		if err == nil {
			return sandboxfiles.RunViaE2B(ctx, sess, req, in, out)
		}
		if errors.Is(err, e2b.ErrSandboxNotFound) {
			return sandboxfiles.ErrNotFound
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return err
		}
		logger.Warn("连接 E2B 沙箱数据面失败",
			zap.String("instance", instance),
			zap.String("namespace", ns),
			zap.Error(err))
		return sandboxfiles.ErrUnavailable
	}
}
