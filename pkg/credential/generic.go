package credential

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// GenericCredential 是 type=generic 凭证约定的账号形态：key 为用户名，value 为密码。
type GenericCredential struct {
	Username string
	Password string
}

// 凭证服务以错误码前缀表达不可用原因：不存在（含跨空间）、已禁用、已过期。
var unavailableCodes = []string{"CRD-NF-001", "CRD-VAL-005", "CRD-VAL-006"}

// ResolveGeneric 按凭证 ID 解析空间级 generic 凭证。
//
// 同一空间可有多条 generic 凭证，不能按类型取最新一条；空间归属、禁用 / 过期检查与用途审计
// 由凭证服务的 GetCredentialData 完成，不存在、属于其他空间、已禁用、已过期统一返回 ErrCredentialUnavailable。
func (c *Client) ResolveGeneric(
	ctx context.Context,
	spaceID, credentialID string,
	opts ResolveOptions,
) (*GenericCredential, error) {
	if strings.TrimSpace(spaceID) == "" || strings.TrimSpace(credentialID) == "" {
		return nil, fmt.Errorf("%w: space_id and credential_id are required", ErrCredentialUnavailable)
	}
	resp, err := c.grpc.GetCredentialData(ctx, &pb.GetCredentialDataRequest{
		SpaceId:      spaceID,
		CredentialId: credentialID,
		Purpose:      opts.Purpose,
		ResourceType: opts.ResourceType,
		ResourceId:   opts.ResourceID,
	})
	if err != nil {
		if isCredentialUnavailable(err) {
			return nil, fmt.Errorf("%w: %s", ErrCredentialUnavailable, credentialID)
		}
		return nil, err
	}
	if resp.GetType() != "" && resp.GetType() != model.CredTypeGeneric {
		return nil, fmt.Errorf("%w: credential %s is %s, not generic", ErrCredentialDataInvalid, credentialID, resp.GetType())
	}
	data, err := structpbToMap(resp.GetData())
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCredentialParse, err)
	}
	cred := &GenericCredential{Username: data["key"], Password: data["value"]}
	if cred.Username == "" || cred.Password == "" {
		return nil, fmt.Errorf("%w: generic credential requires key and value", ErrCredentialDataInvalid)
	}
	return cred, nil
}

func isCredentialUnavailable(err error) bool {
	if st, ok := status.FromError(err); ok && st.Code() == codes.NotFound {
		return true
	}
	msg := err.Error()
	for _, code := range unavailableCodes {
		if strings.Contains(msg, code) {
			return true
		}
	}
	return errors.Is(err, ErrCredentialNotFound)
}
