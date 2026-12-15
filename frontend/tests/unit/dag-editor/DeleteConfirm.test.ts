/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */

import { ref } from 'vue';

import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (k: string) => k }),
}));

vi.mock('@/i18n', () => ({
  default: { global: { t: (k: string) => k } },
}));

vi.mock('bkui-vue', () => ({
  Message: vi.fn(),
}));

import { createDagEditorContext, DAG_EDITOR_KEY } from '@/components/dag-editor/composables/context';
import DeleteConfirm from '@/components/dag-editor/editor/DeleteConfirm.vue';

import type { DagNode } from '@/components/dag-editor/types';

const createNode = (id: string, serverId?: string): DagNode => ({
  id,
  templateId: 'tpl-sandbox',
  refName: id,
  displayName: id,
  type: 'sandbox',
  config: {},
  position: { x: 0, y: 0 },
  size: { width: 200, height: 76 },
  status: serverId ? 'running' : 'pending',
  topologyLevel: 0,
  metadata: serverId ? { serverId, instanceName: id } : { instanceName: id },
});

describe('DeleteConfirm 清空画布回收站行为', () => {
  it('清空画布时应将已落库存量组件移入回收站，并直接移除未落库草稿节点', async () => {
    const ctx = createDagEditorContext(ref('space-1'), ref('env-1'), ref(false));
    const clearCells = vi.fn();
    ctx.graph.value = { clearCells } as never;

    const existingRunning = createNode('cmp-running', 'cmp-running');
    const existingFailed = { ...createNode('cmp-failed', 'cmp-failed'), status: 'failed' as const };
    const draftNew = createNode('draft-new');
    ctx.nodes.value = [existingRunning, existingFailed, draftNew];
    ctx.allNodes.value = [existingRunning, existingFailed, draftNew];

    const wrapper = mount(DeleteConfirm, {
      global: {
        provide: {
          [DAG_EDITOR_KEY as symbol]: ctx,
        },
        stubs: {
          'bk-dialog': {
            props: ['isShow', 'title'],
            emits: ['confirm', 'update:isShow'],
            template:
              '<div class="stub-dialog" :data-open="String(isShow)" :data-title="title"><slot /><button class="confirm-btn" @click="$emit(\'confirm\')">confirm</button></div>',
          },
        },
      },
    });

    ctx.emit('clear:request');
    await wrapper.vm.$nextTick();
    const clearDialog = wrapper.find('.stub-dialog[data-title="确认清空"]');
    expect(clearDialog.attributes('data-open')).toBe('true');
    await clearDialog.find('.confirm-btn').trigger('click');

    expect(clearCells).toHaveBeenCalledTimes(1);
    expect(ctx.nodes.value).toEqual([]);
    expect(ctx.edges.value).toEqual([]);
    expect(ctx.recycledNodes.value.map(n => n.id)).toEqual(['cmp-running', 'cmp-failed']);
    expect(ctx.allNodes.value.map(n => n.id)).toEqual(['cmp-running', 'cmp-failed']);
    expect(ctx.isDirty.value).toBe(true);
  });
});
