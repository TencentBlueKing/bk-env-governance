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

/** 依赖关系 */
export interface Dependency {
  /** 依赖的组件ID */
  componentId?: string;
  /** 组件引用名（用于渲染） */
  componentRef?: string;
  /** 是否必需依赖 */
  isRequired?: boolean;
  /** 曾设计为边级 output→input 映射（05-dependency-service / DAG FR-011）。
未落地：CanvasDependency 无此字段，转换层丢弃；真传值靠 input_config
的 {{ .ref.field }}。倾向删除（含 DependencyMapping / 相关 RPC），
避免与 input_config 模板双真相源。 */
  mappings?: DependencyMapping[];
}

/** 依赖映射（曾设计；未接入主路径）。倾向随 mappings 删除，勿当作现行 SSOT。 */
export interface DependencyMapping {
  /** 目标字段路径（下游 input） */
  targetField?: string;
  /** 源表达式（如 {{ .mysql.host }}） */
  sourceExpression?: string;
  /** 上游缺失时的默认值 */
  defaultValue?: any;
}

/** 依赖图节点 */
export interface DependencyGraphNode {
  /** 组件ID */
  componentId?: string;
  /** 组件名称 */
  componentName?: string;
  /** 组件类型 */
  componentType?: string;
  /** 组件状态 */
  status?: string;
  /** 依赖的组件ID列表 */
  dependencies?: string[];
  /** 被依赖的组件ID列表 */
  dependents?: string[];
  /** 在拓扑中的深度 */
  depth?: number;
}

/** 依赖图边 */
export interface DependencyGraphEdge {
  /** 源组件ID（被依赖方） */
  fromComponentId?: string;
  /** 目标组件ID（依赖方） */
  toComponentId?: string;
  /** 是否必需依赖 */
  isRequired?: boolean;
  /** 同 Dependency.mappings（倾向删除） */
  mappings?: DependencyMapping[];
}

/** 依赖图 */
export interface DependencyGraph {
  /** 环境ID */
  environmentId?: string;
  /** 节点列表 */
  nodes?: DependencyGraphNode[];
  /** 边列表 */
  edges?: DependencyGraphEdge[];
  /** 拓扑排序结果 */
  topologyOrder?: string[];
  /** 最大深度 */
  maxDepth?: number;
  /** 更新时间 */
  updatedAt?: Date;
}

/** 循环依赖 */
export interface CyclicDependency {
  /** 循环路径（组件ID列表） */
  cyclePath?: string[];
  /** 循环路径（组件名称列表） */
  cycleNames?: string[];
}

/** 校验错误 */
export interface ValidationError {
  /** 错误码 */
  code?: string;
  /** 错误消息 */
  message?: string;
  /** 相关组件ID */
  componentId?: string;
  /** 循环依赖信息（如有） */
  cyclicDependency?: CyclicDependency;
  /** 缺失依赖列表 */
  missingDependencies?: string[];
}

/** 拓扑层级 */
export interface TopologyLevel {
  /** 层级编号（从0开始） */
  level?: number;
  /** 该层级的组件ID列表 */
  componentIds?: string[];
}

/** 依赖链节点 */
export interface DependencyChainNode {
  /** 组件ID */
  componentId?: string;
  /** 组件名称 */
  componentName?: string;
  /** 组件类型 */
  componentType?: string;
  /** 组件状态 */
  status?: string;
  /** 健康状态 */
  healthStatus?: string;
  /** 深度 */
  depth?: number;
  /** 是否必需依赖 */
  isRequired?: boolean;
  /** 同 Dependency.mappings（倾向删除） */
  mappings?: DependencyMapping[];
}

/** 渲染警告 */
export interface RenderWarning {
  /** 字段路径 */
  field?: string;
  /** 表达式 */
  expression?: string;
  /** 警告消息 */
  message?: string;
}

/** 组件配置变更 */
export interface ComponentConfigDiff {
  /** 组件ID */
  componentId?: string;
  /** 字段路径 */
  field?: string;
  /** 旧值 */
  oldValue?: any;
  /** 新值 */
  newValue?: any;
}

/** 受影响组件 */
export interface AffectedComponent {
  /** 组件ID */
  componentId?: string;
  /** 组件名称 */
  componentName?: string;
  /** 受影响的字段列表 */
  affectedFields?: string[];
  /** 是否需要更新 */
  requiresUpdate?: boolean;
}

/** 构建依赖图请求 */
export interface BuildDependencyGraphRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 是否强制刷新缓存 */
  forceRefresh?: boolean;
}

/** 构建依赖图响应 */
export interface BuildDependencyGraphResponse {
  /** 依赖图 */
  graph?: DependencyGraph;
  /** 是否来自缓存 */
  fromCache?: boolean;
}

/** 校验依赖关系请求 */
export interface ValidateDependenciesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（可选，不填则校验空间级） */
  environmentId?: string;
  /** 组件ID（可选，不填则校验整个环境） */
  componentId?: string;
  /** 新增依赖（用于预校验） */
  newDependencies?: Dependency[];
}

/** 校验依赖关系响应 */
export interface ValidateDependenciesResponse {
  /** 是否有效 */
  isValid?: boolean;
  /** 错误列表 */
  errors?: ValidationError[];
  /** 校验记录ID */
  validationId?: string;
}

/** 检测循环依赖请求 */
export interface DetectCyclicDependenciesRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 源组件ID（可选，从该组件开始检测） */
  sourceComponentId?: string;
  /** 目标组件ID（可选，检测添加依赖后是否产生循环） */
  targetComponentId?: string;
}

/** 检测循环依赖响应 */
export interface DetectCyclicDependenciesResponse {
  /** 是否存在循环 */
  hasCycle?: boolean;
  /** 循环列表 */
  cycles?: CyclicDependency[];
}

/** 获取拓扑排序请求 */
export interface GetTopologyOrderRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 指定组件ID列表（可选，不填则返回全部） */
  componentIds?: string[];
  /** 是否包含指定组件的依赖 */
  includeDependencies?: boolean;
}

/** 获取拓扑排序响应 */
export interface GetTopologyOrderResponse {
  /** 拓扑排序结果（组件ID列表） */
  order?: string[];
  /** 分层结果（可并行执行的层级） */
  levels?: TopologyLevel[];
}

/** 获取逆向拓扑排序请求 */
export interface GetReverseTopologyOrderRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
  /** 指定组件ID列表（可选） */
  componentIds?: string[];
  /** 是否包含指定组件的被依赖组件 */
  includeDependents?: boolean;
}

/** 获取逆向拓扑排序响应 */
export interface GetReverseTopologyOrderResponse {
  /** 逆向拓扑排序结果 */
  order?: string[];
  /** 分层结果 */
  levels?: TopologyLevel[];
}

/** 获取上游依赖请求 */
export interface GetUpstreamDependenciesRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 最大深度（默认-1表示无限制） */
  maxDepth?: number;
  /** 是否包含可选依赖 */
  includeOptional?: boolean;
}

/** 获取上游依赖响应 */
export interface GetUpstreamDependenciesResponse {
  /** 依赖链 */
  chain?: DependencyChainNode[];
  /** 总依赖数量 */
  totalCount?: number;
}

/** 获取下游被依赖请求 */
export interface GetDownstreamDependentsRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 最大深度（默认-1表示无限制） */
  maxDepth?: number;
}

/** 获取下游被依赖响应 */
export interface GetDownstreamDependentsResponse {
  /** 被依赖链 */
  chain?: DependencyChainNode[];
  /** 总被依赖数量 */
  totalCount?: number;
}

/** 获取依赖关系详情请求 */
export interface GetDependencyDetailsRequest {
  /** 源组件ID（被依赖方） */
  fromComponentId?: string;
  /** 目标组件ID（依赖方） */
  toComponentId?: string;
}

/** 获取依赖关系详情响应 */
export interface GetDependencyDetailsResponse {
  /** 依赖关系是否存在 */
  exists?: boolean;
  /** 依赖详情 */
  dependency?: Dependency;
  /** 源组件输出值 */
  sourceOutputs?: Record<string, any>;
  /** 渲染后的值 */
  renderedValues?: Record<string, any>;
}

/** 渲染组件配置请求 */
export interface RenderComponentConfigRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 原始输入配置（必填） */
  inputConfig?: Record<string, any>;
  /** 是否跳过校验 */
  skipValidation?: boolean;
}

/** 渲染组件配置响应 */
export interface RenderComponentConfigResponse {
  /** 渲染后的配置 */
  renderedConfig?: Record<string, any>;
  /** 渲染警告列表 */
  warnings?: RenderWarning[];
  /** 是否有未解析的表达式 */
  hasUnresolved?: boolean;
  /** 未解析的表达式列表 */
  unresolvedExpressions?: string[];
}

/** 批量渲染组件配置请求 */
export interface BatchRenderComponentConfigsRequest {
  /** 渲染请求列表 */
  requests?: RenderComponentConfigRequest[];
}

/** 批量渲染组件配置响应 */
export interface BatchRenderComponentConfigsResponse {
  /** 渲染响应列表 */
  responses?: RenderComponentConfigResponse[];
}

/** 校验映射表达式请求 */
export interface ValidateMappingExpressionRequest {
  /** 表达式（必填） */
  expression?: string;
  /** 源组件ID（可选，用于校验输出字段是否存在） */
  sourceComponentId?: string;
}

/** 校验映射表达式响应 */
export interface ValidateMappingExpressionResponse {
  /** 是否有效 */
  isValid?: boolean;
  /** 错误消息 */
  errorMessage?: string;
  /** 引用的字段列表 */
  referencedFields?: string[];
}

/** 添加依赖请求 */
export interface AddDependencyRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 依赖声明（必填） */
  dependency?: Dependency;
  /** 是否跳过校验 */
  skipValidation?: boolean;
}

/** 移除依赖请求 */
export interface RemoveDependencyRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 依赖的组件ID（必填） */
  dependencyComponentId?: string;
}

/** 更新依赖映射请求（倾向随 mappings 删除） */
export interface UpdateDependencyMappingsRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 依赖的组件ID（必填） */
  dependencyComponentId?: string;
  /** 新映射配置（必填） */
  mappings?: DependencyMapping[];
}

/** 通知输出变更请求 */
export interface NotifyOutputChangeRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 旧输出值 */
  oldOutput?: Record<string, any>;
  /** 新输出值 */
  newOutput?: Record<string, any>;
  /** 变更的字段列表 */
  changedFields?: string[];
}

/** 通知输出变更响应 */
export interface NotifyOutputChangeResponse {
  /** 受影响组件数量 */
  affectedCount?: number;
  /** 受影响组件ID列表 */
  affectedComponentIds?: string[];
  /** 配置变更Diff */
  diffs?: ComponentConfigDiff[];
}

/** 获取受影响下游组件请求 */
export interface GetAffectedDownstreamComponentsRequest {
  /** 组件ID（必填） */
  componentId?: string;
  /** 变更的输出字段列表（可选） */
  changedOutputFields?: string[];
}

/** 获取受影响下游组件响应 */
export interface GetAffectedDownstreamComponentsResponse {
  /** 受影响组件列表 */
  components?: AffectedComponent[];
}

/** 刷新依赖图缓存请求 */
export interface RefreshDependencyGraphCacheRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 环境ID（必填） */
  environmentId?: string;
}

/** 清除依赖图缓存请求 */
export interface ClearDependencyGraphCacheRequest {
  /** 空间ID（可选，不填则清除所有） */
  spaceId?: string;
  /** 环境ID（可选） */
  environmentId?: string;
}
