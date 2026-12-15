/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { type Component, defineComponent, h, markRaw, provide, shallowReactive, Teleport } from 'vue';

import { type Dom, NodeView } from '@antv/x6';
import { shapeMaps } from '@antv/x6-vue-shape';

interface MountedVueNodeEntry {
  component: Component;
  container: Element;
  graph: NodeView['graph'];
  mountKey: string;
  node: NodeView['cell'];
  version: number;
}

let mountSeq = 0;

/**
 * 按 Graph 实例（view.cid）隔离的响应式节点表。
 * 修复 @antv/x6-vue-shape 内置 getTeleport() 的两个缺陷：
 * 1. 内置 getTeleport() 是全局一次性单例，第二个 DagCanvas（如弹窗或切页后）调用会返回 null 导致节点空白；
 * 2. 内置 Fragment 渲染未设置 vnode key，删除后重建同 id 节点（如拓扑聚合组展开后再收起）时 Teleport 目标不会更新，导致节点消失。
 */
const graphEntriesMap = new Map<string, Record<string, MountedVueNodeEntry>>();

const getGraphEntries = (graphCid: string): Record<string, MountedVueNodeEntry> => {
  let entries = graphEntriesMap.get(graphCid);
  if (!entries) {
    entries = shallowReactive<Record<string, MountedVueNodeEntry>>({});
    graphEntriesMap.set(graphCid, entries);
  }
  return entries;
};

export const DAG_VUE_SHAPE_VIEW = 'dag-vue-shape-view';

let viewRegistered = false;

export function cleanupGraphVueNodes(graphCid?: string) {
  if (!graphCid) return;
  const entries = graphEntriesMap.get(graphCid);
  if (entries) {
    for (const key of Object.keys(entries)) delete entries[key];
    graphEntriesMap.delete(graphCid);
  }
}

export function ensureDagVueShapeViewRegistered() {
  if (viewRegistered) return;
  class DagVueShapeView extends NodeView {
    private mountedKey: null | string = null;

    static action = 'vue' as const;

    override confirmUpdate(flag: number) {
      const ret = super.confirmUpdate(flag);
      return this.handleAction(ret, DagVueShapeView.action, () => {
        this.renderVueComponent();
      });
    }

    getComponentContainer(): Element | null {
      return (this.selectors && (this.selectors.foContent as Element | undefined)) || null;
    }

    override onMouseDown(e: Dom.MouseDownEvent, x: number, y: number) {
      const target = e.target as HTMLElement | null;
      const tagName = target?.tagName?.toLowerCase();
      if (tagName === 'input') {
        const type = target?.getAttribute('type');
        if (type == null || ['text', 'password', 'number', 'email', 'search', 'tel', 'url'].includes(type)) {
          return;
        }
      }
      super.onMouseDown(e, x, y);
    }

    renderVueComponent() {
      this.unmountVueComponent();
      const root = this.getComponentContainer();
      const node = this.cell;
      const graph = this.graph;
      const shapeRecord = shapeMaps[node.shape];
      if (!root || !shapeRecord?.component) return;

      const graphCid = graph.view.cid;
      const entries = getGraphEntries(graphCid);
      const version = ++mountSeq;
      const itemId = `${this.cid}:${node.id}`;
      this.mountedKey = itemId;
      entries[itemId] = {
        mountKey: `${itemId}:${version}`,
        component: markRaw(shapeRecord.component),
        container: root,
        node,
        graph,
        version,
      };
    }

    override unmount() {
      this.unmountVueComponent();
      super.unmount();
      return this;
    }

    unmountVueComponent() {
      const graphCid = this.graph?.view?.cid;
      if (graphCid && this.mountedKey) {
        const entries = graphEntriesMap.get(graphCid);
        if (entries) delete entries[this.mountedKey];
      }
      this.mountedKey = null;
      // 严禁在此处同步执行 root.innerHTML = ''！
      // 原因：delete entries[key] 后，Vue 会在下一个微任务卸载 Teleport 及其锚点注释节点（anchor.nextSibling）；
      // 若此时提前同步清空了 foContent.innerHTML，Vue 的 Teleport.remove 在遍历锚点时 parentNode 已为 null，
      // 会直接抛出 TypeError: Cannot read properties of null (reading 'nextSibling')，中断整棵 DagVueTeleportHost
      // 的组件更新批次，导致同批次新展开/收起的其余所有节点全部停止挂载而消失！
    }
  }

  DagVueShapeView.config({
    bootstrap: [DagVueShapeView.action],
    actions: {
      component: DagVueShapeView.action,
    },
  });

  NodeView.registry.register(DAG_VUE_SHAPE_VIEW, DagVueShapeView, true);
  viewRegistered = true;
}

export const DagVueNodeHostItem = defineComponent({
  name: 'DagVueNodeHostItem',
  props: {
    entry: {
      type: Object as () => MountedVueNodeEntry,
      required: true,
    },
  },
  setup(props) {
    provide('getNode', () => props.entry.node);
    provide('getGraph', () => props.entry.graph);
    return () => {
      const { container, component, node, graph } = props.entry;
      return h(Teleport, { to: container }, [h(component, { node, graph })]);
    };
  },
});

export function useGraphVueEntries(graphCid: () => string) {
  return () => {
    const cid = graphCid();
    return cid ? Object.values(getGraphEntries(cid)) : [];
  };
}
