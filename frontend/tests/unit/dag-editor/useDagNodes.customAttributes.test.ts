/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { ref } from 'vue';

import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { DagNode } from '@/components/dag-editor/types';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (value: string) => value }),
  createI18n: () => ({
    global: { t: (value: string) => value },
    install: () => {},
  }),
}));

vi.mock('@/i18n', () => ({
  default: { global: { t: (v: string) => v } },
}));

vi.mock('bkui-vue', () => ({
  Message: vi.fn(),
}));

vi.mock('@/api/environmentservice/api', () => ({
  SaveCanvas: vi.fn(),
}));

vi.mock('@/api/componentservice/api', () => ({
  ListInstances: vi.fn(async () => ({ instances: [], total: 0, page: 1, pageSize: 200 })),
  GetTemplate: vi.fn(async () => ({ template: null })),
  UpdateInstance: vi.fn(async () => ({ instance: null })),
}));

import { GetTemplate, ListInstances, UpdateInstance } from '@/api/componentservice/api';
import { createDagEditorContext } from '@/components/dag-editor/composables/context';
import { useDagNodes } from '@/components/dag-editor/composables/useDagNodes';
import { buildCanvasPayload, loadTopologyFromApi } from '@/components/dag-editor/composables/useDagTopology';

const createNode = (id: string, overrides: Partial<DagNode> = {}): DagNode => ({
  id,
  templateId: `${id}-tpl`,
  refName: id,
  displayName: id,
  type: 'mysql',
  config: { host: 'db.local' },
  position: { x: 0, y: 0 },
  size: { width: 200, height: 70 },
  status: 'unknown',
  topologyLevel: 0,
  ...overrides,
});

describe('自定义属性提交链路', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('ListInstances 返回的属性进入节点 metadata，且不用 {} 兜底缺失字段', async () => {
    const listResponse = {
      instances: [
        {
          componentId: 'comp-with-attrs',
          name: 'mysql-main',
          templateId: 'tpl-mysql',
          customAttributes: { 维护者: '张三', env: 'prod' },
        },
        {
          componentId: 'comp-omitted',
          name: 'redis-cache',
          templateId: 'tpl-redis',
        },
        {
          componentId: 'comp-empty',
          name: 'kafka',
          templateId: 'tpl-kafka',
          customAttributes: {},
        },
      ],
      total: 3,
      page: 1,
      pageSize: 200,
    };
    const templateResponse = { template: null };
    vi.mocked(ListInstances).mockResolvedValueOnce(listResponse as never);
    vi.mocked(GetTemplate).mockResolvedValue(templateResponse as never);

    const result = await loadTopologyFromApi('space-1', 'env-1');
    const byId = new Map(result.allNodes.map(node => [node.id, node]));

    expect(byId.get('comp-with-attrs')?.metadata?.customAttributes).toEqual({ 维护者: '张三', env: 'prod' });
    expect(byId.get('comp-omitted')?.metadata?.customAttributes).toBeUndefined();
    expect(byId.get('comp-empty')?.metadata?.customAttributes).toEqual({});
  });

  it('已落库节点保存时 UpdateInstance 携带属性', async () => {
    const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false));
    const node = createNode('comp-1', {
      metadata: { serverId: 'comp-1', customAttributes: { owner: 'team-a' } },
    });
    ctx.nodes.value = [node];
    ctx.allNodes.value = [node];

    const dagNodes = useDagNodes(ctx);
    await dagNodes.updateNode('comp-1', {
      displayName: 'MySQL',
      customAttributes: { owner: 'team-a', env: 'prod' },
    });

    expect(UpdateInstance).toHaveBeenCalledTimes(1);
    expect(vi.mocked(UpdateInstance).mock.calls[0][0]).toMatchObject({
      componentId: 'comp-1',
      customAttributes: { owner: 'team-a', env: 'prod' },
    });
  });

  it('未落库节点属性只进本地草稿，SaveCanvas 载荷携带该对象', async () => {
    const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false));
    const draft = createNode('draft-1', { metadata: {} });
    ctx.nodes.value = [draft];
    ctx.allNodes.value = [draft];

    const dagNodes = useDagNodes(ctx);
    await dagNodes.updateNode('draft-1', {
      customAttributes: { owner: 'draft' },
    });

    expect(UpdateInstance).not.toHaveBeenCalled();
    expect(ctx.nodes.value[0].metadata?.customAttributes).toEqual({ owner: 'draft' });

    const [payload] = buildCanvasPayload(ctx.nodes.value, []);
    expect(payload.customAttributes).toEqual({ owner: 'draft' });
  });

  it('属性未被编辑时提交省略字段而非发空对象（含未打开过属性区块的节点）', () => {
    const neverOpened = createNode('comp-untouched', {
      metadata: { serverId: 'comp-untouched' },
    });
    const edited = createNode('comp-edited', {
      metadata: { serverId: 'comp-edited', customAttributes: { k: 'v' } },
    });
    const cleared = createNode('comp-cleared', {
      metadata: { serverId: 'comp-cleared', customAttributes: {} },
    });

    const payload = buildCanvasPayload([neverOpened, edited, cleared], []);
    const byId = new Map(payload.map(item => [item.componentId, item]));

    expect('customAttributes' in (byId.get('comp-untouched') || {})).toBe(false);
    expect(byId.get('comp-edited')?.customAttributes).toEqual({ k: 'v' });
    expect('customAttributes' in (byId.get('comp-cleared') || {})).toBe(true);
    expect(byId.get('comp-cleared')?.customAttributes).toEqual({});
  });

  it('已落库但未编辑属性时 UpdateInstance 不发 customAttributes', async () => {
    const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false));
    const node = createNode('comp-2', {
      metadata: { serverId: 'comp-2' },
    });
    ctx.nodes.value = [node];
    ctx.allNodes.value = [node];

    const dagNodes = useDagNodes(ctx);
    await dagNodes.updateNode('comp-2', { displayName: 'Redis' });

    expect(UpdateInstance).toHaveBeenCalledTimes(1);
    expect(vi.mocked(UpdateInstance).mock.calls[0][0]).not.toHaveProperty('customAttributes');
  });
});
