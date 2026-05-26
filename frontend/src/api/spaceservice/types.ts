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
}

/** 创建空间响应 */
export interface CreateSpaceResponse {
  /** 创建的空间信息 */
  space?: Space;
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
  /** 空间信息 */
  space?: Space;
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
}

/** 更新空间响应 */
export interface UpdateSpaceResponse {
  /** 更新后的空间信息 */
  space?: Space;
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
  /** 更新后的空间信息 */
  space?: Space;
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
  /** 更新后的空间信息 */
  space?: Space;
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
  /** 更新后的空间信息 */
  space?: Space;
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
