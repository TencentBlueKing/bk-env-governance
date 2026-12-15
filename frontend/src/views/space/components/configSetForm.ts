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
/** 配置集表单与引用表达式的纯函数（与后端 pkg/configsetref 约束保持一致）。 */

export const CONFIG_SET_NAME_PATTERN = /^[a-z0-9]([a-z0-9-]{0,126}[a-z0-9])?$/;
export const CONFIG_SET_FILE_NAME_PATTERN = /^[A-Za-z0-9._-]{1,128}$/;
export const MAX_CONFIG_SET_FILES = 64;
export const MAX_CONFIG_SET_FILE_BYTES = 512 * 1024;
export const MAX_CONFIG_SET_BYTES = 2 * 1024 * 1024;
export const MAX_CONFIG_SET_GROUP_LENGTH = 64;

export interface ConfigSetFileDraft {
  content: string;
  description?: string;
  group?: string;
  name: string;
}

export interface ConfigSetFileGroupItem {
  file: ConfigSetFileDraft;
  index: number;
}

export interface ConfigSetFileGroupSection {
  items: ConfigSetFileGroupItem[];
  /** 分组 key，未分组为 '' */
  key: string;
  /** 分组展示标题 */
  label: string;
}

/** 生成配置集文件引用表达式：{{ configSetFile "<配置集名>/<文件名>" }} */
export const configSetFileExpression = (configSet: string, file: string) =>
  `{{ configSetFile "${configSet}/${file}" }}`;

/** 提取配置集内所有已使用的非空分组名称（保持首次出现顺序） */
export const collectConfigSetGroups = (files: ConfigSetFileDraft[], extraGroups: string[] = []): string[] => {
  const seen = new Set<string>();
  const result: string[] = [];
  const pushGroup = (raw?: string) => {
    const trimmed = raw?.trim() || '';
    if (!trimmed || seen.has(trimmed)) return;
    seen.add(trimmed);
    result.push(trimmed);
  };
  files.forEach(file => pushGroup(file.group));
  extraGroups.forEach(group => pushGroup(group));
  return result;
};

/** 按分组聚合配置集文件列表，未设置分组的文件归入末尾「未分组」分组 */
export const groupConfigSetFiles = (
  files: ConfigSetFileDraft[],
  ungroupedLabel = '未分组',
  extraGroups: string[] = [],
): ConfigSetFileGroupSection[] => {
  const namedGroups = collectConfigSetGroups(files, extraGroups);
  const groupMap = new Map<string, ConfigSetFileGroupItem[]>();
  namedGroups.forEach(group => groupMap.set(group, []));
  const ungroupedItems: ConfigSetFileGroupItem[] = [];

  files.forEach((file, index) => {
    const group = file.group?.trim() || '';
    if (!group) {
      ungroupedItems.push({ file, index });
      return;
    }
    groupMap.get(group)?.push({ file, index });
  });

  const sections: ConfigSetFileGroupSection[] = namedGroups.map(group => ({
    key: group,
    label: group,
    items: groupMap.get(group) || [],
  }));

  if (ungroupedItems.length > 0 || sections.length === 0) {
    sections.push({
      key: '',
      label: ungroupedLabel,
      items: ungroupedItems,
    });
  }

  return sections;
};

const utf8Bytes = (value: string) => new TextEncoder().encode(value).length;

/**
 * 校验配置集文件列表，返回第一条错误信息（键为 i18n 文案，参数用于插值）；通过时返回 null。
 */
export const validateConfigSetFiles = (
  files: ConfigSetFileDraft[],
): null | { key: string; params?: Record<string, number | string> } => {
  if (!files.length) return { key: '配置集至少包含一个文件' };
  if (files.length > MAX_CONFIG_SET_FILES)
    return { key: '配置集最多包含 {max} 个文件', params: { max: MAX_CONFIG_SET_FILES } };
  const seen = new Set<string>();
  let total = 0;
  for (const file of files) {
    if (!CONFIG_SET_FILE_NAME_PATTERN.test(file.name)) {
      return { key: '文件名 {name} 不合法，仅支持字母、数字、点、下划线与中划线', params: { name: file.name || '-' } };
    }
    if (seen.has(file.name)) return { key: '文件名 {name} 重复', params: { name: file.name } };
    seen.add(file.name);
    const group = file.group?.trim() || '';
    if (Array.from(group).length > MAX_CONFIG_SET_GROUP_LENGTH) {
      return {
        key: '文件 {name} 分组名称超过 {max} 个字符',
        params: { name: file.name, max: MAX_CONFIG_SET_GROUP_LENGTH },
      };
    }
    if (file.content.includes('\u0000')) return { key: '文件 {name} 不能包含空字节', params: { name: file.name } };
    if (/\{\{[^}]*\bconfigSetFile\b/.test(file.content)) {
      return { key: '文件 {name} 正文不能使用 configSetFile（不支持嵌套引用）', params: { name: file.name } };
    }
    const size = utf8Bytes(file.content);
    if (size > MAX_CONFIG_SET_FILE_BYTES) {
      return { key: '文件 {name} 超过 512 KiB', params: { name: file.name } };
    }
    total += size;
  }
  if (total > MAX_CONFIG_SET_BYTES) return { key: '配置集总大小超过 2 MiB' };
  return null;
};

/** 格式化字节数 */
export const formatBytes = (bytes?: number) => {
  const value = bytes ?? 0;
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KiB`;
  return `${(value / 1024 / 1024).toFixed(2)} MiB`;
};
