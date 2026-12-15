package iam

// CreateGradeManagerRequest 创建分级管理员。
type CreateGradeManagerRequest struct {
	Name                string
	Description         string
	Members             []string
	AuthorizationScopes []AuthorizationScope
}

// UserGroupParam 待创建的用户组。
type UserGroupParam struct {
	Name string `json:"name"`
	// Description 权限中心必填。
	Description string `json:"description"`
	Readonly    bool   `json:"readonly"`
}

// UserGroup 已创建的用户组。
type UserGroup struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Readonly    bool   `json:"readonly"`
}

// UserMember 用户组成员。
type UserMember struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// Action 权限中心动作。
type Action struct {
	ID string `json:"id"`
}

// ResourcePath 资源拓扑节点。
type ResourcePath struct {
	System string `json:"system"`
	Type   string `json:"type"`
	ID     string `json:"id"`
	Name   string `json:"name"`
}

// Resource 授权资源。
type Resource struct {
	System string           `json:"system"`
	Type   string           `json:"type"`
	Paths  [][]ResourcePath `json:"paths"`
}

// AuthorizationScope 一组授权范围，对应一次 policies 请求体。
type AuthorizationScope struct {
	System    string     `json:"system"`
	Actions   []Action   `json:"actions"`
	Resources []Resource `json:"resources,omitempty"`
}

type subjectScope struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type createGradeManagerBody struct {
	System              string               `json:"system"`
	Name                string               `json:"name"`
	Description         string               `json:"description"`
	Members             []string             `json:"members"`
	AuthorizationScopes []AuthorizationScope `json:"authorization_scopes"`
	SubjectScopes       []subjectScope       `json:"subject_scopes"`
}
