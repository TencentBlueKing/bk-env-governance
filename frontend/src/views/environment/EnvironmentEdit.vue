<template>
  <div class="flex flex-col bg-bg h-[calc(100%-52px)]">
    <bk-loading :loading="pageLoading">
      <div class="flex-1 flex flex-col min-h-0 p-0">
        <DagEditorSection
          ref="dagSectionRef"
          :bk-biz-id="space?.bkBizId"
          :environment-id="envId"
          :readonly="!canUserEdit"
          :show-recycle-bin="true"
          :space-id="spaceId"
          @dirty-change="handleDirtyChange"
        />
      </div>
    </bk-loading>

    <div class="shrink-0 flex justify-center gap-3 px-6 py-2.5 bg-white border-t border-border">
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
</template>

<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router';

  import { GetEnvironment } from '@/api/environmentservice/api';
  import { GetSpace } from '@/api/spaceservice/api';
  import DagEditorSection from '@/components/dag-editor/editor/DagEditorSection.vue';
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
      dagSectionRef.value?.flushCache?.();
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
