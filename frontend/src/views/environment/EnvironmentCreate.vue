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

        <div class="flex-1 overflow-auto px-5 py-4 min-h-0">
          <div class="gov-panel max-w-[800px] mx-auto p-6">
            <bk-form
              v-if="currentStep === 1"
              ref="formRef"
              form-type="vertical"
              :model="form"
              :rules="formRules"
            >
              <bk-form-item :label="t('创建方式')">
                <bk-radio-group
                  v-model="createMode"
                  class="flex flex-wrap gap-4"
                  data-testid="env-create-mode-group"
                >
                  <bk-radio
                    class="!ml-0"
                    label="blank"
                  >
                    <span class="inline-flex items-center">
                      <span class="text-[13px]">{{ t('空白创建') }}</span>
                      <span class="ml-2 inline-flex items-center text-[11px] leading-none text-[#979BA5]">
                        {{ t('创建空白环境后在编排画布中添加组件') }}
                      </span>
                    </span>
                  </bk-radio>
                  <bk-radio
                    class="!ml-0"
                    label="template"
                  >
                    <span class="inline-flex items-center">
                      <span class="text-[13px]">{{ t('从模板创建') }}</span>
                      <span class="ml-2 inline-flex items-center text-[11px] leading-none text-[#979BA5]">
                        {{ t('基于已有环境模板预填组件与变量') }}
                      </span>
                    </span>
                  </bk-radio>
                </bk-radio-group>
              </bk-form-item>

              <bk-form-item
                v-if="createMode === 'template'"
                :label="t('环境模板')"
                property="templateId"
                required
              >
                <bk-select
                  v-model="selectedTemplateId"
                  data-testid="env-create-template-select"
                  filterable
                  :loading="templatesLoading"
                  :placeholder="templates.length ? t('请选择环境模板') : t('当前空间暂无可用模板')"
                >
                  <bk-option
                    v-for="item in templates"
                    :id="item.templateId"
                    :key="item.templateId"
                    :name="`${item.displayName || item.name} · ${item.version}`"
                  />
                </bk-select>
              </bk-form-item>

              <bk-form-item
                :label="t('环境标识')"
                property="name"
                required
              >
                <bk-input
                  v-model="form.name"
                  :maxlength="63"
                  :placeholder="t('请输入环境标识，如 dev-feature-001')"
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

              <template v-if="createMode === 'template' && selectedTemplateId">
                <div
                  v-bkloading="{ loading: templateDetailLoading }"
                  class="grid grid-cols-1 sm:grid-cols-2 gap-x-4"
                >
                  <bk-form-item
                    v-for="variable in selectedTemplate?.variables || []"
                    :key="variable.name"
                    :label="variable.name"
                    :required="variable.required"
                  >
                    <bk-select
                      v-if="variable.type === 'boolean'"
                      :clearable="!variable.required"
                      :model-value="templateVariables.get(variable.name || '') ?? ''"
                      @update:model-value="setTemplateVariable(variable.name, $event)"
                    >
                      <bk-option
                        id="true"
                        name="true"
                      />
                      <bk-option
                        id="false"
                        name="false"
                      />
                    </bk-select>
                    <bk-input
                      v-else
                      :model-value="templateVariables.get(variable.name || '') ?? ''"
                      :placeholder="variable.description || ''"
                      :type="variableInputType(variable)"
                      @update:model-value="setTemplateVariable(variable.name, $event)"
                    />
                    <p
                      v-if="variable.description"
                      class="mt-1 text-xs text-text-light leading-normal"
                    >
                      {{ variable.description }}
                    </p>
                  </bk-form-item>
                </div>
                <bk-form-item>
                  <bk-checkbox v-model="deployAfterCreate">{{ t('创建后立即发布') }}</bk-checkbox>
                </bk-form-item>
              </template>
            </bk-form>
            <bk-form
              v-else
              form-type="vertical"
            >
              <bk-form-item :label="t('容器项目来源')">
                <bk-radio-group
                  v-model="bcsSourceType"
                  class="flex flex-col gap-2"
                >
                  <bk-radio
                    class="!ml-0"
                    :label="BCS_SOURCE_NONE"
                  >
                    <span class="inline-flex items-center">
                      <span class="text-[13px]">{{ t('不指定') }}</span>
                      <span class="ml-2 inline-flex items-center text-[11px] leading-none text-[#979BA5]">
                        <Info class="mr-1 h-3 w-3 shrink-0" />
                        {{ t('暂不关联容器项目') }}
                      </span>
                    </span>
                  </bk-radio>
                  <bk-radio
                    class="!ml-0"
                    :label="BCS_SOURCE_BIND"
                  >
                    <span class="inline-flex items-center">
                      <span class="text-[13px]">{{ t('绑定已有项目') }}</span>
                      <span class="ml-2 inline-flex items-center text-[11px] leading-none text-[#979BA5]">
                        <Info class="mr-1 h-3 w-3 shrink-0" />
                        {{ t('仅能关联当前空间已绑定的容器项目') }}
                      </span>
                    </span>
                  </bk-radio>
                </bk-radio-group>
              </bk-form-item>
              <BcsProjectCandidateSelect
                v-if="bcsSourceType === BCS_SOURCE_BIND"
                v-model="selectedBcsProjectCode"
                required
                :space-id="spaceId"
              />
              <!-- 空间开启环境编号开关时展示编号申请选项（创建后只读，首次发布时事务分配） -->
              <template v-if="spaceNumberingConfig?.enabled">
                <bk-form-item :label="t('环境编号分配')">
                  <bk-radio-group
                    v-model="numberingMode"
                    class="flex flex-col gap-2"
                  >
                    <bk-radio
                      class="!ml-0"
                      label="none"
                    >
                      <span class="inline-flex items-center">
                        <span class="text-[13px]">{{ t('不申请（普通环境）') }}</span>
                      </span>
                    </bk-radio>
                    <bk-radio
                      class="!ml-0"
                      label="request"
                    >
                      <span class="inline-flex items-center">
                        <span class="text-[13px]">{{ t('申请连续环境编号') }}</span>
                        <span class="ml-2 inline-flex items-center text-[11px] leading-none text-[#979BA5]">
                          <Info class="mr-1 h-3 w-3 shrink-0" />
                          {{
                            t('首次有效发布时一次性分配，当前最大连续可用长度：{max}', {
                              max: spaceNumberingSummary?.max_contiguous_available ?? 0,
                            })
                          }}
                        </span>
                      </span>
                    </bk-radio>
                  </bk-radio-group>
                </bk-form-item>
                <bk-form-item
                  v-if="numberingMode === 'request'"
                  :label="t('申请编号数量')"
                  required
                >
                  <bk-input
                    v-model="requestedNumberCount"
                    class="max-w-[240px]"
                    data-testid="env-numbering-count-input"
                    :max="spaceNumberingMaxCount"
                    :min="1"
                    type="number"
                  />
                  <p class="mt-1 text-xs text-text-light leading-normal">
                    {{
                      t('范围 1 ~ {max}；第 0 项为主编号（GAME_ENV_ID），创建后不可修改', {
                        max: spaceNumberingMaxCount,
                      })
                    }}
                  </p>
                </bk-form-item>
              </template>

              <section
                v-if="createMode === 'template' && templatePreview"
                class="mt-4 rounded-sm border border-border p-4"
              >
                <h3 class="mb-2 text-sm font-semibold">{{ t('预检结果') }}</h3>
                <p class="mb-2 text-xs text-content">{{ t('新增组件') }} {{ templatePreview.summary?.create || 0 }}</p>
                <ul
                  v-if="templatePreview.diff?.create?.length"
                  class="mb-3 grid grid-cols-2 gap-1 font-mono text-xs"
                >
                  <li
                    v-for="component in templatePreview.diff.create"
                    :key="component.name"
                  >
                    {{ component.name }}
                  </li>
                </ul>
                <pre class="max-h-72 overflow-auto rounded-sm bg-[#f5f7fa] p-3 text-xs">{{
                  templatePreview.renderedYaml
                }}</pre>
              </section>
              <p
                v-if="templateError"
                class="mt-3 text-xs text-danger"
                role="alert"
              >
                {{ templateError }}
              </p>
              <div
                v-if="templateCreatedWithDeployError"
                class="mt-4 rounded-sm border border-warning p-4 text-xs"
                role="status"
              >
                <p class="font-semibold">{{ t('环境已创建，发布失败') }}</p>
                <p class="my-2 text-content">{{ templateCreatedWithDeployError.error }}</p>
                <router-link
                  class="text-primary"
                  :to="routePaths.envDetail(spaceId, templateCreatedWithDeployError.id)"
                  >{{ t('进入环境重试发布') }}</router-link
                >
              </div>
            </bk-form>
          </div>
        </div>
        <div class="flex justify-center gap-2 shrink-0 px-6 py-2.5 bg-white border-t border-border">
          <template v-if="currentStep === 1">
            <bk-button @click="router.back()">{{ t('取消') }}</bk-button>
            <bk-button
              :disabled="!basicReady"
              theme="primary"
              @click="goNext"
              >{{ t('下一步') }}</bk-button
            >
          </template>
          <template v-else>
            <bk-button
              :disabled="isSubmitting || templatePreviewLoading"
              @click="currentStep = 1"
              >{{ t('上一步') }}</bk-button
            >
            <bk-button
              v-if="createMode === 'template'"
              :disabled="!settingsReady || isSubmitting || !!templateCreatedWithDeployError"
              :loading="templatePreviewLoading"
              @click="runTemplateAction(true)"
            >
              {{ t('预检') }}
            </bk-button>
            <bk-button
              :disabled="
                !settingsReady ||
                (createMode === 'template' &&
                  (!templatePreview || templatePreviewLoading || !!templateCreatedWithDeployError))
              "
              :loading="isSubmitting"
              theme="primary"
              @click="createMode === 'template' ? runTemplateAction(false) : create()"
            >
              {{ t('创建环境') }}
            </bk-button>
          </template>
        </div>
      </div>
    </bk-loading>
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';

  import { type Form, Message } from 'bkui-vue';
  import { Info } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';
  import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router';

  import {
    CreateEnvironment,
    CreateEnvironmentFromTemplate,
    GetTemplate,
    ListTemplates,
  } from '@/api/environmentservice/api';
  import { extractErrorMessage } from '@/api/errors';
  import { GetSpaceNumbering } from '@/api/spaceservice/api';
  import { BCS_SOURCE_BIND, BCS_SOURCE_NONE } from '@/constants/bcs';
  import { routePaths } from '@/router/constants';
  import BcsProjectCandidateSelect from '@/views/environment/components/BcsProjectCandidateSelect.vue';

  import type {
    CreateEnvironmentFromTemplateRequest,
    CreateEnvironmentResponse,
    EnvironmentTemplate,
    TemplateVariable,
  } from '@/api/environmentservice/types';
  import type { SpaceNumberingConfig, SpaceNumberingSummary } from '@/api/spaceservice/types';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();

  const spaceId = computed(() => route.params.spaceId as string);
  const pageLoading = ref(false);
  const currentStep = ref(1);
  const isSubmitting = ref(false);
  const formRef = ref<InstanceType<typeof Form> | null>(null);

  const steps = [
    { title: t('基本信息'), icon: 1 },
    { title: t('可选设置'), icon: 2 },
  ];

  const NAME_PATTERN = /^[a-z][a-z0-9-]{0,61}[a-z0-9]$/;

  const createMode = ref<'blank' | 'template'>(route.query.mode === 'template' ? 'template' : 'blank');
  const templates = ref<EnvironmentTemplate[]>([]);
  const templatesLoading = ref(false);
  const selectedTemplateId = ref(typeof route.query.templateId === 'string' ? route.query.templateId : '');
  const selectedTemplate = ref<EnvironmentTemplate>();
  const templateDetailLoading = ref(false);
  const templateVariables = ref(new Map<string, string>());
  const deployAfterCreate = ref(false);
  const templatePreviewLoading = ref(false);
  const templatePreview = ref<CreateEnvironmentResponse>();
  const templateError = ref('');
  const templateCreatedWithDeployError = ref<{ error: string; id: string }>();
  let templatePreviewVersion = 0;

  const form = reactive({
    name: '',
    displayName: '',
    description: '',
  });

  const selectedBcsProjectCode = ref('');
  const bcsSourceType = ref(BCS_SOURCE_NONE);
  const spaceNumberingConfig = ref<null | SpaceNumberingConfig>(null);
  const spaceNumberingSummary = ref<null | SpaceNumberingSummary>(null);
  const numberingMode = ref<'none' | 'request'>('none');
  const requestedNumberCount = ref<number>(1);
  const spaceNumberingMaxCount = computed(() => spaceNumberingConfig.value?.max_count || 32);

  watch(bcsSourceType, sourceType => {
    if (sourceType !== BCS_SOURCE_BIND) {
      selectedBcsProjectCode.value = '';
    }
  });

  const formRules = {
    name: [
      { required: true, message: t('环境标识不能为空'), trigger: 'blur' },
      {
        validator: (val: string) => NAME_PATTERN.test(val),
        message: t('以小写字母开头，仅包含小写字母、数字和连字符，长度 2-63 字符'),
        trigger: 'blur',
      },
    ],
    displayName: [{ required: true, message: t('显示名称不能为空'), trigger: 'blur' }],
  };

  const basicReady = computed(() => {
    const baseOk = NAME_PATTERN.test(form.name.trim()) && !!form.displayName.trim();
    if (!baseOk) return false;
    if (createMode.value === 'template') {
      return !!(selectedTemplate.value?.enabled && !templateDetailLoading.value && !templatesLoading.value);
    }
    return true;
  });

  const templatePayload = computed<CreateEnvironmentFromTemplateRequest>(() => ({
    spaceId: spaceId.value,
    templateId: selectedTemplateId.value,
    templateVersion: selectedTemplate.value?.version,
    name: form.name.trim(),
    displayName: form.displayName.trim(),
    description: form.description,
    bcsProject: selectedBcsProjectCode.value ? { projectCode: selectedBcsProjectCode.value } : undefined,
    numbering: numberingMode.value === 'request' ? { count: Number(requestedNumberCount.value) } : undefined,
    variables: Object.fromEntries([...templateVariables.value].filter(([, entry]) => entry !== '')),
    deploy: deployAfterCreate.value,
  }));

  watch(
    [templatePayload, createMode],
    () => {
      templatePreviewVersion++;
      templatePreview.value = undefined;
      templatePreviewLoading.value = false;
      templateError.value = '';
    },
    { deep: true },
  );

  async function loadEnabledTemplates() {
    if (templatesLoading.value || templates.value.length > 0) return;
    templatesLoading.value = true;
    templateError.value = '';
    try {
      const rows: EnvironmentTemplate[] = [];
      for (let page = 1; ; page++) {
        const result = await ListTemplates({ spaceId: spaceId.value, enabled: true, page, pageSize: 100 });
        const batch = result.templates || [];
        rows.push(...batch);
        if (!batch.length || rows.length >= (result.total ?? rows.length)) break;
      }
      templates.value = rows;
    } catch (err) {
      templateError.value = extractErrorMessage(err);
    } finally {
      templatesLoading.value = false;
    }
  }

  watch(
    createMode,
    mode => {
      if (mode === 'template') {
        void loadEnabledTemplates();
      }
    },
    { immediate: true },
  );

  watch(
    selectedTemplateId,
    async (templateId, _, onCleanup) => {
      let cancelled = false;
      onCleanup(() => {
        cancelled = true;
      });
      selectedTemplate.value = undefined;
      templateVariables.value.clear();
      templateDetailLoading.value = false;
      if (!templateId) return;
      templateDetailLoading.value = true;
      try {
        const result = await GetTemplate({ spaceId: spaceId.value, templateId });
        if (cancelled) return;
        selectedTemplate.value = result.template;
        for (const variable of result.template?.variables || []) {
          if (variable.name && !variable.sensitive) {
            setTemplateVariable(variable.name, variable.defaultValue || '');
          }
        }
      } catch (err) {
        if (!cancelled) templateError.value = extractErrorMessage(err);
      } finally {
        if (!cancelled) templateDetailLoading.value = false;
      }
    },
    { immediate: true },
  );

  async function runTemplateAction(dryRun: boolean) {
    if (
      !basicReady.value ||
      !settingsReady.value ||
      isSubmitting.value ||
      templatePreviewLoading.value ||
      (!dryRun && !templatePreview.value)
    ) {
      return;
    }
    const version = ++templatePreviewVersion;
    templateError.value = '';
    templatePreviewLoading.value = dryRun;
    isSubmitting.value = !dryRun;
    try {
      const response = await CreateEnvironmentFromTemplate({ ...templatePayload.value, dryRun });
      if (dryRun) {
        if (version === templatePreviewVersion) templatePreview.value = response;
        return;
      }
      const id = response.environment?.environmentId;
      window.dispatchEvent(new CustomEvent('space-stats-refresh'));
      if (response.deployError && id) {
        allowLeave.value = true;
        templateCreatedWithDeployError.value = { id, error: response.deployError };
        return;
      }
      if (!id) {
        Message({ theme: 'error', message: t('创建环境失败：未返回环境ID') });
        return;
      }
      allowLeave.value = true;
      Message({ theme: 'success', message: response.taskId ? t('环境已创建，发布任务已提交') : t('环境创建成功') });
      await router.replace(routePaths.envDetail(spaceId.value, id));
      window.dispatchEvent(new CustomEvent('space-stats-refresh'));
    } catch (err) {
      if (!dryRun || version === templatePreviewVersion) {
        templateError.value = extractErrorMessage(err);
      }
    } finally {
      if (version === templatePreviewVersion) templatePreviewLoading.value = false;
      if (!dryRun) isSubmitting.value = false;
    }
  }

  function setTemplateVariable(name: string | undefined, value: unknown) {
    if (name) templateVariables.value.set(name, value == null ? '' : String(value));
  }

  function variableInputType(variable: TemplateVariable) {
    if (variable.sensitive) return 'password';
    if (variable.type === 'number') return 'number';
    if (/[\r\n]/.test(variable.defaultValue || '') || /^avatar_(?:env_)?file_\d+$/.test(variable.name || '')) {
      return 'textarea';
    }
    return 'text';
  }
  const settingsReady = computed(() => {
    if (bcsSourceType.value === BCS_SOURCE_BIND && !selectedBcsProjectCode.value) return false;
    if (numberingMode.value !== 'request') return true;
    const count = Number(requestedNumberCount.value);
    return Number.isInteger(count) && count >= 1 && count <= spaceNumberingMaxCount.value;
  });
  const hasUnsavedChanges = computed(() => !!(form.name || form.displayName || form.description));
  const allowLeave = ref(false);

  const onBeforeUnload = (e: BeforeUnloadEvent) => {
    if (hasUnsavedChanges.value) {
      e.preventDefault();
    }
  };

  onBeforeRouteLeave(
    () => allowLeave.value || !hasUnsavedChanges.value || window.confirm(t('当前页面有未保存的更改，确定要离开吗？')),
  );

  onBeforeUnmount(() => window.removeEventListener('beforeunload', onBeforeUnload));

  const goNext = async () => {
    try {
      await formRef.value?.validate();
      currentStep.value = 2;
    } catch {
      // 表单组件展示校验错误。
    }
  };

  const create = async () => {
    if (isSubmitting.value || !basicReady.value || !settingsReady.value || allowLeave.value) return;
    isSubmitting.value = true;
    try {
      const result = await CreateEnvironment({
        spaceId: spaceId.value,
        name: form.name.trim(),
        displayName: form.displayName.trim(),
        description: form.description,
        ...(selectedBcsProjectCode.value ? { bcsProject: { projectCode: selectedBcsProjectCode.value } } : {}),
        ...(numberingMode.value === 'request' ? { numbering: { count: Number(requestedNumberCount.value) } } : {}),
      });
      const id = result.environment?.environmentId;
      if (!id) {
        Message({ theme: 'error', message: t('创建环境失败：未返回环境ID') });
        return;
      }
      allowLeave.value = true;
      Message({ theme: 'success', message: t('环境创建成功') });
      await router.replace(routePaths.envDetail(spaceId.value, id));
      window.dispatchEvent(new CustomEvent('space-stats-refresh'));
    } catch (error) {
      console.error('创建环境失败', error);
    } finally {
      isSubmitting.value = false;
    }
  };

  function syncDisplayName() {
    if (!form.displayName && form.name) {
      form.displayName = form.name;
    }
  }

  onMounted(async () => {
    if (typeof route.query.envId === 'string' && route.query.envId) {
      await router.replace(routePaths.envDetail(spaceId.value, route.query.envId));
      return;
    }
    window.addEventListener('beforeunload', onBeforeUnload);
    pageLoading.value = true;
    try {
      const result = await GetSpaceNumbering({ spaceId: spaceId.value });
      spaceNumberingConfig.value = result.config || null;
      spaceNumberingSummary.value = result.summary || null;
    } catch {
      // 空间编号不可用时仍可创建普通环境。
    } finally {
      pageLoading.value = false;
    }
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

  :deep(.bk-radio-label) {
    display: inline-flex;
    align-items: center;
    font-size: 13px;
    line-height: 18px;
  }
</style>
