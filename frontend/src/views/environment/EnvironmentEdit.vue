<template>
  <div class="flex flex-col bg-bg h-[calc(100%-52px)]">
    <bk-loading :loading="pageLoading">
      <div class="flex-1 flex flex-col min-h-0 p-0">
        <DagEditorSection
          ref="dagSectionRef"
          :bcs-project-code="env?.bcsProjectCode"
          :bk-biz-id="space?.bkBizId"
          :environment-id="envId"
          :readonly="!canUserEdit"
          :show-recycle-bin="true"
          :space-id="spaceId"
          @dirty-change="handleDirtyChange"
        />
      </div>
    </bk-loading>

    <div class="shrink-0 flex items-center justify-between gap-3 px-6 py-2.5 bg-white border-t border-border">
      <span class="text-xs text-text-light">{{ t('待发布变更') }}: {{ pendingCount }}</span>
      <div class="flex items-center gap-3">
        <bk-button @click="showExportDialog = true">{{ t('导出 YAML') }}</bk-button>
        <bk-button @click="handleBack">{{ t('返回') }}</bk-button>
        <bk-button
          :disabled="!canUserEdit"
          :loading="isSaving"
          theme="primary"
          @click="handleSave"
        >
          {{ t('保存') }}
        </bk-button>
      </div>
    </div>

    <ExportYamlDialog
      v-model:is-show="showExportDialog"
      :environment-id="envId"
      :environment-name="env?.name || envId"
      :space-id="spaceId"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router';

  import { GetEnvironment, GetPendingChanges } from '@/api/environmentservice/api';
  import { GetSpace } from '@/api/spaceservice/api';
  import DagEditorSection from '@/components/dag-editor/editor/DagEditorSection.vue';
  import ExportYamlDialog from '@/components/environment/ExportYamlDialog.vue';
  import { clearBreadcrumbData, setBreadcrumbData } from '@/composables/useBreadcrumb';

  import type { Environment } from '@/api/environmentservice/types';
  import type { Space } from '@/api/spaceservice/types';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();

  const spaceId = computed(() => route.params.spaceId as string);
  const envId = computed(() => route.params.envId as string);
  const canUserEdit = computed(() => route.query.readonly !== '1');

  const pageLoading = ref(false);
  const isSaving = ref(false);
  const space = ref<null | Space>(null);
  const env = ref<Environment | null>(null);
  const dagSectionRef = ref<InstanceType<typeof DagEditorSection> | null>(null);
  const dagDirty = ref(false);
  const showExportDialog = ref(false);
  const pendingCount = ref(0);
  const allowLeave = ref(false);
  const isUnmounted = ref(false);

  // 当前环境名，设置到全局面包屑数据
  const currentEnvName = computed(() => {
    const currentEnv = env.value as Environment;
    return currentEnv?.displayName || currentEnv?.display_name || '';
  });
  watch(currentEnvName, name => setBreadcrumbData({ envName: name }), { immediate: true });

  const handleDirtyChange = (dirty: boolean) => {
    dagDirty.value = dirty;
  };

  /** 底栏展示待发布变更计数，数据取自 GetPendingChanges（与发布确认弹窗同源）。 */
  const fetchPendingCount = async () => {
    if (!spaceId.value || !envId.value) return;
    try {
      const response = await GetPendingChanges({ spaceId: spaceId.value, environmentId: envId.value });
      pendingCount.value = response.pendingCount ?? response.changes?.length ?? 0;
    } catch {
      pendingCount.value = 0;
    }
  };

  const onBeforeUnload = (e: BeforeUnloadEvent) => {
    if (dagDirty.value) {
      e.preventDefault();
    }
  };

  onBeforeRouteLeave((_to, _from, next) => {
    if (!dagDirty.value || allowLeave.value) {
      dagSectionRef.value?.flushCache?.();
      next();
      return;
    }
    const confirmed = window.confirm(t('当前页面有未保存的更改，确定要离开吗？'));
    if (confirmed) {
      // 用户明确确认放弃未保存修改，清理本地脏缓存避免下次进入仍弹出旧草稿覆盖服务端状态
      dagSectionRef.value?.discardCache?.();
      dagDirty.value = false;
      next();
    } else {
      next(false);
    }
  });

  onBeforeUnmount(() => {
    isUnmounted.value = true;
    window.removeEventListener('beforeunload', onBeforeUnload);
    clearBreadcrumbData();
  });

  const fetchData = async () => {
    pageLoading.value = true;
    try {
      const [spaceRes, envRes] = await Promise.all([
        GetSpace({ spaceId: spaceId.value }),
        GetEnvironment({ spaceId: spaceId.value, environmentId: envId.value }),
      ]);
      space.value = spaceRes.space || null;
      env.value = envRes.environment || null;
    } catch (e: unknown) {
      console.error('加载数据失败:', e);
    } finally {
      pageLoading.value = false;
    }
  };

  const handleSave = async () => {
    if (!dagSectionRef.value?.saveCanvas) return;
    isSaving.value = true;
    let saveSucceeded = false;
    try {
      const result = await dagSectionRef.value.saveCanvas();
      if (result !== false) {
        dagDirty.value = false;
        saveSucceeded = true;
      }
    } finally {
      isSaving.value = false;
    }
    if (saveSucceeded && !isUnmounted.value) {
      await nextTick();
    }
    if (saveSucceeded && !isUnmounted.value) {
      Message({ theme: 'success', message: t('画布保存成功') });
      router.back();
    }
  };

  const handleBack = () => {
    router.back();
  };

  onMounted(() => {
    fetchData();
    fetchPendingCount();
    window.addEventListener('beforeunload', onBeforeUnload);
  });
</script>

<style scoped>
  :deep(.bk-nested-loading) {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
</style>
