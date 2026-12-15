package sandbox

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestNamespaceForSpace(t *testing.T) {
	got, err := namespaceForSpace(" SPACE_Example ")
	require.NoError(t, err)
	require.Equal(t, "bkenv-sbx-space-example", got)
	got, err = namespaceForSpace(strings.Repeat("a", 53))
	require.NoError(t, err)
	require.Len(t, got, 63)
	for _, invalid := range []string{"", "_", strings.Repeat("a", 54)} {
		_, err := namespaceForSpace(invalid)
		require.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	}
}

func TestNamespaceOwnership(t *testing.T) {
	for _, tc := range []struct {
		name       string
		annotation string
		space      string
		phase      corev1.NamespacePhase
		want       string
	}{
		{"非托管", "", testSpaceID, corev1.NamespaceActive, types.ErrCodeResourceNotOwned},
		{"不同空间", managedByValue, "space-other", corev1.NamespaceActive, types.ErrCodeResourceNotOwned},
		{"正在删除", managedByValue, testSpaceID, corev1.NamespaceTerminating, types.ErrCodePrerequisiteNotMet},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t, nil)
			ctx := context.Background()
			_, err := env.core.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{Name: testNamespace,
					Annotations: map[string]string{annotationManaged: tc.annotation},
					Labels:      map[string]string{labelSpaceID: tc.space}},
				Status: corev1.NamespaceStatus{Phase: tc.phase},
			}, metav1.CreateOptions{})
			require.NoError(t, err)
			for _, mutate := range []func(context.Context, map[string]any) (any, error){env.plugin.Create, env.plugin.Update} {
				_, err = mutate(ctx, env.enrich(baseConfig()))
				require.Equal(t, tc.want, types.GetErrorCode(err))
			}
			require.Empty(t, env.listInstances(t, testNamespace))
			_, err = env.plugin.Delete(ctx, env.enrich(baseConfig()))
			require.NoError(t, err)
			_, err = env.core.CoreV1().Namespaces().Get(ctx, testNamespace, metav1.GetOptions{})
			require.NoError(t, err, "不能回收非本空间的新鲜命名空间或正在删除的命名空间")
		})
	}
}
