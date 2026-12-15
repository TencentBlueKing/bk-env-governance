// Package auth provides package functionality.
package auth

// Permission constants used across all services.
const (
	PermSpaceRead          = "space:read"
	PermSpaceUpdate        = "space:update"
	PermSpaceDelete        = "space:delete"
	PermSpaceManageMembers = "space:manage_members"

	PermEnvCreate        = "env:create"
	PermEnvRead          = "env:read"
	PermEnvUpdate        = "env:update"
	PermEnvDelete        = "env:delete"
	PermEnvDeploy        = "env:deploy"
	PermEnvManageMembers = "env:manage_members"

	PermComponentCreate  = "component:create"
	PermComponentRead    = "component:read"
	PermComponentUpdate  = "component:update"
	PermComponentDelete  = "component:delete"
	PermComponentOperate = "component:operate"

	// PermVariableRead   = "variable:read"
	// PermVariableManage = "variable:manage"

	// PermCredentialRead   = "credential:read"
	// PermCredentialManage = "credential:manage"

	PermAuditRead = "audit:read"

	PermTaskRead   = "task:read"
	PermTaskCancel = "task:cancel"
)

// DefaultPermissions returns the declarative method-to-permission mapping
// for all environment-server services.
func DefaultPermissions() map[string]MethodPermission {
	return map[string]MethodPermission{
		// Space
		"SpaceService.GetSpace":           {Permission: PermSpaceRead, ResourceType: "space"},
		"SpaceService.ListSpaces":         {Permission: PermSpaceRead, ResourceType: "space"},
		"SpaceService.GetSpaceStatistics": {Permission: PermSpaceRead, ResourceType: "space"},
		"SpaceService.CheckSpaceQuota":    {Permission: PermSpaceRead, ResourceType: "space"},
		"SpaceService.UpdateSpace":        {Permission: PermSpaceUpdate, ResourceType: "space"},
		"SpaceService.EnableSpace":        {Permission: PermSpaceUpdate, ResourceType: "space"},
		"SpaceService.DisableSpace":       {Permission: PermSpaceUpdate, ResourceType: "space"},
		"SpaceService.UpdateSpaceQuota":   {Permission: PermSpaceUpdate, ResourceType: "space"},
		"SpaceService.GetSpaceNumbering":  {Permission: PermSpaceRead, ResourceType: "space"},

		// Member
		"MemberService.AddMember":       {Permission: PermSpaceManageMembers, ResourceType: "space"},
		"MemberService.BatchAddMembers": {Permission: PermSpaceManageMembers, ResourceType: "space"},
		"MemberService.ListMembers":     {Permission: PermSpaceRead, ResourceType: "space"},
		"MemberService.GetMember":       {Permission: PermSpaceRead, ResourceType: "space"},

		// Environment
		"EnvironmentService.CreateEnvironment":             {Permission: PermEnvCreate, ResourceType: "space"},
		"EnvironmentService.CreateEnvironmentFromTemplate": {Permission: PermEnvCreate, ResourceType: "space"},
		"EnvironmentService.ApplyEnvironment":              {Permission: PermEnvCreate, ResourceType: "space"},
		"EnvironmentService.ListBcsProjects":               {Permission: PermEnvCreate, ResourceType: "space"},
		"EnvironmentService.GetEnvironment":                {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.ListEnvironments":              {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.ListEnvironmentComponents":     {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.GetEnvironmentStatistics":      {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.GetEnvironmentTopology":        {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.ListTemplates":                 {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.GetTemplate":                   {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.UpdateEnvironment":             {Permission: PermEnvUpdate, ResourceType: "space"},
		"EnvironmentService.SaveCanvas":                    {Permission: PermEnvUpdate, ResourceType: "space"},
		"EnvironmentService.RegisterTemplate":              {Permission: PermEnvUpdate, ResourceType: "space"},
		"EnvironmentService.SetTemplateEnabled":            {Permission: PermEnvUpdate, ResourceType: "space"},
		"EnvironmentService.UpdateTemplate":                {Permission: PermEnvUpdate, ResourceType: "space"},
		"EnvironmentService.SaveEnvironmentAsTemplate":     {Permission: PermEnvUpdate, ResourceType: "space"},
		"EnvironmentService.DeleteEnvironment":             {Permission: PermEnvDelete, ResourceType: "space"},
		"EnvironmentService.DestroyEnvironment":            {Permission: PermEnvDelete, ResourceType: "space"},
		"EnvironmentService.ArchiveEnvironment":            {Permission: PermEnvDelete, ResourceType: "space"},
		"EnvironmentService.DeleteTemplate":                {Permission: PermEnvDelete, ResourceType: "space"},
		"EnvironmentService.DeployEnvironment":             {Permission: PermEnvDeploy, ResourceType: "space"},
		"EnvironmentService.RestartEnvironment":            {Permission: PermEnvDeploy, ResourceType: "space"},
		"EnvironmentService.StopEnvironment":               {Permission: PermEnvDeploy, ResourceType: "space"},

		// Component
		"ComponentService.CreateInstance":          {Permission: PermComponentCreate, ResourceType: "space"},
		"ComponentService.ImportInstance":          {Permission: PermComponentCreate, ResourceType: "space"},
		"ComponentService.CreateSharedInstance":    {Permission: PermComponentCreate, ResourceType: "space"},
		"ComponentService.CreateDerivedInstance":   {Permission: PermComponentCreate, ResourceType: "space"},
		"ComponentService.GetInstance":             {Permission: PermComponentRead, ResourceType: "space"},
		"ComponentService.ListInstances":           {Permission: PermComponentRead, ResourceType: "space"},
		"ComponentService.GetOutputValues":         {Permission: PermComponentRead, ResourceType: "space"},
		"ComponentService.ListAvailableActions":    {Permission: PermComponentRead, ResourceType: "space"},
		"ComponentService.ListSharedInstances":     {Permission: PermComponentRead, ResourceType: "space"},
		"ComponentService.ListDerivedInstances":    {Permission: PermComponentRead, ResourceType: "space"},
		"ComponentService.ListDerivableComponents": {Permission: PermComponentRead, ResourceType: "space"},
		"ComponentService.UpdateInstance":          {Permission: PermComponentUpdate, ResourceType: "space"},
		"ComponentService.DiscardDraft":            {Permission: PermComponentUpdate, ResourceType: "space"},
		"ComponentService.UpdateOutputValues":      {Permission: PermComponentUpdate, ResourceType: "space"},
		"ComponentService.UpdateDerivedConfig":     {Permission: PermComponentUpdate, ResourceType: "space"},
		"ComponentService.DeleteInstance":          {Permission: PermComponentDelete, ResourceType: "space"},
		"ComponentService.DeleteDerivedInstance":   {Permission: PermComponentDelete, ResourceType: "space"},
		"ComponentService.ExecuteAction":           {Permission: PermComponentOperate, ResourceType: "space"},
		// Space-Scoped Component
		"ComponentService.CreateSpaceScopedComponent": {Permission: PermSpaceUpdate, ResourceType: "space"},
		"ComponentService.UpdateSpaceScopedComponent": {Permission: PermSpaceUpdate, ResourceType: "space"},
		"ComponentService.DeleteSpaceScopedComponent": {Permission: PermSpaceUpdate, ResourceType: "space"},
		"ComponentService.DeploySpaceScopedComponent": {Permission: PermSpaceUpdate, ResourceType: "space"},
		"ComponentService.GetSpaceScopedComponent":    {Permission: PermComponentRead, ResourceType: "space"},
		"ComponentService.ListSpaceScopedComponents":  {Permission: PermComponentRead, ResourceType: "space"},

		// ConfigSet：配置集与空间级公共组件、凭证一致，写操作仅空间管理员，空间成员可读取与引用。
		"ConfigSetService.CreateConfigSet":         {Permission: PermSpaceUpdate, ResourceType: "space"},
		"ConfigSetService.UpdateConfigSet":         {Permission: PermSpaceUpdate, ResourceType: "space"},
		"ConfigSetService.DeleteConfigSet":         {Permission: PermSpaceUpdate, ResourceType: "space"},
		"ConfigSetService.GetConfigSet":            {Permission: PermSpaceRead, ResourceType: "space"},
		"ConfigSetService.ListConfigSets":          {Permission: PermSpaceRead, ResourceType: "space"},
		"ConfigSetService.ListConfigSetReferences": {Permission: PermSpaceRead, ResourceType: "space"},

		// Credential：GetCredentialData 无 HTTP 路由，仅供内部服务解密，不进入用户权限表。
		"CredentialService.GetCredential": {Permission: PermSpaceRead, ResourceType: "space"},
		// 七彩石凭证解析在部署链路以内部身份按类型列举凭证。
		"CredentialService.ListCredentials": {
			Permission: PermSpaceRead, ResourceType: "space", AllowServiceCall: true,
		},
		"CredentialService.ListCredentialReferences": {Permission: PermSpaceRead, ResourceType: "space"},
		"CredentialService.CheckCredentialDeletable": {Permission: PermSpaceRead, ResourceType: "space"},
		"CredentialService.ListUsageLogs":            {Permission: PermSpaceRead, ResourceType: "space"},
		"CredentialService.ListPendingRotations":     {Permission: PermSpaceRead, ResourceType: "space"},
		"CredentialService.CreateCredential":         {Permission: PermSpaceUpdate, ResourceType: "space"},
		"CredentialService.UpdateCredential":         {Permission: PermSpaceUpdate, ResourceType: "space"},
		"CredentialService.DeleteCredential":         {Permission: PermSpaceUpdate, ResourceType: "space"},
		"CredentialService.EnableCredential":         {Permission: PermSpaceUpdate, ResourceType: "space"},
		"CredentialService.DisableCredential":        {Permission: PermSpaceUpdate, ResourceType: "space"},
		"CredentialService.VerifyCredential":         {Permission: PermSpaceUpdate, ResourceType: "space"},
		"CredentialService.UpdateRotationConfig":     {Permission: PermSpaceUpdate, ResourceType: "space"},
		"CredentialService.RecordRotation":           {Permission: PermSpaceUpdate, ResourceType: "space"},
		"CredentialService.RecordUsage":              {Permission: PermSpaceUpdate, ResourceType: "space"},
	}
}

// DefaultSkipMethods returns methods that bypass AuthWrapper middleware.
// These methods handle authorization in the service layer instead, or (see
// per-entry notes) derive their visible scope from an upstream system.
func DefaultSkipMethods() map[string]bool {
	return map[string]bool{
		"SpaceService.CreateSpace": true,
		"SpaceService.DeleteSpace": true,
		// 空间环境编号配置与号段变更仅限平台管理员，服务层通过 GlobalAdminChecker 强校验。
		"SpaceService.UpdateSpaceNumbering":   true,
		"SpaceService.CreateSpaceNumberRange": true,
		"SpaceService.UpdateSpaceNumberRange": true,
		// 授权项目列表在创建空间时调用，此时还没有 spaceId 可鉴权；可见范围由 BCS
		// 按当前用户名过滤保证。若改为以应用身份查询 BCS，必须补业务维度鉴权。
		"SpaceService.ListAuthorizedBcsProjects": true,
		// CC 业务列表在创建空间时调用，此时还没有 spaceId 可鉴权；可见范围由 CC
		// 按当前用户凭证过滤保证。若改为以应用身份查询 CC，必须补用户维度鉴权。
		"SpaceService.SearchBkccBusinesses": true,

		"MemberService.RemoveMember":       true,
		"MemberService.UpdateMember":       true,
		"MemberService.BatchRemoveMembers": true,

		// 沙箱 WebConsole 会话申请在加载真实组件与环境后，由服务层按 ScopeTypeEnvironment
		// 精确校验 component:operate（空间级组件校验 space:update），避免同空间跨环境水平越权。
		"ComponentService.CreateConsoleSession": true,
	}
}
