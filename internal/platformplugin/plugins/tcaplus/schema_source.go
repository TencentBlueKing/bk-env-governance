package tcaplus

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

// credentialPurposeSchema 是拉取表结构包时写入凭证使用审计的用途。
const credentialPurposeSchema = "tcaplus_schema"

// CredentialResolver 按 ID 解析空间级 generic 凭证（key 为用户名，value 为密码）。
type CredentialResolver interface {
	ResolveGeneric(
		ctx context.Context, spaceID, credentialID string, opts credgrpc.ResolveOptions,
	) (*credgrpc.GenericCredential, error)
}

// WithCredentialResolver 注入业务 bkrepo 凭证解析器。
func WithCredentialResolver(resolver CredentialResolver) Option {
	return func(p *tcaplusPlugin) { p.credResolver = resolver }
}

// EnrichConfig 从请求上下文注入 space_id 与 environment_name，供解析业务仓库账号与派生 Zone 名称。
func (p *tcaplusPlugin) EnrichConfig(_ types.ActionType, config map[string]interface{}, actx plugin.ActionContext) {
	plugin.InjectContextString(config, actx, "space_id", "space_id")
	plugin.InjectContextString(config, actx, "environment_name", "environment_name")
}

func (s inputSchemaSource) usesBusinessRepo() bool {
	return s.CredentialID != "" || s.Project != "" || s.Repo != ""
}

func validateBusinessRepo(s inputSchemaSource) error {
	if !s.usesBusinessRepo() {
		return nil
	}
	if strings.TrimSpace(s.CredentialID) == "" || strings.TrimSpace(s.Project) == "" || strings.TrimSpace(s.Repo) == "" {
		return types.ErrValidation("schema_source", "credential_id, project and repo must be set together")
	}
	return nil
}

// resolveSchema 拉取并解析组件声明的表结构包；声明了业务仓库时先按凭证 ID 解析账号。
func (p *tcaplusPlugin) resolveSchema(ctx context.Context, input createInput) (*bkrepo.Manifest, error) {
	if p.resolver == nil {
		return nil, types.ErrPrerequisiteNotMet("tcaplus schema resolver is not configured")
	}
	repository, err := p.businessRepository(ctx, input)
	if err != nil {
		return nil, err
	}
	manifest, err := p.resolver.Resolve(ctx, bkrepo.ResolveRequest{
		BkBizID: input.BkBizID,
		Source: bkrepo.SchemaSource{
			Branch:   input.SchemaSource.Branch,
			Version:  input.SchemaSource.Version,
			Artifact: input.SchemaSource.Artifact,
		},
		WorkDir:    filepath.Join(p.runtimeDir, input.ComponentID),
		Repository: repository,
	})
	if err != nil {
		return nil, types.ErrOperationFailed("resolve tcaplus schema artifact", err)
	}
	return manifest, nil
}

func (p *tcaplusPlugin) businessRepository(ctx context.Context, input createInput) (*bkrepo.Repository, error) {
	src := input.SchemaSource
	if err := validateBusinessRepo(src); err != nil {
		return nil, err
	}
	if !src.usesBusinessRepo() {
		return nil, nil
	}
	if strings.TrimSpace(input.SpaceID) == "" {
		return nil, types.ErrValidation("space_id", "space_id is required to resolve the bkrepo credential")
	}
	if p.credResolver == nil {
		return nil, types.ErrPrerequisiteNotMet("tcaplus credential resolver is not configured")
	}
	cred, err := p.credResolver.ResolveGeneric(ctx, input.SpaceID, src.CredentialID, credgrpc.ResolveOptions{
		Purpose:      credentialPurposeSchema,
		ResourceType: "component_instance",
		ResourceID:   input.ComponentID,
	})
	switch {
	case errors.Is(err, credgrpc.ErrCredentialUnavailable):
		return nil, types.ErrPrerequisiteNotMet(fmt.Sprintf("bkrepo 凭证不存在或已禁用: credential_id=%s", src.CredentialID))
	case errors.Is(err, credgrpc.ErrCredentialDataInvalid):
		return nil, types.ErrValidation("schema_source.credential_id",
			fmt.Sprintf("credential %s must be a generic credential with key and value", src.CredentialID))
	case err != nil:
		return nil, types.ErrOperationFailed("resolve bkrepo credential", err)
	}
	return &bkrepo.Repository{
		Project:  src.Project,
		Repo:     src.Repo,
		Username: cred.Username,
		Password: cred.Password,
	}, nil
}
