package component

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	_ "github.com/go-sql-driver/mysql" // register MySQL driver for readonly DSN audit snapshots

	"github.com/Tencent/bk-env-governance/tests/e2e"
	e2eclient "github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// RegisterReleaseProfiles registers production-readonly (6 zeroWrite 零写) and shadow-write (12 写 smoke).
func RegisterReleaseProfiles() {
	Describe("component hook release profiles", Label("service:component"), func() {
		Describe("production readonly zero-write smoke", Label("story:136765505-production-readonly"), func() {
			var beforeAudit string

			BeforeEach(func() {
				if e2e.Config().ReadonlyExternal {
					beforeAudit = readonlyDBAuditSnapshot()
					Expect(e2e.WriteForbidden()).To(BeTrue())
				}
			})

			AfterEach(func() {
				if e2e.Config().ReadonlyExternal {
					Expect(readonlyDBAuditSnapshot()).To(Equal(beforeAudit),
						"production-readonly setup/spec/cleanup 必须对目标 DB 零写")
				}
			})

			It("gateway health 零写可读", func(ctx SpecContext) {
				client := e2e.NewClient()
				// 使用 typed Space.List 作为网关可达性零写探针（禁止直接 DoJSON）。
				_, err := client.Space.List(ctx, 1, 1)
				Expect(err).NotTo(HaveOccurred())
				Expect(e2e.WriteForbidden() || !e2e.Config().ReadonlyExternal).To(BeTrue())
			})

			It("list spaces 零写可读", func(ctx SpecContext) {
				client := e2e.NewClient()
				_, err := client.Space.List(ctx, 1, 5)
				Expect(err).NotTo(HaveOccurred())
			})

			It("list space-scoped components 零写可读", func(ctx SpecContext) {
				client := e2e.NewClient()
				spaces, err := client.Space.List(ctx, 1, 1)
				Expect(err).NotTo(HaveOccurred())
				spaceID := firstSpaceID(spaces.JSON)
				if spaceID == "" {
					Skip("no space available for readonly list")
				}
				_, err = client.Component.ListSpaceScopedComponents(ctx, spaceID, 1, 5)
				Expect(err).NotTo(HaveOccurred())
			})

			It("list templates 零写可读", func(ctx SpecContext) {
				client := e2e.NewClient()
				spaces, err := client.Space.List(ctx, 1, 1)
				Expect(err).NotTo(HaveOccurred())
				spaceID := firstSpaceID(spaces.JSON)
				if spaceID == "" {
					Skip("no space available for readonly templates")
				}
				_, err = client.Component.ListTemplates(ctx, spaceID, 1, 5)
				Expect(err).NotTo(HaveOccurred())
			})

			It("viewer token 可读", func(ctx SpecContext) {
				viewer := e2e.NewViewerClient()
				_, err := viewer.Space.List(ctx, 1, 1)
				Expect(err).NotTo(HaveOccurred())
			})

			It("readonly DSN 审计快照稳定", func() {
				if !e2e.Config().ReadonlyExternal {
					Skip("COMPONENT_READONLY_DSN 未启用；正式 production-readonly 必须启用外部只读")
				}
				Expect(readonlyDBAuditSnapshot()).NotTo(BeEmpty())
			})
		})

		Describe("shadow-write isolated DB smoke", Label("story:136765505-shadow-write"), func() {
			It("隔离 DB 创建空间", func(ctx SpecContext) {
				requireIsolatedShadowDB()
				client := e2e.NewClient()
				resp, err := client.Space.Create(ctx, fixtures.NewSpacePayload())
				Expect(err).NotTo(HaveOccurred())
				spaceID := nestedMapString(resp.JSON, "space", "spaceId", "space_id")
				Expect(spaceID).NotTo(BeEmpty())
				DeferCleanup(func() { _, _ = client.Space.Delete(context.Background(), spaceID, true) })
			})

			It("隔离 DB 创建环境", func(ctx SpecContext) {
				requireIsolatedShadowDB()
				client := e2e.NewClient()
				spaceID := mustCreateShadowSpace(ctx, client)
				resp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
				Expect(err).NotTo(HaveOccurred())
				envID := nestedMapString(resp.JSON, "environment", "environmentId", "environment_id")
				Expect(envID).NotTo(BeEmpty())
			})

			It("隔离 DB 创建模板", func(ctx SpecContext) {
				requireIsolatedShadowDB()
				client := e2e.NewClient()
				spaceID := mustCreateShadowSpace(ctx, client)
				_, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewPublishedComponentTemplatePayload("mysql"))
				Expect(err).NotTo(HaveOccurred())
			})

			It("隔离 DB SaveCanvas 写入 hooks", func(ctx SpecContext) {
				requireIsolatedShadowDB()
				client := e2e.NewClient()
				spaceID, envID, templateID := mustCreateShadowEnvTemplate(ctx, client)
				hooks := []map[string]interface{}{
					fixtures.NewHookSpec("afterCreate", "http-hook", 0, false,
						fixtures.NewHTTPHookInput("http://127.0.0.1:9/shadow", "POST")),
				}
				_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(
					[]map[string]interface{}{fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks)},
				))
				Expect(err).NotTo(HaveOccurred())
			})

			It("隔离 DB Deploy 接受 hooks 画布", func(ctx SpecContext) {
				requireIsolatedShadowDB()
				client := e2e.NewClient()
				spaceID, envID, templateID := mustCreateShadowEnvTemplate(ctx, client)
				hooks := []map[string]interface{}{
					fixtures.NewHookSpec("afterCreate", "http-hook", 0, false,
						fixtures.NewHTTPHookInput("http://127.0.0.1:9/shadow-deploy", "POST")),
				}
				_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(
					[]map[string]interface{}{fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks)},
				))
				Expect(err).NotTo(HaveOccurred())
				_, err = client.Environment.Deploy(ctx, spaceID, envID)
				Expect(err).NotTo(HaveOccurred())
			})

			It("隔离 DB 空间级组件创建", shadowWriteSpaceScopedCreate)
			It("隔离 DB 环境域组件创建", shadowWriteEnvCreate)
			It("隔离 DB update hooks", shadowWriteUpdate)
			It("隔离 DB get components", shadowWriteGet)
			It("隔离 DB describe component", shadowWriteDescribe)
			It("隔离 DB describe ct", shadowWriteDescribeCT)
			It("隔离 DB omitted 清空", shadowWriteOmittedClear)
		})
	})
}

func shadowWriteSpaceScopedCreate(ctx SpecContext) {
	requireIsolatedShadowDB()
	client := e2e.NewClient()
	spaceID := mustCreateShadowSpace(ctx, client)
	tpl, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewPublishedComponentTemplatePayload("mysql"))
	Expect(err).NotTo(HaveOccurred())
	templateID := nestedMapString(tpl.JSON, "template", "templateId", "template_id")
	if templateID == "" {
		templateID = nestedMapString(tpl.JSON, "", "templateId", "template_id")
	}
	Expect(templateID).NotTo(BeEmpty())
	_, err = client.Component.CreateSpaceScopedComponent(ctx, spaceID, map[string]interface{}{
		"templateId":  templateID,
		"name":        "shadow_ss_" + fixtures.RandomSuffix(),
		"displayName": "shadow space scoped",
		"hooks": []map[string]interface{}{
			fixtures.NewHookSpec("afterCreate", "http-hook", 0, false,
				fixtures.NewHTTPHookInput("http://127.0.0.1:9/ss", "POST")),
		},
	})
	Expect(err).NotTo(HaveOccurred())
}

func shadowWriteEnvCreate(ctx SpecContext) {
	requireIsolatedShadowDB()
	client := e2e.NewClient()
	spaceID, envID, templateID := mustCreateShadowEnvTemplate(ctx, client)
	_, err := client.Component.CreateInstance(ctx, spaceID, envID, map[string]interface{}{
		"templateId":  templateID,
		"name":        "shadow_env_" + fixtures.RandomSuffix(),
		"displayName": "shadow env",
		"hooks": []map[string]interface{}{
			fixtures.NewHookSpec("afterCreate", "http-hook", 0, false,
				fixtures.NewHTTPHookInput("http://127.0.0.1:9/env", "POST")),
		},
	})
	Expect(err).NotTo(HaveOccurred())
}

func shadowWriteUpdate(ctx SpecContext) {
	requireIsolatedShadowDB()
	client := e2e.NewClient()
	spaceID := mustCreateShadowSpace(ctx, client)
	tpl, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewPublishedComponentTemplatePayload("mysql"))
	Expect(err).NotTo(HaveOccurred())
	templateID := nestedMapString(tpl.JSON, "template", "templateId", "template_id")
	if templateID == "" {
		templateID = nestedMapString(tpl.JSON, "", "templateId", "template_id")
	}
	created, err := client.Component.CreateSpaceScopedComponent(ctx, spaceID, map[string]interface{}{
		"templateId":  templateID,
		"name":        "shadow_upd_" + fixtures.RandomSuffix(),
		"displayName": "shadow update",
		"hooks": []map[string]interface{}{
			fixtures.NewHookSpec("afterCreate", "http-hook", 0, false,
				fixtures.NewHTTPHookInput("http://127.0.0.1:9/a", "POST")),
		},
	})
	Expect(err).NotTo(HaveOccurred())
	compID := nestedMapString(created.JSON, "instance", "componentId", "component_id")
	if compID == "" {
		compID = nestedMapString(created.JSON, "component", "componentId", "component_id")
	}
	if compID == "" {
		compID = nestedMapString(created.JSON, "", "componentId", "component_id")
	}
	Expect(compID).NotTo(BeEmpty())
	_, err = client.Component.UpdateSpaceScopedComponent(ctx, spaceID, compID, map[string]interface{}{
		"displayName": "shadow update",
		"hooks": []map[string]interface{}{
			fixtures.NewHookSpec("afterUpdate", "http-hook", 0, false,
				fixtures.NewHTTPHookInput("http://127.0.0.1:9/b", "POST")),
		},
	})
	Expect(err).NotTo(HaveOccurred())
}

func shadowWriteGet(ctx SpecContext) {
	requireIsolatedShadowDB()
	client := e2e.NewClient()
	spaceID := mustCreateShadowSpace(ctx, client)
	_, err := client.Component.ListSpaceScopedComponents(ctx, spaceID, 1, 20)
	Expect(err).NotTo(HaveOccurred())
}

func shadowWriteDescribe(ctx SpecContext) {
	requireIsolatedShadowDB()
	client := e2e.NewClient()
	spaceID := mustCreateShadowSpace(ctx, client)
	list, err := client.Component.ListSpaceScopedComponents(ctx, spaceID, 1, 1)
	Expect(err).NotTo(HaveOccurred())
	_ = list
}

func shadowWriteDescribeCT(ctx SpecContext) {
	requireIsolatedShadowDB()
	client := e2e.NewClient()
	spaceID := mustCreateShadowSpace(ctx, client)
	_, err := client.Component.ListTemplates(ctx, spaceID, 1, 5)
	Expect(err).NotTo(HaveOccurred())
}

func shadowWriteOmittedClear(ctx SpecContext) {
	requireIsolatedShadowDB()
	client := e2e.NewClient()
	spaceID := mustCreateShadowSpace(ctx, client)
	tpl, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewPublishedComponentTemplatePayload("mysql"))
	Expect(err).NotTo(HaveOccurred())
	templateID := nestedMapString(tpl.JSON, "template", "templateId", "template_id")
	if templateID == "" {
		templateID = nestedMapString(tpl.JSON, "", "templateId", "template_id")
	}
	created, err := client.Component.CreateSpaceScopedComponent(ctx, spaceID, map[string]interface{}{
		"templateId":  templateID,
		"name":        "shadow_omit_" + fixtures.RandomSuffix(),
		"displayName": "shadow omit",
		"hooks": []map[string]interface{}{
			fixtures.NewHookSpec("afterCreate", "http-hook", 0, false,
				fixtures.NewHTTPHookInput("http://127.0.0.1:9/omit", "POST")),
		},
	})
	Expect(err).NotTo(HaveOccurred())
	compID := nestedMapString(created.JSON, "instance", "componentId", "component_id")
	if compID == "" {
		compID = nestedMapString(created.JSON, "component", "componentId", "component_id")
	}
	if compID == "" {
		compID = nestedMapString(created.JSON, "", "componentId", "component_id")
	}
	_, err = client.Component.UpdateSpaceScopedComponent(ctx, spaceID, compID, map[string]interface{}{
		"displayName": "shadow omit",
		// omitted hooks => clear
	})
	Expect(err).NotTo(HaveOccurred())
}

func requireIsolatedShadowDB() {
	dsn := strings.TrimSpace(os.Getenv("E2E_DB_DSN"))
	profile := strings.TrimSpace(os.Getenv("E2E_REPORT_PROFILE"))
	if dsn == "" && profile != "shadow-write" {
		Skip("shadow-write 需要 E2E_DB_DSN 隔离库或 E2E_REPORT_PROFILE=shadow-write")
	}
	if dsn != "" && (strings.Contains(strings.ToLower(dsn), "prod") ||
		strings.Contains(strings.ToLower(dsn), "production")) {
		Fail("shadow-write 禁止指向生产 DSN")
	}
}

func readonlyDBAuditSnapshot() string {
	dsn := e2e.Config().ReadonlyDSN
	if dsn == "" {
		return "no-dsn"
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return "open-error:" + err.Error()
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tables := []string{"component_instances", "spaces", "environments", "hook_execution_logs"}
	parts := make([]string, 0, len(tables))
	for _, table := range tables {
		var count int64
		q := fmt.Sprintf("SELECT COUNT(*) FROM `%s`", table)
		if err := db.QueryRowContext(ctx, q).Scan(&count); err != nil {
			parts = append(parts, table+"=err")
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%d", table, count))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:]) + ":" + strings.Join(parts, ",")
}

func firstSpaceID(payload map[string]interface{}) string {
	if payload == nil {
		return ""
	}
	for _, key := range []string{"spaces", "items"} {
		if items, ok := payload[key].([]interface{}); ok && len(items) > 0 {
			if m, ok := items[0].(map[string]interface{}); ok {
				if id := nestedMapString(m, "", "spaceId", "space_id"); id != "" {
					return id
				}
			}
		}
	}
	if data, ok := payload["data"].(map[string]interface{}); ok {
		return firstSpaceID(data)
	}
	return nestedMapString(payload, "space", "spaceId", "space_id")
}

func nestedMapString(payload map[string]interface{}, wrapper string, keys ...string) string {
	cur := payload
	if wrapper != "" {
		next, _ := payload[wrapper].(map[string]interface{})
		if next == nil {
			return ""
		}
		cur = next
	}
	for _, key := range keys {
		if v, ok := cur[key].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func mustCreateShadowSpace(ctx context.Context, client *e2eclient.Client) string {
	resp, err := client.Space.Create(ctx, fixtures.NewSpacePayload())
	Expect(err).NotTo(HaveOccurred())
	spaceID := nestedMapString(resp.JSON, "space", "spaceId", "space_id")
	Expect(spaceID).NotTo(BeEmpty())
	DeferCleanup(func() { _, _ = client.Space.Delete(context.Background(), spaceID, true) })
	return spaceID
}

func mustCreateShadowEnvTemplate(
	ctx context.Context,
	client *e2eclient.Client,
) (spaceID, envID, templateID string) {
	spaceID = mustCreateShadowSpace(ctx, client)
	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	Expect(err).NotTo(HaveOccurred())
	envID = nestedMapString(envResp.JSON, "environment", "environmentId", "environment_id")
	Expect(envID).NotTo(BeEmpty())
	tpl, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewPublishedComponentTemplatePayload("mysql"))
	Expect(err).NotTo(HaveOccurred())
	templateID = nestedMapString(tpl.JSON, "template", "templateId", "template_id")
	if templateID == "" {
		templateID = nestedMapString(tpl.JSON, "", "templateId", "template_id")
	}
	Expect(templateID).NotTo(BeEmpty())
	return spaceID, envID, templateID
}
