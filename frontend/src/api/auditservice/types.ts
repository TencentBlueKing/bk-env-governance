/**
 * Auto-generated TypeScript type definitions
 * Generated from proto files
 * DO NOT EDIT MANUALLY
 */

// Well-known types
export namespace google {
  export namespace protobuf {
    /** Empty message (equivalent to void) */
    export interface Empty {}
  }
}

// ========================================
// Message Interfaces
// ========================================

/** AuditLog 审计日志实体 */
export interface AuditLog {
  /** 日志记录ID（存储主键或业务ID） */
  id?: string;
  /** 空间ID */
  spaceId?: string;
  /** 单次请求ID（网关/HTTP 层） */
  requestId?: string;
  /** 分布式链路追踪ID */
  traceId?: string;
  /** 审计分类（如 auth、resource，与平台约定一致） */
  category?: string;
  /** 操作动作（如 create、update、delete） */
  action?: string;
  /** 被操作资源类型 */
  resourceType?: string;
  /** 被操作资源ID */
  resourceId?: string;
  /** 资源名称（展示用，可脱敏） */
  resourceName?: string;
  /** 操作人信息 */
  operator?: Operator;
  /** 执行结果：success/failed/denied 等（与实现约定一致） */
  result?: string;
  /** 失败时的错误码（成功时通常为空） */
  errorCode?: string;
  /** 失败时的错误描述 */
  errorMessage?: string;
  /** 变更前状态快照（JSON 结构） */
  beforeState?: Record<string, any>;
  /** 变更后状态快照（JSON 结构） */
  afterState?: Record<string, any>;
  /** 字段级差异汇总 */
  diff?: DiffResult;
  /** 请求参数概要（宜脱敏） */
  requestParams?: Record<string, any>;
  /** 响应概要（宜脱敏） */
  responseSummary?: Record<string, any>;
  /** 操作耗时（毫秒），≥0 */
  durationMs?: number;
  /** 扩展元数据 */
  metadata?: Record<string, any>;
  /** 自定义标签（检索、分类） */
  labels?: Record<string, string>;
  /** 是否敏感日志（影响展示/导出策略） */
  isSensitive?: boolean;
  /** 记录创建时间 */
  createdAt?: Date;
}

/** Operator 操作人信息 */
export interface Operator {
  /** 用户ID */
  userId?: string;
  /** 用户名（登录名） */
  username?: string;
  /** 显示名称 */
  displayName?: string;
  /** 客户端IP */
  ipAddress?: string;
  /** User-Agent */
  userAgent?: string;
}

/** DiffResult 结构化差异结果 */
export interface DiffResult {
  /** 发生变更的字段列表 */
  changedFields?: ChangedField[];
}

/** ChangedField 单个字段的变更 */
export interface ChangedField {
  /** 字段路径或名称 */
  field?: string;
  /** 变更前值（动态类型） */
  oldValue?: any;
  /** 变更后值（动态类型） */
  newValue?: any;
}

/** AlertRule 审计告警规则 */
export interface AlertRule {
  /** 规则ID */
  id?: string;
  /** 规则名称 */
  name?: string;
  /** 规则说明 */
  description?: string;
  /** 所属空间ID */
  spaceId?: string;
  /** 状态：enabled/disabled 等（与实现约定一致） */
  status?: string;
  /** 匹配条件与阈值 */
  condition?: AlertCondition;
  /** 通知方式与接收方 */
  notification?: AlertNotification;
  /** 冷却时间（秒），两次有效触发的最小间隔，≥0 */
  cooldown?: number;
  /** 优先级：low/medium/high 等（与实现约定一致） */
  priority?: string;
  /** 创建人用户ID */
  createdBy?: string;
  /** 最后更新人用户ID */
  updatedBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
}

/** AlertCondition 告警匹配条件 */
export interface AlertCondition {
  /** 匹配的审计分类；空表示不限 */
  category?: string[];
  /** 匹配的动作；空表示不限 */
  action?: string[];
  /** 匹配的资源类型；空表示不限 */
  resourceType?: string[];
  /** 匹配的 result；空表示不限 */
  result?: string[];
  /** 次数与时间窗口阈值 */
  threshold?: AlertThreshold;
}

/** AlertThreshold 告警触发阈值 */
export interface AlertThreshold {
  /** 时间窗口内达到该次数则触发，>0 */
  count?: number;
  /** 统计时间窗口（秒），>0 */
  timeWindow?: number;
}

/** AlertNotification 告警通知配置 */
export interface AlertNotification {
  /** 通知渠道（如 email、webhook，与实现约定一致） */
  channels?: string[];
  /** 接收人标识（用户ID、邮箱等，依渠道而定） */
  recipients?: string[];
  /** 消息模板ID或名称 */
  template?: string;
}

/** Alert 告警实例（一次规则触发产生的记录） */
export interface Alert {
  /** 告警实例ID */
  id?: string;
  /** 关联告警规则ID */
  ruleId?: string;
  /** 规则名称快照（触发时复制） */
  ruleName?: string;
  /** 空间ID */
  spaceId?: string;
  /** 优先级 */
  priority?: string;
  /** 状态：open/acknowledged/resolved 等 */
  status?: string;
  /** 触发本告警的审计日志ID列表 */
  triggeredLogIds?: string[];
  /** 概要描述 */
  summary?: string;
  /** 扩展详情（结构化） */
  details?: Record<string, any>;
  /** 通知发出时间 */
  notifiedAt?: Date;
  /** 确认人用户ID */
  acknowledgedBy?: string;
  /** 确认时间 */
  acknowledgedAt?: Date;
  /** 解决人用户ID */
  resolvedBy?: string;
  /** 解决时间 */
  resolvedAt?: Date;
  /** 处理备注 */
  resolutionNote?: string;
  /** 告警创建时间 */
  createdAt?: Date;
}

/** RecordAuditLogRequest 记录单条审计日志请求 */
export interface RecordAuditLogRequest {
  /** 空间ID */
  spaceId?: string;
  /** 请求ID */
  requestId?: string;
  /** 链路追踪ID */
  traceId?: string;
  /** 审计分类 */
  category?: string;
  /** 操作动作 */
  action?: string;
  /** 资源类型 */
  resourceType?: string;
  /** 资源ID */
  resourceId?: string;
  /** 资源名称 */
  resourceName?: string;
  /** 操作人 */
  operator?: Operator;
  /** 执行结果 */
  result?: string;
  /** 错误码 */
  errorCode?: string;
  /** 错误信息 */
  errorMessage?: string;
  /** 变更前状态 */
  beforeState?: Record<string, any>;
  /** 变更后状态 */
  afterState?: Record<string, any>;
  /** 请求参数概要 */
  requestParams?: Record<string, any>;
  /** 响应概要 */
  responseSummary?: Record<string, any>;
  /** 耗时（毫秒），≥0 */
  durationMs?: number;
  /** 扩展元数据 */
  metadata?: Record<string, any>;
  /** 标签 */
  labels?: Record<string, string>;
  /** 是否敏感 */
  isSensitive?: boolean;
}

/** RecordAuditLogResponse 记录单条审计日志响应 */
export interface RecordAuditLogResponse {
  /** 新写入日志的ID */
  logId?: string;
}

/** BatchRecordAuditLogsRequest 批量记录审计日志请求 */
export interface BatchRecordAuditLogsRequest {
  /** 待写入的日志条目列表 */
  logs?: RecordAuditLogRequest[];
}

/** BatchRecordAuditLogsResponse 批量记录审计日志响应 */
export interface BatchRecordAuditLogsResponse {
  /** 成功写入的日志ID列表（顺序可与请求对应，以实现为准） */
  logIds?: string[];
  /** 成功条数，≥0 */
  successCount?: number;
  /** 失败条数，≥0 */
  failedCount?: number;
}

/** ListAuditLogsRequest 分页查询审计日志请求 */
export interface ListAuditLogsRequest {
  /** 空间ID（通常必填） */
  spaceId?: string;
  /** 按分类过滤；空表示不限 */
  category?: string;
  /** 按动作过滤；空表示不限 */
  action?: string;
  /** 按资源类型过滤；空表示不限 */
  resourceType?: string;
  /** 按资源ID过滤；空表示不限 */
  resourceId?: string;
  /** 按操作人用户ID过滤；空表示不限 */
  operatorUserId?: string;
  /** 按执行结果过滤；空表示不限 */
  result?: string;
  /** 时间范围起始（含） */
  startTime?: Date;
  /** 时间范围结束（含） */
  endTime?: Date;
  /** 关键词（全文或指定字段，以实现为准） */
  keyword?: string;
  /** 按标签精确匹配（多键与实现约定一致） */
  labels?: Record<string, string>;
  /** 是否只查敏感日志；默认行为以实现为准 */
  isSensitive?: boolean;
  /** 页码，通常从1开始，≥1 */
  page?: number;
  /** 每页条数，≥1，上限以实现为准 */
  pageSize?: number;
  /** 排序字段（如 created_at） */
  sortBy?: string;
  /** 排序方向：asc/desc */
  sortOrder?: string;
}

/** ListAuditLogsResponse 分页查询审计日志响应 */
export interface ListAuditLogsResponse {
  /** 当前页日志列表 */
  logs?: AuditLog[];
  /** 符合条件的总条数，≥0 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页条数 */
  pageSize?: number;
}

/** GetAuditLogRequest 查询单条审计日志请求 */
export interface GetAuditLogRequest {
  /** 日志ID */
  logId?: string;
}

/** GetAuditLogResponse 查询单条审计日志响应 */
export interface GetAuditLogResponse {
  /** 日志详情 */
  log?: AuditLog;
}

/** GetResourceHistoryRequest 查询资源历史审计请求 */
export interface GetResourceHistoryRequest {
  /** 资源类型（路径参数） */
  resourceType?: string;
  /** 资源ID（路径参数） */
  resourceId?: string;
  /** 起始时间 */
  startTime?: Date;
  /** 结束时间 */
  endTime?: Date;
  /** 页码，≥1 */
  page?: number;
  /** 每页条数，≥1 */
  pageSize?: number;
}

/** GetResourceHistoryResponse 查询资源历史审计响应 */
export interface GetResourceHistoryResponse {
  /** 历史日志列表 */
  logs?: AuditLog[];
  /** 总条数 */
  total?: number;
}

/** ExportAuditLogsRequest 导出审计日志请求 */
export interface ExportAuditLogsRequest {
  /** 空间ID */
  spaceId?: string;
  /** 导出时间范围起始 */
  startTime?: Date;
  /** 导出时间范围结束 */
  endTime?: Date;
  /** 导出格式：csv/json 等（与实现约定一致） */
  format?: string;
  /** 导出列/字段名列表；空表示默认全集 */
  fields?: string[];
}

/** ExportAuditLogsResponse 导出审计日志流式分块 */
export interface ExportAuditLogsResponse {
  /** 当前分块的二进制内容（文件片段） */
  data?: Uint8Array;
  /** 是否为最后一个分块 */
  isComplete?: boolean;
  /** 已导出或预计总记录数（以实现为准），≥0 */
  totalRecords?: number;
}

/** GetAuditStatisticsRequest 审计统计请求 */
export interface GetAuditStatisticsRequest {
  /** 空间ID */
  spaceId?: string;
  /** 统计时间范围起始 */
  startTime?: Date;
  /** 统计时间范围结束 */
  endTime?: Date;
  /** 分组维度：category/action/resource_type 等 */
  groupBy?: string;
}

/** GetAuditStatisticsResponse 审计统计响应 */
export interface GetAuditStatisticsResponse {
  /** 操作总次数，≥0 */
  totalOperations?: number;
  /** 成功次数，≥0 */
  successCount?: number;
  /** 失败次数，≥0 */
  failedCount?: number;
  /** 拒绝次数，≥0 */
  deniedCount?: number;
  /** 按 group_by 的分组统计项 */
  items?: StatisticsItem[];
}

/** StatisticsItem 统计分组项 */
export interface StatisticsItem {
  /** 分组键（如某分类名） */
  key?: string;
  /** 该组计数，≥0 */
  count?: number;
  /** 占比（0–100，或 0–1，以实现约定为准） */
  percentage?: number;
}

/** CreateAlertRuleRequest 创建告警规则请求 */
export interface CreateAlertRuleRequest {
  /** 规则名称 */
  name?: string;
  /** 规则说明 */
  description?: string;
  /** 空间ID */
  spaceId?: string;
  /** 匹配条件 */
  condition?: AlertCondition;
  /** 通知配置 */
  notification?: AlertNotification;
  /** 冷却时间（秒），≥0 */
  cooldown?: number;
  /** 优先级 */
  priority?: string;
}

/** CreateAlertRuleResponse 创建告警规则响应 */
export interface CreateAlertRuleResponse {
  /** 创建后的规则（含生成的 id 等） */
  rule?: AlertRule;
}

/** UpdateAlertRuleRequest 更新告警规则请求 */
export interface UpdateAlertRuleRequest {
  /** 规则ID（路径与请求体一致） */
  ruleId?: string;
  /** 新名称；空表示不修改（以实现为准） */
  name?: string;
  /** 新说明 */
  description?: string;
  /** 新条件 */
  condition?: AlertCondition;
  /** 新通知配置 */
  notification?: AlertNotification;
  /** 新冷却时间（秒） */
  cooldown?: number;
  /** 新优先级 */
  priority?: string;
}

/** UpdateAlertRuleResponse 更新告警规则响应 */
export interface UpdateAlertRuleResponse {
  /** 更新后的规则 */
  rule?: AlertRule;
}

/** DeleteAlertRuleRequest 删除告警规则请求 */
export interface DeleteAlertRuleRequest {
  /** 规则ID */
  ruleId?: string;
}

/** GetAlertRuleRequest 查询单条告警规则请求 */
export interface GetAlertRuleRequest {
  /** 规则ID */
  ruleId?: string;
}

/** GetAlertRuleResponse 查询单条告警规则响应 */
export interface GetAlertRuleResponse {
  /** 规则详情 */
  rule?: AlertRule;
}

/** ListAlertRulesRequest 分页查询告警规则请求 */
export interface ListAlertRulesRequest {
  /** 空间ID；空表示跨空间或默认空间（以实现为准） */
  spaceId?: string;
  /** 按状态过滤；空表示不限 */
  status?: string;
  /** 按优先级过滤；空表示不限 */
  priority?: string;
  /** 页码，≥1 */
  page?: number;
  /** 每页条数，≥1 */
  pageSize?: number;
}

/** ListAlertRulesResponse 分页查询告警规则响应 */
export interface ListAlertRulesResponse {
  /** 当前页规则列表 */
  rules?: AlertRule[];
  /** 总条数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页条数 */
  pageSize?: number;
}

/** EnableAlertRuleRequest 启用告警规则请求 */
export interface EnableAlertRuleRequest {
  /** 规则ID */
  ruleId?: string;
}

/** EnableAlertRuleResponse 启用告警规则响应 */
export interface EnableAlertRuleResponse {
  /** 更新状态后的规则 */
  rule?: AlertRule;
}

/** DisableAlertRuleRequest 禁用告警规则请求 */
export interface DisableAlertRuleRequest {
  /** 规则ID */
  ruleId?: string;
}

/** DisableAlertRuleResponse 禁用告警规则响应 */
export interface DisableAlertRuleResponse {
  /** 更新状态后的规则 */
  rule?: AlertRule;
}

/** ListAlertsRequest 分页查询告警实例请求 */
export interface ListAlertsRequest {
  /** 空间ID */
  spaceId?: string;
  /** 按规则ID过滤；空表示不限 */
  ruleId?: string;
  /** 按告警状态过滤；空表示不限 */
  status?: string;
  /** 按优先级过滤；空表示不限 */
  priority?: string;
  /** 创建或触发时间范围起始 */
  startTime?: Date;
  /** 时间范围结束 */
  endTime?: Date;
  /** 页码，≥1 */
  page?: number;
  /** 每页条数，≥1 */
  pageSize?: number;
}

/** ListAlertsResponse 分页查询告警实例响应 */
export interface ListAlertsResponse {
  /** 当前页告警列表 */
  alerts?: Alert[];
  /** 总条数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页条数 */
  pageSize?: number;
}

/** GetAlertRequest 查询单条告警请求 */
export interface GetAlertRequest {
  /** 告警ID */
  alertId?: string;
}

/** GetAlertResponse 查询单条告警响应 */
export interface GetAlertResponse {
  /** 告警详情 */
  alert?: Alert;
  /** 关联的触发审计日志（可选，以实现为准） */
  triggeredLogs?: AuditLog[];
}

/** AcknowledgeAlertRequest 确认告警请求 */
export interface AcknowledgeAlertRequest {
  /** 告警ID */
  alertId?: string;
}

/** AcknowledgeAlertResponse 确认告警响应 */
export interface AcknowledgeAlertResponse {
  /** 更新后的告警 */
  alert?: Alert;
}

/** ResolveAlertRequest 解决告警请求 */
export interface ResolveAlertRequest {
  /** 告警ID */
  alertId?: string;
  /** 处理说明（可选） */
  resolutionNote?: string;
}

/** ResolveAlertResponse 解决告警响应 */
export interface ResolveAlertResponse {
  /** 更新后的告警 */
  alert?: Alert;
}
