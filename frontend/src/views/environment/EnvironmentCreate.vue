<template>
  <div class="h-full flex flex-col bg-bg">
    <bk-loading :loading="pageLoading">
      <div class="create-wizard-container h-full flex flex-col overflow-hidden">
        <!-- Steps -->
        <div class="wizard-steps-wrapper shrink-0 flex justify-center py-4 bg-white border-b border-border">
          <bk-steps
            :cur-step="currentStep"
            :steps="steps"
            type="circle"
          />
        </div>

        <!-- Step Content -->
        <div
          class="flex-1 overflow-auto p-6 min-h-0"
          :class="{ '!p-0 !overflow-hidden flex': currentStep === 2 }"
        >
          <!-- Step 1: Basic Information -->
          <div
            v-if="currentStep === 1"
            class="max-w-[800px] mx-auto bg-white p-8 rounded-sm shadow-[0_2px_4px_0_rgba(0,0,0,0.1)]"
          >
            <bk-form
              ref="formRef"
              form-type="vertical"
              :model="form"
              :rules="formRules"
            >
              <bk-form-item
                :label="t('环境名称')"
                property="name"
                required
              >
                <bk-input
                  v-model="form.name"
                  :disabled="isEditMode"
                  :maxlength="63"
                  :placeholder="t('请输入环境名称，如 dev-feature-001')"
                  @blur="syncDisplayName"
                />
                <p class="mt-1 text-xs text-text-light leading-normal">
                  {{ t('以小写字母开头，仅包含小写字母、数字和连字符，长度 2-63 字符') }}
                </p>
              </bk-form-item>
              <bk-form-item
                :label="t('显示名称')"
                property="displayName"
                required
              >
                <bk-input
                  v-model="form.displayName"
                  :maxlength="128"
                  :placeholder="t('请输入显示名称')"
                />
              </bk-form-item>
              <bk-form-item
                :label="t('环境描述')"
                property="description"
              >
                <bk-input
                  v-model="form.description"
                  :maxlength="500"
                  :placeholder="t('请输入环境描述（可选）')"
                  type="textarea"
                />
              </bk-form-item>
            </bk-form>
          </div>

          <!-- Step 2: DAG Editor -->
          <div
            v-if="currentStep === 2 && envId"
            class="flex-1 flex flex-col min-h-0"
          >
            <DagEditorSection
              ref="dagSectionRef"
              :bk-biz-id="space?.bkBizId"
              :environment-id="envId"
              :readonly="!canUserEdit"
              :space-id="spaceId"
              @dirty-change="handleDirtyChange"
            />
          </div>
        </div>

        <!-- Footer -->
        <div class="flex justify-center gap-2 shrink-0 px-6 py-2.5 bg-white border-t border-border">
          <!-- Step 1 Footer -->
          <template v-if="currentStep === 1">
            <bk-button @click="cancel">{{ t('取消') }}</bk-button>
            <bk-button
              :disabled="!canGoNext"
              :loading="isSubmitting"
              theme="primary"
              @click="handleStep1Save"
            >
              {{ t('保存并下一步') }}
            </bk-button>
          </template>

          <!-- Step 2 Footer -->
          <template v-if="currentStep === 2">
            <bk-button @click="handlePrevStep">{{ t('上一步') }}</bk-button>
            <bk-button
              :loading="isSavingCanvas"
              @click="handleSaveCanvas"
              >{{ t('保存画布') }}</bk-button
            >
            <bk-button
              :loading="isDeploying"
              theme="primary"
              @click="handleDeploy"
              >{{ t('发布') }}</bk-button
            >
            <bk-button
              theme="danger"
              @click="handleSkipToDetail"
              >{{ t('退出') }}</bk-button
            >
          </template>
        </div>
      </div>
    </bk-loading>

    <!-- Unsaved Changes Dialog -->
    <bk-dialog
      v-model:is-show="unsavedDialogVisible"
      :title="t('未保存的更改')"
      @confirm="handleUnsavedSave"
    >
      <p>{{ t('画布有未保存的更改，是否保存？') }}</p>
      <template #footer>
        <bk-button @click="handleUnsavedCancel">{{ t('取消') }}</bk-button>
        <bk-button
          class="ml-2"
          @click="handleUnsavedDiscard"
          >{{ t('放弃') }}</bk-button
        >
        <bk-button
          class="ml-2"
          :loading="isSavingCanvas"
          theme="primary"
          @click="handleUnsavedSave"
          >{{ t('保存') }}</bk-button
        >
      </template>
    </bk-dialog>

    <!-- Exit Confirm Dialog -->
    <bk-dialog
      v-model:is-show="exitDialogVisible"
      header-align="center"
      :title="t('退出确认')"
      @closed="exitDialogVisible = false"
      @confirm="confirmExit"
    >
      <p>{{ t('退出前请确认已保存画布，若未保存画布退出则会丢失画布信息，请谨慎操作！') }}</p>
      <template #footer>
        <bk-button @click="exitDialogVisible = false">{{ t('取消') }}</bk-button>
        <bk-button
          class="ml-2"
          theme="danger"
          @click="confirmExit"
          >{{ t('确认退出') }}</bk-button
        >
      </template>
    </bk-dialog>
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';

  import { type Form, Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router';

  import {
    CreateEnvironment,
    DeployEnvironment,
    GetEnvironment,
    UpdateEnvironment,
  } from '@/api/environmentservice/api';
  import { Environment } from '@/api/environmentservice/types';
  import { GetSpace } from '@/api/spaceservice/api';
  import DagEditorSection from '@/components/dag-editor/editor/DagEditorSection.vue';
  import { routePaths } from '@/router/constants';

  import type { Space } from '@/api/spaceservice/types';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();

  const spaceId = computed(() => route.params.spaceId as string);
  const envId = computed(() => (typeof route.query.envId === 'string' ? route.query.envId : ''));

  const pageLoading = ref(false);
  const space = ref<null | Space>(null);

  const currentStep = ref(Number(route.query.step) || 1);
  const isSubmitting = ref(false);
  const isSavingCanvas = ref(false);
  const isDeploying = ref(false);
  const formRef = ref<InstanceType<typeof Form> | null>(null);

  const steps = [
    { title: t('基本信息'), icon: 1 },
    { title: t('组件编排'), icon: 2 },
  ];

  const NAME_PATTERN = /^[a-z][a-z0-9-]{0,61}[a-z0-9]$/;

  const form = reactive({
    name: '',
    displayName: '',
    description: '',
  });

  const formRules = {
    name: [
      { required: true, message: t('环境名称不能为空'), trigger: 'blur' },
      {
        validator: (val: string) => NAME_PATTERN.test(val),
        message: t('以小写字母开头，仅包含小写字母、数字和连字符，长度 2-63 字符'),
        trigger: 'blur',
      },
    ],
    displayName: [{ required: true, message: t('显示名称不能为空'), trigger: 'blur' }],
  };

  const isEditMode = computed(() => !!envId.value);

  const canGoNext = computed(() => {
    if (currentStep.value === 1) {
      return form.name.trim() !== '' && form.displayName.trim() !== '' && NAME_PATTERN.test(form.name.trim());
    }
    return true;
  });

  const canUserEdit = computed(() => route.query.readonly !== '1');
  const dagSectionRef = ref<InstanceType<typeof DagEditorSection> | null>(null);

  const dagDirty = ref(false);
  const isFormDirty = computed(() => {
    if (envId.value) return false;
    return form.name !== '' || form.displayName !== '' || form.description !== '';
  });
  const hasUnsavedChanges = computed(() => dagDirty.value || isFormDirty.value);
  const allowLeave = ref(false);

  const handleDirtyChange = (dirty: boolean) => {
    dagDirty.value = dirty;
  };

  const onBeforeUnload = (e: BeforeUnloadEvent) => {
    if (hasUnsavedChanges.value) {
      e.preventDefault();
    }
  };

  onBeforeRouteLeave((_to, _from, next) => {
    if (!hasUnsavedChanges.value || allowLeave.value) {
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
    window.removeEventListener('beforeunload', onBeforeUnload);
  });

  const updateUrlQuery = (params: Record<string, string>) => {
    router.replace({
      query: { ...route.query, ...params },
    });
  };

  // ==================== Step 1: Save & Next ====================

  const handleStep1Save = async () => {
    try {
      await formRef.value?.validate();
    } catch {
      return;
    }

    isSubmitting.value = true;
    try {
      if (envId.value) {
        await UpdateEnvironment({
          spaceId: spaceId.value,
          environmentId: envId.value,
          displayName: form.displayName.trim(),
          description: form.description || '',
        });
        Message({ theme: 'success', message: t('环境信息已更新') });
      } else {
        const result = await CreateEnvironment({
          spaceId: spaceId.value,
          name: form.name.trim(),
          displayName: form.displayName.trim(),
          description: form.description || '',
        });
        const createdEnv = result.environment as Environment;
        const newEnvId = createdEnv?.environmentId || '';
        if (!newEnvId) {
          Message({ theme: 'error', message: t('创建环境失败：未返回环境ID') });
          return;
        }
        updateUrlQuery({ envId: newEnvId, step: '2' });
        Message({ theme: 'success', message: t('环境创建成功') });
      }
      currentStep.value = 2;
      if (envId.value) {
        updateUrlQuery({ step: '2' });
      }
    } catch (e: unknown) {
      console.error('操作失败:', e);
    } finally {
      isSubmitting.value = false;
    }
  };

  // ==================== Step 2: Canvas Actions ====================

  const handleSaveCanvas = async () => {
    if (!dagSectionRef.value?.saveCanvas) return;
    isSavingCanvas.value = true;
    try {
      const result = await dagSectionRef.value.saveCanvas();
      if (result !== false) {
        Message({ theme: 'success', message: t('画布保存成功') });
      }
    } finally {
      isSavingCanvas.value = false;
    }
  };

  const exitDialogVisible = ref(false);

  const handleSkipToDetail = () => {
    exitDialogVisible.value = true;
  };

  const confirmExit = () => {
    exitDialogVisible.value = false;
    allowLeave.value = true;
    router.push(routePaths.envDetail(spaceId.value, envId.value));
  };

  const handleDeploy = async () => {
    isSavingCanvas.value = true;
    try {
      const saveResult = await dagSectionRef.value?.saveCanvas?.();
      if (saveResult === false) {
        Message({ theme: 'error', message: t('保存画布失败，无法发布') });
        return;
      }
    } finally {
      isSavingCanvas.value = false;
    }

    isDeploying.value = true;
    try {
      await DeployEnvironment({
        spaceId: spaceId.value,
        environmentId: envId.value,
      });
      Message({ theme: 'success', message: t('发布任务已提交') });
      allowLeave.value = true;
      router.push(routePaths.envDetail(spaceId.value, envId.value));
    } catch (e: unknown) {
      console.error('发布失败:', e);
    } finally {
      isDeploying.value = false;
    }
  };

  // ==================== Step 2: Previous with unsaved prompt ====================

  const unsavedDialogVisible = ref(false);

  const handlePrevStep = () => {
    if (dagDirty.value) {
      unsavedDialogVisible.value = true;
      return;
    }
    goToStep1();
  };

  const goToStep1 = () => {
    currentStep.value = 1;
    updateUrlQuery({ step: '1' });
  };

  const handleUnsavedCancel = () => {
    unsavedDialogVisible.value = false;
  };

  const handleUnsavedDiscard = () => {
    unsavedDialogVisible.value = false;
    dagDirty.value = false;
    goToStep1();
  };

  const handleUnsavedSave = async () => {
    isSavingCanvas.value = true;
    try {
      const result = await dagSectionRef.value?.saveCanvas?.();
      if (result !== false) {
        Message({ theme: 'success', message: t('画布保存成功') });
        unsavedDialogVisible.value = false;
        goToStep1();
      }
    } finally {
      isSavingCanvas.value = false;
    }
  };

  // ==================== Navigation ====================

  const cancel = () => {
    router.back();
  };

  // ==================== Data Loading ====================

  const fetchData = async () => {
    pageLoading.value = true;
    try {
      const spaceRes = await GetSpace({ spaceId: spaceId.value });
      space.value = spaceRes.space || null;

      if (envId.value) {
        const envRes = await GetEnvironment({
          spaceId: spaceId.value,
          environmentId: envId.value,
        });
        const env = envRes.environment;
        if (env) {
          const currentEnv = env as Environment;
          form.name = currentEnv?.name || '';
          form.displayName = currentEnv?.displayName || '';
          form.description = env.description || '';
        }
      }
    } catch (e: unknown) {
      console.error('加载数据失败:', e);
    } finally {
      pageLoading.value = false;
    }
  };

  function syncDisplayName() {
    if (!form.displayName && form.name) {
      form.displayName = form.name;
    }
  }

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

  .wizard-steps-wrapper :deep(.bk-steps) {
    width: 600px;
  }
</style>
