<template>
  <bk-sideslider
    v-model:is-show="localVisible"
    :esc-close="!!isReadonly"
    :quick-close="!!isReadonly"
    :title="title"
    :width="720"
    @closed="handleClose"
  >
    <template #default>
      <!-- Tab 切换 -->
      <div class="border-b border-border px-6 pt-4 flex gap-6">
        <button
          v-for="tab in TABS"
          :key="tab.key"
          class="pb-2.5 text-sm border-b-2 transition-colors"
          :class="
            activeTab === tab.key
              ? 'border-primary text-primary font-medium'
              : 'border-transparent text-content hover:text-title'
          "
          type="button"
          @click="activeTab = tab.key"
        >
          {{ t(tab.label) }}
          <span
            v-if="tab.key === 'hooks' && localHooks.length > 0"
            class="ml-1 inline-flex items-center justify-center min-w-[16px] h-4 px-1 rounded-full text-[10px]"
            :class="activeTab === 'hooks' ? 'bg-primary text-white' : 'bg-[#f0f1f5] text-content'"
          >
            {{ localHooks.length }}
          </span>
        </button>
      </div>

      <!-- 配置 Tab -->
      <div
        v-show="activeTab === 'config'"
        class="px-6 py-5"
      >
        <!-- 存量 deprecated 组件：提示替代方案，但不阻断查看与编辑 -->
        <div
          v-if="isDeprecatedTemplate"
          class="readonly-hint is-warning"
        >
          {{ t('该模板已停止新建，存量实例仍可查看、修改与删除。替代方案：') }}
          {{ activeTemplate?.description }}
        </div>
        <bk-collapse
          v-model="expandedSections"
          :has-header-hover="false"
          use-block-theme
        >
          <bk-collapse-panel
            :name="CONFIG_SECTION_KEYS[0]"
            render-directive="show"
          >
            <template #header>
              <div
                class="flex items-center justify-between w-full text-[14px] font-bold text-[#4D4F56] leading-[32px] bg-[#F5F7FA] h-[32px] px-[16px] rounded-[2px] cursor-pointer"
              >
                <span>{{ t('基本信息') }}</span>
                <ChevronDown
                  class="size-3.5 shrink-0 transition-transform duration-200"
                  :class="{ 'rotate-180': expandedSections.includes(CONFIG_SECTION_KEYS[0]) }"
                />
              </div>
            </template>
            <template #content>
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
                    :placeholder="namePlaceholder"
                    @change="handleNameChange"
                  />
                  <div
                    v-if="isNameEditable"
                    class="mt-1 text-[11px] leading-4 text-text-light"
                  >
                    {{ t('仅支持小写字母、数字和下划线（_），不支持中划线（-）') }}
                  </div>
                </bk-form-item>

                <bk-form-item
                  :label="t('显示名称')"
                  property="displayName"
                >
                  <bk-input
                    v-model="baseFormData.displayName"
                    :disabled="isReadonly"
                    :placeholder="displayNamePlaceholder"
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
                    disable-scroll-to-selected-option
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
            </template>
          </bk-collapse-panel>

          <bk-collapse-panel
            :name="CONFIG_SECTION_KEYS[1]"
            render-directive="show"
          >
            <template #header>
              <div
                class="flex items-center justify-between w-full text-[14px] font-bold text-[#4D4F56] leading-[32px] bg-[#F5F7FA] h-[32px] px-[16px] rounded-[2px] cursor-pointer"
              >
                <span>{{ t('输入参数') }}</span>
                <ChevronDown
                  class="size-3.5 shrink-0 transition-transform duration-200"
                  :class="{ 'rotate-180': expandedSections.includes(CONFIG_SECTION_KEYS[1]) }"
                />
              </div>
            </template>
            <template #content>
              <div
                v-if="!dynamicInputSchema || !Object.keys(dynamicInputSchema.properties || {}).length"
                class="text-sm text-text-light py-2"
              >
                {{ noSchemaMessage }}
              </div>
              <div
                v-else
                ref="schemaFormWrapRef"
              >
                <ConfigSetRefPicker
                  v-if="!isReadonly"
                  :active="localVisible"
                  :space-id="ctx.spaceId.value || ''"
                />
                <BkSchemaForm
                  ref="schemaFormRef"
                  v-model="formConfig"
                  :context="schemaFormContext"
                  :disabled="isReadonly"
                  form-type="vertical"
                  :http-adapter="formHttpAdapter"
                  :schema="clonedDynamicInputSchema"
                />
              </div>

              <div
                v-if="showCustomAttributesSection"
                class="mt-5"
              >
                <CustomAttributesEditor
                  v-model:rows="localCustomAttributeRows"
                  :error="customAttributesError"
                  :readonly="isReadonly"
                />
              </div>
            </template>
          </bk-collapse-panel>

          <bk-collapse-panel
            :name="CONFIG_SECTION_KEYS[2]"
            render-directive="show"
          >
            <template #header>
              <div
                class="flex items-center justify-between w-full text-[14px] font-bold text-[#4D4F56] leading-[32px] bg-[#F5F7FA] h-[32px] px-[16px] rounded-[2px] cursor-pointer"
              >
                <span>{{ t('输出参数') }}</span>
                <ChevronDown
                  class="size-3.5 shrink-0 transition-transform duration-200"
                  :class="{ 'rotate-180': expandedSections.includes(CONFIG_SECTION_KEYS[2]) }"
                />
              </div>
            </template>
            <template #content>
              <SchemaTable
                :component-ref="componentRef"
                :output-values="isReadonly ? activeNode?.metadata?.outputValues : undefined"
                :schema="outputSchema"
              />
            </template>
          </bk-collapse-panel>

          <!-- 策略配置（只读）：敏感字段保留字段名并脱敏值，引导导出 YAML -->
          <bk-collapse-panel
            :name="CONFIG_SECTION_KEYS[3]"
            render-directive="show"
          >
            <template #header>
              <div class="readonly-section-head">
                <span>{{ t('策略配置（只读）') }} · {{ policyRows.length }}</span>
                <ChevronDown
                  class="size-3.5 shrink-0 transition-transform duration-200"
                  :class="{ 'rotate-180': expandedSections.includes(CONFIG_SECTION_KEYS[3]) }"
                />
              </div>
            </template>
            <template #content>
              <div class="readonly-section-body">
                <p class="readonly-hint">
                  {{ t('策略请通过 YAML 编辑，页面保存时自动原样保留，不会丢失。') }}
                </p>
                <table
                  v-if="policyRows.length"
                  class="readonly-table"
                >
                  <thead>
                    <tr>
                      <th>{{ t('策略类型') }}</th>
                      <th>{{ t('标识') }}</th>
                      <th>{{ t('配置字段') }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr
                      v-for="(row, index) in policyRows"
                      :key="`${row.type}-${index}`"
                    >
                      <td>{{ row.type }}</td>
                      <td>{{ row.key }}</td>
                      <td>{{ row.fields }}</td>
                    </tr>
                  </tbody>
                </table>
                <p
                  v-else
                  class="readonly-hint"
                >
                  {{ t('当前尚未声明策略，保存后可通过导出 YAML 添加 policies 配置。') }}
                </p>
              </div>
            </template>
          </bk-collapse-panel>

          <!-- 外部依赖（只读）：画布保存时自动保留 -->
          <bk-collapse-panel
            :name="CONFIG_SECTION_KEYS[4]"
            render-directive="show"
          >
            <template #header>
              <div class="readonly-section-head">
                <span>{{ t('外部依赖（只读）') }} · {{ externalDepRows.length }}</span>
                <ChevronDown
                  class="size-3.5 shrink-0 transition-transform duration-200"
                  :class="{ 'rotate-180': expandedSections.includes(CONFIG_SECTION_KEYS[4]) }"
                />
              </div>
            </template>
            <template #content>
              <div class="readonly-section-body">
                <p class="readonly-hint">
                  {{ t('对空间公共组件的依赖请通过 YAML 维护，画布保存时自动保留。') }}
                </p>
                <div
                  v-for="(row, index) in externalDepRows"
                  :key="`${row.name}-${index}`"
                  class="readonly-dep-row"
                >
                  <span>{{ row.name }}</span>
                  <span class="readonly-dep-tag">{{ t('空间公共组件') }}</span>
                </div>
                <p
                  v-if="!externalDepRows.length"
                  class="readonly-hint"
                >
                  {{ t('暂无外部依赖') }}
                </p>
              </div>
            </template>
          </bk-collapse-panel>
        </bk-collapse>
      </div>

      <!-- 生命周期 Hook Tab -->
      <div v-show="activeTab === 'hooks'">
        <LifecycleHookTab
          :component-type="activeComponentType"
          :hooks="localHooks"
          :readonly="isReadonly"
          :schema-form-context="schemaFormContext"
          :space-id="ctx.spaceId.value || ''"
          @update:hooks="localHooks = $event"
        />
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
  import { Form, Message } from 'bkui-vue';
  import { ChevronDown } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { useDagEditor } from '../composables/context';
  import {
    canUseCreateSchema,
    isValidInstanceName,
    resolveConfigFormIdentity,
    resolveInstanceName,
    sanitizeInstanceName,
  } from '../composables/helpers';
  import { useDagEdges } from '../composables/useDagEdges';
  import { useDagNodes } from '../composables/useDagNodes';
  import { SUGGESTION_TEMPLATE, useUpstreamHints } from '../composables/useUpstreamHints';
  import { buildSchemaFormContext } from './configFormContext';
  import {
    hasNodeSubmissionChanges,
    mergeSubmittedFormConfig,
    resolveSubmittedCustomAttributes,
  } from './configFormSubmit';
  import { resolveInputSchemaForConfigForm } from './configSchema';
  import ConfigSetRefPicker from './ConfigSetRefPicker.vue';
  import CustomAttributesEditor from './CustomAttributesEditor.vue';
  import {
    recordToRows,
    shouldShowCustomAttributesSection,
    validateCustomAttributes,
  } from './customAttributesValidator';
  import DateTimeStringPicker from './dateTimeStringPicker';
  import { formatDateTimeValue } from './dateTimeValue';
  import { resolveHooksFromSources } from './lifecycleHook';
  import LifecycleHookTab from './LifecycleHookTab.vue';
  import { resolveNamespaceActualName, syncNamespaceNameHint } from './namespaceNameInput';
  import { createRemoteSourceErrorNotifier, remoteSourceKey } from './remoteSourceErrorNotifier';
  import {
    applySchemaAnnotations,
    collectCarrierCandidates,
    collectDeployScriptOptions,
    findCarrierNodeByName,
    isRefForbidden,
  } from './schemaAnnotations';
  import { findVisibleSchemaFormErrorTips } from './schemaFormErrors';
  import { patchSchemaForSchemaForm } from './schemaValidatorBypass';
  import httpClient from '@/api/http-client';
  import SchemaTable from '@/components/common/SchemaTable.vue';

  import type { InstanceTypeOption, JSONSchema } from '../types';
  import type { AttributeRow } from './customAttributesValidator';
  import type { DatePickerValue } from './dateTimeValue';
  import type { ComponentHookSpec } from '@/api/environmentservice/types';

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

  const REMOTE_SOURCE_ERROR_DELAY_MS = 800;
  const remoteSourceErrorNotifier = createRemoteSourceErrorNotifier(
    message => Message({ theme: 'error', message }),
    REMOTE_SOURCE_ERROR_DELAY_MS,
  );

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

      const sourceKey = remoteSourceKey(url);
      const token = remoteSourceErrorNotifier.begin(sourceKey);
      let response;
      try {
        response = await httpClient.request({
          url,
          method: (config?.method as string) || 'get',
          params: filteredParams,
          interceptorErr: false,
        });
      } catch (err) {
        const { status, message } = (err ?? {}) as { message?: string; status?: number };
        if (status !== 401) {
          remoteSourceErrorNotifier.fail(sourceKey, token, message || t('数据源加载失败'));
        }
        throw err;
      }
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

  const TABS = [
    { key: 'config', label: '基本配置' },
    { key: 'hooks', label: '生命周期 Hook' },
  ] as const;
  type TabKey = (typeof TABS)[number]['key'];

  const CONFIG_SECTION_KEYS = ['base', 'input', 'output', 'policies', 'externalDeps'] as const;

  const { t } = useI18n();
  const ctx = useDagEditor();
  const dagNodes = useDagNodes(ctx);
  const dagEdges = useDagEdges(ctx);

  const localVisible = ref(false);
  const activeNodeId = ref<null | string>(null);
  const activeTab = ref<TabKey>('config');
  const expandedSections = ref<string[]>([...CONFIG_SECTION_KEYS]);

  // 生命周期 Hook 草稿（本地编辑，保存时一起提交到节点 metadata）
  const localHooks = ref<ComponentHookSpec[]>([]);

  // 自定义属性草稿（本地编辑行列表）
  const localCustomAttributeRows = ref<AttributeRow[]>([]);
  // 自定义属性校验错误提示（提交时显示）
  const customAttributesError = ref('');

  // 收集上游节点提示值
  const { suggestions } = useUpstreamHints(ctx, activeNodeId);
  const formConfig = ref<Record<string, unknown>>({});
  const schemaFormRef = ref<InstanceType<typeof BkSchemaForm> | null>(null);
  const schemaFormWrapRef = ref<HTMLElement | null>(null);
  const baseFormRef = ref<InstanceType<typeof Form> | null>(null);

  const baseFormData = ref({
    name: '',
    displayName: '',
    provider: '',
    instanceType: '',
  });
  const instanceNamePlaceholderHint = computed(() => t('英文开头，仅支持英文、数字和下划线'));
  // 示例前缀取当前组件类型，让提示贴合用户正在配置的组件
  const instanceNameExample = computed(() => {
    const base = sanitizeInstanceName(activeComponentType.value || '').toLowerCase();
    const prefix = base && isValidInstanceName(base) ? base : 'rainbow_app';
    return `${prefix}_01`;
  });
  const instanceNameRuleMessage = computed(() =>
    t('名称需以英文字母开头，仅支持英文字母、数字和下划线，如 {example}', { example: instanceNameExample.value }),
  );
  const genericDisplayNamePlaceholder = computed(() => t('请输入显示名称'));

  const baseFormRules = computed(() => ({
    name: isNameEditable.value
      ? [
          {
            required: true,
            message: t('请输入名称'),
            trigger: 'blur',
          },
          {
            validator: isValidInstanceName,
            message: instanceNameRuleMessage.value,
            // 输入过程中即时提示合法格式，不必等失焦
            trigger: ['change', 'blur'],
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
        trigger: 'blur',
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
  const showCustomAttributesSection = computed(() =>
    shouldShowCustomAttributesSection(isReadonly.value, localCustomAttributeRows.value.length),
  );
  const isNameEditable = computed(() => !isReadonly.value && canUseCreateSchema(activeNode.value));

  // 深拷贝 suggestions，防止 bkui-form executeExpression 原地修改污染原始数据。
  // 使用 computed 缓存：只有 suggestions 引用变化时才重新深拷贝，
  // 避免画布其他无关操作（如拖拽、边变动）触发 schemaFormContext 重算时产生不必要的拷贝。
  const clonedSuggestions = computed(() => JSON.parse(JSON.stringify(suggestions.value)));
  const carrierOptions = computed(() => {
    const carrier = formConfig.value?.carrier as Record<string, unknown> | undefined;
    const carrierType = typeof carrier?.type === 'string' ? carrier.type.trim().toLowerCase() : '';
    const allowedTypes = carrierType === 'cvm' || carrierType === 'sandbox' ? [carrierType] : ['cvm', 'sandbox'];
    return collectCarrierCandidates(ctx.nodes.value, activeNodeId.value, allowedTypes);
  });
  const deployScriptOptions = computed(() => collectDeployScriptOptions(formConfig.value));

  const schemaFormContext = computed(() =>
    buildSchemaFormContext({
      bcsProjectCode: ctx.bcsProjectCode.value,
      bkBizId: ctx.bkBizId.value,
      carrierOptions: carrierOptions.value.map(item => ({ ...item })),
      deployScriptOptions: deployScriptOptions.value.map(item => ({ ...item })),
      environmentId: ctx.environmentId.value,
      spaceId: ctx.spaceId.value,
      upstreamSuggestions: clonedSuggestions.value,
      suggestionTemplate: suggestions.value.length > 0 ? SUGGESTION_TEMPLATE : undefined,
    }),
  );

  const activeNode = computed(() => ctx.allNodes.value.find(node => node.id === activeNodeId.value) || null);
  const identityFields = computed(() =>
    resolveConfigFormIdentity(activeNode.value, {
      genericNamePlaceholder: instanceNamePlaceholderHint.value,
      genericDisplayNamePlaceholder: genericDisplayNamePlaceholder.value,
    }),
  );
  const namePlaceholder = computed(() => identityFields.value.namePlaceholder);
  const displayNamePlaceholder = computed(() => identityFields.value.displayNamePlaceholder);
  const activeComponentType = computed(
    () => activeTemplate.value?.type || (activeNode.value as null | { type?: string })?.type || '',
  );
  const activeTemplate = computed(() => {
    if (!activeNode.value) return null;
    return activeNode.value.templateData || ctx.templateMap.value.get(activeNode.value.templateId) || null;
  });

  const title = computed(() => activeNode.value?.displayName || t('组件配置'));

  const isDeprecatedTemplate = computed(() => activeTemplate.value?.status === 'deprecated');

  /** 只读策略表：优先读顶层透传的 metadata.policies；敏感字段保留字段名并以 ****** 脱敏，不暴露明文值。 */
  const policyRows = computed(() => {
    const config = (activeNode.value?.config ?? {}) as Record<string, unknown>;
    const inputConfig = (activeNode.value?.metadata?.inputConfig ?? {}) as Record<string, unknown>;
    const policies = (activeNode.value?.metadata?.policies ?? config.policies ?? inputConfig.policies ?? {}) as Record<
      string,
      unknown
    >;
    const formatFieldKeys = (record: Record<string, unknown>): string =>
      Object.keys(record)
        .map(field => (/secret|password|passwd|token|credential|private_key/i.test(field) ? `${field}: ******` : field))
        .join('、');
    const rows: { fields: string; key: string; type: string }[] = [];
    for (const [type, value] of Object.entries(policies)) {
      if (Array.isArray(value)) {
        value.forEach((item, index) => {
          const record = (item ?? {}) as Record<string, unknown>;
          rows.push({
            type,
            key: String(record.name ?? record.key ?? index),
            fields: formatFieldKeys(record),
          });
        });
      } else if (value && typeof value === 'object') {
        rows.push({
          type,
          key: '-',
          fields: formatFieldKeys(value as Record<string, unknown>),
        });
      }
    }
    return rows;
  });

  const externalDepRows = computed(() => {
    const deps = activeNode.value?.metadata?.externalDependencies;
    if (!Array.isArray(deps)) return [];
    return deps.map(dep => ({
      name: String(dep.componentRef || dep.componentId || '--'),
    }));
  });

  const carrierCandidates = computed(() => collectCarrierCandidates(ctx.nodes.value, activeNodeId.value));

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
  // 已部署存量组件不允许修改实例类型，与名称锁定及后端 validateCommittedCanvasUpdates 保持一致
  const instanceTypeDisabled = computed(
    () => isReadonly.value || !baseFormData.value.provider || !canUseCreateSchema(activeNode.value),
  );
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

        // 跳过声明了 x-ref: forbid 的字段（不允许填模板变量引用）
        if (isRefForbidden(fieldDef as Record<string, unknown>)) continue;

        // 跳过枚举字段：bkui-form 中 suggestions 的控件优先级高于 enum，
        // 注入后枚举会被降级为文本框；且枚举值不允许填变量表达式。
        if (Array.isArray(fieldDef.enum) && fieldDef.enum.length > 0) continue;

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

    // 消费 Schema 语义注解（x-update: immutable / recreate、应用层 carrier.name 同画布候选）
    return applySchemaAnnotations(cloned, {
      isCommitted: !canUseCreateSchema(activeNode.value),
      isReadonly: isReadonly.value,
      carrierCandidates: carrierCandidates.value,
    });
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

  // 共享集群实际名称预览：前缀模板由组件 schema 的 name 字段下发，
  // 前端不再另写一份前缀规则，也不必按组件类型硬编码判断。
  const sharedNamePrefixTemplate = computed(() => {
    const nameField = dynamicInputSchema.value?.properties?.name;
    const uiComp = nameField?.['ui:component'] as Record<string, unknown> | undefined;
    return uiComp?.sharedNamePrefixTemplate;
  });

  watch(
    () => [
      localVisible.value,
      activeTab.value,
      sharedNamePrefixTemplate.value,
      formConfig.value.cluster_mode,
      formConfig.value.name,
      schemaFormContext.value.bcsProjectCode,
      clonedDynamicInputSchema.value,
    ],
    async () => {
      if (!localVisible.value || activeTab.value !== 'config') {
        return;
      }
      await nextTick();
      const actual = resolveNamespaceActualName(
        sharedNamePrefixTemplate.value,
        formConfig.value.cluster_mode,
        schemaFormContext.value.bcsProjectCode,
        formConfig.value.name,
      );
      const text =
        actual.state === 'ready'
          ? `${t('实际名称')}：${actual.actualName}`
          : actual.state === 'unavailable'
            ? t('环境未绑定 BCS 项目，无法预览实际名称')
            : '';
      syncNamespaceNameHint(schemaFormWrapRef.value, text);
    },
    { flush: 'post' },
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
    expandedSections.value = [...CONFIG_SECTION_KEYS];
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
    remoteSourceErrorNotifier.dispose();
  });

  // 记录打开抽屉时的原始配置与表单初始化基线，用于区分「BkSchemaForm 自动补全默认空值」与「用户真实修改」
  const originalConfigSnapshot = ref<Record<string, unknown>>({});
  const initialRenderedConfigSnapshot = ref<Record<string, unknown>>({});
  const originalHooksSnapshot = ref<ComponentHookSpec[]>([]);
  let baselineCaptureSeq = 0;

  const clonePlain = <T,>(val: T): T => JSON.parse(JSON.stringify(val ?? {})) as T;

  const captureInitialRenderedBaseline = async (nodeId: string) => {
    const seq = ++baselineCaptureSeq;
    await nextTick();
    await nextTick();
    if (seq !== baselineCaptureSeq || activeNodeId.value !== nodeId) return;
    initialRenderedConfigSnapshot.value = clonePlain(
      normalizeFormConfigForSchema(formConfig.value || {}, dynamicInputSchema.value),
    );
  };

  watch(activeNode, node => {
    const identity = resolveConfigFormIdentity(node, {
      genericNamePlaceholder: instanceNamePlaceholderHint.value,
      genericDisplayNamePlaceholder: genericDisplayNamePlaceholder.value,
    });
    baseFormData.value.name = identity.name;
    baseFormData.value.displayName = identity.displayName;
    baseFormData.value.provider = node?.provider || node?.templateData?.provider || '';
    baseFormData.value.instanceType = node?.instanceType || '';
    // hooks 存储在 node.metadata.hooks，由 SaveCanvas 管理，不应进入组件参数表单。
    const { hooks: _dropped, ...configWithoutHooks } = node?.config || {};
    const clonedOriginal = clonePlain(configWithoutHooks);
    originalConfigSnapshot.value = clonedOriginal;
    initialRenderedConfigSnapshot.value = clonePlain(clonedOriginal);
    formConfig.value = clonePlain(clonedOriginal);
    const resolvedHooks = [
      ...resolveHooksFromSources(
        node?.metadata,
        node?.metadata?.desiredConfig || node?.metadata?.desired_config,
        node?.metadata?.inputConfig || node?.metadata?.input_config,
      ),
    ];
    localHooks.value = resolvedHooks;
    originalHooksSnapshot.value = JSON.parse(JSON.stringify(resolvedHooks)) as ComponentHookSpec[];
    // 加载已有自定义属性（undefined 表示未加载，不默认为空对象）
    localCustomAttributeRows.value = recordToRows(node?.metadata?.customAttributes);
    customAttributesError.value = '';
    if (node?.id) {
      void captureInitialRenderedBaseline(node.id);
    }
  });

  // 用户修正属性行后立即撤掉上一次提交的报错，避免红字滞留到下次提交
  watch(localCustomAttributeRows, () => {
    customAttributesError.value = '';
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
    activeTab.value = 'config';
    localHooks.value = [];
    localCustomAttributeRows.value = [];
    customAttributesError.value = '';
    expandedSections.value = [...CONFIG_SECTION_KEYS];
    baseFormRef.value?.clearValidate?.();
  };

  const handleNameChange = (value: string) => {
    const next = sanitizeInstanceName(value || '');
    if (next !== baseFormData.value.name) {
      baseFormData.value.name = next;
    }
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

    // 自定义属性校验（提交前检查，阻止无效提交）
    const attrValidation = validateCustomAttributes(localCustomAttributeRows.value);
    if (!attrValidation.valid) {
      customAttributesError.value = attrValidation.error || t('自定义属性有误，请检查');
      return;
    }
    customAttributesError.value = '';

    baseFormData.value.name = sanitizeInstanceName(baseFormData.value.name);
    const baseValid = await baseFormRef.value?.validate?.().catch(() => false);
    if (!baseValid) return;

    if (dynamicInputSchema.value && Object.keys(dynamicInputSchema.value.properties || {}).length) {
      formConfig.value = normalizeFormConfigForSchema(formConfig.value || {}, dynamicInputSchema.value);
      await nextTick();
      // validateForm() 是 @blueking/bkui-form 的模块级全局函数，会校验页面上所有已挂载的
      // BkSchemaForm（包括 Hook 弹窗内的表单）。因此不能依赖其布尔返回值来判断本组件参数是否
      // 合法——否则一旦 Hook 弹窗表单存在未填必填项（如已打开又取消未保存的 Hook），组件保存
      // 会被静默拦截、毫无反馈。改为仅检查本组件表单 DOM 内「可见」错误提示来决定是否阻断
      // （隐藏字段 display:none 上的误报不能拦截保存）。
      schemaFormRef.value?.validateForm?.();
      await nextTick();
      const errorEl = findVisibleSchemaFormErrorTips(schemaFormRef.value?.$el as ParentNode | undefined);
      if (errorEl) {
        errorEl.closest('.bk-form-item')?.scrollIntoView({ behavior: 'smooth', block: 'center' });
        return;
      }
    }

    // 在关闭表单之前先捕获所有需要的值，避免关闭后 computed 失效
    const currentNode = activeNode.value;
    const currentNodeId = activeNodeId.value;
    const currentName = sanitizeInstanceName(baseFormData.value.name.trim());
    const currentIsNewNode = canUseCreateSchema(currentNode);
    const currentDisplayName = baseFormData.value.displayName.trim();
    const currentProvider = baseFormData.value.provider;
    const currentInstanceType = baseFormData.value.instanceType;
    const normalizedSubmittedConfig = normalizeFormConfigForSchema(formConfig.value || {}, dynamicInputSchema.value);
    const currentFormConfig = mergeSubmittedFormConfig({
      originalConfig: originalConfigSnapshot.value,
      initialRenderedConfig: initialRenderedConfigSnapshot.value,
      submittedConfig: normalizedSubmittedConfig,
      schema: dynamicInputSchema.value,
      isNewNode: currentIsNewNode,
    });
    const currentTemplate = activeTemplate.value;
    const currentInstanceTypeOptions = instanceTypeOptions.value;
    const currentHooks = [...localHooks.value];
    // 仅当原节点已加载自定义属性或本次确实编辑了属性时才回写，避免未触碰时发 {} 清空服务端属性
    const currentCustomAttributes = resolveSubmittedCustomAttributes(
      currentNode?.metadata?.customAttributes,
      localCustomAttributeRows.value,
    );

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

    const nextTemplateId = nextTemplate?.id || currentNode?.templateId || '';
    const nextDisplayName =
      currentDisplayName !== '' || !currentIsNewNode ? currentDisplayName : currentNode?.displayName || '';
    const prevName = resolveInstanceName(currentNode);
    const shouldCheckNoop = !!currentNode && (!currentIsNewNode || !!currentNode.metadata?.identityConfirmed);
    const hasChanges = !shouldCheckNoop
      ? true
      : hasNodeSubmissionChanges({
          originalNode: currentNode,
          prevName,
          nextName: currentIsNewNode ? currentName : prevName,
          nextDisplayName,
          nextProvider: currentProvider,
          nextInstanceType: currentInstanceType,
          nextTemplateId,
          nextConfig: currentFormConfig,
          nextCustomAttributes: currentCustomAttributes,
          originalHooks: originalHooksSnapshot.value,
          nextHooks: currentHooks,
        });

    // 先关闭表单再更新节点，防止节点更新触发 watcher 导致表单重渲染时 datasource 未加载报错
    localVisible.value = false;
    activeNodeId.value = null;

    if (!hasChanges) {
      return;
    }

    await dagNodes.updateNode(currentNodeId, {
      ...(currentIsNewNode ? { name: currentName } : {}),
      ...(currentDisplayName !== '' || !currentIsNewNode ? { displayName: currentDisplayName } : {}),
      identityConfirmed: true,
      config: currentFormConfig,
      provider: currentProvider,
      instanceType: currentInstanceType,
      ...(currentCustomAttributes !== undefined ? { customAttributes: currentCustomAttributes } : {}),
      ...(nextTemplate && nextTemplate.id !== currentTemplate?.id
        ? { templateId: nextTemplate.id, templateData: nextTemplate }
        : {}),
    });

    // 仅在 Hook 发生实际变更时更新 Hook，避免无意义的节点重绘与标脏
    if (JSON.stringify(originalHooksSnapshot.value) !== JSON.stringify(currentHooks)) {
      dagNodes.updateNodeHooks(currentNodeId, currentHooks);
    }

    // 应用组件指定画布内的载体组件（cvm/sandbox）时，自动补全载体 -> 应用的依赖连线
    const carrier = currentFormConfig?.carrier as Record<string, unknown> | undefined;
    const carrierName = typeof carrier?.name === 'string' ? carrier.name.trim() : '';
    if (carrierName) {
      const carrierType = typeof carrier?.type === 'string' ? carrier.type.trim().toLowerCase() : '';
      const allowedTypes = carrierType === 'cvm' || carrierType === 'sandbox' ? [carrierType] : ['cvm', 'sandbox'];
      const carrierNode = findCarrierNodeByName(ctx.nodes.value, currentNodeId, carrierName, allowedTypes);
      if (
        carrierNode &&
        !ctx.edges.value.some(edge => edge.source === carrierNode.id && edge.target === currentNodeId)
      ) {
        dagEdges.addEdge(carrierNode.id, currentNodeId, 'required');
      }
    }
  };
</script>

<style scoped>
  :deep(.bk-modal-body),
  :deep(.bk-modal-content) {
    overflow: visible;
  }

  :deep(.bk-collapse-block .bk-collapse-item) {
    margin-bottom: 8px;
    border: none;
    background: transparent;
  }

  :deep(.bk-collapse-block .bk-collapse-item:last-child) {
    margin-bottom: 0;
  }

  :deep(.bk-collapse-content) {
    padding: 16px;
  }

  :deep(.bk-collapse-content .bk-form-item:last-child) {
    margin-bottom: 0;
  }

  .readonly-section-head {
    display: flex;
    width: 100%;
    align-items: center;
    justify-content: space-between;
    height: 32px;
    padding: 0 16px;
    border-radius: 2px;
    background: #f5f7fa;
    color: #4d4f56;
    font-size: 14px;
    font-weight: 700;
    line-height: 32px;
    cursor: pointer;
  }

  .readonly-hint {
    margin: 0 0 10px;
    color: #979ba5;
    font-size: 12px;
    line-height: 18px;
  }

  .readonly-hint.is-warning {
    margin-bottom: 12px;
    padding: 8px 12px;
    border: 1px solid #ffe2a6;
    border-radius: 2px;
    background: #fff9e6;
    color: #63656e;
  }

  .readonly-section-body {
    padding: 12px 0;
  }

  .readonly-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12px;
  }

  .readonly-table th,
  .readonly-table td {
    padding: 6px 8px;
    border-bottom: 1px solid #f0f1f5;
    text-align: left;
    overflow-wrap: anywhere;
  }

  .readonly-table th {
    background: #fafbfd;
    color: #979ba5;
    font-weight: 400;
  }

  .readonly-dep-row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 0;
    border-bottom: 1px solid #f0f1f5;
    font-size: 12px;
  }

  .readonly-dep-tag {
    padding: 1px 6px;
    border-radius: 2px;
    background: #f0f1f5;
    color: #979ba5;
    font-size: 11px;
  }
</style>
