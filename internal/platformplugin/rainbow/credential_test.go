package rainbow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

type stubCredentialClient struct {
	cred    *credgrpc.RainbowCredential
	err     error
	spaceID string
	opts    credgrpc.ResolveOptions
}

func (s *stubCredentialClient) ResolveRainbow(
	_ context.Context,
	spaceID string,
	opts credgrpc.ResolveOptions,
) (*credgrpc.RainbowCredential, error) {
	s.spaceID = spaceID
	s.opts = opts
	if s.err != nil {
		return nil, s.err
	}
	return s.cred, nil
}

func testDefaultCred() pluginconfig.RainbowDefaultCredential {
	return pluginconfig.RainbowDefaultCredential{UserID: "default-user", UserKey: "default-key"}
}

func TestCredResolver_Resolve_UsesSpaceCredential(t *testing.T) {
	stub := &stubCredentialClient{
		cred: &credgrpc.RainbowCredential{UserID: "space-user", UserKey: "space-key"},
	}
	resolver := NewCredResolver(stub, testDefaultCred())

	got, err := resolver.Resolve(context.Background(), "space-1", ResolveOptions{
		Purpose:             "create",
		ComponentInstanceID: "inst-1",
	})
	require.NoError(t, err)
	assert.Equal(t, &credgrpc.RainbowCredential{UserID: "space-user", UserKey: "space-key"}, got)
	assert.Equal(t, credgrpc.ResolveOptions{
		Purpose:      "create",
		ResourceType: "component_instance",
		ResourceID:   "inst-1",
	}, stub.opts)
}

func TestCredResolver_Resolve_FallsBackToDefaultWhenSpaceMissing(t *testing.T) {
	stub := &stubCredentialClient{err: credgrpc.ErrCredentialNotFound}
	resolver := NewCredResolver(stub, testDefaultCred())

	got, err := resolver.Resolve(context.Background(), "space-1", ResolveOptions{Purpose: "create"})
	require.NoError(t, err)
	assert.Equal(t, &credgrpc.RainbowCredential{UserID: "default-user", UserKey: "default-key"}, got)
}

func TestCredResolver_Resolve_ReturnsCredentialMissingWhenBothMissing(t *testing.T) {
	stub := &stubCredentialClient{err: credgrpc.ErrCredentialNotFound}
	resolver := NewCredResolver(stub, pluginconfig.RainbowDefaultCredential{})

	_, err := resolver.Resolve(context.Background(), "space-1", ResolveOptions{})
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeCredentialMissing, types.GetErrorCode(err))
}

func TestCredResolver_Resolve_PropagatesRPCErrorWithoutFallback(t *testing.T) {
	rpcErr := errors.New("rpc unavailable")
	stub := &stubCredentialClient{err: rpcErr}
	resolver := NewCredResolver(stub, testDefaultCred())

	_, err := resolver.Resolve(context.Background(), "space-1", ResolveOptions{})
	require.Error(t, err)
	assert.ErrorIs(t, err, rpcErr)
}

func TestCredResolver_Resolve_PropagatesResolveErrorForEmptySpaceID(t *testing.T) {
	rpcErr := errors.New("invalid space id")
	stub := &stubCredentialClient{err: rpcErr}
	resolver := NewCredResolver(stub, testDefaultCred())

	_, err := resolver.Resolve(context.Background(), "", ResolveOptions{})
	require.Error(t, err)
	assert.ErrorIs(t, err, rpcErr)
	assert.Empty(t, stub.spaceID)
}

func TestNewCredResolver_PanicsWhenClientNil(t *testing.T) {
	assert.Panics(t, func() {
		NewCredResolver(nil, testDefaultCred())
	})
}
