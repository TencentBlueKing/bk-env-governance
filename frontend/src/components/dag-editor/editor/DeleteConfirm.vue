<template>
  <bk-dialog
    v-model:is-show="deleteVisible"
    theme="danger"
    :title="t('确认删除')"
    @confirm="confirmDelete"
  >
    <template v-if="deleteTarget.type === 'edge'">
      <p>{{ t('确认删除该连线吗？') }}</p>
    </template>
    <template v-else>
      <p
        v-if="deleteImpactEdges > 0"
        class="text-warning"
      >
        {{ t('删除该组件将同时删除 {n} 条关联连线', { n: deleteImpactEdges }) }}
      </p>
      <p v-else>{{ t('确认删除该组件吗？') }}</p>
    </template>
  </bk-dialog>

  <bk-dialog
    v-model:is-show="clearVisible"
    theme="danger"
    :title="t('确认清空')"
    @confirm="confirmClear"
  >
    <p
      v-if="clearImpactNodes > 0"
      class="text-warning"
    >
      {{
        t('将清空 {nodes} 个组件和 {edges} 条连线。', {
          nodes: clearImpactNodes,
          edges: clearImpactEdges,
        })
      }}
    </p>
    <p v-else>{{ t('当前画布为空，无需清空。') }}</p>
  </bk-dialog>

  <bk-dialog
    v-model:is-show="conflictVisible"
    :title="t('版本冲突')"
    @confirm="conflictVisible = false"
  >
    <p>{{ t('环境已被他人修改，请刷新后重试') }}</p>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, ref } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { useDagEditor } from '../composables/context';
  import { hasServerId } from '../composables/helpers';
  import { useDagEdges } from '../composables/useDagEdges';
  import { useDagNodes } from '../composables/useDagNodes';

  const { t } = useI18n();
  const ctx = useDagEditor();
  const dagNodes = useDagNodes(ctx);
  const dagEdges = useDagEdges(ctx);

  const deleteVisible = ref(false);
  const deleteTarget = ref({ type: 'node', id: '' });
  const deleteImpactEdges = computed(() => {
    if (deleteTarget.value.type !== 'node') return 0;
    return ctx.canvasEdges.value.filter(e => e.source === deleteTarget.value.id || e.target === deleteTarget.value.id)
      .length;
  });

  const clearVisible = ref(false);
  const clearImpactNodes = computed(() => ctx.canvasNodes.value.length);
  const clearImpactEdges = computed(() => ctx.canvasEdges.value.length);

  const conflictVisible = ref(false);

  const handleDeleteRequest = (target: import('../types').DeleteRequestPayload) => {
    deleteTarget.value = target;
    deleteVisible.value = true;
  };

  const handleClearRequest = () => {
    clearVisible.value = true;
  };

  const handleSaveConflict = () => {
    conflictVisible.value = true;
  };

  ctx.on('delete:request', handleDeleteRequest);
  ctx.on('clear:request', handleClearRequest);
  ctx.on('save:conflict', handleSaveConflict);

  onBeforeUnmount(() => {
    ctx.off('delete:request', handleDeleteRequest);
    ctx.off('clear:request', handleClearRequest);
    ctx.off('save:conflict', handleSaveConflict);
  });

  const confirmDelete = () => {
    if (deleteTarget.value.type === 'node') dagNodes.removeNode(deleteTarget.value.id);
    else dagEdges.removeEdge(deleteTarget.value.id);
    deleteVisible.value = false;
  };

  const confirmClear = async () => {
    if (!ctx.canvasNodes.value.length) {
      clearVisible.value = false;
      return;
    }
    const graph = ctx.graph.value;
    if (!graph) return;
    // 将已落库的存量组件移入回收站（与单节点删除及 Undo/Redo 保持一致），避免清空后无法恢复
    const existingIds = new Set(ctx.recycledNodes.value.map(node => node.id));
    const serverNodesToRecycle = ctx.nodes.value.filter(node => hasServerId(node) && !existingIds.has(node.id));
    if (serverNodesToRecycle.length > 0) {
      ctx.recycledNodes.value = [...ctx.recycledNodes.value, ...serverNodesToRecycle];
    }
    graph.clearCells();
    ctx.nodes.value = [];
    ctx.allNodes.value = [...ctx.recycledNodes.value];
    ctx.edges.value = [];
    ctx.selectedNodeId.value = null;
    ctx.selectedEdgeId.value = null;
    ctx.isDirty.value = true;
    ctx.emit('cache:schedule');
    clearVisible.value = false;
  };
</script>
