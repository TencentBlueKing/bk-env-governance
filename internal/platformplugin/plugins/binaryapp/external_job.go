package binaryapp

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
)

const jobNameMaxLength = 100

// externalJobScope 为同任务中的执行步骤划分命名空间，子作业仍保留原来的名称片段。
// 空值保留历史命名，以便回查升级前已提交的作业及沙箱状态。
type externalJobScope string

func newExternalJobScope(kind, stepKey string, legacy bool) externalJobScope {
	if legacy || stepKey == "" {
		return ""
	}
	return externalJobScope(kind + "-" + shortJobHash(stepKey))
}

func shortJobHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:6])
}

func (s externalJobScope) jobName(taskID, step string) string {
	if s == "" {
		return "bkenv-" + taskID + "-" + step
	}
	prefix := "bkenv-" + externalNamePart(taskID, 48) + "-" + string(s) + "-"
	return prefix + externalNamePart(step, jobNameMaxLength-len(prefix))
}

// externalNamePart 为外部作业及路径使用安全的 ASCII 字符。截断或替换时追加原值摘要，避免复用另一作业。
func externalNamePart(raw string, limit int) string {
	normalized := []byte(raw)
	for i, c := range normalized {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			normalized[i] = '_'
		}
	}
	part := string(normalized)
	if part == raw && len(part) <= limit {
		return part
	}
	suffix := "-" + shortJobHash(raw)
	return part[:min(len(part), limit-len(suffix))] + suffix
}

func (s externalJobScope) stateDir(taskID, step string) string {
	if s == "" {
		return stateDir(taskID, step)
	}
	return path.Join(stateRoot, s.taskDir(taskID), externalNamePart(step, jobNameMaxLength))
}

func (s externalJobScope) taskDir(taskID string) string {
	if s == "" {
		return taskID
	}
	return path.Join(externalNamePart(taskID, jobNameMaxLength), string(s))
}
