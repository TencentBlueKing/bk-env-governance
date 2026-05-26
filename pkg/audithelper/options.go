// Package audithelper provides package functionality.
package audithelper

// RecordOptions 审计记录选项（由业务层传入，由 Helper 转为 RecordAuditLogRequest）。
type RecordOptions struct {
	SpaceID      string
	Category     string
	Action       string
	ResourceType string
	ResourceID   string
	ResourceName string
	Result       string
	ErrorCode    string
	ErrorMessage string
	BeforeState  interface{}
	AfterState   interface{}
	DurationMS   int32
	IsSensitive  bool
	Metadata     map[string]interface{}
	Labels       map[string]string
}
