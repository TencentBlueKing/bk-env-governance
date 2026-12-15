package main

import (
	microserver "go-micro.dev/v5/server"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	credentialpb "github.com/Tencent/bk-env-governance/api/proto/credential"
	dependencypb "github.com/Tencent/bk-env-governance/api/proto/dependency"
	environmentpb "github.com/Tencent/bk-env-governance/api/proto/environment"
	memberpb "github.com/Tencent/bk-env-governance/api/proto/member"
	pluginpb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	spacepb "github.com/Tencent/bk-env-governance/api/proto/space"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	variablepb "github.com/Tencent/bk-env-governance/api/proto/variable"
	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/internal/component"
	"github.com/Tencent/bk-env-governance/internal/configset"
	"github.com/Tencent/bk-env-governance/internal/credential"
	"github.com/Tencent/bk-env-governance/internal/dependency"
	"github.com/Tencent/bk-env-governance/internal/environment"
	"github.com/Tencent/bk-env-governance/internal/member"
	"github.com/Tencent/bk-env-governance/internal/space"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/internal/variable"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/iamsync"
	"github.com/Tencent/bk-env-governance/pkg/log"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	configsetstore "github.com/Tencent/bk-env-governance/pkg/store/configset"
	credentialstore "github.com/Tencent/bk-env-governance/pkg/store/credential"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	spacebcsprojectstore "github.com/Tencent/bk-env-governance/pkg/store/spacebcsproject"
	variablestore "github.com/Tencent/bk-env-governance/pkg/store/variable"
)

// SpaceService 是环境治理平台的多租户隔离层，作为所有资源的顶层容器。
//
// 负责空间 CRUD、启用/禁用、配额配置与校验、统计汇总，以及空间与 CMDB
// 业务、BCS 容器项目的绑定。空间内环境、组件、成员的业务逻辑由各自服务处理。

// spaceDeps 汇总注册 SpaceService 所需的依赖，由 main 装配后传入。
type spaceDeps struct {
	Config *config.EnvironmentServerConfig
	Logger log.Logger

	SpaceStore                spacestore.SpaceStore
	SpaceBcsProjectStore      spacebcsprojectstore.Store
	EnvironmentStore          environmentstore.EnvironmentStore
	EnvironmentNumberingStore environmentstore.EnvironmentNumberingStore
	ComponentInstanceStore    componentstore.ComponentInstanceStore
	MemberStore               memberstore.MemberStore

	Authorizer   auth.Authorizer
	PluginClient pluginpb.PluginResourceServiceClient
	AuditHelper  *audithelper.Helper
	IAMSyncer    *iamsync.Syncer
}

// registerSpaceService 注册 SpaceService handler。BKCC 客户端既是 handler 的
// 直接依赖，也是 TE 版 BCS 建项目的依赖，故在此构造一次后共享。
func registerSpaceService(srv microserver.Server, deps spaceDeps) error {
	bkccClient, err := newBkccClient(deps.Logger)
	if err != nil {
		return err
	}
	bcsClient, err := newBCSClient(deps.Logger, bkccClient)
	if err != nil {
		return err
	}

	h := space.NewHandler(
		deps.SpaceStore,
		space.WithHandlerEnvironmentStore(deps.EnvironmentStore),
		space.WithHandlerEnvironmentNumberingStore(deps.EnvironmentNumberingStore),
		space.WithHandlerAuthorizer(deps.Authorizer),
		space.WithHandlerComponentInstanceStore(deps.ComponentInstanceStore),
		space.WithHandlerMemberStore(deps.MemberStore),
		space.WithHandlerBusinessClient(space.NewPluginBusinessClient(deps.PluginClient)),
		space.WithHandlerBusinessAuthBypass(deps.Config.SpaceAuth.BypassBusinessRoleCheck),
		space.WithHandlerAuditHelper(deps.AuditHelper),
		space.WithHandlerBCSClient(bcsClient),
		space.WithHandlerBkccClient(bkccClient),
		space.WithHandlerSpaceBcsProjectStore(deps.SpaceBcsProjectStore),
		space.WithHandlerIAMSyncer(deps.IAMSyncer),
	)
	return spacepb.RegisterSpaceServiceHandler(srv, h)
}

// 同进程装配：member 只认 IAMSyncer，由 iamsync.Syncer 满足。
var _ member.IAMSyncer = (*iamsync.Syncer)(nil)

// MemberService 负责空间成员的全生命周期管理与 RBAC 权限控制。
//
// 负责成员增删改查、内置角色分配、空间/环境/组件三级权限校验、用户可访问
// 空间与环境查询，以及最后管理员保护与临时授权。用户身份认证由 Gateway
// 完成，审计由 Audit Service 记录。

// memberDeps 汇总注册 MemberService 所需的依赖，由 main 装配后传入。
type memberDeps struct {
	MemberStore            memberstore.MemberStore
	RoleStore              memberstore.RoleStore
	SpaceStore             spacestore.SpaceStore
	EnvironmentStore       environmentstore.EnvironmentStore
	ComponentInstanceStore componentstore.ComponentInstanceStore
	Authorizer             auth.Authorizer
	AuditHelper            *audithelper.Helper
	IAMSyncer              member.IAMSyncer
}

// registerMemberService 注册 MemberService handler。
func registerMemberService(srv microserver.Server, deps memberDeps) error {
	return memberpb.RegisterMemberServiceHandler(
		srv,
		member.NewHandler(
			deps.MemberStore,
			deps.RoleStore,
			deps.SpaceStore,
			deps.EnvironmentStore,
			deps.ComponentInstanceStore,
			member.WithAuthorizer(deps.Authorizer),
			member.WithHandlerAuditHelper(deps.AuditHelper),
			member.WithHandlerIAMSyncer(deps.IAMSyncer),
		),
	)
}

// EnvironmentService 是环境治理平台的核心业务服务。
//
// 负责环境全生命周期、画布编排、配置草稿（desired_config → 部署时写入
// input_config）以及部署/停止/重建任务编排。组件模板定义、任务实际执行、
// 依赖运行时解析分别由 Component / Task / Dependency Service 处理。

// environmentDeps 汇总注册 EnvironmentService 所需的依赖，由 main 装配后传入。
type environmentDeps struct {
	DBClient                  *mysql.Client
	EnvironmentTemplateStore  environmentstore.EnvironmentTemplateStore
	EnvironmentStore          environmentstore.EnvironmentStore
	Authorizer                auth.Authorizer
	EnvironmentNumberingStore environmentstore.EnvironmentNumberingStore
	SpaceStore                spacestore.SpaceStore
	ComponentInstanceStore    componentstore.ComponentInstanceStore
	ComponentTemplateStore    componentstore.ComponentTemplateStore
	SpaceBcsProjectStore      spacebcsprojectstore.Store
	TaskClient                taskpb.TaskServiceClient
	PluginClient              pluginpb.PluginResourceServiceClient
	SubResourcePlanner        *subresource.Planner
	AuditHelper               *audithelper.Helper
	SecretCipher              crypto.EncryptionService
	// ApplicationValidator 经插件校验动态应用配置（environment-server 不依赖任何插件实现）
	ApplicationValidator application.ConfigValidator
	// ConfigSetStore 配置集存储，用于展开组件配置中的 configSetFile 引用
	ConfigSetStore configsetstore.Store
}

// registerEnvironmentService 注册 EnvironmentService handler。
func registerEnvironmentService(srv microserver.Server, deps environmentDeps) error {
	return environmentpb.RegisterEnvironmentServiceHandler(srv, environment.NewHandler(
		deps.EnvironmentStore,
		deps.SpaceStore,
		deps.ComponentInstanceStore,
		environment.WithHandlerAuthorizer(deps.Authorizer),
		environment.WithHandlerDBClient(deps.DBClient),
		environment.WithHandlerTemplateStore(deps.EnvironmentTemplateStore),
		environment.WithHandlerComponentTemplateStore(deps.ComponentTemplateStore),
		environment.WithHandlerTaskClient(deps.TaskClient),
		environment.WithHandlerAuditHelper(deps.AuditHelper),
		environment.WithHandlerSpaceBcsProjectStore(deps.SpaceBcsProjectStore),
		environment.WithHandlerSubResourcePlanner(deps.SubResourcePlanner),
		environment.WithHandlerSecretCipher(deps.SecretCipher),
		environment.WithHandlerApplicationValidator(deps.ApplicationValidator),
		environment.WithHandlerConfigSetSource(deps.ConfigSetStore),
		environment.WithHandlerNumberingStore(deps.EnvironmentNumberingStore),
	))
}

// ComponentService 是环境治理平台的核心资源管理层。
//
// 负责组件模板注册与版本管理、组件实例（托管/导入/派生）全生命周期、
// 空间级共享组件与派生实例治理。实际云资源的创建销毁由 Plugin / Task
// 驱动，环境级部署编排由 Environment Service 负责。

// componentDeps 汇总注册 ComponentService 所需的依赖，由 main 装配后传入。
type componentDeps struct {
	ComponentTemplateStore    componentstore.ComponentTemplateStore
	ComponentInstanceStore    componentstore.ComponentInstanceStore
	SpaceStore                spacestore.SpaceStore
	EnvironmentStore          environmentstore.EnvironmentStore
	EnvironmentNumberingStore environmentstore.EnvironmentNumberingStore
	TaskClient                taskpb.TaskServiceClient
	Authorizer                auth.Authorizer
	SecretCipher              crypto.EncryptionService
	ApplicationValidator      application.ConfigValidator
	ConsoleOpener             component.ConsoleOpener
	AuditHelper               *audithelper.Helper
	SubResourceStore          componentstore.ComponentSubResourceStore
	ConfigSetStore            configsetstore.Store
}

// registerComponentService 注册 ComponentService handler。
func registerComponentService(srv microserver.Server, deps componentDeps) error {
	return componentpb.RegisterComponentServiceHandler(
		srv,
		component.NewHandler(
			deps.ComponentTemplateStore,
			deps.ComponentInstanceStore,
			deps.SpaceStore,
			deps.EnvironmentStore,
			component.WithTaskClient(deps.TaskClient),
			component.WithAuthorizer(deps.Authorizer),
			component.WithSecretCipher(deps.SecretCipher),
			component.WithApplicationValidator(deps.ApplicationValidator),
			component.WithConsoleOpener(deps.ConsoleOpener),
			component.WithAuditHelper(deps.AuditHelper),
			component.WithSubResourceStore(deps.SubResourceStore),
			component.WithConfigSetSource(deps.ConfigSetStore),
			component.WithEnvironmentNumberingStore(deps.EnvironmentNumberingStore),
		),
	)
}

// DependencyService 负责环境中组件之间的依赖关系。
//
// 提供 DAG 拓扑构建、循环依赖检测、拓扑排序与输出映射渲染，保证组件按
// 正确顺序部署、更新和销毁，并通过变量引用在组件间传递数据。

// registerDependencyService 注册 DependencyService handler。
func registerDependencyService(srv microserver.Server) error {
	return dependencypb.RegisterDependencyServiceHandler(srv, dependency.NewHandler())
}

// VariableService 负责变量的全生命周期管理。
//
// 支持空间 → 环境 → 组件三级作用域与继承覆盖、模板渲染、敏感变量加密
// 存储与版本历史。不负责空间/环境/组件资源本身的管理。

// registerVariableService 注册 VariableService handler。
func registerVariableService(
	srv microserver.Server,
	store variablestore.VariableStore,
	historyStore variablestore.VariableHistoryStore,
	encryption crypto.EncryptionService,
) error {
	return variablepb.RegisterVariableServiceHandler(
		srv,
		variable.NewHandler(store, historyStore, encryption),
	)
}

// ConfigSetService 负责空间级配置集（具名文本文件组）的版本化管理、引用保护与审计。
//
// 组件配置中的 {{ configSetFile }} 引用由 environment / task 服务经 pkg/configsetref 展开，插件不感知配置集。

// configSetDeps 汇总注册 ConfigSetService 所需的依赖。
type configSetDeps struct {
	ConfigSetStore         configsetstore.Store
	SpaceStore             spacestore.SpaceStore
	ComponentInstanceStore componentstore.ComponentInstanceStore
	EnvironmentStore       environmentstore.EnvironmentStore
	AuditHelper            *audithelper.Helper
}

// registerConfigSetService 注册 ConfigSetService handler。
func registerConfigSetService(srv microserver.Server, deps configSetDeps) error {
	svc := configset.NewService(
		deps.ConfigSetStore,
		configset.WithSpaceStore(deps.SpaceStore),
		configset.WithComponentInstanceStore(deps.ComponentInstanceStore),
		configset.WithEnvironmentStore(deps.EnvironmentStore),
		configset.WithAuditHelper(deps.AuditHelper),
	)
	return environmentpb.RegisterConfigSetServiceHandler(srv, configset.NewHandler(svc))
}

// CredentialService 负责敏感凭证的全生命周期管理。
//
// 提供按空间隔离的凭证 CRUD、加密存储与按用途解密读取、类型 Schema、
// 轮转提醒与使用审计。凭证向组件的实际注入由 Component Service 负责。

// registerCredentialService 注册 CredentialService handler。
func registerCredentialService(
	srv microserver.Server,
	store credentialstore.CredentialStore,
	typeStore credentialstore.CredentialTypeStore,
	usageStore credentialstore.CredentialUsageLogStore,
	encryption crypto.EncryptionService,
) error {
	return credentialpb.RegisterCredentialServiceHandler(
		srv,
		credential.NewHandler(store, typeStore, usageStore, encryption),
	)
}
