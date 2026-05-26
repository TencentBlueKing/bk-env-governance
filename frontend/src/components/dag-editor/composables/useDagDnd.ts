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

import { type Ref, ref } from 'vue';

import { type Node, Dnd, Snapline } from '@antv/x6';
import { Message } from 'bkui-vue';
import { useI18n } from 'vue-i18n';

import { DEFAULT_NODE_SHAPE, NODE_HEIGHT, NODE_WIDTH } from './helpers';

import type { ComponentTemplate, DagNode } from '../types';
import type { DagEditorContext } from './context';

/** Dnd 拖拽载荷：写入 X6 临时节点的 data 字段，用于 validateNode 中区分来源 */
export interface DndDragPayload {
  /** 区分拖拽来源类型 */
  _dndType: 'recycle' | 'template';
  /** 回收站节点数据（_dndType='recycle' 时有值） */
  _recycleNode?: DagNode;
  /** 组件模板数据（_dndType='template' 时有值） */
  _template?: ComponentTemplate;
}

/** useDagDnd composable 返回值 */
export interface UseDagDndReturn {
  /** 当前是否正在拖拽中（驱动画布边框高亮状态） */
  isDndDragging: Ref<boolean>;
  /** 清理资源 */
  dispose: () => void;
  /** 从回收站节点发起拖拽 */
  startDragRecycleNode: (node: DagNode, event: MouseEvent) => void;
  /** 从组件模板发起拖拽 */
  startDragTemplate: (template: ComponentTemplate, event: MouseEvent) => void;
}

interface UseDagDndOptions {
  addNode: (template: ComponentTemplate, position: { x: number; y: number }) => DagNode | null;
  restoreNode: (node: DagNode, position: { x: number; y: number }) => DagNode | null;
}

/**
 * 封装 X6 Dnd 拖拽插件 + Snapline 对齐线插件。
 *
 * 职责：
 * 1. 在 Graph 初始化后创建 Dnd 实例和 Snapline 实例
 * 2. 提供 startDragTemplate / startDragRecycleNode 方法供面板组件调用
 * 3. validateNode 回调中调用 dagNodes.addNode / restoreNode 完成节点创建
 * 4. 管理 isDndDragging 状态（驱动画布蓝色边框高亮）
 */
export function useDagDnd(ctx: DagEditorContext, options: UseDagDndOptions): UseDagDndReturn {
  const { t } = useI18n();

  const isDndDragging = ref(false);

  let dndInstance: Dnd | null = null;
  let snaplineInstance: null | Snapline = null;

  const graph = ctx.graph.value;
  if (!graph) {
    console.warn('[useDagDnd] Graph not initialized yet. Call after graph-ready.');
    return {
      isDndDragging,
      startDragTemplate: () => {},
      startDragRecycleNode: () => {},
      dispose: () => {},
    };
  }

  // ─── Snapline 插件 ───
  if (!ctx.isReadOnly.value) {
    snaplineInstance = new Snapline({ enabled: true, tolerance: 10 });
    graph.use(snaplineInstance);
  }

  // ─── Dnd 插件 ───
  dndInstance = new Dnd({
    target: graph,
    scaled: false,
    getDragNode: (node: Node) => node.clone(),
    getDropNode: (node: Node) => node.clone(),
    validateNode: (droppingNode: Node) => {
      isDndDragging.value = false;

      if (ctx.isReadOnly.value) return false;

      const data = droppingNode.getData<DndDragPayload>();
      if (!data?._dndType) return false;

      const position = droppingNode.getPosition();

      if (data._dndType === 'recycle' && data._recycleNode) {
        try {
          const restoredNode = options.restoreNode(data._recycleNode, position);
          if (restoredNode) ctx.emit('node:added', restoredNode);
        } catch {
          Message({ theme: 'error', message: t('解析组件数据失败') });
        }
      } else if (data._dndType === 'template' && data._template) {
        try {
          const newNode = options.addNode(data._template, position);
          if (newNode) ctx.emit('node:added', newNode);
        } catch {
          Message({ theme: 'error', message: t('解析组件模板失败') });
        }
      }

      // 返回 false：由 addNode / restoreNode 自行创建真实节点，丢弃 Dnd 的临时节点
      return false;
    },
  });

  /** 拖拽中途在画布外松开鼠标时，重置 isDndDragging */
  const onDocumentMouseUp = () => {
    if (isDndDragging.value) {
      isDndDragging.value = false;
    }
  };

  document.addEventListener('mouseup', onDocumentMouseUp);
  // ─── 拖拽启动方法 ───

  const startDragTemplate = (template: ComponentTemplate, event: MouseEvent) => {
    if (!dndInstance || !graph || ctx.isReadOnly.value) return;

    isDndDragging.value = true;

    const payload: DndDragPayload = { _dndType: 'template', _template: template };
    const node = graph.createNode({
      shape: DEFAULT_NODE_SHAPE,
      width: NODE_WIDTH,
      height: NODE_HEIGHT,
      data: {
        ...payload,
        displayName: template.displayName || template.name,
        type: template.type,
        templateId: template.id,
        templateData: template,
        metadata: { _readonly: true },
      },
    });

    dndInstance.start(node, event);
  };

  const startDragRecycleNode = (recycleNode: DagNode, event: MouseEvent) => {
    if (!dndInstance || !graph || ctx.isReadOnly.value) return;

    isDndDragging.value = true;

    const payload: DndDragPayload = { _dndType: 'recycle', _recycleNode: recycleNode };
    const node = graph.createNode({
      shape: DEFAULT_NODE_SHAPE,
      width: recycleNode.size?.width || NODE_WIDTH,
      height: recycleNode.size?.height || NODE_HEIGHT,
      data: {
        ...payload,
        ...recycleNode,
        metadata: { ...recycleNode.metadata, _readonly: true },
      },
    });

    dndInstance.start(node, event);
  };

  // ─── 清理 ───

  const dispose = () => {
    dndInstance = null;
    document.removeEventListener('mouseup', onDocumentMouseUp);
    if (snaplineInstance) {
      snaplineInstance.dispose();
      snaplineInstance = null;
    }
  };

  return {
    isDndDragging,
    startDragTemplate,
    startDragRecycleNode,
    dispose,
  };
}
