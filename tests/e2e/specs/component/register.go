// Package component provides package functionality.
package component

import (
	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

var _ = Describe("component", Label("service:component"), func() {
	var t testctx.T

	BeforeEach(func() {
		t = testctx.New()
	})

	AfterEach(func() {
		t = nil
	})

	When("管理组件实例", func() {
		It("可以完成创建、查询、更新和删除", func(ctx SpecContext) {
			TestComponentInstance_CRUD(t)
		})

		It("可以使用完整参数创建实例", func(ctx SpecContext) {
			TestComponentInstance_Create_Full(t)
		})
	})

	When("使用尚未发布的模板创建组件实例", func() {
		It("拒绝创建组件实例", func(ctx SpecContext) {
			TestComponentInstance_CreateWithUnpublishedTemplate(t)
		})
	})

	When("查询声明了依赖关系的组件实例", func() {
		It("在查询和列表接口中返回依赖信息", func(ctx SpecContext) {
			TestComponentInstance_Dependencies_ReturnedInGetAndList(t)
		})
	})

	When("查询没有依赖关系的组件实例", func() {
		It("返回空依赖数组", func(ctx SpecContext) {
			TestComponentInstance_NoDependencies_EmptyArray(t)
		})
	})

	When("访问不存在的组件实例", func() {
		It("查询详情返回未找到", func(ctx SpecContext) {
			TestComponentInstance_Get_NotFound(t)
		})

		It("健康检查返回未找到", func(ctx SpecContext) {
			TestComponentInstance_HealthCheck_NotFound(t)
		})
	})

	When("调用共享组件接口", func() {
		It("创建接口返回占位响应", func(ctx SpecContext) {
			TestComponentShared_Create_ReturnsStubPayload(t)
		})

		It("列表接口返回占位响应", func(ctx SpecContext) {
			TestComponentShared_List_ReturnsStubPayload(t)
		})
	})

	When("管理空间级组件", func() {
		It("AC-001 空间管理员可创建并查询", func(ctx SpecContext) {
			TestSpaceScoped_AC001_CreateAndList(t)
		})

		It("AC-002 存在依赖引用时删除保护（单测覆盖）", func(ctx SpecContext) {
			TestSpaceScoped_AC002_DeleteBlockedByReference(t)
		})

		It("AC-003 存在派生实例时删除保护（单测覆盖）", func(ctx SpecContext) {
			TestSpaceScoped_AC003_DeleteBlockedByDerived(t)
		})

		It("AC-004 无阻碍时可删除", func(ctx SpecContext) {
			TestSpaceScoped_AC004_DeleteSuccess(t)
		})

		It("AC-005 空间管理员可更新配置", func(ctx SpecContext) {
			TestSpaceScoped_AC005_UpdateSuccess(t)
		})

		It("AC-S01 派生边界声明（单测+stub）", func(ctx SpecContext) {
			TestSpaceScoped_ACS01_DerivationBoundary(t)
		})
	})

	When("管理空间级托管 CLB", Label("type:clb", "story:139983802-space-scoped-base"), func() {
		It("带公共监听器创建并部署，删除时先回收监听器再销毁 CLB 并删除记录", func(ctx SpecContext) {
			TestSpaceScopedCLB_DeployAndDestroy(t)
		})

		It("skipCleanup 只删除平台记录，云上 CLB 保留", func(ctx SpecContext) {
			TestSpaceScopedCLB_SkipCleanupKeepsCloudResource(t)
		})

		It("未部署时直接删除记录，通用 DeleteInstance 拒绝删除空间级组件", func(ctx SpecContext) {
			TestSpaceScopedCLB_UndeployedDeleteAndInstanceAPIRejected(t)
		})

		It("策略引用环境内组件时拒绝创建", func(ctx SpecContext) {
			TestSpaceScopedCLB_PoliciesRejectEnvironmentReference(t)
		})
	})

	When("CLB 监听器使用端口池与沙箱 IP 后端", Label("type:clb", "story:139983803-port-pool-eni"), func() {
		It("从默认端口池分配端口并输出，ENI 后端按 IP 挂载，重新部署端口不变，销毁时回收", func(ctx SpecContext) {
			TestSpaceScopedCLB_DynamicPortsAndEniBackends(t)
		})
	})

	When("环境通过引用实例共享空间级 CLB", Label("type:clb", "story:139983821-reference"), func() {
		It("两个环境同名监听器各自分配端口、域名挂公共监听器，冲突拦截，删除单环境只回收自身资源", func(ctx SpecContext) {
			TestReferenceCLB_TwoEnvironmentsShareSpaceCLB(t)
		})

		It("公共 CLB 未部署时环境发布被拒绝，引用不存在的公共 CLB 时保存被拒绝", func(ctx SpecContext) {
			TestReferenceCLB_DeployRequiresDeployedSource(t)
		})
	})

	When("管理组件模板", func() {
		It("可以完成创建、查询、更新和删除", func(ctx SpecContext) {
			TestComponentTemplate_CRUD(t)
		})

		It("可以注册模板", func(ctx SpecContext) {
			TestComponentTemplate_Register(t)
		})

		It("AC-001 注册并读取子资源与策略契约声明，存量模板不受影响", Label("story:139220699-sub-resource-model"), func(ctx SpecContext) {
			TestComponentTemplate_SubResourceDeclarations(t)
		})

		It("策略展开未声明的子资源类型时拒绝注册", Label("story:139220699-sub-resource-model"), func(ctx SpecContext) {
			TestComponentTemplate_InvalidSubResourceDeclarations(t)
		})

		It("可以完成状态流转", func(ctx SpecContext) {
			TestComponentTemplate_StatusTransition(t)
		})

		It("内置平台插件模板全部声明非空 layer 且符合三层划分", Label("story:139965893-template-layers"), func(ctx SpecContext) {
			TestComponentTemplate_BuiltinTemplatesDeclareLayer(t)
		})

		It("已停止新建模板不进入可新建列表且页面保存被拒绝", func(ctx SpecContext) {
			TestComponentTemplate_DeprecatedNotCreatable(t)
		})
	})

	When("管理组件策略草稿", Label("story:139220700-policy-expand"), func() {
		It("AC-006 inputConfig 与 policies 同级保存后读取一致，草稿版本乐观锁生效", func(ctx SpecContext) {
			TestComponentPolicies_RoundTrip(t)
		})

		It("AC-001 策略唯一键冲突时拒绝保存", func(ctx SpecContext) {
			TestComponentPolicies_UniqueConflict(t)
		})

		It("未部署组件放弃草稿被拒绝", func(ctx SpecContext) {
			TestComponentPolicies_DiscardUndeployedRejected(t)
		})
	})

	When("管理应用层组件", Label("story:139220705-application-layer"), func() {
		It("AC-001 注册应用模板并以类型匹配的载体创建应用实例", func(ctx SpecContext) {
			TestApplication_TemplateAndCarrier(t)
		})

		It("AC-002 载体不存在或类型不匹配时拒绝保存", func(ctx SpecContext) {
			TestApplication_InvalidCarrierRejected(t)
		})

		It(
			"未声明 ApplicationDefinition 的应用层模板免载体校验且支持 YAML v2 导入导出",
			Label("story:139965893-template-layers"),
			func(ctx SpecContext) {
				TestApplication_WithoutDefinitionSkipsCarrierAndExportsYAMLv2(t)
			},
		)
	})

	When("管理二进制应用组件", Label("type:binary_app", "story:139461167-binary-app"), func() {
		It("US-1 分发更新：创建、升版、仅改配置仍全量分发、bkrepo 切换为源主机", func(ctx SpecContext) {
			TestBinaryApp_DistributeLifecycle(t)
		})

		It("US-2 CFS 轻量化更新：挂载、源变更重挂、版本目录缺失与挂载点被占用失败", func(ctx SpecContext) {
			TestBinaryApp_CFSLifecycle(t)
		})

		It("US-4 违反语义规则时画布与组件服务均拒绝保存", func(ctx SpecContext) {
			TestBinaryApp_SaveRejected(t)
		})

		It("US-5 删除执行 delete 序列并按标记清理 CFS 挂载", func(ctx SpecContext) {
			TestBinaryApp_DeleteSequenceAndCleanup(t)
		})

		It("US-5 delete 序列失败时保留组件记录", func(ctx SpecContext) {
			TestBinaryApp_DeleteFailureKeepsRecord(t)
		})

		It("US-5 载体已被 force 删除时跳过主机操作并完成删除", func(ctx SpecContext) {
			TestBinaryApp_DeleteAfterCarrierForceDeleted(t)
		})

		It("US-3 沙箱载体默认经 JOB 执行：按交付业务与 IP 寻址，单台失败后重试成功", func(ctx SpecContext) {
			TestBinaryApp_SandboxCarrierViaJOB(t)
		})

		It("单台主机脚本失败后同一任务重试成功", func(ctx SpecContext) {
			TestBinaryApp_RetryAfterSingleHostFailure(t)
		})

		It("SC-02 配置以引用传入密码：仅主机收到明文，步骤产物与组件输出无明文", func(ctx SpecContext) {
			TestBinaryApp_SecretOnlyReachesHosts(t)
		})

		It("自定义动作 run_script：冻结配置集脚本、安全转义、主机子集与失败保留运行态", func(ctx SpecContext) {
			TestBinaryApp_RunScriptLifecycle(t)
		})

		It("自定义动作 stop / start 与显式有序停服更新联动", Label("story:140839366"), func(ctx SpecContext) {
			TestBinaryApp_StopStartLifecycle(t)
		})

		It("脚本执行后联动重启进程串行执行，脚本失败自动中止后续步骤", Label("story:140929747"), func(ctx SpecContext) {
			TestBinaryApp_RunScriptPostProcessLinkage(t)
		})
	})

	When("维护二进制应用可复用脚本配置集", Label("type:configset", "story:140208680-configset"), func() {
		It("配置集增删改查：版本递增、期望版本冲突、文件约束与跨空间隔离", func(ctx SpecContext) {
			TestConfigSet_CRUDAndVersioning(t)
		})

		It("画布引用：整体替换语法、展开后依赖推导与被草稿引用禁止删除", func(ctx SpecContext) {
			TestConfigSet_CanvasReferenceValidation(t)
		})

		It("写操作仅空间管理员，空间成员可读取", func(ctx SpecContext) {
			TestConfigSet_PermissionAndAudit(t)
		})

		It("binary-app 发布展开最新版本、删除按 configset_refs 记录的版本展开", func(ctx SpecContext) {
			TestConfigSet_BinaryAppReleaseLifecycle(t)
		})

		It("发布预览列出配置集文件版本变化并在发布时使用新版本", func(ctx SpecContext) {
			TestConfigSet_PreviewShowsVersionChange(t)
		})
	})

	When("以发起人身份调用 JOB", Label("type:binary_app", "story:139574130-user-access-token"), func() {
		It("JOB 拒绝发起人令牌时提示网页登录，重新登录后同一任务重试成功", func(ctx SpecContext) {
			TestBinaryApp_StarterTokenRejectedThenRelogin(t)
		})
	})

	When("按引用推导环境组件级 DAG", Label("story:139220701-component-dag"), func() {
		It("AC-001 仅凭引用推导发布顺序", func(ctx SpecContext) {
			TestComponentDAG_OrderFromReferences(t)
		})

		It("AC-002 组件间双向引用成环时拒绝保存", func(ctx SpecContext) {
			TestComponentDAG_CycleRejected(t)
		})

		It("显式依赖与配置引用合并后成环时拒绝保存", func(ctx SpecContext) {
			TestComponentDAG_ExplicitDependencyAndReferenceCycleRejected(t)
		})
	})

	When("按三段格式导入导出环境 YAML", Label("story:139220706-yaml-segments"), func() {
		It("AC-001/AC-002 三段导出、口令脱敏，并导入到新环境", func(ctx SpecContext) {
			TestYAMLSegments_ExportAndImportToNewEnv(t)
		})

		It("AC-003 version 1 单一 components 格式仍可导入", func(ctx SpecContext) {
			TestYAMLSegments_Version1StillImports(t)
		})

		It("version 2 严格按模板层级分段，未声明层级的模板只能使用 version 1", func(ctx SpecContext) {
			TestYAMLSegments_Version2RequiresTemplateLayer(t)
		})

		It("AC-004 组件相互引用时导入被拒绝", func(ctx SpecContext) {
			TestYAMLSegments_ReferenceCycleRejected(t)
		})
	})

	When("创建组件模板时输入不合法", func() {
		It("拒绝创建模板", func(ctx SpecContext) {
			TestComponentTemplate_Create_InvalidInput(t)
		})
	})

	When("查询不存在的组件模板", func() {
		It("查询详情返回未找到", func(ctx SpecContext) {
			TestComponentTemplate_Get_NotFound(t)
		})
	})

	When("管理 DBM Kafka 组件", Label("type:dbm"), func() {
		It("可以完成完整生命周期", func(ctx SpecContext) {
			TestDBMKafka_FullLifecycle(t)
		})

		It("输出自定义参数对应的值", func(ctx SpecContext) {
			TestDBMKafka_CustomParams_OutputValues(t)
		})

		It("拒绝非法规格", func(ctx SpecContext) {
			TestDBMKafka_InvalidSpec(t)
		})

		It("拒绝非法模板 ID", func(ctx SpecContext) {
			TestDBMKafka_InvalidTemplateID(t)
		})

		It("拒绝缺少名称的创建请求", func(ctx SpecContext) {
			TestDBMKafka_MissingName(t)
		})

		It("健康检查不存在实例时返回未找到", func(ctx SpecContext) {
			TestDBMKafka_HealthCheckNonExistent(t)
		})
	})

	When("管理 DBM ES 组件", Label("type:dbm", "component:es"), func() {
		It("可以完成完整生命周期", func(ctx SpecContext) {
			TestDBMES_FullLifecycle(t)
		})
	})

	When("管理 DBM MySQL 组件", Label("type:dbm", "component:mysql"), func() {
		It("可以完成完整生命周期", func(ctx SpecContext) {
			TestDBMMySQL_FullLifecycle(t)
		})

		It("支持账号策略增删改、清空与密码引用", func(ctx SpecContext) {
			TestDBMMySQL_AccountPolicies_FullLifecycle(t)
		})

		It("单据终止后返回输出值", func(ctx SpecContext) {
			TestDBMMySQL_TicketTerminated_OutputValues(t)
		})

		It("拒绝非法模板 ID", func(ctx SpecContext) {
			TestDBMMySQL_InvalidTemplateID(t)
		})

		It("拒绝缺少名称的创建请求", func(ctx SpecContext) {
			TestDBMMySQL_MissingName(t)
		})

		It("健康检查不存在实例时返回未找到", func(ctx SpecContext) {
			TestDBMMySQL_HealthCheckNonExistent(t)
		})
	})

	When("管理 DBM Redis 组件", Label("type:dbm"), func() {
		It("可以完成完整生命周期", func(ctx SpecContext) {
			TestDBMRedis_FullLifecycle(t)
		})
	})

	When("导入已有 DBM MySQL 集群纳管", Label("type:dbm"), func() {
		It("bk_biz_id 与集群归属业务一致时部署成功并回填输出值，删除仅解绑", func(ctx SpecContext) {
			TestDBMMySQLImported_BizMatch_Lifecycle(t)
		})

		It("bk_biz_id 与集群归属业务不一致时部署任务失败", func(ctx SpecContext) {
			TestDBMMySQLImported_BizMismatch_DeployFails(t)
		})
	})

	When("管理 CVM 组件", Label("type:cvm"), func() {
		It("可以完成完整生命周期（HCM API 已 mock）", func(ctx SpecContext) {
			TestCVMLifecycle(t)
		})
	})

	When("管理 COS 组件", Label("type:cos"), func() {
		It("可以指定云账号完成完整生命周期（HCM API 已 mock）", func(ctx SpecContext) {
			TestCOSLifecycle(t)
		})
	})

	When("导入已有 COS Bucket 纳管", Label("type:cos"), func() {
		It("部署时查询回填输出值，删除仅解绑不销毁，允许重复导入", func(ctx SpecContext) {
			TestCOSImportedLifecycle(t)
		})

		It("导入不存在的 Bucket 时部署任务失败", func(ctx SpecContext) {
			TestCOSImported_NotFound_DeployFails(t)
		})
	})

	When("导入已有 CLB 实例纳管", Label("type:clb"), func() {
		It("部署时查询回填 VIP 等输出值，删除仅解绑不销毁", func(ctx SpecContext) {
			TestCLBImportedLifecycle(t)
		})

		It("导入不存在的 CLB 实例时部署任务失败", func(ctx SpecContext) {
			TestCLBImported_NotFound_DeployFails(t)
		})

		It("支持监听器与规则策略的新增、后端变更与清空", func(ctx SpecContext) {
			TestCLB_Policies_ImportedLifecycle(t)
		})
	})

	When("删除托管 CLB", Label("type:clb"), func() {
		It("云上实例已不存在时（bk-hcm 返回 2000003）视为删除成功", func(ctx SpecContext) {
			TestCLBManaged_DeleteAlreadyGoneSucceeds(t)
		})
	})

	When("导入已有 CVM 主机纳管", Label("type:cvm"), func() {
		It("按实例 ID 列表批量部署时聚合回填内网 IP 与状态，删除不回收云上主机", func(ctx SpecContext) {
			TestCVMImportedLifecycle(t)
		})

		It("全部录入标识在 HCM 中都不存在时部署成功并写入 missing_targets", func(ctx SpecContext) {
			TestCVMImported_NotFound_DeploySucceeds(t)
		})

		It("部分主机查询不到时仍纳管已找到的主机并回填 missing_targets", func(ctx SpecContext) {
			TestCVMImported_PartiallyFound(t)
		})
	})

	When("管理沙箱（PVM）组件", Label("type:sandbox", "story:139382641"), func() {
		It("平台登记沙箱集群后自动注册资源层模板", func(ctx SpecContext) {
			TestSandbox_TemplateRegistered(t)
		})

		It("缺少空间上下文时拒绝创建", func(ctx SpecContext) {
			TestSandbox_CreateRequiresSpace(t)
		})

		It("完整环境部署失败后重新部署并经 task-server 轮询回收", func(ctx SpecContext) {
			TestSandboxEnvironmentDeployFailureRetryDelete(t)
		})

		It("实际网关链路完成批量交付、扩缩容和同空间隔离回收", func(ctx SpecContext) {
			TestSandboxDeliveryRecycle(t)
		})

		It("CR Running 但 Pod 未调度到母机时不登记资产", func(ctx SpecContext) {
			TestSandboxPodReadiness(t)
		})

		It("SOPS 偶发失败时在原任务上自动重试节点并完成交付", func(ctx SpecContext) {
			TestSandboxSOPSTransientFailureAutoRetry(t)
		})

		It("SOPS 自动重试耗尽后保留资源并通过重新部署在原任务上重试恢复交付", func(ctx SpecContext) {
			TestSandboxSOPSFailureRetry(t)
		})

		It("缺少业务执行上下文时在创建 CR 前拒绝交付", func(ctx SpecContext) {
			TestSandboxContextRequired(t)
		})

		It("镜像策略 reset 时逐台重置根盘、保留数据盘，失败后重新部署续跑", Label("story:139923624"), func(ctx SpecContext) {
			TestSandboxImageResetRootDisk(t)
		})

		It("磁盘异步扩容等待 PVC 到位、数据盘变更边界校验与原地重启保留静态 IP", Label("story:140428333"), func(ctx SpecContext) {
			TestSandboxDiskExpandAndIPRetain(t)
		})

		It("沙箱实例 WebConsole 直连登录：纯应用态调用、环境级 RBAC 防越权与敏感审计脱敏", Label("story:140929747"), func(ctx SpecContext) {
			TestSandboxWebConsole_AuthAuditAndIsolation(t)
		})
	})

	When("管理 BCS 托管集群组件", Label("type:cluster"), func() {
		It("可以使用 mock BCS 完成完整生命周期", func(ctx SpecContext) {
			TestClusterManaged_FullLifecycle(t)
		})
	})

	When("查询 namespace 系统模板", Label("type:namespace"), func() {
		It("managed create schema 含 cluster_mode 且不含 bcs_project_code", func(ctx SpecContext) {
			TestNamespaceSharedCluster_ManagedCreateSchema(t)
		})
	})

	When("管理 namespace 共享集群模式", Label("type:namespace"), func() {
		It("共享集群不在允许名单时拒绝创建", func(ctx SpecContext) {
			TestNamespaceSharedCluster_SharedModeOnClusterOutsideAllowlist(t)
		})

		It("非共享集群填 shared 模式时拒绝创建", func(ctx SpecContext) {
			TestNamespaceSharedCluster_SharedModeOnNonSharedCluster(t)
		})
	})

	When("管理 UDNS 组件", Label("service:udns"), func() {
		It("可以完成 managed 全生命周期（创建→查询→修改→删除）", func(ctx SpecContext) {
			TestUDNSManagedLifecycle(t)
		})

		It("导入已有域名时回填输出值，删除仅解绑", func(ctx SpecContext) {
			TestUDNSImportedLifecycle(t)
		})

		It("config 数组内引用依赖输出时不被编排引擎误解析", func(ctx SpecContext) {
			TestUDNSNestedTemplateFromDependencyOutput(t)
		})

		It("导入不存在的域名时部署任务失败", func(ctx SpecContext) {
			TestUDNSImported_NotFound_DeployFails(t)
		})

		It("导入空解析记录域名时仍就绪", func(ctx SpecContext) {
			TestUDNSImported_EmptyConfig_Ready(t)
		})

		It("同名多条解析记录时取第一条并成功", func(ctx SpecContext) {
			TestUDNSImported_MultipleRecords(t)
		})

		It("允许同一域名重复导入不冲突", func(ctx SpecContext) {
			TestUDNSImported_DuplicateImportAllowed(t)
		})
	})

	When("管理 GSLB 组件", Label("service:gslb"), func() {
		It("可以完成 managed 全生命周期（创建→查询→修改→删除）", func(ctx SpecContext) {
			TestGSLBManagedLifecycle(t)
		})

		It("导入已有域名时回填输出值，删除仅解绑", func(ctx SpecContext) {
			TestGSLBImportedLifecycle(t)
		})

		It("导入不存在的域名时部署任务失败", func(ctx SpecContext) {
			TestGSLBImported_NotFound_DeployFails(t)
		})

		It("导入空 RR/IDC 域名时仍就绪", func(ctx SpecContext) {
			TestGSLBImported_EmptyRR_Ready(t)
		})

		It("关闭 enable_country_block 时不补制裁国家封禁解析", func(ctx SpecContext) {
			TestGSLBCountryBlockDisabled(t)
		})
	})

	When("管理 rainbow_app 组件", Label("type:rainbow"), func() {
		It("Create 成功并回写合并后的 project_managers", func(ctx SpecContext) {
			TestRainbowApp_Create_Success(t)
		})

		It("Create 在 QueryDeptList 失败时仍成功且不携带 dept", func(ctx SpecContext) {
			TestRainbowApp_Create_DeptQueryFailure_Continues(t)
		})

		It("Create 必填字段为空时失败", func(ctx SpecContext) {
			TestRainbowApp_Create_ValidationFailure(t)
		})

		It("未支持 Action 返回后台暂未支持", func(ctx SpecContext) {
			TestRainbowApp_UnsupportedActions(t)
		})

		It("已部署实例从画布移除后发布失败且实例仍在", func(ctx SpecContext) {
			TestRainbowApp_Delete_PublishFails(t)
		})
	})

	registerRainbowEnvSpecs(&t)
	registerRainbowSpaceScopedSpecs(&t)
	registerCLIHookSpecs()
	registerCustomActionSpecs()
	registerTcaplusDeliverySpecs()
	RegisterReleaseProfiles()

	When("管理组件自定义属性", Label("feature:custom-attributes"), func() {
		It("AC-001/007 带属性创建后详情与列表可见", func(ctx SpecContext) {
			TestCustomAttributes_CreateVisibleInGetAndList(t)
		})
		It("AC-005 仅改属性不置 pending", func(ctx SpecContext) {
			TestCustomAttributes_AttrsOnlyDoesNotMarkPending(t)
		})
		It("AC-006 同时改描述与属性时属性落库", func(ctx SpecContext) {
			TestCustomAttributes_InputUpdateStillPending(t)
		})
		It("AC-009/010 删除单条与清空", func(ctx SpecContext) {
			TestCustomAttributes_DeleteOneAndClear(t)
		})
		It("AC-011/012 上限与超长拒绝", func(ctx SpecContext) {
			TestCustomAttributes_LimitsRejected(t)
		})
		It("更新时省略属性字段保留已有值", func(ctx SpecContext) {
			TestCustomAttributes_OmittedFieldPreserves(t)
		})
		It("AC-003/004 属性不泄漏进 inputConfig", func(ctx SpecContext) {
			TestCustomAttributes_SameNameDoesNotBleedIntoInput(t)
		})
		It("AC-015/016 只读成员不能写入属性", func(ctx SpecContext) {
			TestCustomAttributes_ViewerCannotWrite(t)
		})
	})
})
