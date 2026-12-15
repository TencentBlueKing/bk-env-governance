package application_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/internal/application/testapp"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func appDef() *componentpb.ApplicationDefinition {
	def, err := application.Definition(testapp.Template())
	if err != nil {
		panic(err)
	}
	return def
}

func TestValidateDefinition(t *testing.T) {
	require.NoError(t, application.ValidateDefinition("application", appDef()))
	require.NoError(t, application.ValidateDefinition("application", nil))
	require.NoError(t, application.ValidateDefinition("resource", nil))
	require.NoError(t, application.ValidateDefinition("", nil))

	assert.ErrorContains(t, application.ValidateDefinition("resource", appDef()), "仅 layer=application")
	assert.ErrorContains(t, application.ValidateDefinition("application",
		&componentpb.ApplicationDefinition{}), "carrierTypes 不能为空")
	assert.ErrorContains(t, application.ValidateDefinition("application",
		&componentpb.ApplicationDefinition{CarrierTypes: []string{"cvm"}, EndpointKind: "pods"}), "endpointKind")
	assert.ErrorContains(t, application.ValidateDefinition("application",
		&componentpb.ApplicationDefinition{CarrierTypes: []string{"cvm"}}), "endpointKind")
	assert.ErrorContains(t, application.ValidateDefinition("application", &componentpb.ApplicationDefinition{
		CarrierTypes: []string{"cvm"}, EndpointKind: "instances",
		ReleaseSteps: []*componentpb.ReleaseStepDefinition{{Name: "render"}, {Name: "render"}},
	}), "重复")
	assert.ErrorContains(t, application.ValidateDefinition("application", &componentpb.ApplicationDefinition{
		CarrierTypes: []string{"cvm"}, EndpointKind: "instances",
		ReleaseSteps: []*componentpb.ReleaseStepDefinition{{Name: "Bad-Name"}},
	}), "格式非法")

	// 动态发布步骤：仅 binary 流程可声明，且与 releaseSteps 互斥
	require.NoError(t, application.ValidateDefinition("application", &componentpb.ApplicationDefinition{
		Flow: "binary", CarrierTypes: []string{"cvm"}, EndpointKind: "instances", DynamicReleaseSteps: true,
	}))
	assert.ErrorContains(t, application.ValidateDefinition("application", &componentpb.ApplicationDefinition{
		Flow: "binary", CarrierTypes: []string{"cvm"}, EndpointKind: "instances", DynamicReleaseSteps: true,
		ReleaseSteps: []*componentpb.ReleaseStepDefinition{{Name: "render"}},
	}), "互斥")
	assert.ErrorContains(t, application.ValidateDefinition("application", &componentpb.ApplicationDefinition{
		Flow: "helm", CarrierTypes: []string{"namespace"}, EndpointKind: "services", DynamicReleaseSteps: true,
	}), "不支持动态发布步骤")
}

func TestInjectEndpointSchema(t *testing.T) {
	out, err := application.InjectEndpointSchema(model.JSON(`{"properties":{"version":{"type":"string"}}}`), "services")
	require.NoError(t, err)
	var schema map[string]any
	require.NoError(t, json.Unmarshal(out, &schema))
	props := schema["properties"].(map[string]any)
	assert.Contains(t, props, "version")
	services := props["services"].(map[string]any)
	assert.Equal(t, "array", services["type"])
	assert.Equal(t, map[string]any{"type": "string"}, props["service_endpoints"])

	out, err = application.InjectEndpointSchema(nil, "instances")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(out, &schema))
	props = schema["properties"].(map[string]any)
	assert.Equal(t, map[string]any{"type": "string"}, props["instance_ids"])
	assert.Equal(t, map[string]any{"type": "string"}, props["instance_ips"])
	itemProps := props["instances"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
	assert.Contains(t, itemProps, "bk_cloud_id")
}

func carrierConfig(typ, name any) map[string]any {
	return map[string]any{"carrier": map[string]any{"type": typ, "name": name}}
}

func TestCarrierOf(t *testing.T) {
	c, err := application.CarrierOf(carrierConfig(" cvm ", " cvm_group "))
	require.NoError(t, err)
	assert.Equal(t, application.Carrier{Type: "cvm", Name: "cvm_group"}, c)

	c, err = application.CarrierOf(map[string]any{})
	require.NoError(t, err)
	assert.Equal(t, application.Carrier{}, c)

	_, err = application.CarrierOf(map[string]any{"carrier": "cvm_group"})
	assert.ErrorContains(t, err, "必须为对象")
	_, err = application.CarrierOf(carrierConfig(1, "cvm_group"))
	assert.ErrorContains(t, err, "carrier.type 必须为字符串")
	_, err = application.CarrierOf(carrierConfig("cvm", true))
	assert.ErrorContains(t, err, "carrier.name 必须为字符串")
}

func TestValidateCarrier(t *testing.T) {
	// AC-001 / AC-002：载体须存在且类型与声明一致
	lookup := func(name string) (application.CarrierInfo, bool) {
		switch name {
		case "cvm_group":
			return application.CarrierInfo{ComponentType: "cvm"}, true
		case "mysql_main":
			return application.CarrierInfo{ComponentType: "mysql"}, true
		}
		return application.CarrierInfo{}, false
	}
	def := appDef()
	require.NoError(t, application.ValidateCarrier(def, carrierConfig("cvm", "cvm_group"), nil, lookup))
	require.NoError(t, application.ValidateCarrier(def, carrierConfig("cvm", "cvm_group"),
		carrierConfig("cvm", "cvm_group"), lookup))

	cases := map[string]struct {
		desired map[string]any
		applied map[string]any
		want    string
	}{
		"缺少载体":      {desired: map[string]any{}, want: "必须填写部署载体"},
		"缺少类型":      {desired: carrierConfig("", "cvm_group"), want: "carrier.type"},
		"缺少名称":      {desired: carrierConfig("cvm", ""), want: "carrier.name"},
		"载体不存在":     {desired: carrierConfig("cvm", "cvm_x"), want: "不存在"},
		"类型不在允许范围":  {desired: carrierConfig("mysql", "mysql_main"), want: "不在允许的载体类型"},
		"声明类型与组件不符": {desired: carrierConfig("cvm", "mysql_main"), want: "与声明的 carrier.type"},
		"名称写引用表达式":  {desired: carrierConfig("cvm", "{{ .cvm_group.name }}"), want: "不能填写"},
		"类型写引用表达式":  {desired: carrierConfig("{{ .x }}", "cvm_group"), want: "不能填写"},
		"创建后修改名称": {
			desired: carrierConfig("cvm", "cvm_group"), applied: carrierConfig("cvm", "cvm_old"), want: "不可修改",
		},
		"创建后修改类型": {
			desired: carrierConfig("cvm", "cvm_group"), applied: carrierConfig("sandbox", "cvm_group"), want: "不可修改",
		},
		"结构非法": {desired: map[string]any{"carrier": "cvm_group"}, want: "必须为对象"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			assert.ErrorContains(t, application.ValidateCarrier(def, c.desired, c.applied, lookup), c.want)
		})
	}

	// 非应用模板不校验
	require.NoError(t, application.ValidateCarrier(nil, map[string]any{}, nil, lookup))
}

func TestCarrierContext(t *testing.T) {
	output := map[string]any{
		"bk_biz_id":   float64(100148),
		"bk_cloud_id": float64(0),
		"image":       "mirrors.tencent.com/game:1",
		"status":      map[string]any{"ready": true},
		"hosts": []any{
			map[string]any{
				"bk_host_id": float64(11), "bk_cloud_id": float64(0), "ip": "10.0.0.1",
				"cloud_inst_id": "ins-a", "name": "vm-a", "ready": true, "asset_id": "x",
			},
			map[string]any{"ip": "10.0.0.2", "name": "sbx-1", "ready": false},
		},
	}
	got := application.CarrierContext(application.Carrier{Type: "cvm", Name: "cvm_group"}, output)
	assert.Equal(t, map[string]any{
		"type": "cvm", "name": "cvm_group",
		"bk_biz_id": float64(100148), "bk_cloud_id": float64(0), "image": "mirrors.tencent.com/game:1",
		"hosts": []any{
			map[string]any{
				"bk_host_id": float64(11), "bk_cloud_id": float64(0), "ip": "10.0.0.1",
				"cloud_inst_id": "ins-a", "name": "vm-a", "ready": true,
			},
			map[string]any{"ip": "10.0.0.2", "name": "sbx-1", "ready": false},
		},
	}, got)

	// 载体无输出时缺失字段为零值、主机列表为空
	assert.Equal(t, map[string]any{
		"type": "sandbox", "name": "sbx", "bk_biz_id": float64(0), "bk_cloud_id": float64(0), "image": "",
		"hosts": []any{},
	},
		application.CarrierContext(application.Carrier{Type: "sandbox", Name: "sbx"}, nil))
}

func TestValidateEndpoints(t *testing.T) {
	// AC-003：输出须含约定结构的运行端点
	def := appDef()
	require.NoError(t, application.ValidateEndpoints(def, map[string]any{
		"instances": []any{map[string]any{"ip": "10.0.0.1", "cloud_inst_id": "ins-a", "zone": "ap-1"}},
		"other":     "x",
	}))
	assert.ErrorContains(t, application.ValidateEndpoints(def, map[string]any{}), "instances: 缺少必填字段")
	assert.ErrorContains(t, application.ValidateEndpoints(def, map[string]any{"instances": "x"}), "期望 array")
	assert.ErrorContains(t, application.ValidateEndpoints(def, map[string]any{
		"instances": []any{map[string]any{"cloud_inst_id": "ins-a"}},
	}), "instances[0].ip: 缺少必填字段")
	assert.ErrorContains(t, application.ValidateEndpoints(def, map[string]any{
		"instances": []any{map[string]any{"ip": ""}},
	}), "instances[0].ip")

	services := &componentpb.ApplicationDefinition{EndpointKind: "services"}
	require.NoError(t, application.ValidateEndpoints(services, map[string]any{
		"services": []any{map[string]any{"name": "web", "ports": []any{map[string]any{"port": float64(80)}}}},
	}))
	assert.ErrorContains(t, application.ValidateEndpoints(services, map[string]any{
		"services": []any{map[string]any{"name": "web", "ports": []any{map[string]any{"port": "80"}}}},
	}), "services[0].ports[0].port")

	require.NoError(t, application.ValidateEndpoints(nil, map[string]any{}))
}

func TestFlattenEndpoints(t *testing.T) {
	// 二进制应用：取各机器的 cloud_inst_id，跳过未填写的机器，覆盖插件同名输出
	output := map[string]any{
		"instances": []any{
			map[string]any{"ip": "10.0.0.1", "cloud_inst_id": "ins-a"},
			map[string]any{"ip": "10.0.0.2"},
			map[string]any{"ip": "10.0.0.3", "cloud_inst_id": "ins-c"},
		},
		"instance_ids": "stale",
	}
	application.FlattenEndpoints(appDef(), output)
	assert.Equal(t, "ins-a,ins-c", output["instance_ids"])
	assert.Equal(t, "10.0.0.1,10.0.0.2,10.0.0.3", output["instance_ips"])

	// 微服务：每个端口一项 {name}:{port}，未声明端口时只有 name
	services := &componentpb.ApplicationDefinition{EndpointKind: "services"}
	output = map[string]any{"services": []any{
		map[string]any{"name": "web", "ports": []any{
			map[string]any{"port": float64(80)}, map[string]any{"port": float64(443)},
		}},
		map[string]any{"name": "admin"},
	}}
	application.FlattenEndpoints(services, output)
	assert.Equal(t, "web:80,web:443,admin", output["service_endpoints"])

	// 没有端点时为空串
	output = map[string]any{"instances": []any{}}
	application.FlattenEndpoints(appDef(), output)
	assert.Equal(t, "", output["instance_ids"])
	assert.Equal(t, "", output["instance_ips"])

	// 非应用模板不写入任何字段
	output = map[string]any{}
	application.FlattenEndpoints(nil, output)
	assert.Empty(t, output)
}
