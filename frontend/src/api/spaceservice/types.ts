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

/** 空间信息 */
export interface Space {
  /** 数据库ID */
  id?: string;
  /** 业务ID（space-{uuid}格式） */
  spaceId?: string;
  /** 空间名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 状态: active/disabled */
  status?: string;
  /** 所有者 */
  owner?: string;
  /** 配额配置 */
  quota?: SpaceQuota;
  /** 统计信息 */
  statistics?: SpaceStatistics;
  /** 标签 */
  labels?: Record<string, string>;
  /** 创建者 */
  createdBy?: string;
  /** 更新者 */
  updatedBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
  /** CMDB 业务 ID */
  bkBizId?: number;
}

/** 空间详情 */
export interface SpaceDetail {
  /** 数据库ID */
  id?: string;
  /** 业务ID（space-{uuid}格式） */
  spaceId?: string;
  /** 空间名称 */
  name?: string;
  /** 显示名称 */
  displayName?: string;
  /** 描述 */
  description?: string;
  /** 状态: active/disabled */
  status?: string;
  /** 所有者 */
  owner?: string;
  /** 配额配置 */
  quota?: SpaceQuota;
  /** 统计信息 */
  statistics?: SpaceStatistics;
  /** 标签 */
  labels?: Record<string, string>;
  /** 创建者 */
  createdBy?: string;
  /** 更新者 */
  updatedBy?: string;
  /** 创建时间 */
  createdAt?: Date;
  /** 更新时间 */
  updatedAt?: Date;
  /** CMDB 业务 ID */
  bkBizId?: number;
  /** 已关联 BCS 容器项目英文标识，按关联时间升序；未关联为空。产品 UI 暂时一条 */
  bcsProjectCodes?: string[];
}

/** 空间配额 */
export interface SpaceQuota {
  /** 最大环境数量 */
  maxEnvironments?: number;
  /** 最大组件数量 */
  maxComponents?: number;
  /** 最大成员数量 */
  maxMembers?: number;
}

/** 空间统计 */
export interface SpaceStatistics {
  /** 环境数量 */
  environmentCount?: number;
  /** 组件数量 */
  componentCount?: number;
  /** 成员数量 */
  memberCount?: number;
}

/** 创建空间请求 */
export interface CreateSpaceRequest {
  /** 空间名称（必填，唯一） */
  name?: string;
  /** 显示名称（必填） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 所有者（可选，后端自动设置为当前用户） */
  owner?: string;
  /** 配额配置（可选，使用默认值） */
  quota?: SpaceQuota;
  /** 标签（可选） */
  labels?: Record<string, string>;
  /** CMDB 业务 ID（创建必填，必须大于 0） */
  bkBizId?: number;
  /** 可选；省略即不指定 BCS */
  bcsProject?: CreateSpaceBcsProject;
  /** 空间管理员用户名；调用方传入（前端预填创建者），服务端按列表写入 */
  managers?: string[];
}

/** 创建空间响应 */
export interface CreateSpaceResponse {
  /** 创建的空间详情 */
  space?: SpaceDetail;
}

/** 获取空间请求 */
export interface GetSpaceRequest {
  /** 空间ID（二选一） */
  spaceId?: string;
  /** 空间名称（二选一） */
  spaceName?: string;
}

/** 获取空间响应 */
export interface GetSpaceResponse {
  /** 空间详情 */
  space?: SpaceDetail;
}

/** 更新空间请求 */
export interface UpdateSpaceRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 显示名称（可选） */
  displayName?: string;
  /** 描述（可选） */
  description?: string;
  /** 所有者（可选） */
  owner?: string;
  /** 标签（可选） */
  labels?: Record<string, string>;
  /** CMDB 业务 ID（可选，<= 0 时跳过更新，大于 0 时更新并校验权限） */
  bkBizId?: number;
  /** 补绑或更换 BCS 容器项目（可选；省略时保持原关联不变） */
  bcsProject?: CreateSpaceBcsProject;
}

/** 更新空间响应 */
export interface UpdateSpaceResponse {
  /** 更新后的空间详情 */
  space?: SpaceDetail;
}

/** 删除空间请求 */
export interface DeleteSpaceRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 是否强制删除（忽略级联检查） */
  force?: boolean;
}

/** 查询空间列表请求 */
export interface ListSpacesRequest {
  /** 状态过滤（可选） */
  status?: string;
  /** 所有者过滤（可选） */
  owner?: string;
  /** 标签过滤（可选） */
  labels?: Record<string, string>;
  /** 关键字搜索（名称/描述） */
  keyword?: string;
  /** 页码，从1开始 */
  page?: number;
  /** 每页数量，默认20 */
  pageSize?: number;
  /** 排序字段：created_at/updated_at/name */
  sortBy?: string;
  /** 排序方向：asc/desc */
  sortOrder?: string;
  /** CMDB 业务 ID 过滤（可选） */
  bkBizId?: number;
  /** 空间名称等值过滤 */
  name?: string;
}

/** 查询空间列表响应 */
export interface ListSpacesResponse {
  /** 空间列表 */
  spaces?: Space[];
  /** 总数 */
  total?: number;
  /** 当前页码 */
  page?: number;
  /** 每页数量 */
  pageSize?: number;
}

/** 启用空间请求 */
export interface EnableSpaceRequest {
  /** 空间ID（必填） */
  spaceId?: string;
}

/** 启用空间响应 */
export interface EnableSpaceResponse {
  /** 更新后的空间详情 */
  space?: SpaceDetail;
}

/** 禁用空间请求 */
export interface DisableSpaceRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 是否级联禁用环境，默认true */
  cascade?: boolean;
}

/** 禁用空间响应 */
export interface DisableSpaceResponse {
  /** 更新后的空间详情 */
  space?: SpaceDetail;
  /** 受影响的环境数量 */
  affectedEnvironments?: number;
}

/** 更新空间配额请求 */
export interface UpdateSpaceQuotaRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 新的配额配置（必填） */
  quota?: SpaceQuota;
}

/** 更新空间配额响应 */
export interface UpdateSpaceQuotaResponse {
  /** 更新后的空间详情 */
  space?: SpaceDetail;
}

/** 获取空间统计请求 */
export interface GetSpaceStatisticsRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 是否强制刷新统计 */
  refresh?: boolean;
}

/** 获取空间统计响应 */
export interface GetSpaceStatisticsResponse {
  /** 空间ID */
  spaceId?: string;
  /** 统计信息 */
  statistics?: SpaceStatistics;
  /** 统计刷新时间 */
  refreshedAt?: Date;
}

/** 校验空间配额请求 */
export interface CheckSpaceQuotaRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 资源类型：environment/component/member */
  resourceType?: string;
  /** 增量数量 */
  increment?: number;
}

/** 校验空间配额响应 */
export interface CheckSpaceQuotaResponse {
  /** 是否允许 */
  allowed?: boolean;
  /** 当前使用量 */
  current?: number;
  /** 配额上限 */
  limit?: number;
  /** 剩余配额 */
  remaining?: number;
}

/** BCS 容器项目（授权列表项） */
export interface BcsProject {
  /** BCS 项目 ID */
  projectId?: string;
  /** 项目英文标识 */
  projectCode?: string;
  /** 项目展示名 */
  projectName?: string;
}

/** 创建空间时的 BCS 容器项目来源。省略整段即不指定。 */
export interface CreateSpaceBcsProject {
  /** bind=绑定已有；create=新建 */
  sourceType?: string;
  /** 项目英文标识 */
  projectCode?: string;
  /** 可选展示名；绑定时服务端以授权列表快照为准 */
  projectName?: string;
}

/** 列出当前用户在指定业务下有权限的 BCS 项目请求 */
export interface ListAuthorizedBcsProjectsRequest {
  /** CC 业务 ID（必填，必须大于 0） */
  bkBizId?: number;
  /** 可选：按项目英文标识精确查询（直连 GetProject，避免全量列表超限） */
  projectCode?: string;
}

/** 列出当前用户在指定业务下有权限的 BCS 项目响应 */
export interface ListAuthorizedBcsProjectsResponse {
  projects?: BcsProject[];
}

/** 搜索蓝鲸 CC 业务请求 */
export interface SearchBkccBusinessesRequest {
  /** 业务名称关键字，按 bk_biz_name 模糊匹配 */
  keyword?: string;
  /** 业务 ID 精确过滤（可选） */
  bkBizId?: number;
}

/** 蓝鲸 CC 业务信息 */
export interface BkccBusiness {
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
  /** 二级业务 ID（腾讯 CC bs2_name_id）；无值则为空字符串 */
  level2BizId?: string;
}

/** 搜索蓝鲸 CC 业务响应 */
export interface SearchBkccBusinessesResponse {
  /** 业务列表 */
  businesses?: BkccBusiness[];
  /** 总数 */
  count?: number;
}

/** 空间环境编号配置 */
export interface SpaceNumberingConfig {
  /** 空间业务ID */
  space_id?: string;
  /** 是否开启编号分配 */
  enabled?: boolean;
  /** 单环境最大可申请编号数量（默认 32，平台硬上限 32） */
  max_count?: number;
  /** 外部系统范围说明（如 Tcaplus App、北极星命名空间） */
  external_scope?: string;
  /** 最后更新人 */
  updated_by?: string;
  /** 最后更新时间 */
  updated_at?: Date;
  /** 当前用户是否为平台管理员（是否有权编辑） */
  can_manage?: boolean;
  /** 环境销毁后编号回收冷却时间（秒，默认 600；0 表示立即可复用） */
  cooldown_seconds?: number;
}

/** 空间专用环境号段 */
export interface SpaceNumberRange {
  /** 号段业务ID */
  range_id?: string;
  /** 空间业务ID */
  space_id?: string;
  /** 起始编号（含） */
  start_number?: number;
  /** 结束编号（含，最大 2147483647） */
  end_number?: number;
  /** 是否启用 */
  enabled?: boolean;
  /** 号段冲突核对说明（记录与外部系统可用范围的核对结果） */
  verification_note?: string;
  /** 号段总容量 */
  total_count?: number;
  /** 当前活跃已分配数量 */
  allocated_count?: number;
  /** 当前立即可用数量 */
  remaining_count?: number;
  /** 创建人 */
  created_by?: string;
  /** 更新人 */
  updated_by?: string;
  /** 创建时间 */
  created_at?: Date;
  /** 更新时间 */
  updated_at?: Date;
  /** 当前处于回收冷却期的数量 */
  cooling_count?: number;
  /** 本号段当前最大可用连续长度 */
  max_contiguous_available?: number;
}

/** 空间号段容量汇总 */
export interface SpaceNumberingSummary {
  /** 全部号段总容量 */
  total_count?: number;
  /** 当前活跃已分配数量 */
  allocated_count?: number;
  /** 启用号段立即可用总量 */
  remaining_count?: number;
  /** 当前空间最大可用连续长度 */
  max_contiguous_available?: number;
  /** 当前处于回收冷却期的总量 */
  cooling_count?: number;
}

/** 查询空间编号配置请求 */
export interface GetSpaceNumberingRequest {
  /** 空间ID（必填） */
  spaceId?: string;
}

/** 查询空间编号配置响应 */
export interface GetSpaceNumberingResponse {
  /** 空间编号配置 */
  config?: SpaceNumberingConfig;
  /** 已登记号段列表（按 start_number 升序） */
  ranges?: SpaceNumberRange[];
  /** 容量汇总 */
  summary?: SpaceNumberingSummary;
}

/** 更新空间编号配置请求 */
export interface UpdateSpaceNumberingRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 编号开关状态 */
  enabled?: boolean;
  /** 单环境最大可申请编号数量（1~32，传 0 默认 32） */
  max_count?: number;
  /** 外部系统范围说明 */
  external_scope?: string;
  /** 回收冷却时间（秒，0~604800；不传保留原值，首次默认 600） */
  cooldown_seconds?: number;
}

/** 更新空间编号配置响应 */
export interface UpdateSpaceNumberingResponse {
  /** 更新后的空间编号配置 */
  config?: SpaceNumberingConfig;
}

/** 追加空间专用号段请求 */
export interface CreateSpaceNumberRangeRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 起始编号（>= 1） */
  start_number?: number;
  /** 结束编号（>= start_number 且 <= 2147483647） */
  end_number?: number;
  /** 号段冲突核对说明（记录与外部系统可用范围的核对结果） */
  verification_note?: string;
}

/** 追加空间专用号段响应 */
export interface CreateSpaceNumberRangeResponse {
  /** 新建号段详情 */
  range?: SpaceNumberRange;
  /** 更新后的空间容量汇总 */
  summary?: SpaceNumberingSummary;
}

/** 暂停/恢复空间号段请求 */
export interface UpdateSpaceNumberRangeRequest {
  /** 空间ID（必填） */
  spaceId?: string;
  /** 号段ID（必填） */
  rangeId?: string;
  /** 是否启用 */
  enabled?: boolean;
}

/** 暂停/恢复空间号段响应 */
export interface UpdateSpaceNumberRangeResponse {
  /** 更新后的号段详情 */
  range?: SpaceNumberRange;
  /** 更新后的空间容量汇总 */
  summary?: SpaceNumberingSummary;
}
