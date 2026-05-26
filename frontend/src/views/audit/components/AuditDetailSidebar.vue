<template>
  <bk-sideslider
    v-model:is-show="isVisible"
    :title="t('日志详情')"
    :width="640"
    @closed="handleClose"
  >
    <div
      v-if="log"
      class="p-5 flex flex-col gap-5"
    >
      <!-- 基本信息 -->
      <section>
        <h4 class="text-3.5 font-500 text-title mb-3">{{ t('基本信息') }}</h4>
        <div class="flex flex-col gap-2">
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('日志 ID') }}</span>
            <span class="text-content">{{ log.id || '-' }}</span>
          </div>
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('分类') }}</span>
            <bk-tag v-if="log.category">
              {{ log.category }}
            </bk-tag>
            <span v-else>-</span>
          </div>
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('动作') }}</span>
            <bk-tag :theme="getActionTheme(log.action)">
              {{ log.action || '-' }}
            </bk-tag>
          </div>
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('资源类型') }}</span>
            <span class="text-content">{{ log.resourceType || '-' }}</span>
          </div>
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('资源 ID') }}</span>
            <span class="text-content">{{ log.resourceId || '-' }}</span>
          </div>
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('资源名称') }}</span>
            <span class="text-primary">{{ log.resourceName || '-' }}</span>
          </div>
        </div>
      </section>

      <!-- 操作人 -->
      <section>
        <h4 class="text-3.5 font-500 text-title mb-3">{{ t('操作人') }}</h4>
        <div class="flex flex-col gap-2">
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('用户名') }}</span>
            <span class="text-content">{{ log.operator?.username || '-' }}</span>
          </div>
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('显示名称') }}</span>
            <span class="text-content">{{ log.operator?.displayName || '-' }}</span>
          </div>
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('IP 地址') }}</span>
            <span class="text-content">{{ log.operator?.ipAddress || '-' }}</span>
          </div>
        </div>
      </section>

      <!-- 执行结果 -->
      <section>
        <h4 class="text-3.5 font-500 text-title mb-3">{{ t('执行结果') }}</h4>
        <div class="flex flex-col gap-2">
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('结果') }}</span>
            <bk-tag :theme="getResultTheme(log.result)">
              {{ log.result || '-' }}
            </bk-tag>
          </div>
          <div
            v-if="log.errorCode"
            class="flex items-center justify-between text-3"
          >
            <span class="text-text-light">{{ t('错误码') }}</span>
            <span class="text-content">{{ log.errorCode }}</span>
          </div>
          <div
            v-if="log.errorMessage"
            class="flex flex-col gap-1 text-3"
          >
            <span class="text-text-light">{{ t('错误信息') }}</span>
            <span class="text-danger break-all">{{ log.errorMessage }}</span>
          </div>
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('耗时') }}</span>
            <span class="text-content">{{ log.durationMs != null ? `${log.durationMs}ms` : '-' }}</span>
          </div>
          <div class="flex items-center justify-between text-3">
            <span class="text-text-light">{{ t('创建时间') }}</span>
            <span class="text-content">{{ formatTime(log.createdAt) }}</span>
          </div>
        </div>
      </section>

      <!-- 关联任务 -->
      <section v-if="taskEntries.length > 0">
        <h4 class="text-3.5 font-500 text-title mb-3">{{ t('关联任务') }}</h4>
        <div class="flex flex-col gap-3">
          <div
            v-for="entry in taskEntries"
            :key="entry.taskId"
            class="bg-bg rounded-sm p-3 flex flex-col gap-2"
          >
            <div class="flex items-center justify-between gap-4 text-3">
              <span class="text-text-light">{{ t(entry.label) }}</span>
              <bk-button
                text
                theme="primary"
                @click="emit('open-task', entry.taskId)"
              >
                {{ t('查看步骤') }}
              </bk-button>
            </div>
            <div class="flex items-center justify-between gap-4 text-3">
              <span class="text-text-light">{{ t('任务 ID') }}</span>
              <span class="text-content break-all text-right">{{ entry.taskId }}</span>
            </div>
            <div class="flex items-center justify-between gap-4 text-3">
              <span class="text-text-light">{{ t('状态') }}</span>
              <bk-tag
                v-if="taskStatusMap[entry.taskId]"
                :theme="getTaskStatusTheme(taskStatusMap[entry.taskId])"
              >
                {{ getTaskStatusText(taskStatusMap[entry.taskId]) }}
              </bk-tag>
              <span
                v-else
                class="text-text-light"
              >
                {{ t('状态获取中') }}
              </span>
            </div>
          </div>
        </div>
      </section>

      <!-- 变更详情 -->
      <section v-if="hasDiff">
        <h4 class="text-3.5 font-500 text-title mb-3">{{ t('变更详情') }}</h4>
        <div class="bg-bg rounded-sm p-3 flex flex-col gap-2">
          <template v-if="log.beforeState">
            <span class="text-3 text-text-light">{{ t('变更前') }}:</span>
            <pre class="text-3 text-content m-0 whitespace-pre-wrap break-all">{{ formatJson(log.beforeState) }}</pre>
          </template>
          <template v-if="log.afterState">
            <span class="text-3 text-text-light mt-2">{{ t('变更后') }}:</span>
            <pre class="text-3 text-content m-0 whitespace-pre-wrap break-all">{{ formatJson(log.afterState) }}</pre>
          </template>
          <template v-if="log.diff?.changedFields?.length">
            <span class="text-3 text-text-light mt-2">{{ t('字段差异') }}:</span>
            <div class="flex flex-col gap-1">
              <div
                v-for="(field, idx) in log.diff.changedFields"
                :key="idx"
                class="text-3 text-content"
              >
                {{ field.field }}: {{ JSON.stringify(field.oldValue) }} → {{ JSON.stringify(field.newValue) }}
              </div>
            </div>
          </template>
        </div>
      </section>

      <!-- 标签 -->
      <section v-if="log.labels && Object.keys(log.labels).length > 0">
        <h4 class="text-3.5 font-500 text-title mb-3">{{ t('标签') }}</h4>
        <div class="flex flex-wrap gap-2">
          <bk-tag
            v-for="(value, key) in log.labels"
            :key="key"
          >
            {{ key }}: {{ value }}
          </bk-tag>
        </div>
      </section>
    </div>

    <!-- 空状态 -->
    <div
      v-else
      class="py-15 text-center text-text-light"
    >
      {{ t('暂无日志详情') }}
    </div>
  </bk-sideslider>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { getAuditTaskEntries } from '../auditTaskStatus';
  import { formatJson } from '@/utils/common';
  import { formatTime } from '@/utils/time';

  import type { AuditLog } from '@/api/auditservice/types';

  const props = defineProps<{
    isShow: boolean;
    log: AuditLog | null;
    taskStatusMap: Record<string, string>;
  }>();

  const emit = defineEmits<{
    (e: 'update:isShow', value: boolean): void;
    (e: 'open-task', taskId: string): void;
  }>();

  const { t } = useI18n();

  const isVisible = computed({
    get: () => props.isShow,
    set: (val: boolean) => emit('update:isShow', val),
  });

  const hasDiff = computed(() => {
    if (!props.log) return false;
    return !!(props.log.beforeState || props.log.afterState || (props.log.diff?.changedFields?.length ?? 0) > 0);
  });

  const taskEntries = computed(() => {
    if (!props.log) return [];
    return getAuditTaskEntries(props.log);
  });

  const taskStatusMap = computed(() => props.taskStatusMap || {});

  const handleClose = () => {
    isVisible.value = false;
  };

  // 动作标签
  const getActionTheme = (action?: string): string => {
    const map: Record<string, string> = {
      create: 'success',
      update: '',
      delete: 'danger',
      deploy: 'warning',
    };
    return map[action || ''] ?? '';
  };

  // 结果标签
  const getResultTheme = (result?: string): string => {
    const map: Record<string, string> = {
      success: 'success',
      failed: 'danger',
      denied: 'warning',
    };
    return map[result || ''] ?? '';
  };

  const getTaskStatusTheme = (status?: string): string => {
    const map: Record<string, string> = {
      success: 'success',
      failed: 'danger',
      running: 'warning',
      pending: 'warning',
      paused: '',
      init: '',
      cancelled: '',
      canceled: '',
    };
    return map[status || ''] ?? '';
  };

  const getTaskStatusText = (status?: string): string => {
    const map: Record<string, string> = {
      success: t('成功'),
      failed: t('失败'),
      running: t('执行中'),
      pending: t('排队中'),
      paused: t('已暂停'),
      init: t('未开始'),
      cancelled: t('已取消'),
      canceled: t('已取消'),
      finished: t('已完成'),
      rolledback: t('已回滚'),
    };
    return map[status || ''] || status || '-';
  };
</script>
