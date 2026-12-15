package component

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// 配置集 E2E（二进制应用可复用脚本与配置集方案设计）：
// 管理接口与引用校验只依赖环境服务；发布链路用例复用 binary-app 的 Mock JOB / Mock HCM。

func configSetExpr(configSet, file string) string {
	return fmt.Sprintf(`{{ configSetFile "%s/%s" }}`, configSet, file)
}

func configSetFilesPayload(kv ...string) []interface{} {
	out := make([]interface{}, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, map[string]interface{}{"name": kv[i], "content": kv[i+1]})
	}
	return out
}

func createConfigSet(t testctx.T, c *client.Client, ctx context.Context, spaceID, name string, kv ...string) {
	t.Helper()
	_, err := c.ConfigSet.Create(ctx, spaceID, map[string]interface{}{
		"name": name, "displayName": name, "memo": "init", "files": configSetFilesPayload(kv...),
	})
	require.NoError(t, err)
}

func updateConfigSet(
	t testctx.T, c *client.Client, ctx context.Context, spaceID, name string, expected int, kv ...string,
) map[string]interface{} {
	t.Helper()
	resp, err := c.ConfigSet.Update(ctx, spaceID, name, map[string]interface{}{
		"expectedVersion": expected, "files": configSetFilesPayload(kv...),
	})
	require.NoError(t, err)
	return resp.JSON
}

func configSetFileContent(configSet map[string]interface{}, name string) string {
	files, _ := configSet["files"].([]interface{})
	for _, raw := range files {
		if f, ok := raw.(map[string]interface{}); ok && cvmGetStringOptional(f, "name") == name {
			return cvmGetStringOptional(f, "content")
		}
	}
	return ""
}

func requireHTTPStatus(t testctx.T, resp *client.Response, err error, code int, msgAndArgs ...interface{}) {
	t.Helper()
	require.Error(t, err, msgAndArgs...)
	require.NotNil(t, resp, msgAndArgs...)
	require.Equal(t, code, resp.StatusCode, msgAndArgs...)
}

// TestConfigSet_CRUDAndVersioning 验证文件快照、编辑冲突、文件约束和空间隔离。
func TestConfigSet_CRUDAndVersioning(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	spaceID := cvmCreateSpace(t, c, ctx)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })
	name := "game-" + fixtures.RandomSuffix()[:8]

	createConfigSet(t, c, ctx, spaceID, name,
		"start.sh", "echo {{ .GAME_SVR_VERSION }}", "avatar.env", "ip={{ .sbx_game.ips }}")
	resp, err := c.ConfigSet.Create(ctx, spaceID, map[string]interface{}{
		"name": name, "files": configSetFilesPayload("a", "b"),
	})
	requireHTTPStatus(t, resp, err, http.StatusConflict, "同空间同名拒绝")

	resp, err = c.ConfigSet.Get(ctx, spaceID, name)
	require.NoError(t, err)
	configSet := getMap(t, resp.JSON, "configSet")
	require.EqualValues(t, 1, configSet["latestVersion"])
	require.Equal(t, "echo {{ .GAME_SVR_VERSION }}", configSetFileContent(configSet, "start.sh"))

	// 只改展示名推进编辑修订号，沿用原快照。
	resp, err = c.ConfigSet.Update(ctx, spaceID, name, map[string]interface{}{
		"expectedVersion": 1, "displayName": "游戏服脚本",
		"files": configSetFilesPayload("start.sh", "echo {{ .GAME_SVR_VERSION }}", "avatar.env", "ip={{ .sbx_game.ips }}"),
	})
	require.NoError(t, err)
	require.NotEqual(t, true, resp.JSON["versionCreated"])
	require.EqualValues(t, 2, getMap(t, resp.JSON, "configSet")["latestVersion"])

	// 改文件生成新快照，返回文件变化。
	updated := updateConfigSet(t, c, ctx, spaceID, name, 2, "start.sh", "echo v2", "avatar.env", "ip={{ .sbx_game.ips }}")
	require.Equal(t, true, updated["versionCreated"])
	require.EqualValues(t, 3, getMap(t, updated, "configSet")["latestVersion"])
	require.Len(t, getSlice(t, updated, "changes"), 1)

	// 仅调整文件分组可正常持久化。
	resp, err = c.ConfigSet.Update(ctx, spaceID, name, map[string]interface{}{
		"expectedVersion": 3,
		"files": []interface{}{
			map[string]interface{}{"name": "start.sh", "content": "echo v2", "group": "生命周期"},
			map[string]interface{}{"name": "avatar.env", "content": "ip={{ .sbx_game.ips }}", "group": "环境配置"},
		},
	})
	require.NoError(t, err)
	require.Equal(t, true, resp.JSON["versionCreated"])
	groupedFiles := getSlice(t, getMap(t, resp.JSON, "configSet"), "files")
	require.Equal(t, "生命周期", cvmGetStringOptional(groupedFiles[0].(map[string]interface{}), "group"))
	require.Equal(t, "环境配置", cvmGetStringOptional(groupedFiles[1].(map[string]interface{}), "group"))

	resp, err = c.ConfigSet.Update(ctx, spaceID, name, map[string]interface{}{
		"expectedVersion": 1, "files": configSetFilesPayload("start.sh", "echo v3"),
	})
	requireHTTPStatus(t, resp, err, http.StatusConflict, "期望版本号过期拒绝")

	for _, tc := range []struct {
		name  string
		body  map[string]interface{}
		wants string
	}{
		{"名称非 kebab-case", map[string]interface{}{
			"name": "Bad_Name", "files": configSetFilesPayload("a", "b"),
		}, "kebab-case"},
		{"文件名非法", map[string]interface{}{"name": "bad-file", "files": configSetFilesPayload("a/b", "x")}, "文件名"},
		{"正文嵌套引用", map[string]interface{}{
			"name": "nested", "files": configSetFilesPayload("a", configSetExpr(name, "start.sh")),
		}, "嵌套"},
	} {
		resp, err := c.ConfigSet.Create(ctx, spaceID, tc.body)
		requireHTTPStatus(t, resp, err, http.StatusBadRequest, tc.name)
		require.Contains(t, string(resp.Body), tc.wants, tc.name)
	}

	resp, err = c.ConfigSet.List(ctx, spaceID)
	require.NoError(t, err)
	items := getSlice(t, resp.JSON, "configSets")
	require.Len(t, items, 1)
	listed := items[0].(map[string]interface{})
	require.EqualValues(t, 2, listed["fileCount"])
	for _, raw := range cvmGetSlice(listed, "files") {
		require.Empty(t, cvmGetStringOptional(raw.(map[string]interface{}), "content"), "列表不返回正文")
	}

	// 跨空间隔离：其他空间无法读取或引用
	otherSpace := cvmCreateSpace(t, c, ctx)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, otherSpace, true) })
	resp, err = c.ConfigSet.Get(ctx, otherSpace, name)
	requireHTTPStatus(t, resp, err, http.StatusNotFound, "其他空间不可见")

	_, err = c.ConfigSet.Delete(ctx, spaceID, name)
	require.NoError(t, err)
	resp, err = c.ConfigSet.Get(ctx, spaceID, name)
	requireHTTPStatus(t, resp, err, http.StatusNotFound, "硬删除后不可见")
	createConfigSet(t, c, ctx, spaceID, name, "a", "b")
	_, err = c.ConfigSet.Delete(ctx, spaceID, name)
	require.NoError(t, err, "硬删除后可同名重建")
}

// TestConfigSet_CanvasReferenceValidation 画布引用：整体替换语法、配置集与文件存在性、跨空间不可解析、
// 草稿保存原始引用、展开后推导依赖（发布顺序），以及被草稿引用的配置集禁止删除。
func TestConfigSet_CanvasReferenceValidation(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	plainResp, err := c.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	plainID := getString(t, getMap(t, plainResp.JSON, "template"), "templateId")
	t.Cleanup(func() { _, _ = c.Component.DeleteTemplate(ctx, plainID) })
	_, err = c.Component.SetTemplateStatus(ctx, plainID, "published")
	require.NoError(t, err)

	name := "game-" + fixtures.RandomSuffix()[:8]
	createConfigSet(t, c, ctx, spaceID, name, "avatar.env", "host={{ .mysql_main.host }}")
	spec := func(component string, input map[string]interface{}, deps ...string) map[string]interface{} {
		s := map[string]interface{}{
			"templateId": plainID, "name": component, "displayName": component, "componentRef": component,
			"inputConfig": input,
		}
		if len(deps) > 0 {
			list := make([]interface{}, 0, len(deps))
			for _, d := range deps {
				list = append(list, map[string]interface{}{"componentRef": d, "isRequired": true})
			}
			s["dependencies"] = list
		}
		return s
	}
	save := func(specs ...map[string]interface{}) error {
		_, err := c.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(specs))
		return err
	}
	mysql := spec("mysql_main", map[string]interface{}{"port": 3306})

	for _, tc := range []struct{ name, content, want string }{
		{"混写其他文本", "#!/bin/sh " + configSetExpr(name, "avatar.env"), "独占"},
		{"配置集不存在", configSetExpr("missing-configSet", "a"), "missing-configSet"},
		{"文件不存在", configSetExpr(name, "none.sh"), "none.sh"},
	} {
		err := save(mysql, spec("app_svr", map[string]interface{}{"env": tc.content}, "mysql_main"))
		require.Error(t, err, tc.name)
		require.Contains(t, err.Error(), tc.want, tc.name)
	}

	// 文件正文引用 mysql_main：缺少该组件时报告缺失的上游组件名
	err = save(spec("app_svr", map[string]interface{}{"env": configSetExpr(name, "avatar.env")}))
	require.Error(t, err)
	require.Contains(t, err.Error(), "mysql_main")

	app := spec("app_svr", map[string]interface{}{"env": configSetExpr(name, "avatar.env")}, "mysql_main")
	require.NoError(t, save(mysql, app))
	appID := importedFindComponentID(t, c, ctx, spaceID, envID, "app_svr")
	mysqlID := importedFindComponentID(t, c, ctx, spaceID, envID, "mysql_main")
	resp, err := c.Component.GetInstance(ctx, appID)
	require.NoError(t, err)
	require.Contains(t, string(resp.Body), "configSetFile", "草稿保存原始引用")
	require.NotContains(t, string(resp.Body), "host=", "草稿不保存展开后的正文")

	// 发布顺序基于展开后的配置推导：mysql_main 先于 app_svr
	resp, err = c.Environment.PreviewDeploy(ctx, spaceID, envID)
	require.NoError(t, err)
	levels := getSlice(t, resp.JSON, "deployOrder")
	require.Len(t, levels, 2)
	require.Equal(t, []interface{}{mysqlID}, getSlice(t, levels[0].(map[string]interface{}), "componentIds"))
	require.Equal(t, []interface{}{appID}, getSlice(t, levels[1].(map[string]interface{}), "componentIds"))

	// 被草稿引用：禁止删除并返回引用方
	resp, err = c.ConfigSet.ListReferences(ctx, spaceID, name)
	require.NoError(t, err)
	refs := getSlice(t, resp.JSON, "references")
	require.Len(t, refs, 1)
	ref := refs[0].(map[string]interface{})
	require.Equal(t, "app_svr", cvmGetStringOptional(ref, "componentName"))
	require.Equal(t, envID, cvmGetStringOptional(ref, "environmentId"))
	resp, err = c.ConfigSet.Delete(ctx, spaceID, name)
	requireHTTPStatus(t, resp, err, http.StatusPreconditionFailed, "被引用时禁止删除")
	require.Contains(t, string(resp.Body), "仍被 1 个组件引用")
	require.Contains(t, string(resp.Body), "/app_svr")

	// 其他空间的同名引用无法解析
	otherSpace, otherEnv := importedCreateSpaceEnv(t, c, ctx)
	_, err = c.Environment.SaveCanvas(ctx, otherSpace, otherEnv, fixtures.NewSaveCanvasPayload([]map[string]interface{}{
		spec("app_svr", map[string]interface{}{"env": configSetExpr(name, "avatar.env")}),
	}))
	require.Error(t, err, "跨空间不可引用")
	require.Contains(t, err.Error(), name)
}

// TestConfigSet_BinaryAppReleaseLifecycle 发布链路：脚本与配置文件引用配置集，发布时展开最新版本并记录 configset_refs；
// 配置集更新后发布预览列出版本变化；删除配置集中的 stop.sh 后，删除组件仍按记录的版本执行。
func TestConfigSet_BinaryAppReleaseLifecycle(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(1)
	name := "bae2e-" + e.marker[len(e.marker)-8:]
	createConfigSet(t, e.c, e.ctx, e.spaceID, name,
		"start.sh", "echo "+e.marker+"-configSet-start-v1",
		"stop.sh", "echo "+e.marker+"-configSet-stop-v1",
		"app.yaml", "carrier: {{ ."+binaryAppCarrierName+".instance_ids }}",
	)

	input := e.inputConfig(bkrepoPackage("2.3.1"))
	deploy := input["deploy"].(map[string]interface{})
	for _, raw := range deploy["scripts"].([]interface{}) {
		script := raw.(map[string]interface{})
		switch script["name"] {
		case "start":
			script["content"] = configSetExpr(name, "start.sh")
		case "stop":
			script["content"] = configSetExpr(name, "stop.sh")
		}
	}
	input["config_templates"] = []interface{}{map[string]interface{}{
		"path": "/data/conf/app.yaml", "content": configSetExpr(name, "app.yaml"), "mode": "0644",
	}}
	// 文件正文引用载体输出：与直接内联引用一样，画布需声明对应依赖
	appSpec := func() map[string]interface{} {
		spec := e.appSpec(input)
		spec["dependencies"] = []interface{}{map[string]interface{}{"componentRef": binaryAppCarrierName, "isRequired": true}}
		return spec
	}
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), appSpec()))

	taskID := e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	jobs := e.jobs(taskID)
	require.Contains(t, requireJOB(t, jobs, taskID, "start").Script, "echo "+e.marker+"-configSet-start-v1",
		"脚本正文由配置集展开")
	pushed := requireJOB(t, jobs, taskID, "push_config-push-1")
	require.Equal(t, "carrier: "+hosts[0].cloudID, pushed.Files["app.yaml.bkenv.tmp"],
		"文件正文中的上游引用在运行时渲染")
	resp, err := e.c.Component.GetInstance(e.ctx, componentID)
	require.NoError(t, err)
	require.Contains(t, string(resp.Body), "configSetFile", "生效配置保存原始引用")

	// 配置集更新：不触发发布；组件下次因其他变更发布时，预览列出文件版本变化并使用新版本
	updateConfigSet(t, e.c, e.ctx, e.spaceID, name, 1,
		"start.sh", "echo "+e.marker+"-configSet-start-v2",
		"app.yaml", "carrier: {{ ."+binaryAppCarrierName+".instance_ids }}",
	)
	resp, err = e.c.Environment.PreviewDeploy(e.ctx, e.spaceID, e.envID)
	require.NoError(t, err)
	require.Empty(t, getSlice(t, resp.JSON, "changes"), "保存配置集不设置待发布标记")

	// stop.sh 已从最新版本删除：此时修改制品版本会因缺少 stop.sh 被拒绝
	input["package"] = bkrepoPackage("2.3.2")
	err = e.saveCanvas(e.carrierSpec(hosts), appSpec())
	require.Error(t, err)
	require.Contains(t, err.Error(), "stop.sh")

	// 删除组件：按 configset_refs 记录的 v1 展开，配置集后续删除文件不影响销毁
	resp, err = e.c.ConfigSet.Delete(e.ctx, e.spaceID, name)
	requireHTTPStatus(t, resp, err, http.StatusPreconditionFailed, "被生效配置引用时禁止删除")
	deleteTaskID := e.deleteAndDeploy(t, componentID, false, true)
	stop := requireJOB(t, e.jobs(deleteTaskID), deleteTaskID, "stop")
	require.Contains(t, stop.Script, "echo "+e.marker+"-configSet-stop-v1", "删除按记录的版本展开")

	_, err = e.c.ConfigSet.Delete(e.ctx, e.spaceID, name)
	require.NoError(t, err, "引用方销毁后可删除配置集")
}

// TestConfigSet_PreviewShowsVersionChange 发布预览列出本次发布带入的配置集文件版本变化。
func TestConfigSet_PreviewShowsVersionChange(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(1)
	name := "bae2e-pv-" + e.marker[len(e.marker)-6:]
	createConfigSet(t, e.c, e.ctx, e.spaceID, name, "start.sh", "echo "+e.marker+"-pv-v1")
	input := e.inputConfig(bkrepoPackage("2.3.1"))
	for _, raw := range input["deploy"].(map[string]interface{})["scripts"].([]interface{}) {
		if script := raw.(map[string]interface{}); script["name"] == "start" {
			script["content"] = configSetExpr(name, "start.sh")
		}
	}
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(input)))
	e.deploy(t, true)

	updateConfigSet(t, e.c, e.ctx, e.spaceID, name, 1, "start.sh", "echo "+e.marker+"-pv-v2")
	input["package"] = bkrepoPackage("2.3.2")
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(input)))
	resp, err := e.c.Environment.PreviewDeploy(e.ctx, e.spaceID, e.envID)
	require.NoError(t, err)
	var found bool
	for _, raw := range getSlice(t, resp.JSON, "changes") {
		for _, ch := range cvmGetSlice(raw.(map[string]interface{}), "configSetChanges") {
			m := ch.(map[string]interface{})
			if cvmGetStringOptional(m, "file") == "start.sh" {
				found = true
				require.EqualValues(t, 1, m["fromVersion"])
				require.EqualValues(t, 2, m["toVersion"])
			}
		}
	}
	require.True(t, found, "预览应列出 %s/start.sh：v1 → v2", name)

	taskID := e.deploy(t, true)
	require.Contains(t, requireJOB(t, e.jobs(taskID), taskID, "start").Script, "echo "+e.marker+"-pv-v2")
}

// TestConfigSet_PermissionAndAudit 写操作仅空间管理员，空间成员（viewer）可读取与引用。
func TestConfigSet_PermissionAndAudit(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	spaceID := cvmCreateSpace(t, c, ctx)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })
	name := "perm-" + fixtures.RandomSuffix()[:8]
	createConfigSet(t, c, ctx, spaceID, name, "a.sh", "echo")

	// 网关按 Bearer token 识别身份，须使用只读身份的 token
	payload := fixtures.NewMemberPayload("viewer", "space", nil)
	payload["userId"] = e2e.E2EViewerUserID
	_, err := c.Member.Add(ctx, spaceID, payload)
	require.NoError(t, err)
	dev := e2e.NewViewerClient()

	_, err = dev.ConfigSet.Get(ctx, spaceID, name)
	require.NoError(t, err, "空间成员可读取")
	_, err = dev.ConfigSet.List(ctx, spaceID)
	require.NoError(t, err)
	resp, err := dev.ConfigSet.Update(ctx, spaceID, name, map[string]interface{}{
		"expectedVersion": 1, "files": configSetFilesPayload("a.sh", "echo hacked"),
	})
	requireHTTPStatus(t, resp, err, http.StatusForbidden, "非管理员不可更新")
	resp, err = dev.ConfigSet.Delete(ctx, spaceID, name)
	requireHTTPStatus(t, resp, err, http.StatusForbidden, "非管理员不可删除")
	resp, err = dev.ConfigSet.Create(ctx, spaceID, map[string]interface{}{
		"name": "x", "files": configSetFilesPayload("a", "b"),
	})
	requireHTTPStatus(t, resp, err, http.StatusForbidden, "非管理员不可创建")
}
