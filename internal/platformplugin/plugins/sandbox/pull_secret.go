package sandbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/distribution/reference"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	cred "github.com/Tencent/bk-env-governance/pkg/credential"
)

// defaultImageRegistry 为内部统一容器镜像仓库域名。
const defaultImageRegistry = "mirrors.tencent.com"

// RegistryCredentialResolver 按空间及 ID 解析业务镜像仓库凭证（复用 generic 凭证）。
type RegistryCredentialResolver interface {
	ResolveGeneric(context.Context, string, string, cred.ResolveOptions) (*cred.GenericCredential, error)
}

// WithCredentialResolver 注入凭证服务客户端。
func WithCredentialResolver(resolver RegistryCredentialResolver) Option {
	return func(p *sandboxPlugin) { p.credResolver = resolver }
}

func pullSecretName(spaceID, credentialID string) string {
	sum := sha256.Sum256([]byte(spaceID + "\x00" + credentialID))
	return fmt.Sprintf("bkenv-pull-%x", sum[:16])
}

func (p *sandboxPlugin) ensurePullSecret(ctx context.Context, c *clients, t *target, cfg *managedConfig) error {
	id := cfg.ImagePullCredentialID
	if id == "" {
		return nil
	}
	if p.credResolver == nil {
		return types.ErrPrerequisiteNotMet("镜像凭证解析器未配置")
	}
	generic, err := p.credResolver.ResolveGeneric(ctx, t.SpaceID, id, cred.ResolveOptions{
		Purpose: "sandbox_image_pull", ResourceType: "component_instance", ResourceID: t.ComponentID,
	})
	switch {
	case errors.Is(err, cred.ErrCredentialUnavailable), errors.Is(err, cred.ErrCredentialDataInvalid):
		return types.ErrValidation("image_pull_credential_id", err.Error())
	case err != nil:
		return types.ErrOperationFailed("解析镜像拉取凭证", err)
	}
	image, err := reference.ParseNormalizedNamed(cfg.Image)
	if err != nil || !strings.EqualFold(reference.Domain(image), defaultImageRegistry) {
		return types.ErrValidation("image_pull_credential_id", "仅支持为 "+defaultImageRegistry+" 镜像配置拉取凭证")
	}
	auth := base64.StdEncoding.EncodeToString([]byte(generic.Username + ":" + generic.Password))
	auths := map[string]any{defaultImageRegistry: map[string]string{"auth": auth}}
	payload, err := json.Marshal(map[string]any{"auths": auths})
	if err != nil {
		return types.ErrInternal(err)
	}
	name := pullSecretName(t.SpaceID, id)
	secrets := c.core.CoreV1().Secrets(t.Namespace)
	// 空间内各实例共用同一凭证引用，同时首次创建和后续轮换均可能冲突。
	return retry.OnError(retry.DefaultRetry, func(err error) bool {
		return apierrors.IsAlreadyExists(err) || apierrors.IsConflict(err)
	}, func() error {
		existing, err := secrets.Get(ctx, name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			_, err = secrets.Create(ctx, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: t.Namespace,
					Labels: map[string]string{labelManagedBy: managedByValue, labelSpaceID: t.SpaceID}},
				Type: corev1.SecretTypeDockerConfigJson, Data: map[string][]byte{corev1.DockerConfigJsonKey: payload},
			}, metav1.CreateOptions{})
			return err
		}
		if err != nil {
			return err
		}
		if existing.Labels[labelManagedBy] != managedByValue || existing.Labels[labelSpaceID] != t.SpaceID ||
			existing.Type != corev1.SecretTypeDockerConfigJson {
			return types.ErrResourceNotOwned("Secret", name, t.Namespace)
		}
		if bytes.Equal(existing.Data[corev1.DockerConfigJsonKey], payload) {
			return nil
		}
		existing.Data = map[string][]byte{corev1.DockerConfigJsonKey: payload}
		_, err = secrets.Update(ctx, existing, metav1.UpdateOptions{})
		return err
	})
}
