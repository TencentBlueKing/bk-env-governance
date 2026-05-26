/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { describe, expect, it } from 'vitest';

import { resolveInputSchemaForConfigForm } from './configSchema';

import type { ComponentTemplate, InstanceTypeOption, JSONSchema } from '../types';

const createSchema = (fields: string[]): JSONSchema => ({
  type: 'object',
  properties: Object.fromEntries(fields.map(field => [field, { type: 'string' }])),
});

const template: ComponentTemplate = {
  inputSchema: createSchema(['fallback']),
  instanceTypes: [],
  category: '',
  defaultConfig: {},
  description: '',
  displayName: '',
  icon: '',
  id: '',
  inputs: [],
  name: '',
  outputs: [],
  type: '',
};

describe('configSchema', () => {
  it('只读查看已创建的托管实例时应展示创建参数，而不是 get 的 cluster_id', () => {
    const instanceTypeData: InstanceTypeOption = {
      key: 'managed',
      description: '',
      inputSchema: createSchema(['project_id', 'cluster_name', 'environment', 'region', 'vpc_id', 'version', 'nodes']),
      getInputSchema: createSchema(['cluster_id']),
      title: '',
    };

    const schema = resolveInputSchemaForConfigForm({
      activeTemplate: template,
      canUseCreate: false,
      instanceTypeData,
      isReadonly: true,
    });

    expect(Object.keys(schema?.properties || {})).toEqual([
      'project_id',
      'cluster_name',
      'environment',
      'region',
      'vpc_id',
      'version',
      'nodes',
    ]);
  });

  it('编辑已提交实例且不支持 update 时不展示可编辑参数', () => {
    const instanceTypeData: InstanceTypeOption = {
      key: 'managed',
      description: '',
      inputSchema: createSchema(['project_id']),
      getInputSchema: createSchema(['cluster_id']),
      title: '',
    };

    const schema = resolveInputSchemaForConfigForm({
      activeTemplate: template,
      canUseCreate: false,
      instanceTypeData,
      isReadonly: false,
    });

    expect(schema).toBeNull();
  });
});
