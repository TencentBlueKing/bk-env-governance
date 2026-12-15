<template>
  <bk-sideslider
    :is-show="isShow"
    :quick-close="false"
    :title="t('从模板创建环境')"
    :width="760"
    @update:is-show="isShow = $event"
  >
    <div class="p-6">
      <bk-form
        form-type="vertical"
        :model="form"
      >
        <bk-form-item
          :label="t('环境模板')"
          required
        >
          <bk-select
            v-model="form.templateId"
            filterable
            :loading="optionsLoading"
          >
            <bk-option
              v-for="item in templates"
              :id="item.templateId"
              :key="item.templateId"
              :name="`${item.displayName || item.name} · ${item.version}`"
            />
          </bk-select>
        </bk-form-item>
        <div class="grid grid-cols-2 gap-x-4">
          <bk-form-item
            :label="t('环境标识')"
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
            required
          >
            <bk-input
              v-model="form.displayName"
              :maxlength="128"
              :placeholder="t('请输入显示名称')"
            />
          </bk-form-item>
          <BcsProjectCandidateSelect
            v-if="isShow"
            v-model="form.bcsProjectCode"
            :space-id="spaceId"
          />
          <bk-form-item
            v-if="numbering?.config?.enabled"
            :label="t('申请环境编号')"
          >
            <bk-input
              v-model="form.numberCount"
              :max="numbering.config.max_count || 32"
              :min="0"
              type="number"
            />
            <p class="mt-1 text-xs text-content">
              {{ t('最大可用连续编号数量') }} {{ numbering.summary?.max_contiguous_available ?? '—' }}
            </p>
          </bk-form-item>
        </div>
        <bk-form-item :label="t('环境描述')"
          ><bk-input
            v-model="form.description"
            :placeholder="t('请输入环境描述（可选）')"
            type="textarea"
        /></bk-form-item>
        <div
          v-bkloading="{ loading: detailLoading }"
          class="grid grid-cols-2 gap-x-4"
        >
          <bk-form-item
            v-for="variable in template?.variables || []"
            :key="variable.name"
            :label="variable.name"
            :required="variable.required"
          >
            <bk-select
              v-if="variable.type === 'boolean'"
              :clearable="!variable.required"
              :model-value="form.variables.get(variable.name || '') ?? ''"
              @update:model-value="setVariable(variable.name, $event)"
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
              :model-value="form.variables.get(variable.name || '') ?? ''"
              :placeholder="variable.description || ''"
              :type="variableInputType(variable)"
              @update:model-value="setVariable(variable.name, $event)"
            />
            <p
              v-if="variable.description"
              class="mt-1 text-xs text-content"
            >
              {{ variable.description }}
            </p>
          </bk-form-item>
        </div>
        <bk-form-item>
          <bk-checkbox v-model="form.deploy">{{ t('创建后立即发布') }}</bk-checkbox>
        </bk-form-item>
      </bk-form>
      <section
        v-if="preview"
        class="mt-4 rounded-sm border border-border p-4"
      >
        <h3 class="mb-2 font-semibold">{{ t('预检结果') }}</h3>
        <p class="mb-2 text-content">{{ t('新增组件') }} {{ preview.summary?.create || 0 }}</p>
        <ul
          v-if="preview.diff?.create?.length"
          class="mb-3 grid grid-cols-2 gap-1 font-mono text-xs"
        >
          <li
            v-for="component in preview.diff.create"
            :key="component.name"
          >
            {{ component.name }}
          </li>
        </ul>
        <pre class="max-h-72 overflow-auto rounded-sm bg-[#f5f7fa] p-3 text-xs">{{ preview.renderedYaml }}</pre>
      </section>
      <p
        v-if="error"
        class="mt-3 text-danger"
        role="alert"
      >
        {{ error }}
      </p>
      <div
        v-if="created"
        class="mt-4 rounded-sm border border-warning p-4"
        role="status"
      >
        <p class="font-semibold">{{ t('环境已创建，发布失败') }}</p>
        <p class="my-2 text-content">{{ created.error }}</p>
        <router-link
          class="text-primary"
          :to="`/spaces/${spaceId}/envs/${created.id}`"
          >{{ t('进入环境重试发布') }}</router-link
        >
      </div>
    </div>
    <template #footer>
      <bk-button
        :disabled="!canSubmit || saving || !!created"
        :loading="previewLoading"
        @click="run(true)"
        >{{ t('预检') }}</bk-button
      >
      <bk-button
        class="ml-2"
        :disabled="!canSubmit || !preview || previewLoading || !!created"
        :loading="saving"
        theme="primary"
        @click="run(false)"
        >{{ t('创建环境') }}</bk-button
      >
      <bk-button
        class="ml-2"
        :disabled="saving"
        @click="isShow = false"
        >{{ t('关闭') }}</bk-button
      >
    </template>
  </bk-sideslider>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { CreateEnvironmentFromTemplate, GetTemplate, ListTemplates } from '@/api/environmentservice/api';
  import { extractErrorMessage } from '@/api/errors';
  import { GetSpaceNumbering } from '@/api/spaceservice/api';
  import BcsProjectCandidateSelect from '@/views/environment/components/BcsProjectCandidateSelect.vue';

  import type {
    CreateEnvironmentFromTemplateRequest,
    CreateEnvironmentResponse,
    EnvironmentTemplate,
    TemplateVariable,
  } from '@/api/environmentservice/types';
  import type { GetSpaceNumberingResponse } from '@/api/spaceservice/types';

  const props = defineProps<{ spaceId: string; templateId?: string }>();
  const emit = defineEmits<{ created: [] }>();
  const isShow = defineModel<boolean>('isShow', { required: true });
  const { t } = useI18n();

  const initialForm = () => ({
    templateId: props.templateId || '',
    name: '',
    displayName: '',
    description: '',
    bcsProjectCode: '',
    numberCount: 0,
    deploy: false,
    variables: new Map<string, string>(),
  });
  const form = ref(initialForm());
  const templates = ref<EnvironmentTemplate[]>([]);
  const template = ref<EnvironmentTemplate>();
  const numbering = ref<GetSpaceNumberingResponse>();
  const optionsLoading = ref(false);
  const detailLoading = ref(false);
  const previewLoading = ref(false);
  const saving = ref(false);
  const preview = ref<CreateEnvironmentResponse>();
  const created = ref<{ error: string; id: string }>();
  const error = ref('');
  let previewVersion = 0;

  const payload = computed<CreateEnvironmentFromTemplateRequest>(() => {
    const value = form.value;
    return {
      spaceId: props.spaceId,
      templateId: value.templateId,
      templateVersion: template.value?.version,
      name: value.name.trim(),
      displayName: value.displayName.trim(),
      description: value.description,
      bcsProject: value.bcsProjectCode ? { projectCode: value.bcsProjectCode } : undefined,
      numbering: Number(value.numberCount) ? { count: Number(value.numberCount) } : undefined,
      variables: Object.fromEntries([...value.variables].filter(([, entry]) => entry !== '')),
      deploy: value.deploy,
    };
  });
  const canSubmit = computed(
    () =>
      !!(
        template.value?.enabled &&
        payload.value.name &&
        payload.value.displayName &&
        !detailLoading.value &&
        !optionsLoading.value
      ),
  );

  watch(
    [payload, isShow],
    () => {
      previewVersion++;
      preview.value = undefined;
      previewLoading.value = false;
    },
    { deep: true },
  );

  async function listEnabledTemplates(cancelled: () => boolean) {
    const rows: EnvironmentTemplate[] = [];
    for (let page = 1; !cancelled(); page++) {
      const result = await ListTemplates({ spaceId: props.spaceId, enabled: true, page, pageSize: 100 });
      const batch = result.templates || [];
      rows.push(...batch);
      if (!batch.length || rows.length >= (result.total ?? rows.length)) break;
    }
    return rows;
  }

  watch(isShow, async (open, _, onCleanup) => {
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    if (!open) return;
    form.value = initialForm();
    templates.value = [];
    numbering.value = undefined;
    created.value = undefined;
    error.value = '';
    optionsLoading.value = true;
    try {
      const [enabled, numbers] = await Promise.all([
        listEnabledTemplates(() => cancelled),
        GetSpaceNumbering({ spaceId: props.spaceId }),
      ]);
      if (cancelled) return;
      templates.value = enabled;
      numbering.value = numbers;
    } catch (err) {
      if (!cancelled) error.value = extractErrorMessage(err);
    } finally {
      if (!cancelled) optionsLoading.value = false;
    }
  });

  watch([() => form.value.templateId, isShow], async ([templateId, open], _, onCleanup) => {
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    template.value = undefined;
    form.value.variables.clear();
    detailLoading.value = false;
    if (!open || !templateId) return;
    detailLoading.value = true;
    try {
      const result = await GetTemplate({ spaceId: props.spaceId, templateId });
      if (cancelled) return;
      template.value = result.template;
      for (const variable of result.template?.variables || []) {
        if (variable.name && !variable.sensitive) setVariable(variable.name, variable.defaultValue || '');
      }
    } catch (err) {
      if (!cancelled) error.value = extractErrorMessage(err);
    } finally {
      if (!cancelled) detailLoading.value = false;
    }
  });

  async function run(dryRun: boolean) {
    if (!canSubmit.value || saving.value || previewLoading.value || (!dryRun && !preview.value)) return;
    const version = ++previewVersion;
    error.value = '';
    previewLoading.value = dryRun;
    saving.value = !dryRun;
    try {
      const response = await CreateEnvironmentFromTemplate({ ...payload.value, dryRun });
      if (dryRun) {
        if (version === previewVersion) preview.value = response;
        return;
      }
      const id = response.environment?.environmentId;
      if (response.deployError && id) {
        created.value = { id, error: response.deployError };
      } else {
        if (!id) throw new Error(t('创建环境后未返回环境 ID'));
        Message({ theme: 'success', message: response.taskId ? t('环境已创建，发布任务已提交') : t('环境已创建') });
        isShow.value = false;
      }
      window.dispatchEvent(new CustomEvent('space-stats-refresh'));
      emit('created');
    } catch (err) {
      if (!dryRun || version === previewVersion) error.value = extractErrorMessage(err);
    } finally {
      if (version === previewVersion) previewLoading.value = false;
      if (!dryRun) saving.value = false;
    }
  }

  function setVariable(name: string | undefined, value: unknown) {
    if (name) form.value.variables.set(name, value == null ? '' : String(value));
  }

  function syncDisplayName() {
    if (!form.value.displayName && form.value.name) {
      form.value.displayName = form.value.name;
    }
  }

  function variableInputType(variable: TemplateVariable) {
    if (variable.sensitive) return 'password';
    if (variable.type === 'number') return 'number';
    // Avatar 文件参数即使没有多行默认值，也应允许填写多行正文。
    if (/[\r\n]/.test(variable.defaultValue || '') || /^avatar_(?:env_)?file_\d+$/.test(variable.name || '')) {
      return 'textarea';
    }
    return 'text';
  }
</script>
