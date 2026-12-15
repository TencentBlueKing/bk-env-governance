// Package bksops provides a client and types for the BlueKing SOPS
// (标准运维) open API, ported from bk-bcs cluster-manager and adapted to the
// project's net/http conventions.
package bksops

import (
	"slices"
	"time"
)

// Config bksops 客户端配置（与 pkg/config.BKSopsConfig 字段一致）。
type Config struct {
	// APIURL APIGW 网关地址，形如 https://bkapi.example.com/api/bk-sops/prod
	APIURL string
	// AppCode 蓝鲸应用 code
	AppCode string
	// AppSecret 蓝鲸应用 secret
	AppSecret string
	// Timeout 单次 HTTP 请求超时
	Timeout time.Duration
	// CreateTaskQPS CreateTask 的令牌桶速率，<=0 时取默认值 2
	CreateTaskQPS float64
}

// TplSource template_source, 流程模版来源
type TplSource string

const (
	// BusinessTpl 业务流程,默认
	BusinessTpl TplSource = "business"
	// CommonTpl 公共流程
	CommonTpl TplSource = "common"
)

// FlowType flow_type, 任务流程类型
type FlowType string

const (
	// CommonFlow 常规流程
	CommonFlow FlowType = "common"
	// CommonFuncFlow 职能化流程
	CommonFuncFlow FlowType = "common_func"
)

// Scope bk_biz_id 检索的作用域
type Scope string

const (
	// CmdbBizScope 检索的是绑定的 CMDB 业务 ID 为 bk_biz_id 的项目
	CmdbBizScope Scope = "cmdb_biz"
	// ProjectBizScope 检索项目 ID 为 bk_biz_id 的项目
	ProjectBizScope Scope = "project"
)

// TaskState bkops task status
type TaskState string

// String toString
func (ts TaskState) String() string {
	return string(ts)
}

const (
	// StateCreated 未执行
	StateCreated TaskState = "CREATED"
	// StateRunning 执行中
	StateRunning TaskState = "RUNNING"
	// StateFailed 失败
	StateFailed TaskState = "FAILED"
	// StateSuspended 暂停
	StateSuspended TaskState = "SUSPENDED"
	// StateRevoked 已终止
	StateRevoked TaskState = "REVOKED"
	// StateFinished 已完成
	StateFinished TaskState = "FINISHED"
)

// AuthInfo X-Bkapi-Authorization 头内容
type AuthInfo struct {
	BkAppCode   string `json:"bk_app_code"`
	BkAppSecret string `json:"bk_app_secret"`
	BkUserName  string `json:"bk_username"`
}

// CreateTaskPathParas task path paras
type CreateTaskPathParas struct {
	BkBizID    string `json:"bk_biz_id"`
	TemplateID string `json:"template_id"`
	Operator   string `json:"operator"`
}

// CreateTaskRequest create task req
type CreateTaskRequest struct {
	// Scope 检索作用域，省略时由 SOPS 默认按 CMDB 业务解析。
	Scope string `json:"scope,omitempty"`
	// TemplateSource 模版来源(business/common)
	TemplateSource string `json:"template_source"`
	// TaskName 任务名称
	TaskName string `json:"name"`
	// FlowType 任务流程类型（默认 common 即可）
	FlowType string `json:"flow_type"`
	// Constants 任务全局参数
	Constants map[string]string `json:"constants"`
}

// CreateTaskResponse create task resp
type CreateTaskResponse struct {
	Result  bool     `json:"result"`
	Data    *ResData `json:"data"`
	Message string   `json:"message"`
}

// ResData resp data
type ResData struct {
	TaskID  int    `json:"task_id"`
	TaskURL string `json:"task_url"`
}

// TaskPathParas task path paras
type TaskPathParas struct {
	BkBizID  string `json:"bk_biz_id"`
	TaskID   string `json:"task_id"`
	Operator string `json:"operator"`
}

// StartTaskRequest request
type StartTaskRequest struct {
	Scope string `json:"scope"`
}

// StartTaskResponse start task response
type StartTaskResponse struct {
	Result  bool   `json:"result"`
	Message string `json:"message"`
}

// TaskStatusResponse task status response
type TaskStatusResponse struct {
	Result  bool        `json:"result"`
	Data    *StatusData `json:"data"`
	Message string      `json:"message"`
}

// StatusData 任务或节点状态数据（树形结构，children key 为节点执行态 ID）。
type StatusData struct {
	ID       string                `json:"id,omitempty"`
	Name     string                `json:"name,omitempty"`
	State    string                `json:"state"`
	Retry    int                   `json:"retry,omitempty"`
	Children map[string]StatusData `json:"children,omitempty"`
}

// FailedNode 处于 FAILED 状态的叶子节点摘要。
type FailedNode struct {
	ID    string
	Name  string
	Retry int
}

// FailedNodes 提取状态树中所有处于 FAILED 状态的叶子节点（按节点 ID 升序排列）。
// 若子流程节点自身 FAILED 且包含 FAILED 子节点，则下钻返回内层失败节点；若无 FAILED 子节点则返回该节点自身。
func (s *StatusData) FailedNodes() []FailedNode {
	if s == nil || len(s.Children) == 0 {
		return nil
	}
	var out []FailedNode
	for key, child := range s.Children {
		sub := child.FailedNodes()
		if len(sub) > 0 {
			out = append(out, sub...)
			continue
		}
		if TaskState(child.State) == StateFailed {
			id := child.ID
			if id == "" {
				id = key
			}
			if id != "" {
				out = append(out, FailedNode{ID: id, Name: child.Name, Retry: child.Retry})
			}
		}
	}
	slices.SortFunc(out, func(a, b FailedNode) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return out
}

// NodeAction 标准运维节点操作类型。
type NodeAction string

const (
	// NodeActionRetry 重试失败节点
	NodeActionRetry NodeAction = "retry"
	// NodeActionSkip 跳过失败节点
	NodeActionSkip NodeAction = "skip"
)

// OperateNodeRequest 操作任务节点请求体。
// 注意：不修改节点参数重试时 Inputs 须保持为空（omitempty），避免覆盖原节点输入。
type OperateNodeRequest struct {
	Scope  string         `json:"scope"`
	NodeID string         `json:"node_id"`
	Action NodeAction     `json:"action"`
	Inputs map[string]any `json:"inputs,omitempty"`
	Data   map[string]any `json:"data,omitempty"`
}

// OperateNodeResponse 操作任务节点响应。
type OperateNodeResponse struct {
	Result  bool   `json:"result"`
	Message string `json:"message"`
}

// TemplateListPathPara path parameter
type TemplateListPathPara struct {
	BkBizID  string `json:"bk_biz_id"`
	Operator string `json:"operator"`
}

// TemplateRequest body parameter
type TemplateRequest struct {
	BkBizID        string `json:"bk_biz_id,omitempty"`
	TemplateID     string `json:"template_id,omitempty"`
	TemplateSource string `json:"template_source"`
	Scope          Scope  `json:"scope"`
}

// SetDefaultTemplateBody 补全模板查询默认值。
func (tr *TemplateRequest) SetDefaultTemplateBody() {
	if tr.TemplateSource == "" {
		tr.TemplateSource = string(BusinessTpl)
	}
	if string(tr.Scope) == "" {
		tr.Scope = CmdbBizScope
	}
}

// TemplateListResponse templateList response
type TemplateListResponse struct {
	Result  bool            `json:"result"`
	Data    []*TemplateData `json:"data"`
	Message string          `json:"message"`
}

// TemplateData template list
type TemplateData struct {
	BkBizID   int64  `json:"bk_biz_id"`
	BkBizName string `json:"bk_biz_name"`
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Creator   string `json:"creator"`
	Editor    string `json:"editor"`
}

// TemplateDetailPathPara path parameter
type TemplateDetailPathPara struct {
	BkBizID    string `json:"bk_biz_id"`
	TemplateID string `json:"template_id"`
	Operator   string `json:"operator"`
}

// TemplateDetailResponse template data response
type TemplateDetailResponse struct {
	Result  bool               `json:"result"`
	Data    TemplateDetailData `json:"data"`
	Message string             `json:"message"`
}

// TemplateDetailData template detail data
type TemplateDetailData struct {
	TemplateData
	PipeTree PipelineTree `json:"pipeline_tree"`
}

// PipelineTree constants values
type PipelineTree struct {
	Constants map[string]ConstantValue `json:"constants"`
}

const (
	// SourceTypeCustom 自定义变量
	SourceTypeCustom = "custom"
	// SourceTypeComponentInputs 从标准插件输入参数勾选
	SourceTypeComponentInputs = "component_inputs"
	// SourceTypeComponentOutputs 从标准插件输出结果中勾选
	SourceTypeComponentOutputs = "component_outputs"
)

// ConstantValue constant value
type ConstantValue struct {
	// Key 同 KEY
	Key string `json:"key"`
	// Name 变量名字
	Name string `json:"name"`
	// Index 变量在模板中的显示顺序
	Index int `json:"index"`
	// Desc 变量说明
	Desc string `json:"desc"`
	// SourceType 变量来源，custom / component_inputs / component_outputs
	SourceType string `json:"source_type"`
	// CustomType source_type=custom 时有效：input / textarea / datetime / int
	CustomType string `json:"custom_type"`
}
