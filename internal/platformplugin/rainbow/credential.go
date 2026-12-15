// Package rainbow provides Rainbow credential access for platform-plugin.
package rainbow

import (
	"context"
	"errors"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

type credClient interface {
	ResolveRainbow(
		ctx context.Context,
		spaceID string,
		opts credgrpc.ResolveOptions,
	) (*credgrpc.RainbowCredential, error)
}

// ResolveOptions carries audit context for credential-service calls.
type ResolveOptions struct {
	Purpose             string
	ComponentInstanceID string
}

func (o ResolveOptions) toCredResolveOptions() credgrpc.ResolveOptions {
	return credgrpc.ResolveOptions{
		Purpose:      o.Purpose,
		ResourceType: "component_instance",
		ResourceID:   o.ComponentInstanceID,
	}
}

// CredResolver resolves rainbow credentials with space-level priority over system default.
type CredResolver struct {
	credCli     credClient
	defaultCred pluginconfig.RainbowDefaultCredential
}

// NewCredResolver constructs CredResolver. credCli must be non-nil; wire it at platform-plugin startup.
func NewCredResolver(credCli credClient, defaultCred pluginconfig.RainbowDefaultCredential) *CredResolver {
	if credCli == nil {
		panic("rainbow: credCli is required")
	}
	return &CredResolver{defaultCred: defaultCred, credCli: credCli}
}

// Resolve returns rainbow credentials using space-level credential first, then system default.
func (r *CredResolver) Resolve(
	ctx context.Context,
	spaceID string,
	opts ResolveOptions,
) (*credgrpc.RainbowCredential, error) {
	cred, err := r.credCli.ResolveRainbow(ctx, spaceID, opts.toCredResolveOptions())
	if err == nil {
		return cred, nil
	}
	if !errors.Is(err, credgrpc.ErrCredentialNotFound) {
		return nil, err
	}

	if cred := r.parseDefaultCred(); cred != nil {
		return cred, nil
	}
	return nil, types.ErrCredentialMissing()
}

func (r *CredResolver) parseDefaultCred() *credgrpc.RainbowCredential {
	cred := credgrpc.RainbowCredential{
		UserID:  r.defaultCred.UserID,
		UserKey: r.defaultCred.UserKey,
	}
	if !cred.IsValid() {
		return nil
	}
	return &cred
}
