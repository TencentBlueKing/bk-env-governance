<template>
  <bk-dialog
    v-model:is-show="localVisible"
    :title="t('依赖映射配置')"
    width="720"
    @closed="handleClose"
  >
    <div class="px-6 pt-5 pb-3 min-h-50">
      <div
        v-if="!hasSchema"
        class="text-center text-text-light py-8"
      >
        {{ t('上下游组件缺少 Schema，暂无法配置映射') }}
      </div>
      <div v-else>
        <div class="mapping-row text-xs text-text-light mb-2">
          <div>{{ t('下游输入字段') }}</div>
          <div>{{ t('上游输出字段') }}</div>
          <div>{{ t('表达式') }}</div>
          <div></div>
        </div>
        <div
          v-for="(item, index) in localMappings"
          :key="index"
          class="mapping-row"
        >
          <bk-select
            v-model="item.targetField"
            :placeholder="t('选择输入字段')"
            @change="() => syncExpression(item)"
          >
            <bk-option
              v-for="field in targetFields"
              :id="field.name"
              :key="field.name"
              :name="`${field.name} (${field.type})`"
            />
          </bk-select>
          <bk-select
            v-model="item.sourceField"
            :placeholder="t('选择输出字段')"
            @change="() => syncExpression(item)"
          >
            <bk-option
              v-for="field in sourceFields"
              :id="field.name"
              :key="field.name"
              :name="`${field.name} (${field.type})`"
            />
          </bk-select>
          <bk-input
            v-model="item.sourceExpression"
            disabled
            :placeholder="t('自动生成表达式')"
          />
          <bk-button
            text
            theme="danger"
            @click="removeMapping(index)"
            >{{ t('删除') }}</bk-button
          >
        </div>
        <bk-button
          class="mt-1"
          text
          theme="primary"
          @click="addMapping"
          >{{ t('新增映射') }}</bk-button
        >
      </div>
    </div>
    <template #footer>
      <bk-button @click="handleClose">{{ t('取消') }}</bk-button>
      <bk-button
        class="ml-2"
        theme="primary"
        @click="handleSubmit"
        >{{ t('保存') }}</bk-button
      >
    </template>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { useDagEditor } from '../composables/context';
  import { useDagEdges } from '../composables/useDagEdges';

  import type { OutputMapping } from '../types';

  const { t } = useI18n();
  const ctx = useDagEditor();
  const dagEdges = useDagEdges(ctx);

  interface MappingItem {
    defaultValue?: unknown;
    sourceExpression: string;
    sourceField: string;
    targetField: string;
  }

  const localVisible = ref(false);
  const activeEdgeId = ref<null | string>(null);
  const localMappings = ref<MappingItem[]>([]);

  const activeEdge = computed(() => ctx.canvasEdges.value.find(edge => edge.id === activeEdgeId.value) || null);
  const sourceNode = computed(() =>
    activeEdge.value ? ctx.nodes.value.find(node => node.id === activeEdge.value!.source) || null : null,
  );
  const targetNode = computed(() =>
    activeEdge.value ? ctx.nodes.value.find(node => node.id === activeEdge.value!.target) || null : null,
  );
  const sourceTemplate = computed(() => {
    if (!sourceNode.value) return null;
    return sourceNode.value.templateData || ctx.templateMap.value.get(sourceNode.value.templateId) || null;
  });
  const targetTemplate = computed(() => {
    if (!targetNode.value) return null;
    return targetNode.value.templateData || ctx.templateMap.value.get(targetNode.value.templateId) || null;
  });
  const sourceRefName = computed(
    () => sourceNode.value?.metadata?.instanceName || sourceNode.value?.displayName || sourceNode.value?.refName || '',
  );

  const sourceFields = computed(() => sourceTemplate.value?.outputs || []);
  const targetFields = computed(() => targetTemplate.value?.inputs || []);
  const hasSchema = computed(() => sourceFields.value.length > 0 && targetFields.value.length > 0);

  const normalizeKey = (value: string) => value.replace(/[^a-zA-Z0-9]/g, '').toLowerCase();

  const buildExpression = (field: string) => {
    if (!field || !sourceRefName.value) return '';
    return `\${${sourceRefName.value}.${field}}`;
  };

  const parseSourceField = (expression: string) => {
    const match = expression.match(/\$\{[^.]+\.([^}]+)\}/);
    return match ? match[1] : '';
  };

  const buildSuggestedMappings = () => {
    const suggestions: MappingItem[] = [];
    targetFields.value.forEach(target => {
      const normalizedTarget = normalizeKey(target.name);
      const matched = sourceFields.value.find(source => normalizeKey(source.name) === normalizedTarget);
      if (matched) {
        suggestions.push({
          targetField: target.name,
          sourceField: matched.name,
          sourceExpression: buildExpression(matched.name),
        });
      }
    });
    return suggestions.length > 0 ? suggestions : [{ targetField: '', sourceField: '', sourceExpression: '' }];
  };

  const syncExpression = (item: MappingItem) => {
    if (!item.sourceField) {
      item.sourceExpression = '';
      return;
    }
    item.sourceExpression = buildExpression(item.sourceField);
  };

  const openEditor = (edgeId: string) => {
    const edge = ctx.canvasEdges.value.find(item => item.id === edgeId);
    if (!edge) {
      Message({ theme: 'warning', message: t('未找到该依赖连线') });
      return;
    }
    activeEdgeId.value = edgeId;
    localVisible.value = true;
  };

  ctx.on('edge:dblclick', openEditor);
  onBeforeUnmount(() => ctx.off('edge:dblclick', openEditor));

  watch(activeEdge, edge => {
    if (edge && edge.mappings.length > 0) {
      localMappings.value = edge.mappings.map(item => {
        const raw = item as Record<string, unknown>;
        const sourceExpression = item.sourceExpression || (raw.source_expression as string) || '';
        return {
          targetField: item.targetField || (raw.target_field as string) || '',
          sourceField: item.sourceField || parseSourceField(sourceExpression),
          sourceExpression,
          defaultValue: item.defaultValue ?? raw.default_value,
        };
      });
    } else {
      localMappings.value = buildSuggestedMappings();
    }
  });

  const addMapping = () => {
    localMappings.value.push({ targetField: '', sourceField: '', sourceExpression: '' });
  };

  const removeMapping = (index: number) => {
    localMappings.value.splice(index, 1);
    if (localMappings.value.length === 0) {
      localMappings.value.push({ targetField: '', sourceField: '', sourceExpression: '' });
    }
  };

  const handleClose = () => {
    if (localVisible.value) localVisible.value = false;
    activeEdgeId.value = null;
  };

  const handleSubmit = () => {
    if (!activeEdgeId.value) return;
    const payload: OutputMapping[] = localMappings.value
      .filter(item => item.targetField && item.sourceExpression)
      .map(item => ({
        targetField: item.targetField,
        sourceExpression: item.sourceExpression,
        sourceField: item.sourceField,
        sourceComponent: sourceRefName.value,
        defaultValue: item.defaultValue,
      }));
    dagEdges.updateEdgeMappings(activeEdgeId.value, payload);
    localVisible.value = false;
    activeEdgeId.value = null;
  };
</script>

<style scoped>
  .mapping-row {
    display: grid;
    grid-template-columns: 1.2fr 1.2fr 1.4fr 80px;
    gap: 12px;
    align-items: center;
    margin-bottom: 12px;
    font-size: 13px;
    color: #63656e;
  }
</style>
