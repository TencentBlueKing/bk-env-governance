package tcaplus

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

// credentialPurposeOMS 是解析 OMS 签名密钥时写入凭证使用审计的用途。
const credentialPurposeOMS = "tcaplus_oms"

// bindOMSCredential 按组件选择的空间级 generic 凭证（key 为 SecretId，value 为 SecretKey）解析 OMS 密钥并写入 ctx。
//
// OMS 密钥按 App 授权，平台不提供全局密钥。未选择凭证时原样返回 ctx，
// 由 OMS 客户端在发出请求前报 ErrOMSCredentialMissing；ctx 已携带密钥（入口间互相委托）时不重复解析。
func (p *tcaplusPlugin) bindOMSCredential(
	ctx context.Context, rawConfig map[string]interface{},
) (context.Context, error) {
	if _, ok := OMSCredentialFrom(ctx); ok {
		return ctx, nil
	}
	credentialID := configString(rawConfig, "oms_credential_id")
	if credentialID == "" {
		return ctx, nil
	}
	spaceID := configString(rawConfig, "space_id")
	if spaceID == "" {
		return nil, types.ErrValidation("space_id", "space_id is required to resolve the tcaplus OMS credential")
	}
	if p.credResolver == nil {
		return nil, types.ErrPrerequisiteNotMet("tcaplus credential resolver is not configured")
	}
	cred, err := p.credResolver.ResolveGeneric(ctx, spaceID, credentialID, credgrpc.ResolveOptions{
		Purpose:      credentialPurposeOMS,
		ResourceType: "component_instance",
		ResourceID:   componentIDFromState(rawConfig, nil),
	})
	switch {
	case errors.Is(err, credgrpc.ErrCredentialUnavailable):
		return nil, types.ErrPrerequisiteNotMet(fmt.Sprintf(
			"Tcaplus OMS 凭证不存在或已禁用: oms_credential_id=%s；请恢复该凭证，或在组件配置中更换凭证后重新发布", credentialID))
	case errors.Is(err, credgrpc.ErrCredentialDataInvalid):
		return nil, types.ErrValidation("oms_credential_id", fmt.Sprintf(
			"credential %s must be a generic credential with key (SecretId) and value (SecretKey)", credentialID))
	case err != nil:
		return nil, types.ErrOperationFailed("resolve tcaplus OMS credential", err)
	}
	return WithOMSCredential(ctx, OMSCredential{SecretID: cred.Username, SecretKey: cred.Password}), nil
}

func configString(rawConfig map[string]interface{}, key string) string {
	v, _ := rawConfig[key].(string)
	return strings.TrimSpace(v)
}
