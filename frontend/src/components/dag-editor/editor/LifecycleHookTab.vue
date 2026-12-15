<template>
  <div class="lifecycle-hook-tab">
    <!-- 触发点 Tab -->
    <div class="flex flex-wrap gap-1.5 px-4 pt-4 pb-3 border-b border-border">
      <button
        v-for="event in HOOK_EVENTS"
        :key="event"
        class="px-3 py-1 text-xs rounded border transition-colors"
        :class="
          activeEvent === event
            ? 'bg-primary/10 border-primary text-primary font-medium'
            : 'bg-transparent border-border text-content hover:border-primary/60 hover:text-primary/80'
        "
        type="button"
        @click="activeEvent = event"
      >
        {{ HOOK_EVENT_LABELS[event] }}
        <span
          v-if="groupedHooks[event].length > 0"
          class="ml-1 inline-flex items-center justify-center min-w-[16px] h-4 px-1 rounded-full text-[10px]"
          :class="activeEvent === event ? 'bg-primary text-white' : 'bg-[#f0f1f5] text-content'"
        >
          {{ groupedHooks[event].length }}
        </span>
      </button>
    </div>

    <!-- beforeCreate 提示 -->
    <div
      v-if="activeEvent === 'beforeCreate'"
      class="mx-4 mt-3 px-3 py-2 bg-[#fff3e0] border border-[#ff9c01]/30 rounded text-xs text-[#ff9c01] leading-5"
    >
      <span class="font-medium">{{ t('注意：') }}</span>
      {{ t('此触发点下的 Hook 不能引用宿主创建后才产生的输出字段，因为宿主尚未创建。') }}
    </div>

    <!-- afterDelete 提示 -->
    <div
      v-if="activeEvent === 'afterDelete'"
      class="mx-4 mt-3 px-3 py-2 bg-[#fff3e0] border border-[#ff9c01]/30 rounded text-xs text-[#ff9c01] leading-5"
    >
      <span class="font-medium">{{ t('注意：') }}</span>
      {{
        t(
          '删除后触发点的 Hook 均为非必需（自动忽略失败），以确保宿主资源删除后组件记录可正常清理。如需感知执行结果，请通过 Hook 日志查看。',
        )
      }}
    </div>

    <div class="mx-4 mt-3 px-3 py-2 bg-[#f5f7fa] border border-border rounded text-xs text-[#63656e] leading-5">
      {{ hookParamTipText }}
    </div>

    <!-- Hook 列表 -->
    <div class="px-4 py-3 space-y-2 min-h-[80px]">
      <div
        v-if="currentHooks.length === 0"
        class="text-center text-sm text-text-light py-6"
      >
        {{ t('暂无 Hook，点击下方按钮添加') }}
      </div>

      <!-- 可拖拽列表 -->
      <div
        v-for="(hook, idx) in currentHooks"
        :key="hook.name || idx"
        class="hook-item group border border-border rounded-lg px-3 py-2.5 bg-white hover:border-primary/40 transition-colors"
        :draggable="!readonly"
        @dragend="handleDragEnd"
        @dragover.prevent
        @dragstart="handleDragStart(idx, $event)"
        @drop.prevent="handleDrop(idx)"
      >
        <div class="flex items-start gap-2">
          <!-- 拖拽柄 -->
          <div
            v-if="!readonly"
            class="mt-0.5 cursor-grab text-text-light opacity-0 group-hover:opacity-100 transition-opacity shrink-0"
            title="拖拽排序"
          >
            <svg
              class="size-4"
              fill="currentColor"
              viewBox="0 0 16 16"
            >
              <rect
                height="1.5"
                rx="0.75"
                width="10"
                x="3"
                y="4"
              />
              <rect
                height="1.5"
                rx="0.75"
                width="10"
                x="3"
                y="7.25"
              />
              <rect
                height="1.5"
                rx="0.75"
                width="10"
                x="3"
                y="10.5"
              />
            </svg>
          </div>

          <!-- 状态图标 -->
          <div
            class="mt-0.5 shrink-0 size-4 flex items-center justify-center rounded-full text-[10px]"
            :class="hookStatusClass(hook)"
            :title="hookStatusTitle(hook)"
          >
            <span v-if="getHookStatus(hook) === 'success'">✓</span>
            <span v-else-if="getHookStatus(hook) === 'failed'">✗</span>
            <span v-else-if="getHookStatus(hook) === 'running'">↻</span>
            <span v-else>·</span>
          </div>

          <!-- Hook 信息 -->
          <div class="flex-1 min-w-0">
            <div class="flex items-center gap-2 flex-wrap">
              <span class="text-sm font-medium text-title truncate">{{ hook.displayName || hook.name || 'Hook' }}</span>
              <span
                v-if="hook.required"
                class="text-[10px] px-1.5 py-0.5 rounded bg-[#fef3f2] text-[#ea3636] border border-[#ea3636]/20 shrink-0"
              >
                {{ t('必需') }}
              </span>
            </div>
            <div class="text-xs text-text-light mt-0.5">
              {{ t('模板：') }}{{ hook.templateRef || '—' }}
              <template v-if="hookInputSummary(hook)"> · {{ hookInputSummary(hook) }} </template>
            </div>
            <div
              v-if="getExecutionRecord(hook)"
              class="text-xs text-text-light mt-0.5"
            >
              {{ t('上次触发：') }}{{ formatExecTime(getExecutionRecord(hook)?.lastRunAt) }}
              <span
                :class="
                  getExecutionRecord(hook)?.status === 'success'
                    ? 'text-[#2dcb56]'
                    : getExecutionRecord(hook)?.status === 'failed'
                      ? 'text-[#ea3636]'
                      : 'text-text-light'
                "
              >
                {{ resolveStatusText(getExecutionRecord(hook)?.status) }}
              </span>
            </div>
          </div>

          <!-- 操作按钮 -->
          <div
            v-if="!readonly"
            class="shrink-0 flex items-center gap-1 opacity-0 group-hover:opacity-100 transition-opacity"
          >
            <button
              class="text-xs text-primary hover:underline px-1 py-0.5"
              type="button"
              @click="handleEdit(hook)"
            >
              {{ t('编辑') }}
            </button>
            <button
              class="text-xs text-[#ea3636] hover:underline px-1 py-0.5"
              type="button"
              @click="handleDelete(hook)"
            >
              {{ t('删除') }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- 添加按钮 -->
    <div
      v-if="!readonly"
      class="px-4 pb-4"
    >
      <bk-button
        class="w-full"
        size="small"
        @click="handleAdd"
      >
        + {{ t('添加 Hook') }}
      </bk-button>
    </div>

    <!-- 添加/编辑弹窗 -->
    <LifecycleHookDialog
      :component-type="componentType"
      :default-event="activeEvent"
      :is-edit="!!editingHook"
      :model-value="editingHook"
      :schema-form-context="schemaFormContext"
      :space-id="spaceId"
      :visible="dialogVisible"
      @save="handleDialogSave"
      @update:visible="onDialogVisible"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { groupHooksByEvent, HOOK_EVENT_LABELS, HOOK_EVENTS, normalizeHookOrder } from './lifecycleHook';
  import LifecycleHookDialog from './LifecycleHookDialog.vue';

  import type { SchemaFormContext } from './configFormContext';
  import type { HookEvent, HookExecutionRecord } from './lifecycleHook';
  import type { ComponentHookSpec } from '@/api/environmentservice/types';

  const { t } = useI18n();

  // 提示文案中包含 {{ .组件名.变量名 }} 等双花括号，不能直接写在模板 {{ }} 插值中，
  // 否则 Vue 编译器会将其误认为模板插值表达式导致解析失败，因此用变量存储后通过 v-text 渲染。
  const hookParamTipText = t('Hook 参数支持组件模板语法：{{ .组件名.变量名 }}，例如 {{ .cluster.cluster_id }}；');

  interface Props {
    /** 宿主组件类型，用于查询 Hook 模板 */
    componentType: string;
    executionRecords?: HookExecutionRecord[];
    hooks: ComponentHookSpec[];
    readonly?: boolean;
    schemaFormContext: SchemaFormContext;
    spaceId: string;
  }

  const props = withDefaults(defineProps<Props>(), {
    executionRecords: () => [],
    readonly: false,
  });

  const emit = defineEmits<{
    (e: 'update:hooks', hooks: ComponentHookSpec[]): void;
  }>();

  const activeEvent = ref<HookEvent>('beforeCreate');
  const dialogVisible = ref(false);
  const editingHook = ref<ComponentHookSpec | null>(null);

  // 拖拽状态
  let dragFromIdx = -1;

  const groupedHooks = computed(() => groupHooksByEvent(props.hooks));

  const currentHooks = computed(() => groupedHooks.value[activeEvent.value] || []);

  const getHookStatus = (hook: ComponentHookSpec) => {
    const rec = props.executionRecords?.find(r => r.hookName === hook.name);
    return rec?.status ?? 'unknown';
  };

  const getExecutionRecord = (hook: ComponentHookSpec) => {
    return props.executionRecords?.find(r => r.hookName === hook.name) || null;
  };

  const hookStatusClass = (hook: ComponentHookSpec) => {
    const status = getHookStatus(hook);
    if (status === 'success') return 'bg-[#e5f6ea] text-[#2dcb56]';
    if (status === 'failed') return 'bg-[#fef3f2] text-[#ea3636]';
    if (status === 'running') return 'bg-[#e1ecff] text-primary animate-spin';
    return 'bg-[#f0f1f5] text-[#c4c6cc]';
  };

  const hookStatusTitle = (hook: ComponentHookSpec) => {
    const status = getHookStatus(hook);
    const map: Record<string, string> = {
      success: t('执行成功'),
      failed: t('执行失败'),
      running: t('执行中'),
      unknown: t('未执行'),
    };
    return map[status] || t('未执行');
  };

  const hookInputSummary = (hook: ComponentHookSpec) => {
    const cfg = hook.inputConfig as Record<string, unknown> | undefined;
    if (!cfg) {
      return '';
    }
    const url = cfg.url as string | undefined;
    if (url) {
      return `URL: ${url}`;
    }
    const keys = Object.keys(cfg).filter(k => cfg[k] !== undefined && cfg[k] !== '');
    if (!keys.length) {
      return '';
    }
    return keys.slice(0, 3).join(', ');
  };

  const formatExecTime = (time?: string) => {
    if (!time) return t('未知');
    try {
      return new Date(time).toLocaleString('zh-CN', { hour12: false });
    } catch {
      return time;
    }
  };

  const resolveStatusText = (status?: string) => {
    const map: Record<string, string> = {
      success: t('成功'),
      failed: t('失败'),
      running: t('执行中'),
      pending: t('等待中'),
    };
    return status ? (map[status] ?? status) : '';
  };

  // 在所有 hooks 数组中替换/追加指定触发点下的 hooks
  const replaceEventHooks = (eventHooks: ComponentHookSpec[]) => {
    const otherHooks = props.hooks.filter(h => h.hookEvent !== activeEvent.value);
    emit('update:hooks', [...otherHooks, ...normalizeHookOrder(eventHooks)]);
  };

  const handleAdd = () => {
    editingHook.value = null;
    dialogVisible.value = true;
  };

  const handleEdit = (hook: ComponentHookSpec) => {
    editingHook.value = { ...hook };
    dialogVisible.value = true;
  };

  const onDialogVisible = (val: boolean) => {
    dialogVisible.value = val;
    // 取消关闭时清空编辑草稿，避免下次打开残留 isEdit/modelValue
    if (!val) {
      editingHook.value = null;
    }
  };

  const handleDelete = (hook: ComponentHookSpec) => {
    const updated = currentHooks.value.filter(h => h.name !== hook.name);
    replaceEventHooks(updated);
  };

  const handleDialogSave = (hook: ComponentHookSpec) => {
    const idx = currentHooks.value.findIndex(h => h.name === hook.name);
    if (idx >= 0) {
      // 编辑：按稳定 name 替换
      const updated = currentHooks.value.map(h => (h.name === hook.name ? hook : h));
      replaceEventHooks(updated);
    } else {
      // 新增
      replaceEventHooks([...currentHooks.value, hook]);
    }
    editingHook.value = null;
  };

  // 拖拽排序
  const handleDragStart = (idx: number, _e: DragEvent) => {
    dragFromIdx = idx;
  };

  const handleDragEnd = () => {
    dragFromIdx = -1;
  };

  const handleDrop = (toIdx: number) => {
    if (dragFromIdx < 0 || dragFromIdx === toIdx) return;
    const arr = [...currentHooks.value];
    const [moved] = arr.splice(dragFromIdx, 1);
    arr.splice(toIdx, 0, moved);
    dragFromIdx = -1;
    replaceEventHooks(arr);
  };
</script>

<style scoped>
  .hook-item[draggable='true']:hover {
    cursor: grab;
  }
  .hook-item[draggable='true']:active {
    cursor: grabbing;
  }
</style>
