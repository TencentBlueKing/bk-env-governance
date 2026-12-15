/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */

import { describe, expect, it } from 'vitest';

import {
  hasNodeSubmissionChanges,
  mergeSubmittedFormConfig,
  resolveSubmittedCustomAttributes,
} from './configFormSubmit';

import type { DagNode, JSONSchema } from '../types';

const createExistingNode = (overrides: Partial<DagNode> = {}): DagNode => ({
  id: 'cmp-tcaplus',
  templateId: 'tpl-tcaplus',
  refName: 'tcaplus_zone',
  displayName: 'Tcaplus 游戏区',
  type: 'tcaplus',
  provider: 'system',
  instanceType: 'managed',
  config: {
    app_id: 407,
    bk_biz_id: 100148,
    create_tables: true,
    keep_data: false,
    oms_credential_id: '2',
    set_id: 21,
    zone_range: { min: 91001, max: 91020 },
  },
  position: { x: 0, y: 0 },
  size: { width: 200, height: 76 },
  status: 'running',
  topologyLevel: 0,
  metadata: {
    serverId: 'cmp-tcaplus',
    instanceName: 'tcaplus_zone',
    createCommitted: true,
  },
  ...overrides,
});

const tcaplusUpdateSchema: JSONSchema = {
  type: 'object',
  properties: {
    app_id: { type: 'integer' },
    bk_biz_id: { type: 'integer' },
    create_tables: { type: 'boolean' },
    keep_data: { type: 'boolean' },
    oms_credential_id: { type: 'string' },
    set_id: { type: 'integer' },
    instance_type: { type: 'string' },
    output_values: { type: 'object' },
  },
};

describe('configFormSubmit', () => {
  it('已部署存量组件未改任何参数时，保留非 updateSchema 字段且不注入 BkSchemaForm 默认空值', () => {
    const node = createExistingNode();
    // 模拟 BkSchemaForm 挂载后自动补全了 instance_type/output_values 默认空值
    const renderedByForm = {
      ...node.config,
      instance_type: '',
      output_values: {},
    };

    const merged = mergeSubmittedFormConfig({
      originalConfig: node.config,
      initialRenderedConfig: renderedByForm,
      submittedConfig: { ...renderedByForm },
      schema: tcaplusUpdateSchema,
      isNewNode: false,
    });

    expect(merged).toEqual(node.config);
    expect(merged.zone_range).toEqual({ min: 91001, max: 91020 });
    expect('instance_type' in merged).toBe(false);
    expect('output_values' in merged).toBe(false);
  });

  it('已部署存量组件仅修改单个字段时，只更新该字段并保留原创建期字段', () => {
    const node = createExistingNode();
    const renderedByForm = {
      ...node.config,
      instance_type: '',
      output_values: {},
    };

    const merged = mergeSubmittedFormConfig({
      originalConfig: node.config,
      initialRenderedConfig: renderedByForm,
      submittedConfig: {
        ...renderedByForm,
        keep_data: true,
      },
      schema: tcaplusUpdateSchema,
      isNewNode: false,
    });

    expect(merged.keep_data).toBe(true);
    expect(merged.zone_range).toEqual({ min: 91001, max: 91020 });
    expect('instance_type' in merged).toBe(false);
    expect('output_values' in merged).toBe(false);
  });

  it('已部署存量组件无 updateInputSchema 时完整保留原配置', () => {
    const node = createExistingNode();
    const merged = mergeSubmittedFormConfig({
      originalConfig: node.config,
      initialRenderedConfig: {},
      submittedConfig: {},
      schema: null,
      isNewNode: false,
    });

    expect(merged).toEqual(node.config);
  });

  it('新建节点按当前 schema 过滤提交字段', () => {
    const merged = mergeSubmittedFormConfig({
      originalConfig: {},
      initialRenderedConfig: {},
      submittedConfig: {
        app_id: 407,
        unknown_field: 'drop-me',
      },
      schema: tcaplusUpdateSchema,
      isNewNode: true,
    });

    expect(merged).toEqual({ app_id: 407 });
  });

  it('原节点未定义自定义属性且未添加属性行时保持 undefined，避免误发空对象清空', () => {
    expect(resolveSubmittedCustomAttributes(undefined, [])).toBeUndefined();
    expect(resolveSubmittedCustomAttributes(undefined, [{ name: '', value: '' }])).toBeUndefined();
  });

  it('原节点已有自定义属性被清空时返回空对象以保留显式清空语义', () => {
    expect(resolveSubmittedCustomAttributes({ owner: 'alice' }, [])).toEqual({});
  });

  it('原节点未定义自定义属性但用户新增了属性行时返回新对象', () => {
    expect(resolveSubmittedCustomAttributes(undefined, [{ name: 'env', value: 'stag' }])).toEqual({ env: 'stag' });
  });

  it('hasNodeSubmissionChanges 在无任何真实改动时返回 false，有改动时返回 true', () => {
    const node = createExistingNode();
    const baseParams = {
      originalNode: node,
      prevName: 'tcaplus_zone',
      nextName: 'tcaplus_zone',
      nextDisplayName: 'Tcaplus 游戏区',
      nextProvider: 'system',
      nextInstanceType: 'managed',
      nextTemplateId: 'tpl-tcaplus',
      nextConfig: { ...node.config },
      nextCustomAttributes: undefined,
      originalHooks: [],
      nextHooks: [],
    };

    expect(hasNodeSubmissionChanges(baseParams)).toBe(false);
    expect(hasNodeSubmissionChanges({ ...baseParams, nextDisplayName: '新展示名' })).toBe(true);
    expect(
      hasNodeSubmissionChanges({
        ...baseParams,
        nextConfig: { ...node.config, keep_data: true },
      }),
    ).toBe(true);
    expect(hasNodeSubmissionChanges({ ...baseParams, nextCustomAttributes: { owner: 'bob' } })).toBe(true);
  });

  it('新建 binary_app 节点在 image 模式下清理隐藏的空子对象与空 target', () => {
    const binaryAppSchema: JSONSchema = {
      type: 'object',
      required: ['carrier', 'package'],
      properties: {
        carrier: {
          type: 'object',
          required: ['type', 'name'],
          properties: {
            type: { type: 'string' },
            name: { type: 'string' },
          },
        },
        package: {
          type: 'object',
          required: ['source', 'version'],
          properties: {
            source: { type: 'string' },
            version: { type: 'string' },
            target: { type: 'string', pattern: '^/.*[^/]$' },
            bkrepo: {
              type: 'object',
              required: ['file_source_code', 'path'],
              properties: {
                file_source_code: { type: 'string' },
                path: { type: 'string' },
              },
            },
            host: {
              type: 'object',
              required: ['ip', 'path'],
              properties: {
                bk_cloud_id: { type: 'integer', default: 0 },
                ip: { type: 'string' },
                path: { type: 'string' },
              },
            },
            cfs: {
              type: 'object',
              required: ['ip', 'sub_folder'],
              properties: {
                ip: { type: 'string' },
                sub_folder: { type: 'string', default: '/' },
              },
            },
          },
        },
      },
    };

    const merged = mergeSubmittedFormConfig({
      originalConfig: {},
      initialRenderedConfig: {},
      submittedConfig: {
        carrier: { type: 'sandbox', name: 'audit_sandbox_01' },
        package: {
          source: 'image',
          version: '1.0.0',
          target: '',
          bkrepo: { file_source_code: '', path: '' },
          host: { bk_cloud_id: 0, ip: '', path: '' },
          cfs: { ip: '', sub_folder: '/' },
        },
      },
      schema: binaryAppSchema,
      isNewNode: true,
    });

    expect(merged).toEqual({
      carrier: { type: 'sandbox', name: 'audit_sandbox_01' },
      package: {
        source: 'image',
        version: '1.0.0',
      },
    });
  });
});
