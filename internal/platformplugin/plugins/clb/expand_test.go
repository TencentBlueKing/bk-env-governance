package clb

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

const testOwner = "cmp-clb"

func expandReq(t *testing.T, req *pkgplugin.ExpandRequest) ([]pkgplugin.DesiredSub, error) {
	t.Helper()
	if req.OwnerComponentID == "" {
		req.OwnerComponentID = testOwner
	}
	p := New(nil, zap.NewNop()).(*clbPlugin)
	res, err := p.ExpandSubResources(context.Background(), req)
	if err != nil {
		return nil, err
	}
	return res.Resources, nil
}

func expand(t *testing.T, policies ...pkgplugin.ResolvedPolicy) ([]pkgplugin.DesiredSub, error) {
	t.Helper()
	return expandReq(t, &pkgplugin.ExpandRequest{Policies: policies})
}

func listenerPolicy(protocol string, port int, extra map[string]any) pkgplugin.ResolvedPolicy {
	item := map[string]any{"protocol": protocol, "port": float64(port)}
	for k, v := range extra {
		item[k] = v
	}
	return pkgplugin.ResolvedPolicy{Field: policyListeners, Key: "listener/" + listenerKey(protocol, port), Item: item}
}

func namedListenerPolicy(name, protocol string, extra map[string]any) pkgplugin.ResolvedPolicy {
	item := map[string]any{"name": name, "protocol": protocol}
	for k, v := range extra {
		item[k] = v
	}
	return pkgplugin.ResolvedPolicy{Field: policyListeners, Key: "listener/" + name, Item: item}
}

func rulePolicy(key string, item map[string]any) pkgplugin.ResolvedPolicy {
	return pkgplugin.ResolvedPolicy{Field: policyRules, Key: key, Item: item}
}

func slots(subs []pkgplugin.DesiredSub) []string {
	out := make([]string, 0, len(subs))
	for _, s := range subs {
		out = append(out, s.SubType+":"+s.SlotKey)
	}
	return out
}

func TestExpand_Layer7RuleWithInstanceIDString(t *testing.T) {
	subs, err := expand(t,
		listenerPolicy("HTTP", 80, nil),
		rulePolicy("HTTP-80/order.example.com/api/v1", map[string]any{
			"listener": "HTTP-80", "domain": "order.example.com", "path": "/api/v1",
			"backends": "ins-b, ins-c,", "backend_port": float64(8080), "weight": float64(20),
		}),
	)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"listener:cmp-clb/HTTP-80",
		"rule:cmp-clb/HTTP-80/order.example.com/api/v1",
		"target_group:cmp-clb/HTTP-80/order.example.com/api/v1",
		"rs:cmp-clb/HTTP-80/order.example.com/api/v1/ins-b:8080",
		"rs:cmp-clb/HTTP-80/order.example.com/api/v1/ins-c:8080",
	}, slots(subs))

	lis, rule, tg, rs := subs[0], subs[1], subs[2], subs[3]
	assert.Equal(t, "listener/HTTP-80", lis.PolicyKey)
	assert.Equal(t, map[string]any{"protocol": "HTTP", "port": float64(80)}, lis.Spec)
	assert.Equal(t, &pkgplugin.Claim{Pool: "port/tcp", Value: 80}, lis.Claim)
	assert.Equal(t, subListener, rule.ParentType)
	assert.Equal(t, "cmp-clb/HTTP-80", rule.ParentKey)
	assert.Equal(t, map[string]any{"domain": "order.example.com", "path": "/api/v1", "scheduler": "WRR"}, rule.Spec)
	assert.Equal(t, subRule, tg.ParentType)
	assert.Equal(t, map[string]any{"protocol": "HTTP"}, tg.Spec)
	assert.Equal(t, subTargetGroup, rs.ParentType)
	assert.Equal(t, tg.SlotKey, rs.ParentKey)
	assert.Equal(t, map[string]any{"cloud_inst_id": "ins-b", "port": float64(8080), "weight": float64(20)}, rs.Spec)
	for _, s := range subs[1:] {
		assert.Equal(t, "HTTP-80/order.example.com/api/v1", s.PolicyKey)
	}
}

func TestExpand_Layer4RuleWithStaticBackends(t *testing.T) {
	subs, err := expand(t,
		listenerPolicy("TCP", 9000, nil),
		rulePolicy("TCP-9000/", map[string]any{
			"listener":  "TCP-9000",
			"scheduler": "LEAST_CONN",
			"backends": []any{
				map[string]any{"cloud_inst_id": "ins-legacy01", "port": float64(9001), "weight": float64(0)},
				map[string]any{"cloud_inst_id": "ins-legacy02", "port": float64(9001)},
			},
		}),
	)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"listener:cmp-clb/TCP-9000",
		"target_group:cmp-clb/TCP-9000/default",
		"rs:cmp-clb/TCP-9000/default/ins-legacy01:9001",
		"rs:cmp-clb/TCP-9000/default/ins-legacy02:9001",
	}, slots(subs))
	assert.Equal(t, subListener, subs[1].ParentType)
	assert.Equal(t, "cmp-clb/TCP-9000", subs[1].ParentKey)
	assert.Equal(t, map[string]any{"protocol": "TCP", "scheduler": "LEAST_CONN"}, subs[1].Spec)
	assert.Equal(t, float64(0), subs[2].Spec["weight"])
	assert.Equal(t, float64(defaultWeight), subs[3].Spec["weight"])
}

func TestExpand_ListenerPortModes(t *testing.T) {
	gameRule := func(listener string) pkgplugin.ResolvedPolicy {
		return rulePolicy(listener+"/", map[string]any{"listener": listener})
	}
	subs, err := expandReq(t, &pkgplugin.ExpandRequest{
		BaseSpec: map[string]any{"default_port_range": map[string]any{"min": float64(10000), "max": float64(50000)}},
		Policies: []pkgplugin.ResolvedPolicy{
			namedListenerPolicy("dirsvr", "TCP", nil),
			namedListenerPolicy("voice", "UDP", map[string]any{
				"port_range": map[string]any{"min": float64(20000), "max": float64(20099)},
			}),
			namedListenerPolicy("admin", "TCP", map[string]any{"port": float64(8000)}),
			gameRule("dirsvr"), gameRule("voice"), gameRule("admin"),
		},
	})
	require.NoError(t, err)

	byKey := map[string]pkgplugin.DesiredSub{}
	for _, s := range subs {
		byKey[s.SubType+":"+s.SlotKey] = s
	}
	dir := byKey["listener:cmp-clb/dirsvr"]
	assert.Equal(t, "listener/dirsvr", dir.PolicyKey)
	assert.Equal(t, map[string]any{"protocol": "TCP"}, dir.Spec, "动态端口不写入配置，端口创建后不随配置变化")
	assert.Equal(t, &pkgplugin.Claim{Pool: "port/tcp", Min: 10000, Max: 50000}, dir.Claim, "省略端口时继承默认端口池")
	assert.Equal(t, &pkgplugin.Claim{Pool: "port/udp", Min: 20000, Max: 20099}, byKey["listener:cmp-clb/voice"].Claim)
	admin := byKey["listener:cmp-clb/admin"]
	assert.Equal(t, &pkgplugin.Claim{Pool: "port/tcp", Value: 8000}, admin.Claim)
	assert.Equal(t, float64(8000), admin.Spec["port"])
	assert.Equal(t, "cmp-clb/dirsvr", byKey["target_group:cmp-clb/dirsvr/default"].ParentKey)
}

func TestExpand_RuleOnInheritedLayer7Listener(t *testing.T) {
	inherited := pkgplugin.InheritedSub{
		SubType: subListener, SlotKey: "cmp-shared/HTTPS-443", PolicyKey: "listener/HTTPS-443",
		Spec: map[string]any{"protocol": "HTTPS", "port": float64(443)}, AllocValue: 443,
	}
	subs, err := expandReq(t, &pkgplugin.ExpandRequest{
		OwnerComponentID:   "cmp-env-a",
		InheritedResources: []pkgplugin.InheritedSub{inherited},
		Policies: []pkgplugin.ResolvedPolicy{rulePolicy("HTTPS-443/a.example.com/api", map[string]any{
			"listener": "HTTPS-443", "domain": "a.example.com", "path": "/api",
			"backends": "ins-a", "backend_port": float64(8080),
		})},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"rule:cmp-shared/HTTPS-443/a.example.com/api",
		"target_group:cmp-shared/HTTPS-443/a.example.com/api",
		"rs:cmp-shared/HTTPS-443/a.example.com/api/ins-a:8080",
	}, slots(subs), "公共监听器下的规则以监听器槽位键为前缀，同一域名路径在整台 CLB 上唯一")
	assert.Equal(t, "cmp-shared/HTTPS-443", subs[0].ParentKey)
}

func TestExpand_EniBackends(t *testing.T) {
	subs, err := expandReq(t, &pkgplugin.ExpandRequest{
		BaseSpec: map[string]any{"default_port_range": map[string]any{"min": float64(10000), "max": float64(10100)}},
		Policies: []pkgplugin.ResolvedPolicy{
			namedListenerPolicy("dirsvr", "TCP", nil),
			rulePolicy("dirsvr/", map[string]any{
				"listener": "dirsvr", "backend_type": "IP", "backends": "10.0.0.8, 10.0.0.9",
				"backend_port": float64(8201), "weight": float64(10),
			}),
		},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"listener:cmp-clb/dirsvr",
		"target_group:cmp-clb/dirsvr/default",
		"rs:cmp-clb/dirsvr/default/10.0.0.8:8201",
		"rs:cmp-clb/dirsvr/default/10.0.0.9:8201",
	}, slots(subs))
	assert.Equal(t, map[string]any{"ip": "10.0.0.8", "port": float64(8201), "weight": float64(10)}, subs[2].Spec)

	subs, err = expandReq(t, &pkgplugin.ExpandRequest{
		Policies: []pkgplugin.ResolvedPolicy{
			listenerPolicy("TCP", 9000, nil),
			rulePolicy("TCP-9000/", map[string]any{
				"listener": "TCP-9000", "backend_type": "IP",
				"backends": []any{map[string]any{"ip": "10.0.0.8", "port": float64(9001), "weight": float64(5)}},
			}),
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "rs:cmp-clb/TCP-9000/default/10.0.0.8:9001", slots(subs)[2])
}

func TestExpand_EmptyPoliciesReturnEmptySet(t *testing.T) {
	subs, err := expand(t)
	require.NoError(t, err)
	assert.Empty(t, subs)
}

func TestExpand_HTTPSListenerKeepsCertificate(t *testing.T) {
	subs, err := expand(t,
		listenerPolicy("HTTPS", 443, map[string]any{
			"certificate": map[string]any{"ssl_mode": "UNIDIRECTIONAL", "cert_cloud_ids": []any{"cert-1"}},
		}),
		rulePolicy("HTTPS-443/a.com/", map[string]any{"listener": "HTTPS-443", "domain": "a.com", "path": "/"}),
	)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"ssl_mode": "UNIDIRECTIONAL", "cert_cloud_ids": []any{"cert-1"}},
		subs[0].Spec["certificate"])
}

func TestExpand_Rejections(t *testing.T) {
	http80 := listenerPolicy("HTTP", 80, nil)
	tcp9000 := listenerPolicy("TCP", 9000, nil)
	httpRule := rulePolicy("HTTP-80/a/", map[string]any{"listener": "HTTP-80", "domain": "a", "path": "/"})
	tcpRule := rulePolicy("TCP-9000/", map[string]any{"listener": "TCP-9000"})
	hostTCP := pkgplugin.InheritedSub{
		SubType: subListener, SlotKey: "cmp-shared/TCP-7000", Spec: map[string]any{"protocol": "TCP", "port": float64(7000)},
	}
	cases := []struct {
		name     string
		req      *pkgplugin.ExpandRequest
		field    string
		contains string
	}{
		{"unknown policy field", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{{Field: "accounts", Item: map[string]any{}}},
		}, "policies.accounts", ""},
		{"missing owner", &pkgplugin.ExpandRequest{OwnerComponentID: " "}, "owner_component_id", ""},
		{"bad protocol", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{listenerPolicy("QUIC", 80, nil)},
		}, "policies.listeners[0].protocol", ""},
		{"https without certificate", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{listenerPolicy("HTTPS", 443, nil)},
		}, "policies.listeners[0].certificate", ""},
		{"unknown listener field", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{listenerPolicy("TCP", 1, map[string]any{"foo": "x"}), tcpRule},
		}, "policies.listeners[0]", ""},
		{"listener without rule", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{http80},
		}, "policies.listeners[0]", "at least one rule"},
		{"dynamic listener without name", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{{Field: policyListeners, Key: "listener/TCP-", Item: map[string]any{
				"protocol": "TCP", "port_range": map[string]any{"min": float64(1), "max": float64(2)},
			}}},
		}, "policies.listeners[0].name", ""},
		{"invalid listener name", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{namedListenerPolicy("dir-svr", "TCP", map[string]any{"port": float64(1)})},
		}, "policies.listeners[0].name", ""},
		{"port with port_range", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{namedListenerPolicy("a", "TCP", map[string]any{
				"port": float64(1), "port_range": map[string]any{"min": float64(1), "max": float64(2)},
			})},
		}, "policies.listeners[0]", "mutually exclusive"},
		{"inverted port_range", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{namedListenerPolicy("a", "TCP", map[string]any{
				"port_range": map[string]any{"min": float64(20), "max": float64(10)},
			})},
		}, "policies.listeners[0].port_range", ""},
		{"no default port range", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{namedListenerPolicy("dirsvr", "TCP", nil)},
		}, "policies.listeners[0].port", "default_port_range"},
		{"invalid default port range", &pkgplugin.ExpandRequest{
			BaseSpec: map[string]any{"default_port_range": map[string]any{"min": float64(0), "max": float64(10)}},
		}, "inputConfig.default_port_range", ""},
		{"duplicate fixed port", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{
				http80, namedListenerPolicy("web", "HTTP", map[string]any{"port": float64(80)}), httpRule,
			},
		}, "policies.listeners[1]", "port 80 is already used"},
		{"rule references undeclared listener", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{
				rulePolicy("HTTP-81/a/b", map[string]any{"listener": "HTTP-81", "domain": "a", "path": "/b"}),
			},
		}, "policies.rules[0].listener", ""},
		{"rule on inherited layer4 listener", &pkgplugin.ExpandRequest{
			InheritedResources: []pkgplugin.InheritedSub{hostTCP},
			Policies:           []pkgplugin.ResolvedPolicy{rulePolicy("TCP-7000/", map[string]any{"listener": "TCP-7000"})},
		}, "policies.rules[0].listener", "layer-4"},
		{"layer7 rule without path", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{
				http80, rulePolicy("HTTP-80/a", map[string]any{"listener": "HTTP-80", "domain": "a"}),
			},
		}, "policies.rules[0]", ""},
		{"layer4 rule with domain", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{
				tcp9000, rulePolicy("TCP-9000/a", map[string]any{"listener": "TCP-9000", "domain": "a"}),
			},
		}, "policies.rules[0]", ""},
		{"invalid instance id", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{tcp9000, rulePolicy("TCP-9000/", map[string]any{
				"listener": "TCP-9000", "backends": "10.0.0.1", "backend_port": float64(80),
			})},
		}, "policies.rules[0].backends[0]", ""},
		{"invalid eni ip", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{tcp9000, rulePolicy("TCP-9000/", map[string]any{
				"listener": "TCP-9000", "backend_type": "IP", "backends": "ins-a", "backend_port": float64(80),
			})},
		}, "policies.rules[0].backends[0]", ""},
		{"unknown backend type", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{tcp9000, rulePolicy("TCP-9000/", map[string]any{
				"listener": "TCP-9000", "backend_type": "NAT",
			})},
		}, "policies.rules[0].backend_type", ""},
		{"missing backend port", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{tcp9000, rulePolicy("TCP-9000/", map[string]any{
				"listener": "TCP-9000", "backends": "ins-a",
			})},
		}, "policies.rules[0].backends[0]", ""},
		{"duplicate backend", &pkgplugin.ExpandRequest{
			Policies: []pkgplugin.ResolvedPolicy{tcp9000, rulePolicy("TCP-9000/", map[string]any{
				"listener": "TCP-9000", "backends": "ins-a,ins-a", "backend_port": float64(80),
			})},
		}, "policies.rules[0]", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := expandReq(t, tc.req)
			var pluginErr *types.PluginError
			require.ErrorAs(t, err, &pluginErr)
			assert.Contains(t, pluginErr.Message, "field '"+tc.field+"'")
			assert.Contains(t, pluginErr.Message, tc.contains)
		})
	}
}

// 腾讯云约束：同一 IP:端口 不能绑定到同一台 CLB 上同协议的多个四层监听器，
// 展开阶段直接拦截，避免提交后 bk-hcm 任务部分失败（deliver_partial）。
func TestExpand_SameBackendOnTwoLayer4Listeners_Rejected(t *testing.T) {
	_, err := expandReq(t, &pkgplugin.ExpandRequest{
		BaseSpec: map[string]any{"default_port_range": map[string]any{"min": float64(10000), "max": float64(10100)}},
		Policies: []pkgplugin.ResolvedPolicy{
			namedListenerPolicy("dirsvr", "TCP", nil),
			namedListenerPolicy("gamesvr", "TCP", nil),
			rulePolicy("dirsvr/", map[string]any{
				"listener": "dirsvr", "backend_type": "IP", "backends": "10.0.0.8", "backend_port": float64(22),
			}),
			rulePolicy("gamesvr/", map[string]any{
				"listener": "gamesvr", "backend_type": "IP", "backends": "10.0.0.8", "backend_port": float64(22),
			}),
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "policies.rules[1].backends[0]")
	assert.Contains(t, err.Error(), "10.0.0.8:22")
	assert.Contains(t, err.Error(), "policies.rules[0]")
}

// 后端端口不同、或分属 TCP 与 UDP 监听器时不冲突。
func TestExpand_SameIPDifferentPortOrProtocol_Allowed(t *testing.T) {
	_, err := expandReq(t, &pkgplugin.ExpandRequest{
		BaseSpec: map[string]any{"default_port_range": map[string]any{"min": float64(10000), "max": float64(10100)}},
		Policies: []pkgplugin.ResolvedPolicy{
			namedListenerPolicy("dirsvr", "TCP", nil),
			namedListenerPolicy("gamesvr", "TCP", nil),
			namedListenerPolicy("voice", "UDP", nil),
			rulePolicy("dirsvr/", map[string]any{
				"listener": "dirsvr", "backend_type": "IP", "backends": "10.0.0.8", "backend_port": float64(22),
			}),
			rulePolicy("gamesvr/", map[string]any{
				"listener": "gamesvr", "backend_type": "IP", "backends": "10.0.0.8", "backend_port": float64(2222),
			}),
			rulePolicy("voice/", map[string]any{
				"listener": "voice", "backend_type": "IP", "backends": "10.0.0.8", "backend_port": float64(22),
			}),
		},
	})
	require.NoError(t, err)
}
