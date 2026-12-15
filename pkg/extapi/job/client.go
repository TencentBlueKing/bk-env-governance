// Package job 提供蓝鲸作业平台（JOB）开放接口客户端：脚本执行、文件分发、配置文件下发与作业查询。
// 脚本执行与作业查询走 v4；文件分发与配置文件下发网关未提供 v4，走 v3。
//
// 脚本与配置文件可能含渲染后的凭证，请求体与响应体一律不入日志，只记录调用摘要。
package job

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/go-resty/resty/v2"
	"github.com/spf13/cast"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

const (
	// APIName 蓝鲸 APIGW 上的作业平台网关名。
	APIName = "jobv3-cloud"

	pathFastExecuteScript     = "/api/v4/fast_execute_script"
	pathGetJobInstanceStatus  = "/api/v4/get_job_instance_status"
	pathBatchGetExecObjectLog = "/api/v4/batch_get_job_instance_execute_object_log"
	pathGetJobInstanceList    = "/api/v4/get_job_instance_list"
	pathFastTransferFile      = "/api/v3/fast_transfer_file/"
	pathPushConfigFile        = "/api/v3/push_config_file/"

	scopeTypeBiz         = "biz"
	scriptLanguageShell  = 1
	fileTypeServer       = 1
	fileTypeFileSource   = 3
	instanceListPageSize = 100
	// logBatchSize v4 日志接口单次最多查询的执行对象数
	logBatchSize = 50
)

// ErrNoTargetHosts 请求未指定目标主机。
var ErrNoTargetHosts = errors.New("job: target hosts are required")

// Client JOB 客户端。所有接口均要求操作人（bk_username）。
type Client interface {
	// WithOperator 返回以指定操作人调用的副本（应用态带 bk_username）。
	WithOperator(operator string) Client
	// WithUserAuth 返回以用户身份（bk_username + 用户凭证，如 access_token）调用的副本。
	WithUserAuth(userAuth auth.UserAuth) Client
	FastExecuteScript(ctx context.Context, req *ScriptRequest) (*JobInstance, error)
	FastTransferFile(ctx context.Context, req *TransferRequest) (*JobInstance, error)
	PushConfigFile(ctx context.Context, req *PushConfigRequest) (*JobInstance, error)
	GetJobInstanceStatus(ctx context.Context, bizID, jobInstanceID int64) (*InstanceStatus, error)
	// BatchGetExecuteObjectLog 查询主机上的脚本输出。
	BatchGetExecuteObjectLog(
		ctx context.Context, bizID, jobInstanceID, stepInstanceID int64, hosts []Host,
	) ([]HostLog, error)
	// GetJobInstanceList 按作业名模糊匹配，调用方须按全名过滤。
	GetJobInstanceList(ctx context.Context, req *ListRequest) ([]JobInstance, error)
}

type client struct {
	gw     *gateway.Client
	logger *zap.Logger
}

// NewFromConfig 按共享 bk_apigw 配置构造客户端（调用方先以 extapi.job 覆盖 stage / 凭证）。
// 网关传输层不记日志，避免脚本与配置内容入日志。
func NewFromConfig(cfg config.BkAPIGWConfig, logger *zap.Logger, opts ...gateway.Option) (Client, error) {
	gw, err := gateway.NewFromConfig(cfg, APIName, zap.NewNop(), opts...)
	if err != nil {
		return nil, err
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &client{gw: gw, logger: logger}, nil
}

func (c *client) WithOperator(operator string) Client {
	return c.WithUserAuth(auth.UserAuth{Username: operator})
}

func (c *client) WithUserAuth(userAuth auth.UserAuth) Client {
	return &client{gw: c.gw.WithAuth(userAuth), logger: c.logger}
}

func (c *client) FastExecuteScript(ctx context.Context, req *ScriptRequest) (*JobInstance, error) {
	if len(req.Hosts) == 0 {
		return nil, ErrNoTargetHosts
	}
	body := c.scopeBody(req.BizID)
	body["task_name"] = req.TaskName
	body["script_content"] = base64.StdEncoding.EncodeToString([]byte(req.Script))
	body["script_language"] = scriptLanguageShell
	body["timeout"] = req.Timeout
	body["account_alias"] = req.Account
	body["execute_target"] = map[string]any{"host_list": hostList(req.Hosts)}
	return c.submit(ctx, "fast_execute_script", pathFastExecuteScript, req.TaskName, len(req.Hosts), body)
}

func (c *client) FastTransferFile(ctx context.Context, req *TransferRequest) (*JobInstance, error) {
	if len(req.Hosts) == 0 {
		return nil, ErrNoTargetHosts
	}
	source := map[string]any{"file_list": []string{req.Source.Path}}
	if req.Source.FileSourceCode != "" {
		source["file_type"] = fileTypeFileSource
		source["file_source_code"] = req.Source.FileSourceCode
	} else {
		source["file_type"] = fileTypeServer
		source["account"] = map[string]any{"alias": req.Source.Account}
		if req.Source.Server != nil {
			source["server"] = targetServer([]Host{*req.Source.Server})
		}
	}
	body := c.scopeBody(req.BizID)
	body["task_name"] = req.TaskName
	body["timeout"] = req.Timeout
	body["account_alias"] = req.Account
	body["file_target_path"] = req.TargetPath
	body["file_source_list"] = []any{source}
	body["target_server"] = targetServer(req.Hosts)
	return c.submit(ctx, "fast_transfer_file", pathFastTransferFile, req.TaskName, len(req.Hosts), body)
}

func (c *client) PushConfigFile(ctx context.Context, req *PushConfigRequest) (*JobInstance, error) {
	if len(req.Hosts) == 0 {
		return nil, ErrNoTargetHosts
	}
	files := make([]map[string]any, 0, len(req.Files))
	for _, f := range req.Files {
		files = append(files, map[string]any{
			"file_name": f.Name,
			"content":   base64.StdEncoding.EncodeToString(f.Content),
		})
	}
	body := c.scopeBody(req.BizID)
	body["task_name"] = req.TaskName
	body["account_alias"] = req.Account
	body["file_target_path"] = req.TargetPath
	body["file_list"] = files
	body["target_server"] = targetServer(req.Hosts)
	return c.submit(ctx, "push_config_file", pathPushConfigFile, req.TaskName, len(req.Hosts), body)
}

func (c *client) GetJobInstanceStatus(ctx context.Context, bizID, jobInstanceID int64) (*InstanceStatus, error) {
	req, err := c.gw.Request(ctx, gateway.RequireUsername)
	if err != nil {
		return nil, err
	}
	result, err := parseResponse(req.SetQueryParams(map[string]string{
		"bk_scope_type":                scopeTypeBiz,
		"bk_scope_id":                  strconv.FormatInt(bizID, 10),
		"job_instance_id":              strconv.FormatInt(jobInstanceID, 10),
		"return_execute_object_result": "true",
	}).Get(pathGetJobInstanceStatus))
	if err != nil {
		return nil, err
	}
	data := mapx.GetMap(result, "data")
	status := &InstanceStatus{
		Finished: cast.ToBool(data["finished"]),
		Status:   cast.ToInt(mapx.GetMap(data, "job_instance")["status"]),
	}
	for _, item := range mapx.GetList(data, "step_instance_list") {
		step, _ := item.(map[string]any)
		ss := StepStatus{
			StepInstanceID: cast.ToInt64(step["step_instance_id"]),
			Status:         cast.ToInt(step["status"]),
		}
		for _, raw := range mapx.GetList(step, "step_execute_object_result_list") {
			r, _ := raw.(map[string]any)
			h := executeObjectHost(r)
			ss.Hosts = append(ss.Hosts, HostResult{
				HostID:   h.HostID,
				CloudID:  h.CloudID,
				IP:       h.IP,
				Status:   cast.ToInt(r["status"]),
				ExitCode: cast.ToInt(r["exit_code"]),
			})
		}
		status.Steps = append(status.Steps, ss)
	}
	return status, nil
}

// BatchGetExecuteObjectLog host_id_list 存在时 v4 忽略 ip_list，故按主机 ID 与按 IP 寻址的主机分批查询。
func (c *client) BatchGetExecuteObjectLog(
	ctx context.Context, bizID, jobInstanceID, stepInstanceID int64, hosts []Host,
) ([]HostLog, error) {
	var hostIDs []any
	var ips []any
	for _, h := range hosts {
		if h.HostID > 0 {
			hostIDs = append(hostIDs, h.HostID)
		} else {
			ips = append(ips, map[string]any{"bk_cloud_id": h.CloudID, "ip": h.IP})
		}
	}
	var logs []HostLog
	for _, target := range []struct {
		key   string
		items []any
	}{{"host_id_list", hostIDs}, {"ip_list", ips}} {
		for start := 0; start < len(target.items); start += logBatchSize {
			batch := target.items[start:min(start+logBatchSize, len(target.items))]
			entries, err := c.executeObjectLog(ctx, bizID, jobInstanceID, stepInstanceID, target.key, batch)
			if err != nil {
				return nil, err
			}
			logs = append(logs, entries...)
		}
	}
	return logs, nil
}

func (c *client) executeObjectLog(
	ctx context.Context, bizID, jobInstanceID, stepInstanceID int64, key string, targets []any,
) ([]HostLog, error) {
	req, err := c.gw.Request(ctx, gateway.RequireUsername)
	if err != nil {
		return nil, err
	}
	body := c.scopeBody(bizID)
	body["job_instance_id"] = jobInstanceID
	body["step_instance_id"] = stepInstanceID
	body[key] = targets
	result, err := parseResponse(req.SetBody(body).Post(pathBatchGetExecObjectLog))
	if err != nil {
		return nil, err
	}
	var logs []HostLog
	for _, item := range mapx.GetList(mapx.GetMap(result, "data"), "script_step_execute_object_logs") {
		l, _ := item.(map[string]any)
		h := executeObjectHost(l)
		logs = append(logs, HostLog{
			HostID: h.HostID, CloudID: h.CloudID, IP: h.IP, Content: cast.ToString(l["log_content"]),
		})
	}
	return logs, nil
}

func (c *client) GetJobInstanceList(ctx context.Context, lr *ListRequest) ([]JobInstance, error) {
	req, err := c.gw.Request(ctx, gateway.RequireUsername)
	if err != nil {
		return nil, err
	}
	result, err := parseResponse(req.SetQueryParams(map[string]string{
		"bk_scope_type":     scopeTypeBiz,
		"bk_scope_id":       strconv.FormatInt(lr.BizID, 10),
		"name":              lr.Name,
		"create_time_start": strconv.FormatInt(lr.StartTime, 10),
		"create_time_end":   strconv.FormatInt(lr.EndTime, 10),
		"offset":            "0",
		"length":            strconv.Itoa(instanceListPageSize),
	}).Get(pathGetJobInstanceList))
	if err != nil {
		return nil, err
	}
	var list []JobInstance
	for _, item := range mapx.GetList(mapx.GetMap(result, "data"), "job_instance_list") {
		j, _ := item.(map[string]any)
		status, ok := j["status"]
		if !ok {
			status = j["task_status"]
		}
		list = append(list, JobInstance{
			JobInstanceID: cast.ToInt64(j["job_instance_id"]),
			Name:          cast.ToString(j["name"]),
			Status:        cast.ToInt(status),
			CreateTime:    cast.ToInt64(j["create_time"]),
		})
	}
	return list, nil
}

// submit 提交作业类接口并解析作业实例；日志只记录作业名、主机数与结果。
func (c *client) submit(
	ctx context.Context, api, path, taskName string, hosts int, body map[string]any,
) (*JobInstance, error) {
	req, err := c.gw.Request(ctx, gateway.RequireUsername)
	if err != nil {
		return nil, err
	}
	result, err := parseResponse(req.SetBody(body).Post(path))
	if err != nil {
		c.logger.Warn("job api failed", zap.String("api", api), zap.String("task_name", taskName),
			zap.Int("hosts", hosts), zap.Error(err))
		return nil, err
	}
	data := mapx.GetMap(result, "data")
	inst := &JobInstance{
		JobInstanceID:  cast.ToInt64(data["job_instance_id"]),
		Name:           cast.ToString(data["job_instance_name"]),
		StepInstanceID: cast.ToInt64(data["step_instance_id"]),
	}
	c.logger.Info("job submitted", zap.String("api", api), zap.String("task_name", taskName),
		zap.Int("hosts", hosts), zap.Int64("job_instance_id", inst.JobInstanceID))
	return inst, nil
}

func (c *client) scopeBody(bizID int64) map[string]any {
	return map[string]any{
		"bk_scope_type": scopeTypeBiz,
		"bk_scope_id":   strconv.FormatInt(bizID, 10),
	}
}

// hostList v4 execute_target.host_list：有 bk_host_id 的主机按主机 ID 寻址，其余按 {bk_cloud_id, ip}。
func hostList(hosts []Host) []map[string]any {
	list := make([]map[string]any, 0, len(hosts))
	for _, h := range hosts {
		if h.HostID > 0 {
			list = append(list, map[string]any{"bk_host_id": h.HostID})
			continue
		}
		list = append(list, map[string]any{"bk_cloud_id": h.CloudID, "ip": h.IP})
	}
	return list
}

// executeObjectHost 取 v4 结果项 execute_object.host 中的主机标识。
func executeObjectHost(item map[string]any) Host {
	h := mapx.GetMap(mapx.GetMap(item, "execute_object"), "host")
	return Host{
		HostID:  cast.ToInt64(h["bk_host_id"]),
		CloudID: cast.ToInt64(h["bk_cloud_id"]),
		IP:      cast.ToString(h["ip"]),
	}
}

// targetServer v3 target_server：有 bk_host_id 的主机走 host_id_list，其余走 ip_list。
func targetServer(hosts []Host) map[string]any {
	var hostIDs []int64
	var ips []map[string]any
	for _, h := range hosts {
		if h.HostID > 0 {
			hostIDs = append(hostIDs, h.HostID)
			continue
		}
		ips = append(ips, map[string]any{"bk_cloud_id": h.CloudID, "ip": h.IP})
	}
	server := map[string]any{}
	if len(hostIDs) > 0 {
		server["host_id_list"] = hostIDs
	}
	if len(ips) > 0 {
		server["ip_list"] = ips
	}
	return server
}

// userAuthFailureMarkers JOB 网关以 HTTP 400 报告用户身份无效（bk_username 未认证、access_token 失效）。
var userAuthFailureMarkers = []string{"user authentication failed", "access_token is invalid"}

// parseResponse 在 gateway.ParseResponse 基础上，把用户身份无效的 400 也归为 gateway.ErrUnauthenticated，
// 便于调用方作废令牌并提示用户重新登录。
func parseResponse(resp *resty.Response, err error) (map[string]any, error) {
	result, err := gateway.ParseResponse(resp, err)
	if err == nil || errors.Is(err, gateway.ErrUnauthenticated) {
		return result, err
	}
	var httpErr *gateway.HTTPError
	if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusBadRequest {
		for _, marker := range userAuthFailureMarkers {
			if strings.Contains(httpErr.Body, marker) {
				return nil, fmt.Errorf("%w: %w", gateway.ErrUnauthenticated, httpErr)
			}
		}
	}
	return nil, err
}
