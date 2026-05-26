// Package actionctx provides context helpers for task action execution.
package actionctx

import "context"

// WorkflowBaseParam carries workflow and step identity for action execution.
type WorkflowBaseParam struct {
	WorkflowID           string
	WorkflowTaskID       string
	WorkflowTaskCustomID string
	WorkflowTaskName     string
	WorkflowActionName   string
	Operator             string
}

// KeyValueIterateFunc iterates over workflow vars.
type KeyValueIterateFunc func(key, val string) bool

// ShareDataOperator exposes cross-step share-data operations needed by actions.
type ShareDataOperator interface {
	Get(key string) (string, bool)
	GetString(key string) (string, bool)
	GetInt(key string) (int, bool)
	Set(ctx context.Context, key string, val any) error
	BatchSet(ctx context.Context, kv map[string]any) error
}

// ExecuteContext is the project-local action execution context.
type ExecuteContext interface {
	Context() context.Context
	ShareData() ShareDataOperator
	BaseParam() WorkflowBaseParam
	WithValue(key, value any)
	GetVar(varName string) (any, bool)
	IterateVars(iterateFunc KeyValueIterateFunc)
}
