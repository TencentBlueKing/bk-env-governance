// Package auth provides package functionality.
package auth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"
)

func TestNewCredential_AcceptsWhitelistedTypes(t *testing.T) {
	t.Parallel()
	for _, credType := range []string{CredTypeAccessToken, CredTypeBkTicket, CredTypeBkToken} {
		cred := NewCredential(credType, "secret-value")
		require.Equal(t, credType, cred.Type)
		require.Equal(t, "secret-value", cred.Value)
		require.False(t, cred.IsEmpty())
	}
}

// 凭证类型会作为 key 拼进 X-Bkapi-Authorization 载荷，未知类型必须丢弃，
// 否则外部可传 bk_app_secret 之类的键覆盖应用凭证。
func TestNewCredential_RejectsUnknownType(t *testing.T) {
	t.Parallel()
	for _, credType := range []string{"bk_app_secret", "bk_app_code", "bk_username", "", "BK_TICKET"} {
		cred := NewCredential(credType, "secret-value")
		require.True(t, cred.IsEmpty(), "credType %q should be rejected", credType)
	}
}

func TestNewCredential_RejectsEmptyValue(t *testing.T) {
	t.Parallel()
	require.True(t, NewCredential(CredTypeBkToken, "").IsEmpty())
	require.True(t, NewCredential(CredTypeBkToken, "   ").IsEmpty())
}

func TestUserAuthFromContext_FullMetadata(t *testing.T) {
	t.Parallel()
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"x-user-name", "zhangsan",
		"x-user-credential-type", CredTypeBkTicket,
		"x-user-credential-value", "ticket-value",
	))

	userAuth := UserAuthFromContext(ctx)
	require.Equal(t, "zhangsan", userAuth.Username)
	require.Equal(t, CredTypeBkTicket, userAuth.Cred.Type)
	require.Equal(t, "ticket-value", userAuth.Cred.Value)
}

// Bearer JWT / 网关 JWT 链路没有蓝鲸用户凭证，只有操作人，此时退回应用态调用。
func TestUserAuthFromContext_UsernameOnly(t *testing.T) {
	t.Parallel()
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-name", "lisi"))

	userAuth := UserAuthFromContext(ctx)
	require.Equal(t, "lisi", userAuth.Username)
	require.True(t, userAuth.Cred.IsEmpty())
}

func TestUserAuthFromContext_DropsInvalidCredType(t *testing.T) {
	t.Parallel()
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"x-user-name", "wangwu",
		"x-user-credential-type", "bk_app_secret",
		"x-user-credential-value", "forged",
	))

	userAuth := UserAuthFromContext(ctx)
	require.Equal(t, "wangwu", userAuth.Username)
	require.True(t, userAuth.Cred.IsEmpty())
}

func TestUserAuthFromContext_NoMetadata(t *testing.T) {
	t.Parallel()
	userAuth := UserAuthFromContext(context.Background())
	require.Empty(t, userAuth.Username)
	require.True(t, userAuth.Cred.IsEmpty())
}

func TestParsePassthroughCredential_PicksByPriority(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		raw      string
		wantType string
		wantVal  string
	}{
		{
			name:     "三种 key 选用 bk_ticket",
			raw:      `{"bk_ticket":"t1","bk_token":"k1","access_token":"a1"}`,
			wantType: CredTypeBkTicket,
			wantVal:  "t1",
		},
		{
			name:     "无 bk_ticket 选用 bk_token",
			raw:      `{"bk_token":"k1","access_token":"a1"}`,
			wantType: CredTypeBkToken,
			wantVal:  "k1",
		},
		{
			name:     "仅 access_token",
			raw:      `{"access_token":"a1"}`,
			wantType: CredTypeAccessToken,
			wantVal:  "a1",
		},
		{
			name:     "空字符串跳过",
			raw:      `{"bk_ticket":"","bk_token":"k1"}`,
			wantType: CredTypeBkToken,
			wantVal:  "k1",
		},
		{
			name:     "空白跳过",
			raw:      `{"bk_ticket":"   ","bk_token":"k1"}`,
			wantType: CredTypeBkToken,
			wantVal:  "k1",
		},
		{
			name:     "非字符串值跳过",
			raw:      `{"bk_ticket":123,"bk_token":"k1"}`,
			wantType: CredTypeBkToken,
			wantVal:  "k1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cred, err := ParsePassthroughCredential(tt.raw)
			require.NoError(t, err)
			require.Equal(t, tt.wantType, cred.Type)
			require.Equal(t, tt.wantVal, cred.Value)
		})
	}
}

func TestParsePassthroughCredential_InvalidOrUnknownYieldsEmpty(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{name: "非法 JSON", raw: `{not-json`, wantErr: true},
		{name: "非对象", raw: `["bk_ticket"]`, wantErr: true},
		{name: "JSON null", raw: `null`, wantErr: true},
		{name: "未知 key", raw: `{"bk_app_secret":"s"}`},
		{name: "空对象", raw: `{}`},
		{name: "三个 key 全空", raw: `{"bk_ticket":"","bk_token":"   ","access_token":""}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cred, err := ParsePassthroughCredential(tt.raw)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.True(t, cred.IsEmpty())
			require.Empty(t, cred.Type)
		})
	}
}
