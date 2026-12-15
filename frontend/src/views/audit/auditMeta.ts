export interface AuditMetadataEntry {
  key: string;
  label: string;
  value: string;
}

export interface AuditOption {
  label: string;
  value: string;
}

/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 *
 * License for 蓝鲸智云PaaS平台 (BlueKing PaaS):
 *
 * ---------------------------------------------------
 * Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated
 * documentation files (the "Software"), to deal in the Software without restriction, including without limitation
 * the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and
 * to permit persons to whom the Software is furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in all copies or substantial portions of
 * the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO
 * THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF
 * CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
 * IN THE SOFTWARE.
 */
type Translator = (key: string) => string;

const ACTION_LABEL_KEYS: Record<string, string> = {
  create: '创建',
  update: '更新',
  delete: '删除',
  deploy: '部署',
  apply: '声明式变更',
  enable: '启用',
  disable: '禁用',
  add: '添加',
  remove: '移除',
  batch_add: '批量添加',
  batch_remove: '批量移除',
  clone: '克隆',
  archive: '归档',
  unarchive: '取消归档',
  stop: '停止',
  restart: '重启',
  destroy: '销毁',
  execute: '执行动作',
  update_quota: '更新配额',
  console_login: '终端登录',
  file_upload: '文件上传',
  file_download: '文件下载',
  file_preview: '文件预览',
  file_list: '文件浏览',
  file_checksum: '文件校验',
};

const ACTION_THEMES: Record<string, string> = {
  create: 'success',
  update: '',
  delete: 'danger',
  deploy: 'warning',
  apply: 'info',
  enable: 'success',
  disable: '',
  add: 'success',
  remove: 'danger',
  batch_add: 'success',
  batch_remove: 'danger',
  clone: '',
  archive: '',
  unarchive: 'info',
  stop: '',
  restart: 'warning',
  destroy: 'danger',
  execute: 'info',
  update_quota: '',
  console_login: 'warning',
  file_upload: 'warning',
  file_download: 'info',
  file_preview: '',
  file_list: '',
  file_checksum: '',
};

const RESOURCE_TYPE_LABEL_KEYS: Record<string, string> = {
  space: '空间',
  space_quota: '空间配额',
  environment: '环境',
  component: '组件',
  member: '成员',
  configset: '配置集',
  environment_numbering: '环境编号配置',
  environment_number_range: '环境号段',
};

const CATEGORY_LABEL_KEYS: Record<string, string> = {
  space: '空间',
  environment: '环境',
  component: '组件',
};

const RESULT_LABEL_KEYS: Record<string, string> = {
  success: '成功',
  failed: '失败',
  denied: '拒绝',
  started: '已开始',
};

const RESULT_THEMES: Record<string, string> = {
  success: 'success',
  failed: 'danger',
  denied: 'warning',
  started: 'info',
};

const TASK_STATUS_LABEL_KEYS: Record<string, string> = {
  success: '成功',
  failed: '失败',
  running: '执行中',
  pending: '排队中',
  paused: '已暂停',
  init: '未开始',
  cancelled: '已取消',
  canceled: '已取消',
  finished: '已完成',
  rolledback: '已回滚',
};

const TASK_STATUS_THEMES: Record<string, string> = {
  success: 'success',
  failed: 'danger',
  running: 'warning',
  pending: 'warning',
  paused: '',
  init: '',
  cancelled: '',
  canceled: '',
  finished: 'success',
  rolledback: '',
};

const METADATA_LABEL_KEYS: Record<string, string> = {
  instance_name: '实例名称',
  instance_ip: '实例 IP',
  bcs_request_id: 'BCS 请求 ID',
  path: '文件路径',
  overwrite: '覆盖写入',
  action: '动作名称',
  action_name: '动作名称',
};

export function formatMetadataEntries(
  metadata: Record<string, unknown> | undefined,
  t: Translator,
): AuditMetadataEntry[] {
  if (!metadata || typeof metadata !== 'object') return [];
  return Object.entries(metadata)
    .filter(([, val]) => val !== undefined && val !== null && val !== '')
    .map(([key, val]) => {
      const labelKey = METADATA_LABEL_KEYS[key];
      let formatted: string;
      if (typeof val === 'boolean') {
        formatted = val ? t('是') : t('否');
      } else if (typeof val === 'object') {
        formatted = JSON.stringify(val);
      } else {
        formatted = String(val);
      }
      return {
        key,
        label: labelKey ? t(labelKey) : key,
        value: formatted,
      };
    });
}

export function getAuditActionLabel(action: string | undefined, t: Translator): string {
  if (!action) return '-';
  const key = ACTION_LABEL_KEYS[action];
  return key ? t(key) : action;
}

export function getAuditActionOptions(t: Translator, isSpacePage: boolean): AuditOption[] {
  const keys = [
    'create',
    'update',
    'delete',
    'deploy',
    'apply',
    'console_login',
    'file_upload',
    'file_download',
    'file_preview',
    'file_list',
    'file_checksum',
    'execute',
    'enable',
    'disable',
    'add',
    'remove',
    'clone',
    'archive',
    'stop',
    'restart',
    'destroy',
  ];
  if (isSpacePage) {
    keys.push('batch_add', 'batch_remove', 'unarchive', 'update_quota');
  }
  return keys.map(value => ({
    value,
    label: getAuditActionLabel(value, t),
  }));
}

export function getAuditActionTheme(action?: string): string {
  return ACTION_THEMES[action || ''] ?? '';
}

export function getAuditCategoryLabel(category: string | undefined, t: Translator): string {
  if (!category) return '-';
  const key = CATEGORY_LABEL_KEYS[category];
  return key ? t(key) : category;
}

export function getAuditResourceTypeLabel(type: string | undefined, t: Translator): string {
  if (!type) return '-';
  const key = RESOURCE_TYPE_LABEL_KEYS[type];
  return key ? t(key) : type;
}

export function getAuditResourceTypeOptions(t: Translator, isSpacePage: boolean): AuditOption[] {
  const keys = isSpacePage
    ? [
        'space',
        'space_quota',
        'environment',
        'component',
        'member',
        'configset',
        'environment_numbering',
        'environment_number_range',
      ]
    : ['environment', 'component'];
  return keys.map(value => ({
    value,
    label: getAuditResourceTypeLabel(value, t),
  }));
}

export function getAuditResultLabel(result: string | undefined, t: Translator): string {
  if (!result) return '-';
  const key = RESULT_LABEL_KEYS[result];
  return key ? t(key) : result;
}

export function getAuditResultOptions(t: Translator): AuditOption[] {
  return ['success', 'failed', 'denied', 'started'].map(value => ({
    value,
    label: getAuditResultLabel(value, t),
  }));
}

export function getAuditResultTheme(result?: string): string {
  return RESULT_THEMES[result || ''] ?? '';
}

export function getAuditTaskStatusLabel(status: string | undefined, t: Translator): string {
  if (!status) return '-';
  const key = TASK_STATUS_LABEL_KEYS[status];
  return key ? t(key) : status;
}

export function getAuditTaskStatusTheme(status?: string): string {
  return TASK_STATUS_THEMES[status || ''] ?? '';
}

/**
 * 将日期选择器的截止日期补齐到当天 23:59:59.999，避免按日期筛选时漏掉截止日当天的数据。
 */
export function normalizeEndOfDay(date: Date): Date {
  const normalized = new Date(date.getTime());
  normalized.setHours(23, 59, 59, 999);
  return normalized;
}
