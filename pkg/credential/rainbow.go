package credential

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// RainbowCredential 表示七彩石 Admin API 鉴权凭证。
type RainbowCredential struct {
	UserID  string
	UserKey string
}

// IsValid 当 user_id 与 user_key 均非空时返回 true。
func (r RainbowCredential) IsValid() bool {
	return r.UserID != "" && r.UserKey != ""
}

// ResolveRainbow 从 credential-service 解析空间级 type=rainbow 凭证。
func (c *Client) ResolveRainbow(
	ctx context.Context,
	spaceID string,
	opts ResolveOptions,
) (*RainbowCredential, error) {
	data, err := c.resolve(ctx, spaceID, model.CredTypeRainbow, opts)
	if err != nil {
		return nil, err
	}

	cred := RainbowCredential{
		UserID:  data["user_id"],
		UserKey: data["user_key"],
	}
	if !cred.IsValid() {
		return nil, ErrCredentialDataInvalid
	}

	return &cred, nil
}
