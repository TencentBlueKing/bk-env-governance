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
// Enums
// ========================================

/** TaskOrdering 任务步骤的执行顺序 */
export enum TaskOrdering {
  /** 默认按依赖关系调度 */
  TASK_ORDERING_DEPENDENCY = 0,
  /** 按请求中的步骤顺序执行 */
  TASK_ORDERING_SEQUENTIAL = 1,
}

// ========================================
// Message Interfaces
// ========================================

/** Task 任务聚合信息（元数据、DAG、进度、错误与时间戳） */
export interface Task {
  /** 存储层主键 ID（与 task_id 可能不同） */
  id?: string;
  /** 业务任务 ID，路径参数与 FastFlow 实例标识 */
  taskId?: string;
  /** 所属空间 ID */
  spaceId?: string;
  /** 任务显示名称 */
  name?: string;
  /** 任务说明 */
  description?: string;
  /** 类型: environment_deploy | component_action | custom 等 */
  type?: string;
  /** 状态，常见: pending/running/success/failed/cancelled/paused（以服务端为准） */
  status?: string;
  /** 优先级标识（字符串枚举，由服务端约定） */
  priority?: string;
  /** 触发来源与时间 */
  trigger?: TaskTrigger;
  /** 创建时的输入参数快照 */
  inputParams?: Record<string, any>;
  /** 完成后的输出摘要（结构化） */
  outputResult?: Record<string, any>;
  /** DAG 定义与拓扑、并行组 */
  dagConfig?: DAGConfig;
  /** 步骤级进度汇总 */
  progress?: TaskProgress;
  /** 任务级重试策略与计数 */
  retryConfig?: RetryConfig;
  /** 是否允许回滚及关联回滚任务 */
  rollbackConfig?: RollbackConfig;
  /** 整任务超时（秒）；0 或未设表示使用默认 */
  timeoutSeconds?: number;
  /** 终态失败时的错误信息（成功时通常为空） */
  error?: TaskError;
  /** 自定义标签，用于筛选与展示 */
  labels?: Record<string, string>;
  /** 创建人用户标识 */
  createdBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 最近更新时间 */
  updatedAt?: Date;
  /** 首次开始执行时间 */
  startedAt?: Date;
  /** 结束时间（成功/失败/取消等终态） */
  finishedAt?: Date;
}

/** TaskTrigger 任务触发上下文 */
export interface TaskTrigger {
  /** 触发类型，如 manual/api/schedule */
  type?: string;
  /** 触发来源系统或入口标识 */
  source?: string;
  /** 触发者用户或主体 ID */
  triggeredBy?: string;
  /** 触发时间 */
  triggeredAt?: Date;
}

/** DAGConfig DAG 拓扑与 FastFlow 实例关联 */
export interface DAGConfig {
  /** DAG 模板或定义 ID */
  dagId?: string;
  /** 工作流实例 ID（常与 task_id 对齐） */
  dagInstanceId?: string;
  /** 拓扑顺序中的步骤/节点标识列表 */
  topologyOrder?: string[];
  /** 按 level 分组的可并行执行集合 */
  parallelGroups?: ParallelGroup[];
}

/** ParallelGroup 同一拓扑层内可并行的组件步骤 */
export interface ParallelGroup {
  /** DAG 层级，从 0 或 1 递增（与拓扑一致） */
  level?: number;
  /** 该层并行的组件/步骤关联 ID 列表 */
  componentIds?: string[];
}

/** TaskProgress 任务步骤执行进度统计 */
export interface TaskProgress {
  /** 总步骤数，≥0 */
  totalSteps?: number;
  /** 已完成步骤数，0..total_steps */
  completedSteps?: number;
  /** 已失败步骤数 */
  failedSteps?: number;
  /** 完成百分比 0-100 */
  percentage?: number;
}

/** RetryConfig 任务级重试配置 */
export interface RetryConfig {
  /** 最大重试次数，≥0 */
  maxRetries?: number;
  /** 已发生重试次数 */
  retryCount?: number;
  /** 重试间隔（秒），≥0 */
  retryDelaySeconds?: number;
  /** 最近一次重试时间 */
  lastRetryAt?: Date;
}

/** RollbackConfig 回滚策略与关联任务 */
export interface RollbackConfig {
  /** 是否启用回滚能力 */
  enabled?: boolean;
  /** 失败时是否自动触发回滚（由策略决定） */
  rollbackOnFailure?: boolean;
  /** 已生成或关联的回滚任务 ID，无则为空 */
  rollbackTaskId?: string;
}

/** TaskError 任务级错误摘要 */
export interface TaskError {
  /** 机器可读错误码 */
  code?: string;
  /** 人类可读错误说明 */
  message?: string;
  /** 扩展详情（字段随错误类型变化） */
  details?: Record<string, any>;
  /** 首个或主要失败步骤 ID */
  failedStepId?: string;
}

/** TaskStep 单个执行步骤的运行时状态 */
export interface TaskStep {
  /** 存储层步骤记录主键 */
  id?: string;
  /** 步骤业务 ID（工作流内唯一） */
  stepId?: string;
  /** 所属任务 ID */
  taskId?: string;
  /** 步骤显示名 */
  name?: string;
  /** 步骤说明 */
  description?: string;
  /** 顺序号，用于展示排序 */
  sequence?: number;
  /** DAG 层号，与并行调度一致 */
  level?: number;
  /** 操作: create | update | delete 等 */
  action?: string;
  /** 步骤作用的目标资源 */
  target?: StepTarget;
  /** 本步输入参数 */
  inputParams?: Record<string, any>;
  /** 本步输出结果 */
  outputResult?: Record<string, any>;
  /** 步骤状态: pending/running/success/failed/skipped 等 */
  status?: string;
  /** 步骤级重试配置 */
  retryConfig?: StepRetryConfig;
  /** 本步失败时的错误 */
  error?: StepError;
  /** 执行过程日志条目 */
  logs?: StepLog[];
  /** 本步超时（秒） */
  timeoutSeconds?: number;
  /** 本步开始时间 */
  startedAt?: Date;
  /** 本步结束时间 */
  finishedAt?: Date;
  /** 耗时（毫秒），未完成时可能为 0 */
  durationMs?: number;
}

/** StepTarget 步骤目标资源描述 */
export interface StepTarget {
  /** 资源类型: component | script | config 等 */
  type?: string;
  /** 目标资源 ID */
  id?: string;
  /** 目标显示名称 */
  name?: string;
  /** 插件或云厂商等提供者标识 */
  provider?: string;
}

/** StepRetryConfig 单步重试上限与已重试次数 */
export interface StepRetryConfig {
  /** 本步最大重试次数，≥0 */
  maxRetries?: number;
  /** 本步已重试次数 */
  retryCount?: number;
}

/** StepError 单步执行错误 */
export interface StepError {
  /** 错误码 */
  code?: string;
  /** 错误描述 */
  message?: string;
  /** 可选堆栈文本（调试） */
  stackTrace?: string;
}

/** StepLog 步骤执行日志一行 */
export interface StepLog {
  /** 日志时间 */
  timestamp?: Date;
  /** 级别: info/warn/error/debug 等 */
  level?: string;
  /** 日志正文 */
  message?: string;
}

/** TaskStepSpec 步骤规格定义 — 精简版，服务端根据 action_type + resource_id 自动填充完整信息 */
export interface TaskStepSpec {
  /** FastFlow Action 类型: "component_instance" | "script" | ... */
  actionType?: string;
  /** 资源 ID（如 component_id），服务端据此查询完整信息 */
  resourceId?: string;
  /** 可选：覆盖参数（仅用于生命周期步骤） */
  overrideParams?: Record<string, any>;
  /** 可选：覆盖超时（0 = 使用默认） */
  timeoutSeconds?: number;
  /** 可选：覆盖重试配置 */
  retryConfig?: StepRetryConfig;
  /** 可选：组件自定义动作名；非空即为自定义动作，以已发布配置执行并只回写输出 */
  operation?: string;
  /** 可选：自定义动作输入参数（配合 operation 使用） */
  actionParams?: Record<string, any>;
  /** 可选：预期动作断言（create | update | delete | get | custom_action）；不覆盖状态机，不匹配则拒绝 */
  expectedAction?: string;
  /** 可选：预期组件规格版本，不匹配则拒绝（0 表示未指定） */
  expectedSpecVersion?: number;
}

/** CreateTaskRequest 创建任务请求体 */
export interface CreateTaskRequest {
  /** 任务名称，必填 */
  name?: string;
  /** 任务描述，可选 */
  description?: string;
  /** 类型: environment_deploy | component_action | custom */
  type?: string;
  /** 优先级，由服务端约定取值 */
  priority?: string;
  /** 步骤规格列表；仅需 action_type+resource_id，服务端补全 */
  steps?: TaskStepSpec[];
  /** 全局变量/上下文，写入工作流 Vars */
  variables?: Record<string, any>;
  /** 任务级重试策略，可选 */
  retryConfig?: RetryConfig;
  /** 回滚策略，可选 */
  rollbackConfig?: RollbackConfig;
  /** 整任务超时（秒）；0 表示默认 */
  timeoutSeconds?: number;
  /** 步骤执行顺序，默认按依赖关系调度 */
  ordering?: TaskOrdering;
}

/** CreateTaskResponse 创建任务结果 */
export interface CreateTaskResponse {
  /** 新建任务实体（含初始状态） */
  task?: Task;
}

/** GetTaskRequest 查询单个任务 */
export interface GetTaskRequest {
  /** 任务 ID，路径与查询一致 */
  taskId?: string;
  /** 是否同时返回步骤列表 */
  includeSteps?: boolean;
}

/** GetTaskResponse 查询单个任务结果 */
export interface GetTaskResponse {
  /** 任务详情 */
  task?: Task;
  /** 当 include_steps 为 true 时填充 */
  steps?: TaskStep[];
}

/** ListTasksRequest 任务列表筛选与分页 */
export interface ListTasksRequest {
  /** 按空间 ID 过滤 */
  spaceId?: string;
  /** 按环境 ID 过滤（与任务上下文关联） */
  environmentId?: string;
  /** 按任务类型过滤，空表示不限 */
  type?: string;
  /** 按状态过滤，空表示不限 */
  status?: string;
  /** 按优先级过滤，空表示不限 */
  priority?: string;
  /** 按触发者过滤，空表示不限 */
  triggeredBy?: string;
  /** 创建/开始时间范围下限（含） */
  startTime?: Date;
  /** 时间范围上限（含） */
  endTime?: Date;
  /** 名称等关键词模糊搜索，空表示不限 */
  keyword?: string;
  /** 页码，从 1 开始 */
  page?: number;
  /** 每页条数，≥1，上限由服务端约束 */
  pageSize?: number;
  /** 排序字段，如 created_at */
  sortBy?: string;
  /** 排序方向: asc | desc */
  sortOrder?: string;
}

/** ListTasksResponse 任务列表分页结果 */
export interface ListTasksResponse {
  /** 当前页任务列表 */
  tasks?: Task[];
  /** 命中总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页大小 */
  pageSize?: number;
}

/** StartTaskRequest 启动任务 */
export interface StartTaskRequest {
  /** 待启动的任务 ID */
  taskId?: string;
}

/** CancelTaskRequest 取消任务 */
export interface CancelTaskRequest {
  /** 要取消的任务 ID */
  taskId?: string;
  /** 取消原因，可选，供审计展示 */
  reason?: string;
}

/** PauseTaskRequest 暂停任务 */
export interface PauseTaskRequest {
  /** 要暂停的任务 ID */
  taskId?: string;
  /** 暂停原因，可选 */
  reason?: string;
}

/** ResumeTaskRequest 恢复任务 */
export interface ResumeTaskRequest {
  /** 要恢复的任务 ID */
  taskId?: string;
}

/** RetryTaskRequest 重试任务 */
export interface RetryTaskRequest {
  /** 原任务 ID */
  taskId?: string;
  /** true 仅重试失败步骤；false 按 from_step_id 或全量策略 */
  retryFailedOnly?: boolean;
  /** 从指定步骤 ID 起重试，空则按服务端默认 */
  fromStepId?: string;
}

/** RetryTaskResponse 重试任务结果 */
export interface RetryTaskResponse {
  /** 更新后的任务视图 */
  task?: Task;
  /** 若产生新任务实例则返回其 ID，否则可与原 task_id 相同或空 */
  newTaskId?: string;
}

/** RollbackTaskRequest 回滚任务 */
export interface RollbackTaskRequest {
  /** 要回滚的源任务 ID */
  taskId?: string;
  /** 回滚原因，可选 */
  reason?: string;
}

/** RollbackTaskResponse 回滚任务结果 */
export interface RollbackTaskResponse {
  /** 新建的回滚任务实体 */
  rollbackTask?: Task;
}
