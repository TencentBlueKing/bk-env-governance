<template>
  <bk-sideslider
    :is-show="isShow"
    :quick-close="false"
    :title="templateId ? t('编辑模板') : t('新建模板')"
    :width="840"
    @update:is-show="isShow = $event"
  >
    <div
      v-bkloading="{ loading: detailLoading }"
      class="p-6"
    >
      <bk-form
        form-type="vertical"
        :model="form"
      >
        <div class="grid grid-cols-2 gap-x-4">
          <bk-form-item
            :label="t('模板标识')"
            required
          >
            <bk-input
              v-model="form.name"
              :placeholder="t('小写字母、数字与中划线')"
            />
          </bk-form-item>
          <bk-form-item
            :label="t('显示名称')"
            required
          >
            <bk-input
              v-model="form.displayName"
              :maxlength="256"
            />
          </bk-form-item>
          <bk-form-item
            :label="t('版本')"
            required
          >
            <bk-input
              v-model="form.version"
              :maxlength="32"
            />
          </bk-form-item>
          <bk-form-item :label="t('启用')">
            <bk-switcher v-model="form.enabled" />
          </bk-form-item>
        </div>
        <bk-form-item :label="t('描述')">
          <bk-input
            v-model="form.description"
            type="textarea"
          />
        </bk-form-item>
        <bk-form-item :label="t('模板参数')">
          <bk-table :data="form.variables">
            <bk-table-column
              :label="t('参数名称')"
              min-width="100"
            >
              <template #default="{ row }">
                <bk-input v-model="row.name" />
              </template>
            </bk-table-column>
            <bk-table-column
              :label="t('类型')"
              min-width="105"
            >
              <template #default="{ row }">
                <bk-select
                  v-model="row.type"
                  :clearable="false"
                >
                  <bk-option
                    v-for="type in variableTypes"
                    :id="type"
                    :key="type"
                    :name="type"
                  />
                </bk-select>
              </template>
            </bk-table-column>
            <bk-table-column
              :label="t('默认值')"
              min-width="100"
            >
              <template #default="{ row }">
                <bk-input
                  v-model="row.defaultValue"
                  :disabled="row.sensitive"
                />
              </template>
            </bk-table-column>
            <bk-table-column
              :label="t('描述')"
              min-width="105"
            >
              <template #default="{ row }">
                <bk-input v-model="row.description" />
              </template>
            </bk-table-column>
            <bk-table-column
              :label="t('必填')"
              width="70"
            >
              <template #default="{ row }">
                <bk-checkbox v-model="row.required" />
              </template>
            </bk-table-column>
            <bk-table-column
              :label="t('操作')"
              width="150"
            >
              <template #default="{ row }">
                <bk-button
                  class="mr-3"
                  :disabled="!canCopyReference(row.name)"
                  text
                  theme="primary"
                  @click="copyReference(row.name)"
                  >{{ t('复制引用') }}</bk-button
                >
                <bk-button
                  text
                  theme="danger"
                  @click="removeVariable(row)"
                  >{{ t('删除') }}</bk-button
                >
              </template>
            </bk-table-column>
          </bk-table>
          <bk-button
            class="mt-2"
            text
            theme="primary"
            @click="addVariable"
            >{{ t('添加模板参数') }}</bk-button
          >
        </bk-form-item>
        <bk-form-item
          label="Manifest YAML"
          required
        >
          <textarea
            v-model="form.manifestYaml"
            aria-label="Manifest YAML"
            class="template-yaml-editor"
            spellcheck="false"
          />
          <p class="mt-1 text-xs text-content">
            {{ t('使用「复制引用」将模板参数粘贴为组件 inputConfig 中的完整字段值。') }}
          </p>
        </bk-form-item>
      </bk-form>
      <p
        v-if="error"
        class="mt-3 text-danger"
        role="alert"
      >
        {{ error }}
      </p>
    </div>
    <template #footer>
      <bk-button
        :disabled="!valid || detailLoading"
        :loading="saving"
        theme="primary"
        @click="save"
      >
        {{ t('保存') }}
      </bk-button>
      <bk-button
        class="ml-2"
        :disabled="saving"
        @click="isShow = false"
        >{{ t('取消') }}</bk-button
      >
    </template>
  </bk-sideslider>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { useClipboard } from '@vueuse/core';
  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { GetTemplate, RegisterTemplate, UpdateTemplate } from '@/api/environmentservice/api';
  import { extractErrorMessage } from '@/api/errors';

  import type { TemplateVariable } from '@/api/environmentservice/types';

  const props = defineProps<{ spaceId: string; templateId?: string }>();
  const emit = defineEmits<{ saved: [] }>();
  const isShow = defineModel<boolean>('isShow', { required: true });
  const { t } = useI18n();
  const { copy } = useClipboard({ legacy: true });
  const detailLoading = ref(false);
  const detailReady = ref(false);
  const saving = ref(false);
  const error = ref('');
  const variableTypes = ['string', 'number', 'boolean'];
  const reservedNames = new Set(['__proto__', 'constructor', 'prototype']);
  const initialForm = () => ({
    name: '',
    displayName: '',
    description: '',
    version: '1.0.0',
    enabled: true,
    variables: [] as TemplateVariable[],
    manifestYaml: 'version: "2"\nkind: Environment\nmetadata: {}\nresources: []\ncomponents: []\napplications: []\n',
  });
  const form = ref(initialForm());
  const valid = computed(
    () =>
      detailReady.value &&
      !!(
        form.value.name.trim() &&
        form.value.displayName.trim() &&
        form.value.version.trim() &&
        form.value.manifestYaml.trim()
      ),
  );

  watch([isShow, () => props.templateId], async ([open, templateId], _, onCleanup) => {
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    if (!open) return;
    form.value = initialForm();
    error.value = '';
    detailReady.value = !templateId;
    detailLoading.value = !!templateId;
    if (!templateId) return;
    try {
      const { template } = await GetTemplate({ spaceId: props.spaceId, templateId });
      if (cancelled || !template) return;
      form.value = {
        name: template.name || '',
        displayName: template.displayName || '',
        description: template.description || '',
        version: template.version || '',
        enabled: !!template.enabled,
        variables: template.variables || [],
        manifestYaml: template.manifestYaml || '',
      };
      detailReady.value = true;
    } catch (err) {
      if (!cancelled) error.value = extractErrorMessage(err);
    } finally {
      if (!cancelled) detailLoading.value = false;
    }
  });

  function addVariable() {
    form.value.variables.push({ name: '', type: 'string', defaultValue: '', description: '', required: false });
  }

  function canCopyReference(name?: string): name is string {
    return !!name && /^[a-zA-Z_][a-zA-Z0-9_-]*$/.test(name) && !reservedNames.has(name);
  }

  async function copyReference(name?: string) {
    if (!canCopyReference(name)) return;
    try {
      await copy(`'{{ templateVar "${name}" }}'`);
      Message({ theme: 'success', message: t('引用已复制') });
    } catch {
      Message({ theme: 'error', message: t('复制失败，请手动复制') });
    }
  }

  function removeVariable(variable: TemplateVariable) {
    form.value.variables = form.value.variables.filter(item => item !== variable);
  }

  async function save() {
    if (!valid.value || saving.value) return;
    saving.value = true;
    error.value = '';
    const payload = {
      ...form.value,
      spaceId: props.spaceId,
      name: form.value.name.trim(),
      variables: form.value.variables.map(variable =>
        variable.sensitive ? { ...variable, defaultValue: undefined } : variable,
      ),
    };
    try {
      if (props.templateId) {
        await UpdateTemplate({ ...payload, templateId: props.templateId, replaceVariables: true });
      } else {
        await RegisterTemplate(payload);
      }
      isShow.value = false;
      emit('saved');
    } catch (err) {
      error.value = extractErrorMessage(err);
    } finally {
      saving.value = false;
    }
  }
</script>

<style scoped>
  .template-yaml-editor {
    display: block;
    width: 100%;
    min-height: 230px;
    padding: 10px 12px;
    resize: vertical;
    border: 1px solid #c4c6cc;
    border-radius: 2px;
    font-family: monospace;
    line-height: 1.65;
  }
</style>
