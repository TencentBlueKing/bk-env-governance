package sandbox

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	cred "github.com/Tencent/bk-env-governance/pkg/credential"
)

type registryResolver struct {
	password string
	spaces   []string
}

func (r *registryResolver) ResolveGeneric(_ context.Context, spaceID, _ string, _ cred.ResolveOptions) (*cred.GenericCredential, error) {
	r.spaces = append(r.spaces, spaceID)
	return &cred.GenericCredential{Username: "reader", Password: r.password}, nil
}

func TestPullSecretLifecycle(t *testing.T) {
	ctx := t.Context()
	r := &registryResolver{password: "first"}
	env := newTestEnv(t, nil, WithCredentialResolver(r))
	config := env.enrich(baseConfig())
	config["image_pull_credential_id"] = "registry-1"
	_, err := env.plugin.Create(ctx, config)
	require.NoError(t, err)
	name := pullSecretName(testSpaceID, "registry-1")
	secrets := env.core.CoreV1().Secrets(testNamespace)
	secret, err := secrets.Get(ctx, name, metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, corev1.SecretTypeDockerConfigJson, secret.Type)
	require.Equal(t, managedByValue, secret.Labels[labelManagedBy])
	require.Equal(t, testSpaceID, secret.Labels[labelSpaceID])
	require.JSONEq(t, `{"auths":{"mirrors.tencent.com":{"auth":"cmVhZGVyOmZpcnN0"}}}`, string(secret.Data[corev1.DockerConfigJsonKey]))
	refs, found, err := unstructured.NestedSlice(env.instance(t, testInstance0).Object, "spec", "podTemplate", "imagePullSecrets")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, []any{map[string]any{"name": name}}, refs)
	r.password = "second"
	_, err = env.plugin.Update(ctx, config)
	require.NoError(t, err)
	secret, err = secrets.Get(ctx, name, metav1.GetOptions{})
	require.NoError(t, err)
	require.JSONEq(t, `{"auths":{"mirrors.tencent.com":{"auth":"cmVhZGVyOnNlY29uZA=="}}}`, string(secret.Data[corev1.DockerConfigJsonKey]))
	other := env.enrichFor(baseConfig(), "cmp-2", "space-2", "env-2")
	other["image_pull_credential_id"] = "registry-1"
	_, err = env.plugin.Create(ctx, other)
	require.NoError(t, err)
	list, err := secrets.List(ctx, metav1.ListOptions{})
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	otherList, err := env.core.CoreV1().Secrets("bkenv-sbx-space-2").List(ctx, metav1.ListOptions{})
	require.NoError(t, err)
	require.Len(t, otherList.Items, 1)
	require.Equal(t, "space-2", otherList.Items[0].Labels[labelSpaceID])
	require.Equal(t, []string{testSpaceID, testSpaceID, "space-2"}, r.spaces)
}

func TestPullSecretOwnership(t *testing.T) {
	env := newTestEnv(t, nil, WithCredentialResolver(&registryResolver{password: "password"}))
	config := env.enrich(baseConfig())
	config["image_pull_credential_id"] = "registry-1"
	name := pullSecretName(testSpaceID, "registry-1")
	secrets := env.core.CoreV1().Secrets(testNamespace)
	_, err := secrets.Create(t.Context(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name}}, metav1.CreateOptions{})
	require.NoError(t, err)
	_, err = env.plugin.Create(t.Context(), config)
	require.Error(t, err)
	actual, err := secrets.Get(t.Context(), name, metav1.GetOptions{})
	require.NoError(t, err)
	require.Empty(t, actual.Data)
}

func TestPullSecretRejectsNonInternalRegistry(t *testing.T) {
	env := newTestEnv(t, nil, WithCredentialResolver(&registryResolver{password: "password"}))
	config := env.enrich(baseConfig())
	config["image"] = "registry.example.com/team/app:v1"
	config["image_pull_credential_id"] = "registry-1"
	_, err := env.plugin.Create(t.Context(), config)
	require.Error(t, err)
	require.Contains(t, err.Error(), defaultImageRegistry)
}
