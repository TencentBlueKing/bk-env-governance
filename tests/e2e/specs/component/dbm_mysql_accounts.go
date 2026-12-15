package component

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestDBMMySQL_AccountPolicies_FullLifecycle 验证 DBM MySQL 账号策略完整生命周期：
// 模板声明、拒绝密码引用表达式、新增账号与下游引用、工单续查、修改授权、删除单个账号与清空策略。
func TestDBMMySQL_AccountPolicies_FullLifecycle(t testctx.T) {
	startMockDBMForDocker(t)
	mockDBM := dbmCurrentMockServer(t)
	mockDBM.SetAuthorizeRunningPolls(1)
	t.Cleanup(func() { mockDBM.SetAuthorizeRunningPolls(0) })

	c := e2e.NewClient()
	ctx := context.Background()

	const (
		appRWPassword = "AppRw_Pwd#2026"
		dbaROPassword = "DbaRo_Pwd#2026"
		appRWSourceIP = "10.0.0.1"
	)
	// app_rw 配置访问来源机器，走"提交授权单据并续查"流程；dba_ro 不配，走"只建账号与规则"流程
	appRWSourceIPs := []interface{}{map[string]interface{}{"ip": appRWSourceIP}}

	templateID := dbmFindTemplateID(t)
	spaceID := dbmCreateSpaceWithCleanup(t)
	envID := dbmCreateEnvWithCleanup(t, spaceID)

	// 1. 验证 DBM MySQL 模板声明了 layer=component、account 子资源类型与 accounts 策略契约
	t.Run("VerifyTemplateDeclarations", func(t testctx.T) {
		tplResp, err := c.Component.GetTemplate(ctx, templateID)
		require.NoError(t, err)
		require.NotNil(t, tplResp.JSON)

		tpl := dbmGetMap(t, tplResp.JSON, "template")
		assert.Equal(t, "component", dbmGetStringOptional(tpl, "layer"))
		subTypes := dbmGetSliceOptional(tpl, "subResourceTypes")
		if subTypes == nil {
			subTypes = dbmGetSliceOptional(tpl, "sub_resource_types")
		}
		require.NotEmpty(t, subTypes, "DBM MySQL template should declare subResourceTypes")

		contracts := dbmGetSliceOptional(tpl, "policyContracts")
		if contracts == nil {
			contracts = dbmGetSliceOptional(tpl, "policy_contracts")
		}
		require.NotEmpty(t, contracts, "DBM MySQL template should declare policyContracts")
	})

	// 2. 验证账号密码不可修改，因此不允许写成 {{ }} 引用表达式，保存时即被拒绝
	t.Run("RejectPasswordReference", func(t testctx.T) {
		badPayload := fixtures.NewDBMMySQLManagedPayload(templateID, fmt.Sprintf("e2e-bad-%s", fixtures.RandomSuffix()[:8]))
		badPayload["policies"] = map[string]interface{}{
			"accounts": []interface{}{
				map[string]interface{}{
					"name":     "app_user",
					"password": "{{ .other.secret }}",
					"grants": []interface{}{
						map[string]interface{}{
							"access_db": "app_db",
							"dml":       []string{"select"},
						},
					},
				},
			},
		}
		_, err := c.Component.CreateInstance(ctx, spaceID, envID, badPayload)
		require.Error(t, err, "platform should reject {{ }} reference in policies.accounts[].password")
	})

	// 3. 新增账号策略（app_rw 与 dba_ro）并创建引用 __policies.accounts.app_rw.password 的下游组件
	var (
		mysqlComponentID string
		mysqlName        string
		appComponentID   string
		initialPassword  string
	)

	t.Run("CreateMySQLWithAccountsAndDownstreamApp", func(t testctx.T) {
		domainKey := fmt.Sprintf("e2e-acc-%s", fixtures.RandomSuffix()[:10])
		payload := fixtures.NewDBMMySQLManagedPayload(templateID, domainKey)
		payload["policies"] = map[string]interface{}{
			"accounts": []interface{}{
				map[string]interface{}{
					"name":     "app_rw",
					"password": appRWPassword,
					"grants": []interface{}{
						map[string]interface{}{
							"access_db": "order_db",
							"dml":       []string{"SELECT", "insert"},
						},
					},
					"source_ips": appRWSourceIPs,
				},
				map[string]interface{}{
					"name":     "dba_ro",
					"password": dbaROPassword,
					"grants": []interface{}{
						map[string]interface{}{
							"access_db": "%",
							"dml":       []string{"select"},
						},
					},
				},
			},
		}

		resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
		require.NoError(t, err)
		require.NotNil(t, resp.JSON)
		mysqlComponentID = dbmExtractComponentID(resp.JSON)
		require.NotEmpty(t, mysqlComponentID)

		inst := dbmGetMap(t, resp.JSON, "instance")
		mysqlName = dbmGetString(t, inst, "name")

		// 创建下游组件，引用 {{ .<mysql>.__policies.accounts.app_rw.password }}
		downstreamDomainKey := fmt.Sprintf("e2e-app-ref-%s", fixtures.RandomSuffix()[:8])
		appPayload := fixtures.NewDBMMySQLManagedPayload(templateID, downstreamDomainKey)
		appInputConfig := appPayload["inputConfig"].(map[string]interface{})
		appInputConfig["db_user"] = fmt.Sprintf("{{ .%s.__policies.accounts.app_rw.user }}", mysqlName)
		appInputConfig["db_pass"] = fmt.Sprintf("{{ .%s.__policies.accounts.app_rw.password }}", mysqlName)
		appResp, err := c.Component.CreateInstance(ctx, spaceID, envID, appPayload)
		require.NoError(t, err)
		appComponentID = dbmExtractComponentID(appResp.JSON)
		require.NotEmpty(t, appComponentID)

		// 预览校验：仅凭策略输出引用推导 mysql -> app 发布顺序
		previewResp, err := c.Environment.PreviewDeploy(ctx, spaceID, envID)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, previewResp.StatusCode)
		levels := dbmGetSliceOptional(previewResp.JSON, "deployOrder")
		require.Len(t, levels, 2, "deployOrder should have 2 levels: mysql -> downstream app")

		// 发布环境
		deployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
		require.NoError(t, err)
		taskID := dbmExtractTaskIDFromDeploy(t, c, deployResp.JSON, spaceID, envID)
		require.NotEmpty(t, taskID)
		dbmWaitForTaskSuccess(t, c, taskID, dbmDeployTimeout)

		// 校验 MySQL 输出中的 policies.account/app_rw.outputs 与 account/dba_ro.outputs
		outVals := dbmExtractOutputValues(t, c, mysqlComponentID)
		policiesOut, ok := dbmGetMapOptional(outVals, "policies")
		require.True(t, ok, "outputValues should contain policies map")

		appRWState := dbmGetMap(t, policiesOut, "account/app_rw")
		assert.Equal(t, "effective", dbmGetStringOptional(appRWState, "status"))
		appRWOutputs := dbmGetMap(t, appRWState, "outputs")
		assert.Equal(t, "app_rw", dbmGetStringOptional(appRWOutputs, "user"))
		initialPassword = dbmGetStringOptional(appRWOutputs, "password")
		assertSealedPassword(t, initialPassword, appRWPassword, "policy output password")
		bkBizID, ok := outVals["bk_biz_id"].(float64)
		require.True(t, ok, "outputValues should contain bk_biz_id")
		assert.Equal(t, appRWPassword, mockDBM.AccountPassword(int(bkBizID), "app_rw"),
			"DBM create_account should receive the user-supplied password")

		dbaROState := dbmGetMap(t, policiesOut, "account/dba_ro")
		assert.Equal(t, "effective", dbmGetStringOptional(dbaROState, "status"))
		dbaROOutputs := dbmGetMap(t, dbaROState, "outputs")
		assert.Equal(t, "dba_ro", dbmGetStringOptional(dbaROOutputs, "user"))
		assertSealedPassword(t, dbmGetStringOptional(dbaROOutputs, "password"), dbaROPassword, "policy output password")

		// 配置了来源机器的 app_rw 提交授权单据并带上来源 IP；未配置的 dba_ro 不提单
		appRWTickets := mockDBM.AuthorizeTicketSourceIPs("app_rw")
		require.NotEmpty(t, appRWTickets, "app_rw should submit an authorize ticket")
		assert.Equal(t, []string{appRWSourceIP}, appRWTickets[len(appRWTickets)-1])
		assert.Empty(t, mockDBM.AuthorizeTicketSourceIPs("dba_ro"),
			"dba_ro has no source_ips and must not submit an authorize ticket")

		// 组件配置中的策略密码同样为密文
		mysqlGetResp, err := c.Component.GetInstance(ctx, mysqlComponentID)
		require.NoError(t, err)
		mysqlInst := dbmGetMap(t, mysqlGetResp.JSON, "instance")
		storedAccounts := dbmGetSliceOptional(dbmGetMap(t, mysqlInst, "policies"), "accounts")
		require.Len(t, storedAccounts, 2)
		for _, raw := range storedAccounts {
			account := raw.(map[string]interface{})
			plain := appRWPassword
			if dbmGetStringOptional(account, "name") == "dba_ro" {
				plain = dbaROPassword
			}
			assertSealedPassword(t, dbmGetStringOptional(account, "password"), plain, "stored policy password")
		}

		// 校验下游组件成功部署（即模板引用 {{ .<mysql>.__policies.accounts.app_rw.password }} 解析成功）
		appGetResp, err := c.Component.GetInstance(ctx, appComponentID)
		require.NoError(t, err)
		appInst := dbmGetMap(t, appGetResp.JSON, "instance")
		assert.Equal(t, "running", dbmGetStringOptional(appInst, "status"))
	})

	// 4. 修改授权：为 app_rw 新增库与权限，集群本体不变（base_op=none），密码保持不变
	t.Run("UpdateAccountGrantsKeepsPassword", func(t testctx.T) {
		_, err := c.Component.UpdateInstance(ctx, mysqlComponentID, map[string]interface{}{
			"policies": map[string]interface{}{
				"accounts": []interface{}{
					map[string]interface{}{
						"name":     "app_rw",
						"password": appRWPassword,
						"grants": []interface{}{
							map[string]interface{}{
								"access_db": "order_db",
								"dml":       []string{"select", "insert", "update", "delete"},
							},
							map[string]interface{}{
								"access_db": "pay_db",
								"dml":       []string{"select"},
							},
						},
						"source_ips": appRWSourceIPs,
					},
					map[string]interface{}{
						"name":     "dba_ro",
						"password": dbaROPassword,
						"grants": []interface{}{
							map[string]interface{}{
								"access_db": "%",
								"dml":       []string{"select"},
							},
						},
					},
				},
			},
		})
		require.NoError(t, err)

		deployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
		require.NoError(t, err)
		taskID := dbmExtractTaskIDFromDeploy(t, c, deployResp.JSON, spaceID, envID)
		require.NotEmpty(t, taskID)
		dbmWaitForTaskSuccess(t, c, taskID, dbmDeployTimeout)

		outVals := dbmExtractOutputValues(t, c, mysqlComponentID)
		policiesOut := dbmGetMap(t, outVals, "policies")
		appRWOutputs := dbmGetMap(t, dbmGetMap(t, policiesOut, "account/app_rw"), "outputs")
		assert.Equal(t, initialPassword, dbmGetStringOptional(appRWOutputs, "password"),
			"resubmitting the same plaintext password must keep the existing ciphertext unchanged")
	})

	// 5. 删除单个账号（移除 dba_ro，保留 app_rw）
	t.Run("DeleteSingleAccount", func(t testctx.T) {
		_, err := c.Component.UpdateInstance(ctx, mysqlComponentID, map[string]interface{}{
			"policies": map[string]interface{}{
				"accounts": []interface{}{
					map[string]interface{}{
						"name":     "app_rw",
						"password": appRWPassword,
						"grants": []interface{}{
							map[string]interface{}{
								"access_db": "order_db",
								"dml":       []string{"select", "insert", "update", "delete"},
							},
						},
						"source_ips": appRWSourceIPs,
					},
				},
			},
		})
		require.NoError(t, err)

		deployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
		require.NoError(t, err)
		taskID := dbmExtractTaskIDFromDeploy(t, c, deployResp.JSON, spaceID, envID)
		require.NotEmpty(t, taskID)
		dbmWaitForTaskSuccess(t, c, taskID, dbmDeployTimeout)

		outVals := dbmExtractOutputValues(t, c, mysqlComponentID)
		policiesOut := dbmGetMap(t, outVals, "policies")
		_, hasAppRW := policiesOut["account/app_rw"]
		_, hasDBARO := policiesOut["account/dba_ro"]
		assert.True(t, hasAppRW, "app_rw should still exist")
		assert.False(t, hasDBARO, "dba_ro should be removed after account deletion")
	})

	// 6. 清空策略（清空全部账号）
	t.Run("ClearAllAccounts", func(t testctx.T) {
		_, err := c.Component.UpdateInstance(ctx, mysqlComponentID, map[string]interface{}{
			"policies": map[string]interface{}{},
		})
		require.NoError(t, err)

		deployResp, err := c.Environment.Deploy(ctx, spaceID, envID)
		require.NoError(t, err)
		taskID := dbmExtractTaskIDFromDeploy(t, c, deployResp.JSON, spaceID, envID)
		require.NotEmpty(t, taskID)
		dbmWaitForTaskSuccess(t, c, taskID, dbmDeployTimeout)

		outVals := dbmExtractOutputValues(t, c, mysqlComponentID)
		if policiesOut, ok := dbmGetMapOptional(outVals, "policies"); ok {
			assert.Empty(t, policiesOut, "all account policies should be cleared")
		}
	})
}

// assertSealedPassword 断言落库值为平台密文，且不包含用户填写的明文。
func assertSealedPassword(t testctx.T, stored, plain, what string) {
	t.Helper()
	assert.True(t, strings.HasPrefix(stored, "enc:v1:"), "%s should be sealed, got %q", what, stored)
	assert.False(t, strings.Contains(stored, plain), "%s must not contain plaintext", what)
}
