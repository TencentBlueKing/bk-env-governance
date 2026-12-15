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

/** Plugin 插件信息 描述一个已注册到平台的插件完整信息，包括基本属性、健康状态、能力声明和配置。 */
export interface Plugin {
  /** 插件唯一标识（系统生成） */
  id?: string;
  /** 插件名称（如 helm-plugin） */
  name?: string;
  /** 显示名称（如 "Helm 插件"） */
  displayName?: string;
  /** 插件描述 */
  description?: string;
  /** 插件类型（如 component_plugin） */
  type?: string;
  /** 插件分类 */
  category?: string;
  /** 插件版本号（语义化版本） */
  version?: string;
  /** 插件 gRPC 服务地址（host:port） */
  endpoint?: string;
  /** 通信协议: grpc */
  protocol?: string;
  /** 插件状态: active/disabled/deprecated */
  status?: string;
  /** 健康状态信息 */
  health?: HealthStatus;
  /** 能力声明 */
  capabilities?: PluginCapabilities;
  /** 调用配置（超时、重试、熔断等） */
  config?: PluginConfig;
  /** 构建元信息 */
  metadata?: PluginMetadata;
  /** 自定义标签，用于过滤和分类 */
  labels?: Record<string, string>;
  /** 创建时间 */
  createdAt?: Date;
  /** 最后更新时间 */
  updatedAt?: Date;
}

/** HealthStatus 插件健康状态 */
export interface HealthStatus {
  /** 健康状态: healthy/unhealthy/unknown */
  status?: string;
  /** 最近一次健康检查时间 */
  lastCheckAt?: Date;
  /** 最近一次心跳上报时间 */
  lastHeartbeatAt?: Date;
  /** 连续失败次数 */
  failureCount?: number;
  /** 状态描述信息 */
  message?: string;
}

/** PluginCapabilities 插件能力声明 描述插件支持的标准动作、自定义动作和组件类型。 */
export interface PluginCapabilities {
  /** 支持的标准动作列表（如 create/update/delete/health_check/get） */
  standardActions?: string[];
  /** 支持的自定义动作列表 */
  customActions?: CustomAction[];
  /** 支持的组件类型列表（如 helm/mysql/redis） */
  supportedComponents?: string[];
  /** 实例类型支持列表（如 managed/imported/derived） */
  supportedInstanceTypes?: string[];
}

/** CustomAction 自定义动作定义 */
export interface CustomAction {
  /** 动作名称（唯一标识） */
  name?: string;
  /** 动作描述 */
  description?: string;
  /** 输入参数 JSON Schema */
  inputSchema?: string;
  /** 输出结果 JSON Schema */
  outputSchema?: string;
  /** 是否需要审批 */
  requiresApproval?: boolean;
  /** 适用的组件状态列表 */
  applicableStatus?: string[];
}

/** PluginConfig 插件调用配置 */
export interface PluginConfig {
  /** 调用超时时间（秒） */
  timeout?: number;
  /** 失败重试次数 */
  retryCount?: number;
  /** 熔断器配置 */
  circuitBreaker?: CircuitBreakerConfig;
}

/** CircuitBreakerConfig 熔断器配置 */
export interface CircuitBreakerConfig {
  /** 是否启用熔断 */
  enabled?: boolean;
  /** 触发熔断的连续失败次数阈值 */
  failureThreshold?: number;
  /** 熔断恢复超时时间（秒） */
  recoveryTimeout?: number;
}

/** PluginMetadata 插件构建元信息 */
export interface PluginMetadata {
  /** 构建时间 */
  buildTime?: Date;
  /** Git commit SHA */
  gitCommit?: string;
  /** Go 编译器版本 */
  goVersion?: string;
}

/** PluginInstance 插件实例 一个插件可以有多个运行实例，通过权重进行负载均衡。 */
export interface PluginInstance {
  /** 记录唯一标识（系统生成） */
  id?: string;
  /** 所属插件 ID */
  pluginId?: string;
  /** 实例标识（由插件自行生成） */
  instanceId?: string;
  /** 实例 gRPC 服务地址（host:port） */
  endpoint?: string;
  /** 负载均衡权重，范围 0-100 */
  weight?: number;
  /** 实例状态: active/draining/inactive */
  status?: string;
  /** 实例健康状态 */
  health?: InstanceHealth;
  /** 实例元信息 */
  metadata?: InstanceMetadata;
  /** 注册时间 */
  registeredAt?: Date;
  /** 最后更新时间 */
  updatedAt?: Date;
}

/** InstanceHealth 实例健康状态 */
export interface InstanceHealth {
  /** 健康状态: healthy/unhealthy/unknown */
  status?: string;
  /** 最近一次心跳时间 */
  lastHeartbeatAt?: Date;
  /** 连续健康检查失败次数 */
  failureCount?: number;
}

/** InstanceMetadata 实例元信息 */
export interface InstanceMetadata {
  /** 主机名 */
  host?: string;
  /** IP 地址 */
  ip?: string;
  /** 可用区 */
  zone?: string;
}

/** PluginInfo 插件自描述信息 由插件通过 GetPluginInfo 接口返回，描述插件自身的能力和版本。 */
export interface PluginInfo {
  /** 插件名称 */
  name?: string;
  /** 插件类型 */
  type?: string;
  /** 插件版本号 */
  version?: string;
  /** 能力声明 */
  capabilities?: PluginCapabilities;
  /** 构建元信息 */
  metadata?: PluginMetadata;
}

/** PingResponse 存活探测响应 */
export interface PingResponse {
  /** 是否健康 */
  healthy?: boolean;
  /** 描述信息 */
  message?: string;
  /** 响应时间戳 */
  timestamp?: Date;
}

/** CallLog 插件调用日志 记录每次插件调用的详细信息，用于审计和故障排查。 */
export interface CallLog {
  /** 日志唯一标识 */
  id?: string;
  /** 插件 ID */
  pluginId?: string;
  /** 插件服务名 */
  pluginService?: string;
  /** 处理该请求的实例 ID */
  instanceId?: string;
  /** 执行的动作（如 create/update/delete） */
  action?: string;
  /** 目标组件 ID */
  componentId?: string;
  /** 目标组件类型 */
  componentType?: string;
  /** 关联的任务 ID */
  taskId?: string;
  /** 请求唯一标识，用于链路追踪 */
  requestId?: string;
  /** 调用状态: success/failed/timeout */
  status?: string;
  /** 错误码（失败时） */
  errorCode?: string;
  /** 错误描述（失败时） */
  errorMessage?: string;
  /** 调用耗时（毫秒） */
  durationMs?: number;
  /** 实际重试次数 */
  retryCount?: number;
  /** 调用时间 */
  createdAt?: Date;
}

/** RegisterPluginRequest 注册插件请求 */
export interface RegisterPluginRequest {
  /** 插件名称（必填，全局唯一） */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 插件描述 */
  description?: string;
  /** 插件类型（必填） */
  type?: string;
  /** 插件版本号 */
  version?: string;
  /** gRPC 服务地址（必填，host:port） */
  endpoint?: string;
  /** 能力声明 */
  capabilities?: PluginCapabilities;
  /** 调用配置 */
  config?: PluginConfig;
  /** 构建元信息 */
  metadata?: PluginMetadata;
  /** 自定义标签 */
  labels?: Record<string, string>;
}

/** RegisterPluginResponse 注册插件响应 */
export interface RegisterPluginResponse {
  /** 注册成功后的插件信息 */
  plugin?: Plugin;
}

/** DeregisterPluginRequest 注销插件请求 */
export interface DeregisterPluginRequest {
  /** 插件 ID（必填） */
  pluginId?: string;
  /** 插件服务名 */
  pluginService?: string;
  /** 版本号（用于精确匹配） */
  version?: string;
  /** 是否强制注销（忽略存活实例） */
  force?: boolean;
}

/** GetPluginRequest 获取插件详情请求 */
export interface GetPluginRequest {
  /** 插件 ID（必填） */
  pluginId?: string;
  /** 插件服务名 */
  pluginService?: string;
  /** 版本号 */
  version?: string;
}

/** GetPluginResponse 获取插件详情响应 */
export interface GetPluginResponse {
  /** 插件详细信息 */
  plugin?: Plugin;
}

/** ListPluginsRequest 查询插件列表请求 */
export interface ListPluginsRequest {
  /** 按插件类型过滤 */
  type?: string;
  /** 按状态过滤: active/disabled/deprecated */
  status?: string;
  /** 按健康状态过滤: healthy/unhealthy/unknown */
  healthStatus?: string;
  /** 按标签过滤（AND 匹配） */
  labels?: Record<string, string>;
  /** 关键字搜索（匹配名称和描述） */
  keyword?: string;
  /** 页码，从 1 开始 */
  page?: number;
  /** 每页数量，默认 20 */
  pageSize?: number;
  /** 排序字段: name/created_at/updated_at */
  sortBy?: string;
  /** 排序方向: asc/desc */
  sortOrder?: string;
}

/** ListPluginsResponse 查询插件列表响应 */
export interface ListPluginsResponse {
  /** 插件列表 */
  plugins?: Plugin[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** UpdatePluginRequest 更新插件信息请求 */
export interface UpdatePluginRequest {
  /** 插件 ID（必填） */
  pluginId?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** gRPC 服务地址 */
  endpoint?: string;
  /** 调用配置 */
  config?: PluginConfig;
  /** 自定义标签（全量覆盖） */
  labels?: Record<string, string>;
}

/** UpdatePluginResponse 更新插件信息响应 */
export interface UpdatePluginResponse {
  /** 更新后的插件信息 */
  plugin?: Plugin;
}

/** EnablePluginRequest 启用插件请求 */
export interface EnablePluginRequest {
  /** 插件 ID（必填） */
  pluginId?: string;
}

/** EnablePluginResponse 启用插件响应 */
export interface EnablePluginResponse {
  /** 启用后的插件信息 */
  plugin?: Plugin;
}

/** DisablePluginRequest 禁用插件请求 */
export interface DisablePluginRequest {
  /** 插件 ID（必填） */
  pluginId?: string;
  /** 是否优雅禁用（等待请求处理完毕） */
  graceful?: boolean;
  /** 排空超时时间（秒），仅 graceful=true 时生效 */
  drainTimeout?: number;
}

/** DisablePluginResponse 禁用插件响应 */
export interface DisablePluginResponse {
  /** 禁用后的插件信息 */
  plugin?: Plugin;
  /** 仍在处理中的请求数（优雅禁用时） */
  pendingRequests?: number;
}

/** DeprecatePluginRequest 废弃插件请求 */
export interface DeprecatePluginRequest {
  /** 插件 ID（必填） */
  pluginId?: string;
  /** 后继插件 ID（推荐迁移到的插件） */
  successorPluginId?: string;
  /** 废弃说明 */
  deprecationMessage?: string;
}

/** DeprecatePluginResponse 废弃插件响应 */
export interface DeprecatePluginResponse {
  /** 废弃后的插件信息 */
  plugin?: Plugin;
}

/** RegisterInstanceRequest 注册插件实例请求 */
export interface RegisterInstanceRequest {
  /** 所属插件 ID（必填） */
  pluginId?: string;
  /** 实例标识（必填，由插件自行生成） */
  instanceId?: string;
  /** 实例 gRPC 服务地址（必填，host:port） */
  endpoint?: string;
  /** 负载均衡权重，范围 0-100，默认 100 */
  weight?: number;
  /** 实例元信息 */
  metadata?: InstanceMetadata;
}

/** RegisterInstanceResponse 注册插件实例响应 */
export interface RegisterInstanceResponse {
  /** 注册成功后的实例信息 */
  instance?: PluginInstance;
}

/** DeregisterInstanceRequest 注销插件实例请求 */
export interface DeregisterInstanceRequest {
  /** 所属插件 ID（必填） */
  pluginId?: string;
  /** 实例标识（必填） */
  instanceId?: string;
}

/** ListInstancesRequest 查询插件实例列表请求 */
export interface ListInstancesRequest {
  /** 所属插件 ID（必填） */
  pluginId?: string;
  /** 按实例状态过滤: active/draining/inactive */
  status?: string;
  /** 按健康状态过滤: healthy/unhealthy/unknown */
  healthStatus?: string;
}

/** ListInstancesResponse 查询插件实例列表响应 */
export interface ListInstancesResponse {
  /** 实例列表 */
  instances?: PluginInstance[];
  /** 总数 */
  total?: number;
}

/** UpdateInstanceWeightRequest 更新实例权重请求 */
export interface UpdateInstanceWeightRequest {
  /** 所属插件 ID（必填） */
  pluginId?: string;
  /** 实例标识（必填） */
  instanceId?: string;
  /** 新权重值，范围 0-100 */
  weight?: number;
}

/** UpdateInstanceWeightResponse 更新实例权重响应 */
export interface UpdateInstanceWeightResponse {
  /** 更新后的实例信息 */
  instance?: PluginInstance;
}

/** DrainInstanceRequest 排空实例流量请求 */
export interface DrainInstanceRequest {
  /** 所属插件 ID（必填） */
  pluginId?: string;
  /** 实例标识（必填） */
  instanceId?: string;
  /** 排空超时时间（秒），超时后强制停止 */
  timeout?: number;
}

/** DrainInstanceResponse 排空实例流量响应 */
export interface DrainInstanceResponse {
  /** 排空后的实例信息 */
  instance?: PluginInstance;
  /** 仍在处理中的请求数 */
  pendingRequests?: number;
}

/** HeartbeatRequest 实例心跳上报请求 */
export interface HeartbeatRequest {
  /** 插件 ID（必填） */
  pluginId?: string;
  /** 实例标识（必填） */
  instanceId?: string;
  /** 附加元信息（如当前负载、版本等） */
  metadata?: Record<string, string>;
}

/** HeartbeatResponse 实例心跳上报响应 */
export interface HeartbeatResponse {
  /** 心跳是否被接受 */
  accepted?: boolean;
  /** 建议的下次心跳间隔（秒） */
  heartbeatInterval?: number;
}

/** CheckHealthRequest 检查插件健康状态请求 */
export interface CheckHealthRequest {
  /** 插件 ID（必填） */
  pluginId?: string;
  /** 插件服务名 */
  pluginService?: string;
  /** 实例标识（可选，为空时检查所有实例） */
  instanceId?: string;
}

/** CheckHealthResponse 检查插件健康状态响应 */
export interface CheckHealthResponse {
  /** 插件 ID */
  pluginId?: string;
  /** 各实例的健康检查结果 */
  instances?: InstanceHealthResult[];
}

/** InstanceHealthResult 单个实例的健康检查结果 */
export interface InstanceHealthResult {
  /** 实例标识 */
  instanceId?: string;
  /** 是否健康 */
  healthy?: boolean;
  /** 检查结果描述 */
  message?: string;
  /** 检查延迟（毫秒） */
  latencyMs?: number;
  /** 检查时间 */
  checkedAt?: Date;
}

/** BatchCheckHealthRequest 批量健康检查请求 */
export interface BatchCheckHealthRequest {
  /** 插件 ID 列表（为空时检查所有） */
  pluginIds?: string[];
  /** 按插件类型过滤 */
  type?: string;
}

/** BatchCheckHealthResponse 批量健康检查响应 */
export interface BatchCheckHealthResponse {
  /** 各插件的健康检查汇总结果 */
  results?: PluginHealthResult[];
}

/** PluginHealthResult 单个插件的健康检查汇总 */
export interface PluginHealthResult {
  /** 插件 ID */
  pluginId?: string;
  /** 插件服务名 */
  pluginService?: string;
  /** 插件整体健康状态: healthy/degraded/unhealthy */
  healthStatus?: string;
  /** 健康实例数 */
  healthyInstances?: number;
  /** 总实例数 */
  totalInstances?: number;
  /** 检查时间 */
  checkedAt?: Date;
}

/** ExecuteActionRequest 执行标准动作请求 */
export interface ExecuteActionRequest {
  /** 动作名称: create/update/delete/health_check/get（必填） */
  action?: string;
  /** 插件服务名（用于路由到具体插件） */
  pluginService?: string;
  /** 插件 ID（可选，指定时绕过路由直接调用） */
  pluginId?: string;
  /** 目标组件 ID（必填） */
  componentId?: string;
  /** 目标组件类型（如 helm/mysql/redis） */
  componentType?: string;
  /** 组件配置参数（JSON 结构） */
  config?: Record<string, any>;
  /** 访问凭证（如云 API 密钥） */
  credentials?: Record<string, any>;
  /** 上下文信息（空间 ID、环境 ID 等） */
  context?: Record<string, string>;
  /** 关联的任务 ID（用于异步追踪） */
  taskId?: string;
  /** 调用超时时间（秒），0 表示使用默认值 */
  timeout?: number;
  /** 实例类型：managed/imported/derived */
  instanceType?: string;
  /** 组件提供者（system/dbm/local 等） */
  provider?: string;
}

/** ExecuteActionResponse 执行标准动作响应 */
export interface ExecuteActionResponse {
  /** 是否执行成功 */
  success?: boolean;
  /** 动作输出结果（JSON 结构） */
  output?: Record<string, any>;
  /** 错误码（失败时） */
  errorCode?: string;
  /** 错误描述（失败时） */
  errorMessage?: string;
  /** 执行耗时（毫秒） */
  durationMs?: number;
  /** 处理该请求的实例 ID */
  instanceId?: string;
  /** 组件状态字段（从 output.status 提取，便于上层直接判断） 组件是否就绪，上层可直接判断此字段 */
  componentReady?: boolean;
  /** 组件原生状态（如 Available/Active/ready） */
  componentPhase?: string;
  /** 组件状态描述 */
  componentMessage?: string;
}

/** ExecuteCustomActionRequest 执行自定义动作请求 */
export interface ExecuteCustomActionRequest {
  /** 自定义动作名称（必填） */
  actionName?: string;
  /** 插件服务名 */
  pluginService?: string;
  /** 插件 ID */
  pluginId?: string;
  /** 目标组件 ID */
  componentId?: string;
  /** 目标组件类型 */
  componentType?: string;
  /** 动作输入参数（JSON 结构） */
  inputParams?: Record<string, any>;
  /** 访问凭证 */
  credentials?: Record<string, any>;
  /** 上下文信息 */
  context?: Record<string, string>;
  /** 关联的任务 ID */
  taskId?: string;
  /** 调用超时时间（秒） */
  timeout?: number;
}

/** ExecuteCustomActionResponse 执行自定义动作响应 */
export interface ExecuteCustomActionResponse {
  /** 是否执行成功 */
  success?: boolean;
  /** 动作输出结果 */
  output?: Record<string, any>;
  /** 错误码（失败时） */
  errorCode?: string;
  /** 错误描述（失败时） */
  errorMessage?: string;
  /** 执行耗时（毫秒） */
  durationMs?: number;
  /** 处理该请求的实例 ID */
  instanceId?: string;
}

/** BatchExecuteActionRequest 批量执行标准动作请求 */
export interface BatchExecuteActionRequest {
  /** 动作名称（必填，所有组件执行相同动作） */
  action?: string;
  /** 待执行的组件列表 */
  items?: ComponentActionItem[];
  /** 并发数，0 表示不限制 */
  concurrency?: number;
  /** 关联的任务 ID */
  taskId?: string;
  /** 遇到错误是否立即中断 */
  stopOnError?: boolean;
}

/** ComponentActionItem 批量执行中的单个组件项 */
export interface ComponentActionItem {
  /** 插件服务名 */
  pluginService?: string;
  /** 组件 ID */
  componentId?: string;
  /** 组件类型 */
  componentType?: string;
  /** 组件配置参数 */
  config?: Record<string, any>;
  /** 访问凭证 */
  credentials?: Record<string, any>;
  /** 上下文信息 */
  context?: Record<string, string>;
}

/** BatchExecuteActionResponse 批量执行标准动作响应 */
export interface BatchExecuteActionResponse {
  /** 总数 */
  total?: number;
  /** 成功数 */
  succeeded?: number;
  /** 失败数 */
  failed?: number;
  /** 各组件的执行结果 */
  results?: ComponentActionResult[];
}

/** ComponentActionResult 单个组件的动作执行结果 */
export interface ComponentActionResult {
  /** 组件 ID */
  componentId?: string;
  /** 是否成功 */
  success?: boolean;
  /** 输出结果 */
  output?: Record<string, any>;
  /** 错误码（失败时） */
  errorCode?: string;
  /** 错误描述（失败时） */
  errorMessage?: string;
  /** 执行耗时（毫秒） */
  durationMs?: number;
}

/** GetPluginCapabilitiesRequest 获取插件能力请求 */
export interface GetPluginCapabilitiesRequest {
  /** 插件 ID（必填） */
  pluginId?: string;
  /** 插件服务名 */
  pluginService?: string;
}

/** GetPluginCapabilitiesResponse 获取插件能力响应 */
export interface GetPluginCapabilitiesResponse {
  /** 插件 ID */
  pluginId?: string;
  /** 插件服务名 */
  pluginService?: string;
  /** 插件能力声明 */
  capabilities?: PluginCapabilities;
}

/** FindPluginsForComponentRequest 查找可用插件请求 */
export interface FindPluginsForComponentRequest {
  /** 组件类型（必填） */
  componentType?: string;
  /** 需要执行的动作 */
  action?: string;
  /** 是否仅返回健康的插件 */
  healthyOnly?: boolean;
}

/** FindPluginsForComponentResponse 查找可用插件响应 */
export interface FindPluginsForComponentResponse {
  /** 匹配的插件列表 */
  plugins?: Plugin[];
}

/** ListCallLogsRequest 查询调用日志请求 */
export interface ListCallLogsRequest {
  /** 按插件 ID 过滤 */
  pluginId?: string;
  /** 按组件 ID 过滤 */
  componentId?: string;
  /** 按任务 ID 过滤 */
  taskId?: string;
  /** 按动作名称过滤 */
  action?: string;
  /** 按调用状态过滤: success/failed/timeout */
  status?: string;
  /** 起始时间 */
  startTime?: Date;
  /** 截止时间 */
  endTime?: Date;
  /** 页码，从 1 开始 */
  page?: number;
  /** 每页数量，默认 20 */
  pageSize?: number;
}

/** ListCallLogsResponse 查询调用日志响应 */
export interface ListCallLogsResponse {
  /** 调用日志列表 */
  logs?: CallLog[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** GetCallStatisticsRequest 获取调用统计请求 */
export interface GetCallStatisticsRequest {
  /** 插件 ID（为空时统计所有插件） */
  pluginId?: string;
  /** 统计起始时间 */
  startTime?: Date;
  /** 统计截止时间 */
  endTime?: Date;
  /** 时序数据粒度: minute/hour/day */
  granularity?: string;
}

/** GetCallStatisticsResponse 获取调用统计响应 */
export interface GetCallStatisticsResponse {
  /** 总调用次数 */
  totalCalls?: number;
  /** 成功次数 */
  successCalls?: number;
  /** 失败次数 */
  failedCalls?: number;
  /** 成功率（0.0~1.0） */
  successRate?: number;
  /** 平均耗时（毫秒） */
  avgDurationMs?: number;
  /** P99 耗时（毫秒） */
  p99DurationMs?: number;
  /** 时序数据点 */
  timeSeries?: TimeSeriesPoint[];
}

/** TimeSeriesPoint 时序数据点 */
export interface TimeSeriesPoint {
  /** 时间点 */
  timestamp?: Date;
  /** 该时段总调用次数 */
  total?: number;
  /** 该时段成功次数 */
  success?: number;
  /** 该时段失败次数 */
  failed?: number;
  /** 该时段平均耗时（毫秒） */
  avgDurationMs?: number;
}

/** CreateComponentRequest 创建组件请求（插件侧） */
export interface CreateComponentRequest {
  /** 组件 ID（必填） */
  componentId?: string;
  /** 组件类型（必填） */
  componentType?: string;
  /** 组件配置参数 */
  config?: Record<string, any>;
  /** 访问凭证 */
  credentials?: Record<string, any>;
  /** 上下文信息（空间 ID、环境 ID 等） */
  context?: Record<string, string>;
}

/** CreateComponentResponse 创建组件响应 */
export interface CreateComponentResponse {
  /** 是否成功 */
  success?: boolean;
  /** 创建结果输出（如资源 ID、访问地址等） */
  output?: Record<string, any>;
  /** 错误码（失败时） */
  errorCode?: string;
  /** 错误描述（失败时） */
  errorMessage?: string;
}

/** UpdateComponentRequest 更新组件请求（插件侧） */
export interface UpdateComponentRequest {
  /** 组件 ID（必填） */
  componentId?: string;
  /** 组件类型（必填） */
  componentType?: string;
  /** 新的组件配置参数 */
  config?: Record<string, any>;
  /** 访问凭证 */
  credentials?: Record<string, any>;
  /** 上下文信息 */
  context?: Record<string, string>;
}

/** UpdateComponentResponse 更新组件响应 */
export interface UpdateComponentResponse {
  /** 是否成功 */
  success?: boolean;
  /** 更新结果输出 */
  output?: Record<string, any>;
  /** 错误码（失败时） */
  errorCode?: string;
  /** 错误描述（失败时） */
  errorMessage?: string;
}

/** DeleteComponentRequest 删除组件请求（插件侧） */
export interface DeleteComponentRequest {
  /** 组件 ID（必填） */
  componentId?: string;
  /** 组件类型（必填） */
  componentType?: string;
  /** 组件配置参数（用于定位资源） */
  config?: Record<string, any>;
  /** 访问凭证 */
  credentials?: Record<string, any>;
  /** 上下文信息 */
  context?: Record<string, string>;
  /** 是否强制删除（跳过前置检查） */
  force?: boolean;
}

/** DeleteComponentResponse 删除组件响应 */
export interface DeleteComponentResponse {
  /** 是否成功 */
  success?: boolean;
  /** 错误码（失败时） */
  errorCode?: string;
  /** 错误描述（失败时） */
  errorMessage?: string;
}

/** HealthCheckComponentRequest 组件健康检查请求（插件侧） */
export interface HealthCheckComponentRequest {
  /** 组件 ID（必填） */
  componentId?: string;
  /** 组件类型（必填） */
  componentType?: string;
  /** 组件配置参数 */
  config?: Record<string, any>;
  /** 访问凭证 */
  credentials?: Record<string, any>;
}

/** HealthCheckComponentResponse 组件健康检查响应 */
export interface HealthCheckComponentResponse {
  /** 是否健康 */
  healthy?: boolean;
  /** 组件状态（如 running/stopped/degraded） */
  status?: string;
  /** 状态描述信息 */
  message?: string;
  /** 详细信息（如副本数、资源用量等） */
  details?: Record<string, any>;
}

/** GetComponentRequest 获取组件详情请求（插件侧） */
export interface GetComponentRequest {
  /** 组件 ID（必填） */
  componentId?: string;
  /** 组件类型（必填） */
  componentType?: string;
  /** 访问凭证 */
  credentials?: Record<string, any>;
}

/** GetComponentResponse 获取组件详情响应 */
export interface GetComponentResponse {
  /** 组件是否存在 */
  found?: boolean;
  /** 组件详细信息（JSON 结构） */
  component?: Record<string, any>;
}

/** ListComponentsRequest 查询组件列表请求（插件侧） */
export interface ListComponentsRequest {
  /** 组件类型（必填） */
  componentType?: string;
  /** 访问凭证 */
  credentials?: Record<string, any>;
  /** 过滤条件 */
  filters?: Record<string, string>;
  /** 页码，从 1 开始 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** ListComponentsResponse 查询组件列表响应 */
export interface ListComponentsResponse {
  /** 组件列表（JSON 结构数组） */
  components?: Record<string, any>[];
  /** 总数 */
  total?: number;
}

/** ActionRequest 自定义动作请求（插件侧） */
export interface ActionRequest {
  /** 动作名称（必填） */
  actionName?: string;
  /** 目标组件 ID */
  componentId?: string;
  /** 目标组件类型 */
  componentType?: string;
  /** 动作输入参数 */
  inputParams?: Record<string, any>;
  /** 访问凭证 */
  credentials?: Record<string, any>;
  /** 上下文信息 */
  context?: Record<string, string>;
  /** 实例类型：managed/imported/derived */
  instanceType?: string;
  /** 组件提供者（system/dbm/local 等） */
  provider?: string;
}

/** ActionResponse 自定义动作响应 */
export interface ActionResponse {
  /** 是否成功 */
  success?: boolean;
  /** 动作输出结果 */
  output?: Record<string, any>;
  /** 错误码（失败时） */
  errorCode?: string;
  /** 错误描述（失败时） */
  errorMessage?: string;
  /** 组件状态字段（从 output.status 提取，便于上层直接判断） 组件是否就绪 */
  componentReady?: boolean;
  /** 组件原生状态 */
  componentPhase?: string;
  /** 组件状态描述 */
  componentMessage?: string;
}

/** 查询组件状态请求 */
export interface QueryComponentStatusRequest {
  /** 组件 ID 列表（支持批量查询） */
  componentIds?: string[];
}

/** 查询组件状态响应 */
export interface QueryComponentStatusResponse {
  components?: ComponentStatusInfo[];
}

/** 组件状态信息 */
export interface ComponentStatusInfo {
  /** 组件 ID */
  componentId?: string;
  /** 组件状态: creating, running, updating, stopped, failed, deleting, degraded */
  status?: string;
  /** 健康状态: healthy, unhealthy, unknown */
  healthStatus?: string;
  /** 健康状态描述 */
  healthMessage?: string;
  /** 详细信息（如副本数、资源使用等） */
  details?: Record<string, any>;
}

/** ListRegionsRequest 查询云区域列表请求 */
export interface ListRegionsRequest {
  /** 云厂商（可选，默认使用配置 vendor） */
  vendor?: string;
}

/** CloudRegion 云区域信息 */
export interface CloudRegion {
  /** 区域 ID（如 ap-guangzhou） */
  regionId?: string;
  /** 区域名称（如 广州） */
  regionName?: string;
  /** 区域状态 */
  status?: string;
}

/** ListRegionsResponse 查询云区域列表响应 */
export interface ListRegionsResponse {
  /** 区域列表 */
  regions?: CloudRegion[];
  /** 总数 */
  total?: number;
}

export interface ListVpcsRequest {
  bkBizId?: number;
  region?: string;
}

export interface CloudVpc {
  cloudId?: string;
  name?: string;
  region?: string;
}

export interface ListVpcsResponse {
  vpcs?: CloudVpc[];
  total?: number;
}

/** ListSubnetsRequest 查询子网列表请求 */
export interface ListSubnetsRequest {
  /** 蓝鲸业务 ID（必填） */
  bkBizId?: number;
  /** 区域过滤（如 ap-guangzhou） */
  region?: string;
  /** 云 VPC ID 过滤 */
  cloudVpcId?: string;
  /** 可用区过滤（如 ap-guangzhou-3） */
  zone?: string;
}

/** CloudSubnet 云子网信息 */
export interface CloudSubnet {
  /** 云子网 ID */
  cloudId?: string;
  /** 子网名称 */
  name?: string;
  /** 所属 VPC ID */
  cloudVpcId?: string;
  /** 所属区域 */
  region?: string;
  /** 所属可用区 */
  zone?: string;
  /** IPv4 CIDR 地址段列表 */
  ipv4Cidr?: string[];
  /** 备注 */
  memo?: string;
}

/** ListSubnetsResponse 查询子网列表响应 */
export interface ListSubnetsResponse {
  /** 子网列表 */
  subnets?: CloudSubnet[];
  /** 总数 */
  total?: number;
}

export interface ListZonesRequest {
  region?: string;
}

export interface CloudZone {
  name?: string;
  nameCn?: string;
  state?: string;
  region?: string;
}

export interface ListZonesResponse {
  zones?: CloudZone[];
  total?: number;
}

/** ListAccountsRequest 查询业务下云账号列表请求 */
export interface ListAccountsRequest {
  /** 蓝鲸业务 ID（必填） */
  bkBizId?: number;
  /** 云厂商过滤（可选，如 tcloud；由调用方按组件类型指定） */
  vendor?: string;
}

/** CloudAccount 云账号信息 */
export interface CloudAccount {
  /** 账号 ID */
  accountId?: string;
  /** 账号名称 */
  name?: string;
  /** 云厂商 */
  vendor?: string;
  /** 账号备注 */
  memo?: string;
}

/** ListAccountsResponse 查询云账号列表响应 */
export interface ListAccountsResponse {
  /** 账号列表 */
  accounts?: CloudAccount[];
  /** 总数 */
  total?: number;
}

/** ListBusinessGroupsRequest 查询事业群列表请求 */
export interface ListBusinessGroupsRequest {}

/** BusinessGroup 事业群信息 */
export interface BusinessGroup {
  /** 事业群 ID */
  id?: string;
  /** 事业群名称 */
  name?: string;
}

/** ListBusinessGroupsResponse 查询事业群列表响应 */
export interface ListBusinessGroupsResponse {
  /** 事业群列表 */
  groups?: BusinessGroup[];
  /** 总数 */
  total?: number;
}

/** SearchBusinessDepartmentsRequest 搜索业务部门请求 */
export interface SearchBusinessDepartmentsRequest {
  /** 业务部门名称过滤（businessDepartmentName IN） */
  businessDepartmentName?: string;
  limit?: number;
  /** 业务部门ID（businessDepartmentId IN） */
  businessDepartmentId?: string;
}

/** BusinessDepartmentInfo 业务部门信息 */
export interface BusinessDepartmentInfo {
  /** 业务部门 ID */
  id?: string;
  /** 业务部门名称 */
  name?: string;
}

/** SearchBusinessDepartmentsResponse 搜索业务部门响应 */
export interface SearchBusinessDepartmentsResponse {
  /** 业务部门列表 */
  departments?: BusinessDepartmentInfo[];
  /** 总数 */
  total?: number;
}

/** SearchOperationProductsRequest 搜索运营产品请求 */
export interface SearchOperationProductsRequest {
  /** 运营产品名称过滤（operationProductName IN） */
  operationProductName?: string;
  /** 事业群名称过滤（businessGroupName IN） */
  businessGroupName?: string;
  /** 业务部门名称过滤（businessDepartmentName IN，包含新老业务部门） */
  businessDepartmentName?: string;
  /** 事业群ID过滤（businessGroupId IN） */
  businessGroupId?: string;
  /** 初始运维部门ID过滤（initialOperationDepartmentId IN） */
  initialOperationDepartmentId?: string;
}

/** OperationProductInfo 运营产品信息 */
export interface OperationProductInfo {
  operationProductId?: string;
  operationProductName?: string;
  businessGroupId?: string;
  businessGroupName?: string;
  businessDepartmentId?: string;
  businessDepartmentName?: string;
  planProductId?: string;
  planProductName?: string;
  initialOperationDepartmentId?: string;
  initialOperationDepartmentName?: string;
  virtualBusinessGroupId?: string;
  virtualBusinessGroupName?: string;
  /** 是否虚拟部门 */
  isVirtualDepartment?: string;
  /** 是否废弃 */
  isAbandon?: string;
  /** 成本部门ID(OBS虚拟部门) */
  virtualDepartmentId?: string;
  /** 成本部门名称(OBS虚拟部门) */
  virtualDepartmentName?: string;
}

/** SearchOperationProductsResponse 搜索运营产品响应 */
export interface SearchOperationProductsResponse {
  /** 运营产品列表 */
  products?: OperationProductInfo[];
  /** 总数 */
  total?: number;
}

/** SearchBusinessLevel1Request 搜索一级业务请求 */
export interface SearchBusinessLevel1Request {
  /** 一级业务名称过滤（businessLevel1Name IN） */
  businessLevel1Name?: string;
  limit?: number;
  /** 老成本部门ID过滤（businessDepartmentId IN） */
  businessDepartmentIds?: string[];
  /** 一级业务ID过滤（businessLevel1Id IN） */
  businessLevel1Ids?: string[];
  /** 初始运维部门ID过滤（initialOperationDepartmentId IN） */
  initialOperationDepartmentIds?: string[];
  /** 业务部门名称过滤（businessDepartmentName IN） */
  businessDepartmentName?: string;
}

/** BusinessLevel1Info 一级业务详细信息 */
export interface BusinessLevel1Info {
  /** 一级业务ID (businessLevel1Id) */
  id?: string;
  /** 一级业务名称 (businessLevel1Name) */
  name?: string;
  /** 一级业务UID (businessLevel1Uid) */
  uid?: string;
  /** 一级业务负责人 (businessLevel1Operator) */
  operator?: string;
  /** 老成本部门ID(原业务部门) (businessDepartmentId) */
  businessDepartmentId?: string;
  /** 老成本部门名称(原业务部门) (businessDepartmentName) */
  businessDepartmentName?: string;
  /** 一级业务路径 (businessLevel1Path) */
  businessLevel1Path?: string;
  /** 一级业务路径KV (businessLevel1PathKV) */
  businessLevel1PathKv?: string;
  /** 初始运维部门ID (initialOperationDepartmentId) */
  initialOperationDepartmentId?: string;
  /** 初始运维部门名称 (initialOperationDepartmentName) */
  initialOperationDepartmentName?: string;
  /** 运营产品ID (operationProductId) */
  operationProductId?: string;
  /** 运营产品名称 (operationProductName) */
  operationProductName?: string;
  /** 规划产品ID (planProductId) */
  planProductId?: string;
  /** 规划产品名称 (planProductName) */
  planProductName?: string;
  /** 成本部门ID(OBS虚拟部门) (virtualDepartmentId) */
  virtualDepartmentId?: string;
}

/** SearchBusinessLevel1Response 搜索一级业务响应 */
export interface SearchBusinessLevel1Response {
  /** 一级业务列表 */
  businesses?: BusinessLevel1Info[];
  /** 总数 */
  total?: number;
}

/** SearchBusinessLevel2Request 搜索二级业务请求 */
export interface SearchBusinessLevel2Request {
  /** 按一级业务名称过滤（businessLevel1Name IN） */
  businessLevel1Name?: string;
  /** 二级业务名称过滤（businessLevel2Name IN） */
  businessLevel2Name?: string;
  limit?: number;
  /** 老成本部门ID过滤（businessDepartmentId IN） */
  businessDepartmentIds?: string[];
  /** 一级业务ID过滤（businessLevel1Id IN） */
  businessLevel1Ids?: string[];
  /** 二级业务ID过滤（businessLevel2Id IN） */
  businessLevel2Ids?: string[];
  /** 初始运维部门ID过滤（initialOperationDepartmentId IN） */
  initialOperationDepartmentIds?: string[];
}

/** BusinessLevel2Info 二级业务详细信息 */
export interface BusinessLevel2Info {
  /** 二级业务ID (businessLevel2Id) */
  id?: string;
  /** 二级业务名称 (businessLevel2Name) */
  name?: string;
  /** 二级业务UID (businessLevel2Uid) */
  uid?: string;
  /** 二级业务负责人 (businessLevel2Operator) */
  operator?: string;
  /** 一级业务名称 (businessLevel1Name) */
  businessLevel1Name?: string;
  /** 老成本部门ID(原业务部门) (businessDepartmentId) */
  businessDepartmentId?: string;
  /** 老成本部门名称(原业务部门) (businessDepartmentName) */
  businessDepartmentName?: string;
  /** 一级业务ID (businessLevel1Id) */
  businessLevel1Id?: string;
  /** 一级业务负责人 (businessLevel1Operator) */
  businessLevel1Operator?: string;
  /** 一级业务路径 (businessLevel1Path) */
  businessLevel1Path?: string;
  /** 一级业务路径KV (businessLevel1PathKV) */
  businessLevel1PathKv?: string;
  /** 二级业务路径 (businessLevel2Path) */
  businessLevel2Path?: string;
  /** 二级业务路径KV (businessLevel2PathKV) */
  businessLevel2PathKv?: string;
  /** 初始运维部门ID (initialOperationDepartmentId) */
  initialOperationDepartmentId?: string;
  /** 初始运维部门名称 (initialOperationDepartmentName) */
  initialOperationDepartmentName?: string;
  /** 运营产品ID (operationProductId) */
  operationProductId?: string;
  /** 运营产品名称 (operationProductName) */
  operationProductName?: string;
  /** 规划产品ID (planProductId) */
  planProductId?: string;
  /** 规划产品名称 (planProductName) */
  planProductName?: string;
  /** 成本部门ID(OBS虚拟部门) (virtualDepartmentId) */
  virtualDepartmentId?: string;
  /** 成本部门名称(OBS虚拟部门) (virtualDepartmentName) */
  virtualDepartmentName?: string;
  /** 一级业务UID (businessLevel1Uid) */
  businessLevel1Uid?: string;
}

/** SearchBusinessLevel2Response 搜索二级业务响应 */
export interface SearchBusinessLevel2Response {
  /** 二级业务列表 */
  businesses?: BusinessLevel2Info[];
  /** 总数 */
  total?: number;
}

/** SearchBusinessesRequest 搜索业务请求 */
export interface SearchBusinessesRequest {
  /** 业务名称关键字，按 bk_biz_name 模糊匹配 */
  keyword?: string;
  /** 分页起始位置，默认 0 */
  start?: number;
  /** 分页大小，默认 20，最大 200 */
  limit?: number;
  /** 业务 ID 过滤（可选） */
  bkBizId?: number;
}

/** BusinessInfo 业务信息 */
export interface BusinessInfo {
  /** 业务 ID */
  bkBizId?: number;
  /** 业务名称 */
  bkBizName?: string;
  /** 运维人员 */
  bkBizMaintainer?: string;
  /** 产品人员 */
  bkBizProductor?: string;
  /** 开发人员 */
  bkBizDeveloper?: string;
  /** 测试人员 */
  bkBizTester?: string;
  /** 时区 */
  timeZone?: string;
  /** 语言 */
  language?: string;
  /** 开发商账号 */
  bkSupplierAccount?: string;
  /** 创建时间 */
  createTime?: string;
  /** 更新时间 */
  lastTime?: string;
  /** 默认业务标识 */
  default?: number;
  /** 主要维护人 */
  operator?: string;
  /** 生命周期 */
  lifeCycle?: string;
  /** 创建时间 */
  bkCreatedAt?: string;
  /** 更新时间 */
  bkUpdatedAt?: string;
  /** 创建人 */
  bkCreatedBy?: string;
}

/** SearchBusinessesResponse 搜索业务响应 */
export interface SearchBusinessesResponse {
  /** 业务列表 */
  businesses?: BusinessInfo[];
  /** 总数 */
  count?: number;
}

/** ListCommonCountriesRequest 查询国家编码列表请求 */
export interface ListCommonCountriesRequest {}

/** CommonCountry 国家信息 */
export interface CommonCountry {
  /** 国家编码 ID */
  id?: number;
  /** 国家名称 */
  name?: string;
}

/** ListCommonCountriesResponse 查询国家编码列表响应 */
export interface ListCommonCountriesResponse {
  /** 国家列表 */
  countries?: CommonCountry[];
  /** 总数 */
  total?: number;
}

/** ListCommonProvincesRequest 查询省份编码列表请求 */
export interface ListCommonProvincesRequest {
  /** 所属国家编码 ID（必填） */
  countryId?: number;
}

/** CommonProvince 省份信息 */
export interface CommonProvince {
  /** 省份编码 ID */
  id?: number;
  /** 省份名称 */
  name?: string;
}

/** ListCommonProvincesResponse 查询省份编码列表响应 */
export interface ListCommonProvincesResponse {
  /** 省份列表 */
  provinces?: CommonProvince[];
  /** 总数 */
  total?: number;
}

/** ListCommonISPsRequest 查询运营商编码列表请求 */
export interface ListCommonISPsRequest {}

/** CommonISP 运营商信息 */
export interface CommonISP {
  /** 运营商编码 ID */
  id?: number;
  /** 运营商名称 */
  name?: string;
}

/** ListCommonISPsResponse 查询运营商编码列表响应 */
export interface ListCommonISPsResponse {
  /** 运营商列表 */
  isps?: CommonISP[];
  /** 总数 */
  total?: number;
}

/** ListTcaplusSchemaBranchesRequest 查询 Tcaplus branch 目录请求。 */
export interface ListTcaplusSchemaBranchesRequest {
  /** 蓝鲸业务 ID，对应 /tcaplus/{bk_biz_id} */
  bkBizId?: number;
  /** BKRepo 页码，默认由服务端设置 */
  pageNumber?: number;
  /** BKRepo 每页数量，默认由服务端设置 */
  pageSize?: number;
  /** 空间 ID，credentialId 非空时必填 */
  spaceId?: string;
  /** 空间级 generic 凭证 ID，为空时使用平台默认仓库 */
  credentialId?: string;
  /** 业务 bkrepo 项目，与 credentialId 同时填写 */
  project?: string;
  /** 业务 bkrepo 仓库，与 credentialId 同时填写 */
  repo?: string;
}

/** ListTcaplusSchemaVersionsRequest 查询 Tcaplus version 目录请求。 */
export interface ListTcaplusSchemaVersionsRequest {
  /** 蓝鲸业务 ID */
  bkBizId?: number;
  /** 业务分支目录 */
  branch?: string;
  /** BKRepo 页码，默认由服务端设置 */
  pageNumber?: number;
  /** BKRepo 每页数量，默认由服务端设置 */
  pageSize?: number;
  /** 空间 ID，credentialId 非空时必填 */
  spaceId?: string;
  /** 空间级 generic 凭证 ID，为空时使用平台默认仓库 */
  credentialId?: string;
  /** 业务 bkrepo 项目，与 credentialId 同时填写 */
  project?: string;
  /** 业务 bkrepo 仓库，与 credentialId 同时填写 */
  repo?: string;
}

/** ListTcaplusSchemaArtifactsRequest 查询 Tcaplus artifact 文件请求。 */
export interface ListTcaplusSchemaArtifactsRequest {
  /** 蓝鲸业务 ID */
  bkBizId?: number;
  /** 业务分支目录 */
  branch?: string;
  /** 版本目录 */
  version?: string;
  /** BKRepo 页码，默认由服务端设置 */
  pageNumber?: number;
  /** BKRepo 每页数量，默认由服务端设置 */
  pageSize?: number;
  /** 空间 ID，credentialId 非空时必填 */
  spaceId?: string;
  /** 空间级 generic 凭证 ID，为空时使用平台默认仓库 */
  credentialId?: string;
  /** 业务 bkrepo 项目，与 credentialId 同时填写 */
  project?: string;
  /** 业务 bkrepo 仓库，与 credentialId 同时填写 */
  repo?: string;
}

/** TcaplusSchemaNode 是对表单下拉暴露的 BKRepo 节点字段。 */
export interface TcaplusSchemaNode {
  /** 节点名称 */
  name?: string;
  /** 是否目录 */
  folder?: boolean;
  /** 最近修改时间 */
  lastModifiedDate?: string;
  /** 最近修改人 */
  lastModifiedBy?: string;
  /** 文件大小 */
  size?: number;
  /** 文件 sha256 */
  sha256?: string;
}

/** ListTcaplusSchemaNodesResponse 查询 Tcaplus 表结构节点分页响应。 */
export interface ListTcaplusSchemaNodesResponse {
  /** 节点列表 */
  nodes?: TcaplusSchemaNode[];
  /** 当前页码 */
  pageNumber?: number;
  /** 每页数量 */
  pageSize?: number;
  /** BKRepo 原始总数 */
  total?: number;
}

/** ListTcaplusSetsRequest 查询 Tcaplus OMS Set 列表请求。 */
export interface ListTcaplusSetsRequest {
  /** Tcaplus App ID（项目 ID） */
  appId?: number;
  /** 空间 ID，凭证所属空间 */
  spaceId?: string;
  /** 空间级 generic 凭证 ID：key 为 OMS SecretId，value 为 SecretKey */
  credentialId?: string;
}

/** TcaplusSet 是 OMS Set（集群）摘要。 */
export interface TcaplusSet {
  /** 集群 ID */
  setId?: number;
  /** 集群名称 */
  setName?: string;
}

/** ListTcaplusSetsResponse 查询 Tcaplus OMS Set 列表响应。 */
export interface ListTcaplusSetsResponse {
  /** 集群列表 */
  sets?: TcaplusSet[];
}

/** ListBkSopsTemplatesRequest 查询 bksops 业务模板列表请求 */
export interface ListBkSopsTemplatesRequest {
  /** 业务 ID（必填） */
  bkBizId?: string;
  /** 模板来源: business(默认)/common */
  templateSource?: string;
  /** 检索作用域: cmdb_biz(默认)/project */
  scope?: string;
  /** 操作人 bk_username（必填，用于网关鉴权） */
  operator?: string;
}

/** BkSopsTemplate 标准运维流程模板摘要 */
export interface BkSopsTemplate {
  /** 模板 ID */
  id?: number;
  /** 模板名称 */
  name?: string;
  /** 业务 ID */
  bkBizId?: number;
  /** 业务名称 */
  bkBizName?: string;
  /** 创建人 */
  creator?: string;
  /** 最后修改人 */
  editor?: string;
}

/** ListBkSopsTemplatesResponse 查询 bksops 业务模板列表响应 */
export interface ListBkSopsTemplatesResponse {
  /** 模板列表 */
  templates?: BkSopsTemplate[];
}

/** GetBkSopsTemplateInfoRequest 查询 bksops 模板全局变量请求 */
export interface GetBkSopsTemplateInfoRequest {
  /** 业务 ID（必填） */
  bkBizId?: string;
  /** 模板 ID（必填） */
  templateId?: string;
  /** 操作人 bk_username（必填，用于网关鉴权） */
  operator?: string;
}

/** BkSopsConstant 标准运维模板自定义全局变量 */
export interface BkSopsConstant {
  /** 变量 KEY */
  key?: string;
  /** 变量名称 */
  name?: string;
  /** 显示顺序 */
  index?: number;
  /** 变量说明 */
  desc?: string;
  /** 变量来源: custom/component_inputs/component_outputs */
  sourceType?: string;
  /** 自定义类型: input/textarea/datetime/int */
  customType?: string;
}

/** GetBkSopsTemplateInfoResponse 查询 bksops 模板全局变量响应 */
export interface GetBkSopsTemplateInfoResponse {
  /** 自定义全局变量列表 */
  constants?: BkSopsConstant[];
}
