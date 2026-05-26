<template>
  <bk-sideslider
    v-model:is-show="localVisible"
    :quick-close="!!isReadonly"
    :title="title"
    :width="700"
    @closed="handleClose"
  >
    <template #default>
      <div class="pt-5 px-6 pb-3">
        <bk-form
          ref="baseFormRef"
          form-type="vertical"
          :model="baseFormData"
          :rules="baseFormRules"
        >
          <bk-form-item
            :label="t('名称')"
            property="name"
            required
          >
            <bk-input
              v-model="baseFormData.name"
              :disabled="!isNameEditable"
              :placeholder="instanceNameRuleMessage"
            />
          </bk-form-item>

          <bk-form-item
            :label="t('显示名称')"
            property="displayName"
          >
            <bk-input
              v-model="baseFormData.displayName"
              :disabled="isReadonly"
              :placeholder="t('请输入显示名称')"
            />
          </bk-form-item>

          <bk-form-item
            :label="t('提供方')"
            property="provider"
            required
          >
            <bk-input
              v-model="baseFormData.provider"
              disabled
            />
          </bk-form-item>

          <bk-form-item
            v-if="showInstanceTypeSelector"
            :label="t('实例类型')"
            property="instanceType"
            required
          >
            <bk-select
              v-model="baseFormData.instanceType"
              :clearable="false"
              :disabled="instanceTypeDisabled"
              :placeholder="instanceTypePlaceholder"
              :popover-options="{ disableTeleport: true }"
              @change="handleInstanceTypeChange"
            >
              <bk-option
                v-for="item in instanceTypeOptions"
                :key="item.key"
                :label="item.title"
                :value="item.key"
              />
            </bk-select>
          </bk-form-item>
        </bk-form>

        <div class="mt-5">
          <div class="text-sm font-semibold text-title mb-3">{{ t('输入参数') }}</div>
          <div
            v-if="!dynamicInputSchema || !Object.keys(dynamicInputSchema.properties || {}).length"
            class="text-center text-text-light py-6 text-sm"
          >
            {{ noSchemaMessage }}
          </div>
          <BkSchemaForm
            v-else
            ref="schemaFormRef"
            v-model="formConfig"
            :context="schemaFormContext"
            :disabled="isReadonly"
            form-type="vertical"
            :http-adapter="formHttpAdapter"
            :schema="clonedDynamicInputSchema"
          />
        </div>

        <div class="mt-5">
          <SchemaTable
            :component-ref="componentRef"
            :output-values="isReadonly ? activeNode?.metadata?.outputValues : undefined"
            :schema="outputSchema"
            :title="t('输出参数')"
          />
        </div>
      </div>
    </template>
    <template #footer>
      <div class="flex justify-end gap-3">
        <bk-button @click="handleClose">{{ isReadonly ? t('关闭') : t('取消') }}</bk-button>
        <bk-button
          v-if="!isReadonly"
          theme="primary"
          @click="handleSubmit"
          >{{ t('保存') }}</bk-button
        >
      </div>
    </template>
  </bk-sideslider>
</template>

<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, ref, watch, watchEffect } from 'vue';

  import createForm from '@blueking/bkui-form';
  import { Form } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { useDagEditor } from '../composables/context';
  import { canUseCreateSchema, resolveInstanceName } from '../composables/helpers';
  import { useDagNodes } from '../composables/useDagNodes';
  import { SUGGESTION_TEMPLATE, useUpstreamHints } from '../composables/useUpstreamHints';
  import { buildSchemaFormContext } from './configFormContext';
  import { resolveInputSchemaForConfigForm } from './configSchema';
  import DateTimeStringPicker from './dateTimeStringPicker';
  import { formatDateTimeValue } from './dateTimeValue';
  import { patchSchemaForSchemaForm } from './schemaValidatorBypass';
  import httpClient from '@/api/http-client';
  import SchemaTable from '@/components/common/SchemaTable.vue';

  import type { InstanceTypeOption, JSONSchema } from '../types';
  import type { DatePickerValue } from './dateTimeValue';

  import '@blueking/bkui-form/dist/style.css';

  const BkSchemaForm = createForm({
    components: {
      dateTimeStringPicker: DateTimeStringPicker,
    },
  });

  // URL → { paramKey: formFieldName } 映射表，由 watchEffect 在 schema 变化时提前填充
  const remoteParamFieldMap = ref<Record<string, Record<string, string>>>({});

  const normalizeFormConfigForSchema = (config: Record<string, unknown>, schema: JSONSchema | null) => {
    if (!schema?.properties) return config;
    return Object.fromEntries(
      Object.entries(config).map(([key, value]) => {
        const fieldDef = schema.properties?.[key];
        const uiComp = fieldDef?.['ui:component'] as Record<string, unknown> | undefined;
        if (uiComp?.name === 'bk-date-picker' || uiComp?.name === 'dateTimeStringPicker') {
          return [key, formatDateTimeValue(value as DatePickerValue)];
        }
        return [key, value];
      }),
    );
  };

  const formHttpAdapter = {
    request: async (
      url: string,
      config?: Partial<{ method: string; params: Record<string, unknown> }> & Record<string, unknown>,
    ) => {
      const filteredParams: Record<string, unknown> = {};
      if (config?.params) {
        Object.entries(config.params as Record<string, unknown>).forEach(([key, val]) => {
          if (val !== '' && val !== null && val !== undefined) {
            filteredParams[key] = val;
          }
        });
      }

      // bkui-form 会原地修改 remoteConfig.params 对象（将表达式字符串替换为首次求值的结果），
      // 导致切换依赖字段后再次 $loadDataSource 时传入的仍是旧值。
      // 通用处理：根据 remoteParamFieldMap 中记录的模板映射，始终从当前 formConfig 中取最新值。
      const currentData = formConfig.value as Record<string, unknown>;
      // schema 中存储的是相对路径，adapter 收到的是完整 URL，用 includes 做路径匹配
      const fieldMap = Object.entries(remoteParamFieldMap.value).find(([key]) => url.includes(key))?.[1];
      if (fieldMap) {
        for (const [paramKey, fieldName] of Object.entries(fieldMap)) {
          const currentVal = currentData[fieldName];
          if (currentVal !== undefined && currentVal !== '') {
            filteredParams[paramKey] = currentVal;
          } else {
            delete filteredParams[paramKey];
          }
        }
      }

      const response = await httpClient.request({
        url,
        method: (config?.method as string) || 'get',
        params: filteredParams,
      });
      const rawData = response.data;

      const dataMapping = (config as Record<string, unknown>)?.dataMapping as
        | undefined
        | { dataKey?: string; labelKey?: string; valueKey?: string };
      if (dataMapping && typeof dataMapping === 'object') {
        const { dataKey = 'data', labelKey = 'label', valueKey = 'value' } = dataMapping;
        const list = (rawData as Record<string, unknown>)?.[dataKey] as Record<string, unknown>[] | undefined;
        return (list || []).map(item => ({ ...item, label: item[labelKey], value: item[valueKey] }));
      }

      return rawData;
    },
    responseParse: (res: unknown) => res,
  };

  const { t } = useI18n();
  const ctx = useDagEditor();
  const dagNodes = useDagNodes(ctx);
  const INSTANCE_NAME_PATTERN = /^[A-Za-z][A-Za-z0-9_]*$/;

  const localVisible = ref(false);
  const activeNodeId = ref<null | string>(null);

  // 收集上游节点提示值
  const { suggestions } = useUpstreamHints(ctx, activeNodeId);
  const formConfig = ref<Record<string, unknown>>({});
  const schemaFormRef = ref<InstanceType<typeof BkSchemaForm> | null>(null);
  const baseFormRef = ref<InstanceType<typeof Form> | null>(null);

  const baseFormData = ref({
    name: '',
    displayName: '',
    provider: '',
    instanceType: '',
  });
  const instanceNameRuleMessage = computed(() => t('英文开头，仅支持英文、数字和下划线'));

  const baseFormRules = computed(() => ({
    name: isNameEditable.value
      ? [
          {
            required: true,
            message: t('请输入名称'),
            trigger: 'blur',
          },
          {
            validator: (value: string) => !value || INSTANCE_NAME_PATTERN.test(value),
            message: instanceNameRuleMessage.value,
            trigger: 'blur',
          },
          {
            validator: (value: string) => {
              if (!value) return true;
              return !ctx.nodes.value.some(
                node =>
                  node.id !== activeNodeId.value && resolveInstanceName(node).toLowerCase() === value.toLowerCase(),
              );
            },
            message: t('名称已存在，请使用不同的名称'),
            trigger: 'blur',
          },
        ]
      : [],
    displayName: [],
    provider: [
      {
        required: true,
        message: t('请选择提供方'),
        trigger: 'change',
      },
    ],
    instanceType: [
      {
        required: true,
        message: t('请选择实例类型'),
        trigger: 'change',
      },
    ],
  }));

  const isReadonly = computed(() => ctx.isReadOnly.value);
  const isNameEditable = computed(() => !isReadonly.value && canUseCreateSchema(activeNode.value));

  // 深拷贝 suggestions，防止 bkui-form executeExpression 原地修改污染原始数据。
  // 使用 computed 缓存：只有 suggestions 引用变化时才重新深拷贝，
  // 避免画布其他无关操作（如拖拽、边变动）触发 schemaFormContext 重算时产生不必要的拷贝。
  const clonedSuggestions = computed(() => JSON.parse(JSON.stringify(suggestions.value)));

  const schemaFormContext = computed(() =>
    buildSchemaFormContext({
      bkBizId: ctx.bkBizId.value,
      environmentId: ctx.environmentId.value,
      spaceId: ctx.spaceId.value,
      upstreamSuggestions: clonedSuggestions.value,
      suggestionTemplate: suggestions.value.length > 0 ? SUGGESTION_TEMPLATE : undefined,
    }),
  );

  const activeNode = computed(() => ctx.allNodes.value.find(node => node.id === activeNodeId.value) || null);
  const activeTemplate = computed(() => {
    if (!activeNode.value) return null;
    return activeNode.value.templateData || ctx.templateMap.value.get(activeNode.value.templateId) || null;
  });

  const title = computed(() => activeNode.value?.displayName || t('组件配置'));

  const instanceTypeOptions = computed<InstanceTypeOption[]>(() => {
    if (!activeNode.value || !activeTemplate.value) return [];
    const nodeType = activeTemplate.value.type;
    const nodeProvider =
      baseFormData.value.provider || activeNode.value.provider || activeTemplate.value.provider || '';
    const candidates = ctx.templates.value.filter(tpl => {
      if (tpl.type !== nodeType) return false;
      if (nodeProvider && tpl.provider && tpl.provider !== nodeProvider) return false;
      return true;
    });
    const orderedTemplates = [activeTemplate.value, ...candidates.filter(tpl => tpl.id !== activeTemplate.value?.id)];
    const merged: InstanceTypeOption[] = [];
    const seenKeys = new Set<string>();
    orderedTemplates.forEach(tpl => {
      (tpl.instanceTypes || []).forEach(item => {
        if (!item?.key || seenKeys.has(item.key)) return;
        seenKeys.add(item.key);
        merged.push({ ...item, templateId: item.templateId || tpl.id });
      });
    });
    return merged;
  });

  const showInstanceTypeSelector = computed(() => instanceTypeOptions.value.length > 1);
  const instanceTypeDisabled = computed(() => isReadonly.value || !baseFormData.value.provider);
  const instanceTypePlaceholder = computed(() =>
    baseFormData.value.provider ? t('请选择实例类型') : t('请先选择提供方'),
  );

  const selectedInstanceTypeData = computed(() => {
    if (!baseFormData.value.instanceType) return null;
    return instanceTypeOptions.value.find(item => item.key === baseFormData.value.instanceType) || null;
  });

  const dynamicInputSchema = computed<JSONSchema | null>(() => {
    return resolveInputSchemaForConfigForm({
      activeTemplate: activeTemplate.value,
      canUseCreate: canUseCreateSchema(activeNode.value),
      instanceTypeData: selectedInstanceTypeData.value,
      isReadonly: isReadonly.value,
    });
  });

  // 传给 BkSchemaForm 的 schema 会先做深拷贝与 validator 兼容处理，防止 bkui-form 原地修改污染原始对象。
  // 这样 dynamicInputSchema.value 始终保留模板字符串，watchEffect 每次都能正确提取映射。
  // 同时为 string 类型且无显式 ui:component.name 的字段注入 suggestions 配置，
  // 利用 bkui-form InputWidget 原生的输入提示功能展示上游变量。
  // 注意：始终注入 suggestions 表达式（不论当前是否有上游节点），保持 schema 结构稳定，
  // 避免 suggestions 从空变为非空时 schema 变化导致 BkSchemaForm 重初始化丢失用户输入。
  const clonedDynamicInputSchema = computed<JSONSchema | null>(() => {
    const schema = dynamicInputSchema.value;
    if (!schema) return null;
    const cloned = patchSchemaForSchemaForm(schema);

    // 注入上游提示（通过 context 全局引用，bkui-form 表达式自动响应变化）
    if (cloned.properties) {
      for (const [_fieldName, fieldDef] of Object.entries(cloned.properties)) {
        // 仅对 string 类型字段注入
        if (fieldDef.type !== 'string') continue;

        // 跳过已有显式 ui:component.name 的字段（如 select、radio 等）
        const uiComp = fieldDef['ui:component'] as Record<string, unknown> | undefined;
        if (uiComp?.name) continue;

        // 跳过已配置 suggestions 或 suggestionsLoader 的字段
        if (uiComp?.suggestions || uiComp?.suggestionsLoader) continue;

        // 注入 suggestions 引用（通过 $context 表达式），保留原有 ui:component 属性
        (fieldDef as Record<string, unknown>)['ui:component'] = {
          ...(uiComp || {}),
          suggestions: '{{$context.upstreamSuggestions}}',
          suggestionTemplate: '{{$context.suggestionTemplate}}',
        };
      }
    }

    return cloned;
  });

  // 在 BkSchemaForm 挂载（并通过 init reactions 原地修改 params）之前，
  // 从 schema 中提取所有 "{{ $rootData.FIELD }}" 模板映射，供 formHttpAdapter 通用刷新使用。
  watchEffect(
    () => {
      const schema = dynamicInputSchema.value;
      if (!schema?.properties) {
        remoteParamFieldMap.value = {};
        return;
      }
      const mapping: Record<string, Record<string, string>> = {};
      for (const fieldDef of Object.values(schema.properties as Record<string, unknown>)) {
        const uiComp = (fieldDef as Record<string, unknown>)['ui:component'] as Record<string, unknown> | undefined;
        const rc = uiComp?.remoteConfig as Record<string, unknown> | undefined;
        const rcUrl = rc?.url as string | undefined;
        const rcParams = rc?.params as Record<string, unknown> | undefined;
        if (!rcUrl || !rcParams) continue;
        for (const [pKey, pVal] of Object.entries(rcParams)) {
          const m = String(pVal).match(/\{\{\s*\$rootData\.(\w+)\s*\}\}/);
          if (m) {
            mapping[rcUrl] ??= {};
            mapping[rcUrl][pKey] = m[1];
          }
        }
      }
      remoteParamFieldMap.value = mapping;
    },
    { flush: 'sync' },
  );

  const noSchemaMessage = computed(() => {
    if (!baseFormData.value.instanceType) return t('请先选择实例类型');
    if (!canUseCreateSchema(activeNode.value) && !selectedInstanceTypeData.value?.updateInputSchema) {
      return t('当前实例已成功部署，不支持编辑配置或者修改依赖');
    }
    return t('该组件无需配置参数');
  });

  const outputSchema = computed<JSONSchema>(() => {
    const itData = selectedInstanceTypeData.value;
    if (isReadonly.value && itData?.getOutputSchema) return itData.getOutputSchema;
    if (itData?.outputSchema) return itData.outputSchema;
    return activeTemplate.value?.outputSchema || {};
  });

  const componentRef = computed(
    () => activeNode.value?.metadata?.instanceName || activeNode.value?.displayName || activeNode.value?.refName || '',
  );

  const openForm = (nodeId: string) => {
    activeNodeId.value = nodeId;
    localVisible.value = true;
  };

  ctx.on('node:dblclick', openForm);

  const handleOpenConfigEvent = (e: Event) => {
    const nodeId = (e as CustomEvent<{ nodeId: string }>).detail?.nodeId;
    if (nodeId) openForm(nodeId);
  };
  window.addEventListener('dag-node-open-config', handleOpenConfigEvent);

  onBeforeUnmount(() => {
    ctx.off('node:dblclick', openForm);
    window.removeEventListener('dag-node-open-config', handleOpenConfigEvent);
  });

  watch(activeNode, node => {
    baseFormData.value.name = resolveInstanceName(node);
    baseFormData.value.displayName = node?.displayName || '';
    baseFormData.value.provider = node?.provider || node?.templateData?.provider || '';
    baseFormData.value.instanceType = node?.instanceType || '';
    formConfig.value = { ...(node?.config || {}) };
  });

  watch(instanceTypeOptions, options => {
    if (!options.length) return;
    if (!baseFormData.value.instanceType && options.length === 1) {
      baseFormData.value.instanceType = options[0].key;
      return;
    }
    if (baseFormData.value.instanceType && !options.some(item => item.key === baseFormData.value.instanceType)) {
      baseFormData.value.instanceType = options.length === 1 ? options[0].key : '';
    }
  });

  const handleClose = () => {
    if (localVisible.value) localVisible.value = false;
    activeNodeId.value = null;
    baseFormRef.value?.clearValidate?.();
  };

  const handleInstanceTypeChange = () => {
    const itData = selectedInstanceTypeData.value;
    if (!itData) {
      formConfig.value = {};
      return;
    }
    const schema = canUseCreateSchema(activeNode.value)
      ? itData.inputSchema || activeTemplate.value?.inputSchema
      : itData.updateInputSchema;
    if (!schema?.properties) {
      formConfig.value = {};
      return;
    }
    const defaults: Record<string, unknown> = {};
    for (const [key, prop] of Object.entries(schema.properties)) {
      const p = prop as { default?: unknown };
      if (p.default !== undefined) {
        defaults[key] = p.default;
      }
    }
    formConfig.value = defaults;
  };

  const handleSubmit = async () => {
    if (isReadonly.value || !activeNodeId.value) {
      handleClose();
      return;
    }

    const baseValid = await baseFormRef.value?.validate?.().catch(() => false);
    if (!baseValid) return;

    if (dynamicInputSchema.value && Object.keys(dynamicInputSchema.value.properties || {}).length) {
      formConfig.value = normalizeFormConfigForSchema(formConfig.value || {}, dynamicInputSchema.value);
      await nextTick();
      const valid = schemaFormRef.value?.validateForm?.();
      if (!valid) {
        await nextTick();
        const errorEl = schemaFormRef.value?.$el?.querySelector?.(
          '.bk-schema-form-item__error-tips',
        ) as HTMLElement | null;
        errorEl?.closest('.bk-form-item')?.scrollIntoView({ behavior: 'smooth', block: 'center' });
        return;
      }
    }

    // 在关闭表单之前先捕获所有需要的值，避免关闭后 computed 失效
    const currentNodeId = activeNodeId.value;
    const currentName = baseFormData.value.name.trim();
    const currentIsNewNode = canUseCreateSchema(activeNode.value);
    const currentDisplayName = baseFormData.value.displayName;
    const currentProvider = baseFormData.value.provider;
    const currentInstanceType = baseFormData.value.instanceType;
    const allowedKeys = new Set(Object.keys(dynamicInputSchema.value?.properties || {}));
    const filteredFormConfig = Object.fromEntries(
      Object.entries(formConfig.value || {}).filter(([key]) => allowedKeys.size === 0 || allowedKeys.has(key)),
    );
    const currentFormConfig = normalizeFormConfigForSchema(filteredFormConfig, dynamicInputSchema.value);
    const currentTemplate = activeTemplate.value;
    const currentInstanceTypeOptions = instanceTypeOptions.value;

    let nextTemplate = currentTemplate;

    if (
      currentTemplate &&
      currentInstanceType &&
      !(currentTemplate.instanceTypes || []).some(item => item.key === currentInstanceType)
    ) {
      const matchedTemplateId = currentInstanceTypeOptions.find(
        (item: InstanceTypeOption) => item.key === currentInstanceType,
      )?.templateId;
      const matchedTemplate = ctx.templates.value.find(
        tpl => tpl.id === matchedTemplateId || (tpl.instanceTypes || []).some(item => item.key === currentInstanceType),
      );
      if (matchedTemplate) nextTemplate = matchedTemplate;
    }

    // 先关闭表单再更新节点，防止节点更新触发 watcher 导致表单重渲染时 datasource 未加载报错
    localVisible.value = false;
    activeNodeId.value = null;

    await dagNodes.updateNode(currentNodeId, {
      ...(currentIsNewNode ? { name: currentName } : {}),
      displayName: currentDisplayName,
      config: currentFormConfig,
      provider: currentProvider,
      instanceType: currentInstanceType,
      ...(nextTemplate && nextTemplate.id !== currentTemplate?.id
        ? { templateId: nextTemplate.id, templateData: nextTemplate }
        : {}),
    });
  };
</script>

<style scoped>
  :deep(.bk-modal-body),
  :deep(.bk-modal-content) {
    overflow: visible;
  }
</style>
