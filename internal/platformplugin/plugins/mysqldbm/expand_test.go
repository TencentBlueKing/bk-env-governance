package mysqldbm

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

func TestExpandSubResources_NormalAndNormalized(t *testing.T) {
	p := newTestPlugin(&stubDBMClient{})
	req := &pkgplugin.ExpandRequest{
		InstanceType:    string(types.InstanceTypeManaged),
		TemplateVersion: "v1.1.0",
		Policies: []pkgplugin.ResolvedPolicy{
			{
				Field: "accounts",
				Key:   "account/app_user",
				Item: map[string]any{
					"name":     "app_user",
					"password": "Secr3t_Pwd!",
					"grants": []any{
						map[string]any{
							"access_db": "order_db",
							"dml":       []any{"UPDATE", "select", "INSERT", "select"},
							"ddl":       []any{"DROP", "create"},
						},
						map[string]any{
							"access_db": "user_db",
							"dml":       []any{"SELECT"},
							"glob":      []any{"SHOW DATABASES", "process", "PROCESS"},
						},
					},
				},
			},
		},
	}

	res, err := p.ExpandSubResources(context.Background(), req)
	require.NoError(t, err)
	require.Len(t, res.Resources, 1)

	sub := res.Resources[0]
	assert.Equal(t, "account", sub.SubType)
	assert.Equal(t, "account/app_user", sub.SlotKey)
	assert.Equal(t, "account/app_user", sub.PolicyKey)
	assert.Empty(t, sub.ParentType)
	assert.Empty(t, sub.ParentKey)
	assert.Equal(t, "app_user", sub.Spec["name"])
	assert.Equal(t, "Secr3t_Pwd!", sub.Spec["password"])

	grants, ok := sub.Spec["grants"].([]map[string]any)
	require.True(t, ok)
	require.Len(t, grants, 2)
	assert.Equal(t, "order_db", grants[0]["access_db"])
	assert.Equal(t, []string{"insert", "select", "update"}, grants[0]["dml"])
	assert.Equal(t, []string{"create", "drop"}, grants[0]["ddl"])
	assert.Equal(t, []string{}, grants[0]["glob"])

	assert.Equal(t, "user_db", grants[1]["access_db"])
	assert.Equal(t, []string{"select"}, grants[1]["dml"])
	assert.Equal(t, []string{}, grants[1]["ddl"])
	assert.Equal(t, []string{"process", "show databases"}, grants[1]["glob"])
}

func TestExpandSubResources_EmptyPolicies_ReturnsEmptySlice(t *testing.T) {
	p := newTestPlugin(&stubDBMClient{})

	res, err := p.ExpandSubResources(context.Background(), &pkgplugin.ExpandRequest{
		InstanceType: string(types.InstanceTypeManaged),
		Policies:     nil,
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Empty(t, res.Resources)
}

func TestExpandSubResources_Deterministic(t *testing.T) {
	p := newTestPlugin(&stubDBMClient{})

	reqA := &pkgplugin.ExpandRequest{
		InstanceType: string(types.InstanceTypeManaged),
		Policies: []pkgplugin.ResolvedPolicy{
			{
				Field: "accounts",
				Key:   "account/app_rw",
				Item: map[string]any{
					"name":     "app_rw",
					"password": "Secr3t_Pwd!",
					"grants": []any{
						map[string]any{"access_db": "db_b", "dml": []any{"insert", "select"}},
						map[string]any{"access_db": "db_a", "dml": []any{"SELECT", "DELETE", "select"}},
					},
				},
			},
		},
	}
	reqB := &pkgplugin.ExpandRequest{
		InstanceType: string(types.InstanceTypeManaged),
		Policies: []pkgplugin.ResolvedPolicy{
			{
				Field: "accounts",
				Key:   "account/app_rw",
				Item: map[string]any{
					"name":     "app_rw",
					"password": "Secr3t_Pwd!",
					"grants": []any{
						map[string]any{"access_db": "db_a", "dml": []any{"delete", "select"}},
						map[string]any{"access_db": "db_b", "dml": []any{"SELECT", "INSERT"}},
					},
				},
			},
		},
	}

	resA, err := p.ExpandSubResources(context.Background(), reqA)
	require.NoError(t, err)
	resB, err := p.ExpandSubResources(context.Background(), reqB)
	require.NoError(t, err)
	assert.Equal(t, resA, resB)
}

func TestExpandSubResources_InvalidInput_ReturnsValidationError(t *testing.T) {
	p := newTestPlugin(&stubDBMClient{})

	cases := []struct {
		name     string
		policies []pkgplugin.ResolvedPolicy
	}{
		{
			name: "unknown policy field",
			policies: []pkgplugin.ResolvedPolicy{
				{Field: "listeners", Key: "HTTP-80", Item: map[string]any{"name": "app"}},
			},
		},
		{
			name: "missing name",
			policies: []pkgplugin.ResolvedPolicy{
				{Field: "accounts", Item: map[string]any{"grants": []any{map[string]any{"access_db": "%"}}}},
			},
		},
		{
			name: "invalid name pattern",
			policies: []pkgplugin.ResolvedPolicy{
				{Field: "accounts", Item: map[string]any{"name": "1bad-name", "grants": []any{map[string]any{"access_db": "%"}}}},
			},
		},
		{
			name: "missing password",
			policies: []pkgplugin.ResolvedPolicy{
				{Field: "accounts", Item: map[string]any{"name": "app_user", "grants": []any{map[string]any{"access_db": "%"}}}},
			},
		},
		{
			name: "unknown field in account item",
			policies: []pkgplugin.ResolvedPolicy{
				{
					Field: "accounts",
					Item: map[string]any{
						"name":   "app_user",
						"extra":  true,
						"grants": []any{map[string]any{"access_db": "%"}},
					},
				},
			},
		},
		{
			name: "empty grants",
			policies: []pkgplugin.ResolvedPolicy{
				{Field: "accounts", Item: map[string]any{"name": "app_user", "password": "Secr3t_Pwd!", "grants": []any{}}},
			},
		},
		{
			name: "missing access_db",
			policies: []pkgplugin.ResolvedPolicy{
				{
					Field: "accounts",
					Item: map[string]any{
						"name":     "app_user",
						"password": "Secr3t_Pwd!",
						"grants":   []any{map[string]any{"dml": []any{"select"}}},
					},
				},
			},
		},
		{
			name: "unknown field in grant item",
			policies: []pkgplugin.ResolvedPolicy{
				{
					Field: "accounts",
					Item: map[string]any{
						"name":     "app_user",
						"password": "Secr3t_Pwd!",
						"grants":   []any{map[string]any{"access_db": "%", "unknown": "x"}},
					},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := p.ExpandSubResources(context.Background(), &pkgplugin.ExpandRequest{
				InstanceType: string(types.InstanceTypeManaged),
				Policies:     tc.policies,
			})
			requirePluginErrorCode(t, err, types.ErrCodeValidationError)
		})
	}
}

// 策略展开：来源机器按 IP 去重、排序；不填时子资源 spec 不出现 source_ips；非法 IP 报错
func TestExpandSubResources_SourceIPs(t *testing.T) {
	p := newTestPlugin(&stubDBMClient{})
	baseItem := func() map[string]any {
		return map[string]any{
			"name":     "app_user",
			"password": "Secr3t_Pwd!",
			"grants":   []any{map[string]any{"access_db": "app_db", "dml": []any{"select"}}},
		}
	}

	t.Run("normalized", func(t *testing.T) {
		item := baseItem()
		item["source_ips"] = []any{
			map[string]any{"ip": " 10.0.0.2 "},
			map[string]any{"ip": "10.0.0.1", "bk_host_id": float64(7)},
			map[string]any{"ip": "10.0.0.2"},
		}
		res, err := p.ExpandSubResources(context.Background(), &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{{Field: "accounts", Key: "account/app_user", Item: item}},
		})
		require.NoError(t, err)
		require.Len(t, res.Resources, 1)
		assert.Equal(t, []map[string]any{
			{"ip": "10.0.0.1", "bk_host_id": 7},
			{"ip": "10.0.0.2"},
		}, res.Resources[0].Spec["source_ips"])
	})

	t.Run("omitted", func(t *testing.T) {
		res, err := p.ExpandSubResources(context.Background(), &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{{Field: "accounts", Key: "account/app_user", Item: baseItem()}},
		})
		require.NoError(t, err)
		assert.NotContains(t, res.Resources[0].Spec, "source_ips")
	})

	t.Run("invalid ip", func(t *testing.T) {
		item := baseItem()
		item["source_ips"] = []any{map[string]any{"ip": "not-an-ip"}}
		_, err := p.ExpandSubResources(context.Background(), &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{{Field: "accounts", Key: "account/app_user", Item: item}},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid ip")
	})
}
