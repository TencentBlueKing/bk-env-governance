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

		// Member
		"MemberService.AddMember":       {Permission: PermSpaceManageMembers, ResourceType: "space"},
		"MemberService.BatchAddMembers": {Permission: PermSpaceManageMembers, ResourceType: "space"},
		"MemberService.ListMembers":     {Permission: PermSpaceRead, ResourceType: "space"},
		"MemberService.GetMember":       {Permission: PermSpaceRead, ResourceType: "space"},

		// Environment
		"EnvironmentService.CreateEnvironment":             {Permission: PermEnvCreate, ResourceType: "space"},
		"EnvironmentService.CreateEnvironmentFromTemplate": {Permission: PermEnvCreate, ResourceType: "space"},
		"EnvironmentService.GetEnvironment":                {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.ListEnvironments":              {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.ListEnvironmentComponents":     {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.GetEnvironmentStatistics":      {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.GetEnvironmentTopology":        {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.ListTemplates":                 {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.GetTemplate":                   {Permission: PermEnvRead, ResourceType: "space"},
		"EnvironmentService.UpdateEnvironment":             {Permission: PermEnvUpdate, ResourceType: "space"},
		"EnvironmentService.SaveCanvas":                    {Permission: PermEnvUpdate, ResourceType: "space"},
		"EnvironmentService.UpdateTemplate":                {Permission: PermEnvUpdate, ResourceType: "space"},
		"EnvironmentService.SaveEnvironmentAsTemplate":     {Permission: PermEnvUpdate, ResourceType: "space"},
		"EnvironmentService.DeleteEnvironment":             {Permission: PermEnvDelete, ResourceType: "space"},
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
		"ComponentService.UpdateOutputValues":      {Permission: PermComponentUpdate, ResourceType: "space"},
		"ComponentService.UpdateDerivedConfig":     {Permission: PermComponentUpdate, ResourceType: "space"},
		"ComponentService.DeleteInstance":          {Permission: PermComponentDelete, ResourceType: "space"},
		"ComponentService.DeleteDerivedInstance":   {Permission: PermComponentDelete, ResourceType: "space"},
	}
}

// DefaultSkipMethods returns methods that bypass AuthWrapper middleware.
// These methods handle authorization in the service layer instead.
func DefaultSkipMethods() map[string]bool {
	return map[string]bool{
		"SpaceService.CreateSpace": true,
		"SpaceService.DeleteSpace": true,

		"MemberService.RemoveMember":       true,
		"MemberService.UpdateMember":       true,
		"MemberService.BatchRemoveMembers": true,
	}
}
