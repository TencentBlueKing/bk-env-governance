// Package auth provides package functionality.
package auth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestGetUserInfo_FullMetadata(t *testing.T) {
	t.Parallel()
	md := metadata.Pairs(
		"x-user-id", "uid-001",
		"x-user-name", "zhangsan",
		"x-user-display-name", "张三",
	)
	ctx := metadata.NewIncomingContext(context.Background(), md)

	info := GetUserInfo(ctx)
	if info.UserID != "uid-001" {
		t.Fatalf("UserID: got %q, want %q", info.UserID, "uid-001")
	}
	if info.Username != "zhangsan" {
		t.Fatalf("Username: got %q, want %q", info.Username, "zhangsan")
	}
	if info.DisplayName != "张三" {
		t.Fatalf("DisplayName: got %q, want %q", info.DisplayName, "张三")
	}
}

func TestGetUserInfo_PartialMetadata(t *testing.T) {
	t.Parallel()
	md := metadata.Pairs("x-user-id", "uid-002")
	ctx := metadata.NewIncomingContext(context.Background(), md)

	info := GetUserInfo(ctx)
	if info.UserID != "uid-002" {
		t.Fatalf("UserID: got %q, want %q", info.UserID, "uid-002")
	}
	if info.Username != "" {
		t.Fatalf("Username: got %q, want empty", info.Username)
	}
	if info.DisplayName != "" {
		t.Fatalf("DisplayName: got %q, want empty", info.DisplayName)
	}
}

func TestGetUserInfo_NoMetadata(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	info := GetUserInfo(ctx)
	if info.UserID != "" || info.Username != "" || info.DisplayName != "" {
		t.Fatalf("expected empty UserInfo, got %+v", info)
	}
}

func TestGetUserID(t *testing.T) {
	t.Parallel()
	md := metadata.Pairs("x-user-id", "uid-003")
	ctx := metadata.NewIncomingContext(context.Background(), md)

	if got := GetUserID(ctx); got != "uid-003" {
		t.Fatalf("GetUserID: got %q, want %q", got, "uid-003")
	}
}

func TestGetUsername(t *testing.T) {
	t.Parallel()
	md := metadata.Pairs("x-user-name", "lisi")
	ctx := metadata.NewIncomingContext(context.Background(), md)

	if got := GetUsername(ctx); got != "lisi" {
		t.Fatalf("GetUsername: got %q, want %q", got, "lisi")
	}
}

func TestGetOperator_PrefersUsername(t *testing.T) {
	t.Parallel()
	md := metadata.Pairs(
		"x-user-id", "uid-004",
		"x-user-name", "wangwu",
	)
	ctx := metadata.NewIncomingContext(context.Background(), md)

	if got := GetOperator(ctx); got != "wangwu" {
		t.Fatalf("GetOperator: got %q, want %q", got, "wangwu")
	}
}

func TestGetOperator_FallbackToUserID(t *testing.T) {
	t.Parallel()
	md := metadata.Pairs("x-user-id", "uid-005")
	ctx := metadata.NewIncomingContext(context.Background(), md)

	if got := GetOperator(ctx); got != "uid-005" {
		t.Fatalf("GetOperator: got %q, want %q", got, "uid-005")
	}
}

func TestGetOperator_FallbackToSystem(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	if got := GetOperator(ctx); got != "system" {
		t.Fatalf("GetOperator: got %q, want %q", got, "system")
	}
}

func TestForwardUserIdentity(t *testing.T) {
	ctx := WithUserInfo(context.Background(), UserInfo{UserID: "u", Username: "alice"})
	ctx = metadata.AppendToOutgoingContext(ctx, metadataKeyUsername, "stale", "trace-id", "trace")
	err := ForwardUserIdentity(ctx, "/task.TaskService/CreateTask", nil, nil, nil,
		func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
			md, _ := metadata.FromOutgoingContext(ctx)
			require.Equal(t, []string{"alice"}, md.Get(metadataKeyUsername))
			require.Equal(t, []string{"u"}, md.Get(metadataKeyUserID))
			require.Equal(t, []string{"trace"}, md.Get("trace-id"))
			return nil
		})
	require.NoError(t, err)
}
