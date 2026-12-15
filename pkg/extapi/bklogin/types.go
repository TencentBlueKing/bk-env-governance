// Package bklogin provides package functionality.
package bklogin

import "github.com/Tencent/bk-env-governance/pkg/config"

// LoginConfig 登录配置
type LoginConfig = config.LoginConfig

// UserInfo 用户信息
type UserInfo struct {
	BkUID       string `json:"bk_uid"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Department  string `json:"department,omitempty"`
	Email       string `json:"email,omitempty"`
}

type bkLoginUserData struct {
	BkUID          string `json:"bk_uid"`
	Username       string `json:"username"`
	BkUsername     string `json:"bk_username"`
	DisplayName    string `json:"display_name"`
	ChName         string `json:"chname"`
	Department     string `json:"department"`
	DepartmentName string `json:"department_name"`
	Email          string `json:"email"`
}

type bkLoginResult struct {
	Msg    string           `json:"msg"`
	Ret    *int             `json:"ret"`
	Result *bool            `json:"result"`
	Data   *bkLoginUserData `json:"data"`
}
