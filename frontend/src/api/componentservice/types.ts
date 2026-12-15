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

/** 组件模板 */
export interface ComponentTemplate {
  /** 模板ID */
  id?: string;
  /** 模板业务ID */
  templateId?: string;
  /** 空间ID */
  spaceId?: string;
  /** 模板名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 版本号 */
  version?: string;
  /** 分类：infrastructure/middleware/config/access/observability/application */
  category?: string;
  /** 组件提供者（system/DBM/Tencent） */
  provider?: string;
  /** 组件类型（如 mysql、redis） */
  componentType?: string;
  /** 图标URL */
  icon?: string;
  /** 输入Schema */
  inputSchema?: Record<string, any>;
  /** 输出Schema */
  outputSchema?: Record<string, any>;
  /** 生命周期定义 */
  lifecycle?: LifecycleDefinition;
  /** 状态：draft/published/deprecated */
  status?: string;
  /** 是否启用 */
  enabled?: boolean;
  /** 标签列表 */
  tags?: string[];
  /** 元数据 */
  metadata?: Record<string, any>;
  /** 创建者 */
  createdBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
  /** 组件类型依赖约束 */
  componentTypeDependencies?: string[];
  /** 实例类型定义（新），key为instance_type名称（如managed/imported/derived） */
  instanceTypes?: Record<string, InstanceTypeDefinition>;
  /** 模板层级：resource/component/application（空表示未声明） */
  layer?: string;
  /** 子资源类型声明（未声明表示不支持子资源） */
  subResourceTypes?: SubResourceTypeDefinition[];
  /** 策略契约声明（未声明表示不支持策略） */
  policyContracts?: PolicyContractDefinition[];
  /** 应用定义（仅 layer=application） */
  application?: ApplicationDefinition;
}

/** 实例类型定义（新） */
export interface InstanceTypeDefinition {
  title?: string;
  description?: string;
  lifecycle?: InstanceLifecycle;
  /** 基础配置结构（创建与更新共用），字段支持 x-update / x-key / x-secret / x-ref 注解 */
  specSchema?: Record<string, any>;
}

/** 子资源类型定义：子资源归父组件管理，不作为环境 DAG 节点 */
export interface SubResourceTypeDefinition {
  /** 子资源类型，如 listener/rule/target_group/rs/account */
  name?: string;
  /** 显示名称 */
  title?: string;
  /** 允许的上级子资源类型（空表示直接挂在父组件下） */
  parentTypes?: string[];
  /** 子资源配置结构，字段注解同 InstanceTypeDefinition.specSchema */
  specSchema?: Record<string, any>;
}

/** 应用定义：layer=application 的模板声明部署载体、运行端点与有序发布步骤 */
export interface ApplicationDefinition {
  /** 发布流程类型，如 helm / binary */
  flow?: string;
  /** 允许作为部署载体（carrier.type）的组件类型 */
  carrierTypes?: string[];
  /** 运行端点类型：services（微服务）/ instances（二进制） */
  endpointKind?: string;
  /** 有序发布步骤（为空表示由生命周期操作一次完成） */
  releaseSteps?: ReleaseStepDefinition[];
  /** 发布步骤由实例配置动态展开（与 releaseSteps 互斥） */
  dynamicReleaseSteps?: boolean;
}

/** 发布步骤定义 */
export interface ReleaseStepDefinition {
  /** 步骤名，如 render / helm_release / helm_wait */
  name?: string;
  /** 显示名称 */
  title?: string;
  /** 步骤超时（秒，0 表示使用默认值） */
  timeoutSeconds?: number;
}

/** 策略契约定义：声明 policies 下一个策略列表的结构、唯一键与展开关系 */
export interface PolicyContractDefinition {
  /** policies 下的列表字段名，如 listeners/rules/accounts */
  field?: string;
  /** 显示名称 */
  title?: string;
  /** 列表条目结构 */
  itemSchema?: Record<string, any>;
  /** 唯一键字段，同一列表内组合值不可重复 */
  uniqueBy?: string[];
  /** 条目 key 格式，如 account/{name} */
  keyFormat?: string;
  /** 该策略展开的子资源类型 */
  subResourceTypes?: string[];
  /** 条目输出字段结构（无输出可为空） */
  outputSchema?: Record<string, any>;
}

/** 实例生命周期定义（新） */
export interface InstanceLifecycle {
  create?: ActionDefinitionV2;
  update?: ActionDefinitionV2;
  delete?: ActionDefinitionV2;
  get?: ActionDefinitionV2;
  healthCheck?: ActionDefinitionV2;
  /** 自定义动作（如 Tcaplus 清档、重建），经 ExecuteAction 触发 */
  customActions?: CustomAction[];
}

/** 操作定义V2（新，带 input/output schema） */
export interface ActionDefinitionV2 {
  action?: string;
  description?: string;
  timeoutSeconds?: number;
  retryCount?: number;
  inputSchema?: Record<string, any>;
  outputSchema?: Record<string, any>;
}

/** 生命周期定义 */
export interface LifecycleDefinition {
  /** Create操作，创建新资源 */
  create?: ActionDefinition;
  /** Update操作 */
  update?: ActionDefinition;
  /** Delete操作 */
  delete?: ActionDefinition;
  /** HealthCheck操作 */
  healthCheck?: ActionDefinition;
  /** 自定义扩展操作 */
  customActions?: CustomAction[];
  /** Get操作，获取实例状态以判断是否正常 */
  get?: ActionDefinition;
}

/** 操作定义 */
export interface ActionDefinition {
  /** 操作名称 */
  action?: string;
  /** 操作配置 */
  config?: Record<string, any>;
  /** 超时时间（秒） */
  timeoutSeconds?: number;
  /** 重试次数 */
  retryCount?: number;
}

/** 自定义扩展操作 */
export interface CustomAction {
  /** Action名称 */
  name?: string;
  /** 描述 */
  description?: string;
  /** 输入Schema */
  inputSchema?: Record<string, any>;
  /** 输出Schema */
  outputSchema?: Record<string, any>;
  /** 是否需要审批 */
  requiresApproval?: boolean;
  /** 适用的组件状态 */
  applicableStatus?: string[];
  /** 动作执行超时（秒），含异步轮询；0 表示使用默认值 */
  timeoutSeconds?: number;
}

/** 组件实例 ComponentHookSpec 定义组件生命周期 Hook。 */
export interface ComponentHookSpec {
  /** Hook 稳定名称 */
  name?: string;
  /** beforeCreate / afterCreate / beforeUpdate / afterUpdate / beforeDelete / afterDelete */
  hookEvent?: string;
  /** 同触发点内顺序 */
  orderIndex?: number;
  /** Hook 模板引用 */
  templateRef?: string;
  /** Hook 模板版本 */
  templateVersion?: string;
  /** 显示名称 */
  displayName?: string;
  /** Hook 输入配置 */
  inputConfig?: Record<string, any>;
  /** 是否必需 */
  required?: boolean;
  /** 超时时间 */
  timeoutSeconds?: number;
  /** 重试次数 */
  retryCount?: number;
}

export interface ComponentInstance {
  /** 实例ID */
  id?: string;
  /** 组件业务ID */
  componentId?: string;
  /** 空间ID */
  spaceId?: string;
  /** 环境ID（空表示共享组件） */
  environmentId?: string;
  /** [已废弃] 实例级字段，变量引用请使用 name；响应恒为空 */
  componentRef?: string;
  /** 模板ID */
  templateId?: string;
  /** 模板版本 */
  templateVersion?: string;
  /** 实例名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 实例类型：managed/imported/derived */
  instanceType?: string;
  /** 分类 */
  category?: string;
  /** 组件提供者（system/DBM/Tencent） */
  provider?: string;
  /** 组件类型（如 mysql、redis） */
  componentType?: string;
  /** 输入配置 */
  inputConfig?: Record<string, any>;
  /** 输出值 */
  outputValues?: Record<string, any>;
  /** 状态：creating/running/updating/stopped/failed/deleting/degraded */
  status?: string;
  /** 健康状态：healthy/unhealthy/unknown */
  healthStatus?: string;
  /** 健康消息 */
  healthMessage?: string;
  /** 上次健康检查时间 */
  lastHealthCheckAt?: Date;
  /** 额外的资源信息 */
  externalInfo?: Record<string, any>;
  /** 元数据 */
  metadata?: Record<string, any>;
  /** 依赖列表 */
  dependencies?: ComponentDependency[];
  /** 共享引用列表 */
  sharedRefs?: string[];
  /** 派生实例专属字段 派生信息（instance_type=derived时有值） */
  derivation?: DerivationInfo;
  /** 从此组件派生的实例列表 */
  derivedInstances?: DerivedInstanceRef[];
  /** 创建者 */
  createdBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
  /** 配置草稿相关字段 期望配置（草稿） */
  desiredConfig?: Record<string, any>;
  /** 是否有待部署变更 */
  hasPendingChanges?: boolean;
  /** 变更类型：config_update/add/remove */
  pendingChangeType?: string;
  /** 最后编辑时间 */
  lastEditedAt?: Date;
  /** 最后编辑人 */
  lastEditedBy?: string;
  /** 状态描述（失败时记录错误原因，成功时清空） */
  statusMessage?: string;
  /** 有效草稿中的生命周期 Hook */
  hooks?: ComponentHookSpec[];
  /** 有效草稿 Hook 数量 */
  hookCount?: number;
  /** 自定义属性（与 input 正交的平台侧元数据；字段缺失=不改，空对象=清空，非空=全量替换） */
  customAttributes?: Record<string, any>;
  /** 有效草稿中的策略（与 inputConfig 同级，按模板 policyContracts 声明） */
  policies?: Record<string, any>;
  /** 草稿乐观锁版本号，每次保存或放弃草稿加一 */
  specVersion?: number;
}

/** 派生信息 */
export interface DerivationInfo {
  /** 源共享组件ID */
  sourceComponentId?: string;
  /** 派生配置（隔离参数） */
  config?: Record<string, any>;
  /** 派生时间 */
  derivedAt?: Date;
}

/** 派生实例引用 */
export interface DerivedInstanceRef {
  /** 派生实例组件ID */
  componentId?: string;
  /** 派生实例所属环境 */
  environmentId?: string;
  /** 派生配置 */
  derivationConfig?: Record<string, any>;
  /** 派生时间 */
  derivedAt?: Date;
}

/** 组件依赖 */
export interface ComponentDependency {
  /** 依赖的组件ID */
  componentId?: string;
  /** 组件引用别名，用于变量表达式（如 mysql、redis） */
  componentRef?: string;
  /** 是否必需 */
  isRequired?: boolean;
}

/** 注册模板请求 */
export interface RegisterTemplateRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板名称（必填） */
  name?: string;
  /** 显示名称（必填） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 版本号（必填） */
  version?: string;
  /** 分类（必填） */
  category?: string;
  /** 组件提供者（必填，如 system/DBM/Tencent） */
  provider?: string;
  /** 组件类型（必填，如 mysql、redis） */
  componentType?: string;
  /** 图标URL（可选） */
  icon?: string;
  /** 输入Schema（必填） */
  inputSchema?: Record<string, any>;
  /** 输出Schema（必填） */
  outputSchema?: Record<string, any>;
  /** 生命周期定义（必填） */
  lifecycle?: LifecycleDefinition;
  /** 标签列表（可选） */
  tags?: string[];
  /** 元数据（可选） */
  metadata?: Record<string, any>;
  /** 组件类型依赖约束（可选） */
  componentTypeDependencies?: string[];
  /** 实例类型定义（新），key为instance_type名称（如managed/imported/derived） */
  instanceTypes?: Record<string, InstanceTypeDefinition>;
  /** 模板层级（可选）：resource/component/application */
  layer?: string;
  /** 子资源类型声明（可选） */
  subResourceTypes?: SubResourceTypeDefinition[];
  /** 策略契约声明（可选） */
  policyContracts?: PolicyContractDefinition[];
  /** 应用定义（仅 layer=application，可选） */
  application?: ApplicationDefinition;
}

/** 注册模板响应 */
export interface RegisterTemplateResponse {
  /** 注册的模板 */
  template?: ComponentTemplate;
}

/** 更新模板请求 */
export interface UpdateTemplateRequest {
  /** 模板ID（必填） */
  templateId?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 输入Schema（可选） */
  inputSchema?: Record<string, any>;
  /** 输出Schema（可选） */
  outputSchema?: Record<string, any>;
  /** 生命周期定义（可选） */
  lifecycle?: LifecycleDefinition;
  /** 标签列表（可选） */
  tags?: string[];
  /** 元数据（可选） */
  metadata?: Record<string, any>;
  /** 实例类型定义（新），key为instance_type名称（如managed/imported/derived） */
  instanceTypes?: Record<string, InstanceTypeDefinition>;
  /** 分类（可选，如 infrastructure/middleware/application） */
  category?: string;
  /** 模板层级（可选，空表示不修改） */
  layer?: string;
  /** 子资源类型声明（可选，空表示不修改） */
  subResourceTypes?: SubResourceTypeDefinition[];
  /** 策略契约声明（可选，空表示不修改） */
  policyContracts?: PolicyContractDefinition[];
  /** 应用定义（可选，空表示不修改） */
  application?: ApplicationDefinition;
}

/** 更新模板响应 */
export interface UpdateTemplateResponse {
  /** 更新后的模板 */
  template?: ComponentTemplate;
}

/** 获取模板请求 */
export interface GetTemplateRequest {
  /** 模板ID（必填） */
  templateId?: string;
}

/** 获取模板响应 */
export interface GetTemplateResponse {
  /** 模板信息 */
  template?: ComponentTemplate;
}

/** 查询模板列表请求 */
export interface ListTemplatesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 分类过滤（可选） */
  category?: string;
  /** 组件提供者过滤（可选） */
  provider?: string;
  /** 组件类型过滤（可选） */
  componentType?: string;
  /** 状态过滤（可选） */
  status?: string;
  /** 启用状态过滤（可选） */
  enabled?: boolean;
  /** 标签过滤（可选） */
  tags?: string[];
  /** 关键词搜索（可选，搜索name和description） */
  keyword?: string;
  /** 页码（默认1） */
  page?: number;
  /** 每页数量（默认20） */
  pageSize?: number;
}

/** 查询模板列表响应 */
export interface ListTemplatesResponse {
  /** 模板列表 */
  templates?: ComponentTemplate[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 设置模板启用状态请求 */
export interface SetTemplateEnabledRequest {
  /** 模板ID（必填） */
  templateId?: string;
  /** 是否启用（必填） */
  enabled?: boolean;
}

/** 设置模板状态请求 */
export interface SetTemplateStatusRequest {
  /** 模板ID（必填） */
  templateId?: string;
  /** 状态：draft/published/deprecated（必填） */
  status?: string;
}

/** 删除模板请求 */
export interface DeleteTemplateRequest {
  /** 模板ID（必填） */
  templateId?: string;
  /** 是否强制删除（默认false，有实例时不允许删除） */
  force?: boolean;
}

/** 创建实例请求。 主要用于在指定环境下创建组件；创建 space-scoped 组件（支持共享）请优先使用 CreateSpaceScopedComponent。 */
export interface CreateInstanceRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（可选，不填表示创建共享组件） */
  environmentId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 实例名称（必填） */
  name?: string;
  /** [已废弃] 实例级字段，请使用 name；传入忽略 */
  componentRef?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 输入配置（必填） */
  inputConfig?: Record<string, any>;
  /** 依赖列表（可选） */
  dependencies?: ComponentDependency[];
  /** 生命周期 Hook（可选） */
  hooks?: ComponentHookSpec[];
  /** 自定义属性（与 input 正交的平台侧元数据；字段缺失=不改，空对象=清空，非空=全量替换） */
  customAttributes?: Record<string, any>;
  /** 策略（可选，与 inputConfig 同级，按模板 policyContracts 声明） */
  policies?: Record<string, any>;
}

/** 创建实例响应 */
export interface CreateInstanceResponse {
  /** 创建的实例 */
  instance?: ComponentInstance;
  /** 关联的任务ID */
  taskId?: string;
}

/** 更新实例请求。 各字段的空值语义并不统一，勿从某一字段的行为推断其他字段： displayName/description 空串=不改，无法置空（proto3 标量不区分省略与空串）； inputConfig 缺失=不改，非缺失时按实例状态全量覆盖或按 Schema 合并，空对象不表示清空； dependencies 省略与 [] 同形，均=不改，清空依赖须改用 EnvironmentService.SaveCanvas； hooks 省略与 [] 同形，均=清空（与 dependencies 的取值相反）； customAttributes 缺失=不改，空对象=清空，非空=全量替换； policies 缺失=不改，空对象=清空全部策略，非空=全量替换； specVersion 为 0 时不做乐观锁校验，非 0 时须与实例当前版本一致。 */
export interface UpdateInstanceRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** [已废弃] 实例级字段，请使用 name；传入忽略 */
  componentRef?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 输入配置（可选） */
  inputConfig?: Record<string, any>;
  /** 依赖列表（可选） */
  dependencies?: ComponentDependency[];
  /** 最终生命周期 Hook 集合 */
  hooks?: ComponentHookSpec[];
  /** 自定义属性（与 input 正交的平台侧元数据；字段缺失=不改，空对象=清空，非空=全量替换） */
  customAttributes?: Record<string, any>;
  /** 策略（字段缺失=不改，空对象=清空，非空=全量替换） */
  policies?: Record<string, any>;
  /** 期望的草稿版本号（0 表示不校验） */
  specVersion?: number;
}

/** 放弃草稿请求 */
export interface DiscardDraftRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 期望的草稿版本号（0 表示不校验） */
  specVersion?: number;
}

/** 放弃草稿响应 */
export interface DiscardDraftResponse {
  /** 放弃草稿后的实例 */
  instance?: ComponentInstance;
}

/** 更新实例响应 */
export interface UpdateInstanceResponse {
  /** 更新后的实例 */
  instance?: ComponentInstance;
  /** 关联的任务ID */
  taskId?: string;
}

/** 获取实例请求 */
export interface GetInstanceRequest {
  /** 组件ID（必填） */
  componentId?: string;
}

/** 获取实例响应 */
export interface GetInstanceResponse {
  /** 实例信息 */
  instance?: ComponentInstance;
}

/** 查询实例列表请求。 主要用于查询指定环境下的组件列表；查询 space-scoped 组件请优先使用 ListSpaceScopedComponents。 */
export interface ListInstancesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（可选，不填表示查询所有） */
  environmentId?: string;
  /** 模板ID（可选） */
  templateId?: string;
  /** 分类过滤（可选） */
  category?: string;
  /** 组件类型过滤（可选） */
  componentType?: string;
  /** 组件提供者过滤（可选） */
  provider?: string;
  /** 状态过滤（可选） */
  status?: string;
  /** 健康状态过滤（可选） */
  healthStatus?: string;
  /** 实例类型过滤（可选） */
  instanceType?: string;
  /** 仅查询空间级组件（可选）；推荐改用 ListSpaceScopedComponents */
  spaceScopedOnly?: boolean;
  /** 关键词搜索（可选） */
  keyword?: string;
  /** 页码（默认1） */
  page?: number;
  /** 每页数量（默认20） */
  pageSize?: number;
}

/** 查询实例列表响应 */
export interface ListInstancesResponse {
  /** 实例列表 */
  instances?: ComponentInstance[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 删除实例请求 */
export interface DeleteInstanceRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 是否强制删除（默认false） */
  force?: boolean;
  /** 是否跳过清理动作（保留外部资源） */
  skipCleanup?: boolean;
}

/** 导入实例请求 */
export interface ImportInstanceRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（可选） */
  environmentId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 实例名称（必填） */
  name?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 额外的资源信息（必填） */
  externalInfo?: Record<string, any>;
  /** 输入配置（可选） */
  inputConfig?: Record<string, any>;
  /** 自定义属性（与 input 正交的平台侧元数据；字段缺失=不改，空对象=清空，非空=全量替换） */
  customAttributes?: Record<string, any>;
}

/** 导入实例响应 */
export interface ImportInstanceResponse {
  /** 导入的实例 */
  instance?: ComponentInstance;
}

/** 同步状态请求 */
export interface SyncInstanceStatusRequest {
  /** 组件ID（必填） */
  componentId?: string;
}

/** 同步状态响应 */
export interface SyncInstanceStatusResponse {
  /** 同步后的状态 */
  status?: string;
  /** 健康状态 */
  healthStatus?: string;
  /** 健康消息 */
  healthMessage?: string;
  /** 状态描述（失败时记录错误原因） */
  statusMessage?: string;
}

/** 健康检查请求 */
export interface HealthCheckRequest {
  /** 组件ID（必填） */
  componentId?: string;
}

/** 健康检查响应 */
export interface HealthCheckResponse {
  /** 健康状态 */
  healthStatus?: string;
  /** 健康消息 */
  healthMessage?: string;
  /** 检查时间 */
  checkedAt?: Date;
}

/** 批量健康检查请求 */
export interface BatchHealthCheckRequest {
  /** 组件ID列表（必填） */
  componentIds?: string[];
}

/** 批量健康检查响应 */
export interface BatchHealthCheckResponse {
  /** 检查结果列表 */
  results?: HealthCheckResult[];
}

/** 健康检查结果 */
export interface HealthCheckResult {
  /** 组件ID */
  componentId?: string;
  /** 健康状态 */
  healthStatus?: string;
  /** 健康消息 */
  healthMessage?: string;
  /** 检查时间 */
  checkedAt?: Date;
}

/** 更新输出值请求 */
export interface UpdateOutputValuesRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 输出值（必填） */
  outputValues?: Record<string, any>;
}

/** 获取输出值请求 */
export interface GetOutputValuesRequest {
  /** 组件ID（必填） */
  componentId?: string;
}

/** 获取输出值响应 */
export interface GetOutputValuesResponse {
  /** 输出值 */
  outputValues?: Record<string, any>;
}

/** 执行扩展操作请求 */
export interface ExecuteActionRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** Action名称（必填） */
  actionName?: string;
  /** 输入参数（按动作模板 inputSchema 校验；无 schema 时须为空） */
  inputParams?: Record<string, any>;
  /** 空间ID（必填），用于 component:operate 鉴权与组件归属校验 */
  spaceId?: string;
}

/** 执行扩展操作响应 */
export interface ExecuteActionResponse {
  /** 是否成功 */
  success?: boolean;
  /** 输出结果 */
  output?: Record<string, any>;
  /** 错误码 */
  errorCode?: string;
  /** 错误消息 */
  errorMessage?: string;
  /** 关联的任务ID */
  taskId?: string;
}

/** 查询可用操作请求 */
export interface ListAvailableActionsRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 空间ID（可选，传入时按空间鉴权并校验组件归属） */
  spaceId?: string;
}

/** 查询可用操作响应 */
export interface ListAvailableActionsResponse {
  /** 可用操作列表 */
  actions?: CustomAction[];
}

/** 创建空间级组件请求。 创建 space-scoped 组件（支持共享）时优先使用本接口，而非 CreateInstance。 */
export interface CreateSpaceScopedComponentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 实例名称（必填） */
  name?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 输入配置（必填） */
  inputConfig?: Record<string, any>;
  /** 生命周期 Hook（可选） */
  hooks?: ComponentHookSpec[];
  /** 策略（可选，按模板 policyContracts 声明；禁止引用环境内组件） */
  policies?: Record<string, any>;
  /** 自定义属性（可选，语义同 CreateInstanceRequest.customAttributes） */
  customAttributes?: Record<string, any>;
}

/** 创建空间级组件响应 */
export interface CreateSpaceScopedComponentResponse {
  /** 创建的空间级组件 */
  instance?: ComponentInstance;
  /** 关联的任务ID */
  taskId?: string;
}

/** 获取空间级组件请求 */
export interface GetSpaceScopedComponentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 组件ID（必填） */
  componentId?: string;
}

/** 获取空间级组件响应 */
export interface GetSpaceScopedComponentResponse {
  /** 空间级组件信息 */
  instance?: ComponentInstance;
}

/** 更新空间级组件请求 */
export interface UpdateSpaceScopedComponentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 组件ID（必填） */
  componentId?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 输入配置（可选） */
  inputConfig?: Record<string, any>;
  /** 最终生命周期 Hook 集合 */
  hooks?: ComponentHookSpec[];
  /** 策略（字段缺失=不改，空对象=清空，非空=全量替换；禁止引用环境内组件） */
  policies?: Record<string, any>;
  /** 自定义属性（字段缺失=不改，空对象=清空，非空=全量替换） */
  customAttributes?: Record<string, any>;
  /** 期望的草稿版本号（0 表示不校验） */
  specVersion?: number;
}

/** 更新空间级组件响应 */
export interface UpdateSpaceScopedComponentResponse {
  /** 更新后的空间级组件 */
  instance?: ComponentInstance;
  /** 关联的任务ID */
  taskId?: string;
}

/** 删除空间级组件请求 */
export interface DeleteSpaceScopedComponentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 组件ID（必填） */
  componentId?: string;
  /** 是否强制删除（默认false） */
  force?: boolean;
  /** 是否跳过清理动作（保留外部资源） */
  skipCleanup?: boolean;
}

/** 查询空间级组件列表请求。 查询 space-scoped 组件时优先使用本接口，而非 ListInstances。 */
export interface ListSpaceScopedComponentsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 组件类型过滤（可选） */
  componentType?: string;
  /** 关键词搜索（可选） */
  keyword?: string;
  /** 页码（默认1） */
  page?: number;
  /** 每页数量（默认20） */
  pageSize?: number;
  /** 状态过滤（可选）：creating/running/updating/stopped/failed/deleting/degraded */
  status?: string;
}

/** 部署空间级组件请求 */
export interface DeploySpaceScopedComponentRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 组件ID（必填） */
  componentId?: string;
}

/** 部署空间级组件响应 */
export interface DeploySpaceScopedComponentResponse {
  /** 空间级组件信息 */
  instance?: ComponentInstance;
  /** 关联的任务ID */
  taskId?: string;
}

/** 查询空间级组件列表响应 */
export interface ListSpaceScopedComponentsResponse {
  /** 空间级组件列表 */
  instances?: ComponentInstance[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 创建共享组件请求 */
export interface CreateSharedInstanceRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 模板ID（必填） */
  templateId?: string;
  /** 实例名称（必填） */
  name?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 输入配置（必填） */
  inputConfig?: Record<string, any>;
}

/** 创建共享组件响应 */
export interface CreateSharedInstanceResponse {
  /** 创建的共享组件 */
  instance?: ComponentInstance;
  /** 关联的任务ID */
  taskId?: string;
}

/** 引用共享组件请求 */
export interface ReferenceSharedInstanceRequest {
  /** 共享组件ID（必填） */
  componentId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
}

/** 取消引用共享组件请求 */
export interface UnreferenceSharedInstanceRequest {
  /** 共享组件ID（必填） */
  componentId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
}

/** 查询共享组件列表请求 */
export interface ListSharedInstancesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 组件类型过滤（可选） */
  componentType?: string;
  /** 关键词搜索（可选） */
  keyword?: string;
  /** 页码（默认1） */
  page?: number;
  /** 每页数量（默认20） */
  pageSize?: number;
}

/** 查询共享组件列表响应 */
export interface ListSharedInstancesResponse {
  /** 共享组件列表 */
  instances?: ComponentInstance[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 创建派生实例请求 */
export interface CreateDerivedInstanceRequest {
  /** 源共享组件ID（必填） */
  sourceComponentId?: string;
  /** 目标环境ID（必填） */
  environmentId?: string;
  /** 派生实例名称（必填） */
  name?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 派生配置/隔离参数（必填） */
  derivationConfig?: Record<string, any>;
}

/** 创建派生实例响应 */
export interface CreateDerivedInstanceResponse {
  /** 创建的派生实例 */
  instance?: ComponentInstance;
  /** 派生动作的任务ID */
  taskId?: string;
}

/** 更新派生配置请求 */
export interface UpdateDerivedConfigRequest {
  /** 派生实例组件ID（必填） */
  componentId?: string;
  /** 新的派生配置（必填） */
  derivationConfig?: Record<string, any>;
}

/** 更新派生配置响应 */
export interface UpdateDerivedConfigResponse {
  /** 更新后的派生实例 */
  instance?: ComponentInstance;
  /** 更新任务ID */
  taskId?: string;
}

/** 删除派生实例请求 */
export interface DeleteDerivedInstanceRequest {
  /** 派生实例组件ID（必填） */
  componentId?: string;
  /** 是否强制删除（忽略清理动作失败） */
  force?: boolean;
  /** 是否跳过清理动作（保留隔离资源） */
  skipCleanup?: boolean;
}

/** 查询派生实例列表请求 */
export interface ListDerivedInstancesRequest {
  /** 源共享组件ID（必填） */
  sourceComponentId?: string;
  /** 环境ID过滤（可选） */
  environmentId?: string;
  /** 状态过滤（可选） */
  status?: string;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 查询派生实例列表响应 */
export interface ListDerivedInstancesResponse {
  /** 派生实例列表 */
  instances?: ComponentInstance[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 查询可派生的共享组件请求 */
export interface ListDerivableComponentsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 分类过滤（可选） */
  category?: string;
  /** 组件类型过滤（可选） */
  componentType?: string;
  /** 页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 查询可派生的共享组件响应 */
export interface ListDerivableComponentsResponse {
  /** 可派生的共享组件列表 */
  instances?: ComponentInstance[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 创建沙箱实例 WebConsole 临时会话请求 */
export interface CreateConsoleSessionRequest {
  /** 空间ID（必填，路径参数） */
  spaceId?: string;
  /** 组件ID（必填，路径参数） */
  componentId?: string;
  /** 环境业务ID（可选，用于额外校验组件与环境归属一致性） */
  environmentId?: string;
  /** 沙箱实例名称（单实例组件可省略，多实例必填） */
  instanceName?: string;
}

/** 创建沙箱实例 WebConsole 临时会话响应 */
export interface CreateConsoleSessionResponse {
  /** 临时交互终端地址（短效，仅用于浏览器新标签页打开） */
  consoleUrl?: string;
  /** 临时链接换票有效期（秒） */
  expiresInSeconds?: number;
  /** 实际命中的实例名称 */
  instanceName?: string;
  /** 实际命中的实例 IP */
  instanceIp?: string;
}
