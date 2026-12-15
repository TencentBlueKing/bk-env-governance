<template>
  <bk-dialog
    v-model:is-show="localVisible"
    :is-loading="templatesLoading"
    :mask-close="false"
    render-directive="if"
    :title="isEdit ? t('编辑 Hook') : t('添加 Hook')"
    width="720"
    @closed="onDialogClosed"
  >
    <bk-form
      ref="formRef"
      form-type="vertical"
      :model="form"
      :rules="formRules"
    >
      <bk-form-item
        :label="t('名称')"
        property="name"
        required
      >
        <bk-input
          v-model="form.name"
          :disabled="isEdit"
          :placeholder="t('请输入 Hook 名称，如 notify-after-create')"
        />
      </bk-form-item>

      <bk-form-item
        :label="t('触发点')"
        property="hookEvent"
        required
      >
        <bk-select
          v-model="form.hookEvent"
          :clearable="false"
          :disabled="isEdit"
          :placeholder="t('请选择触发点')"
          :popover-options="{ disableTeleport: true }"
        >
          <bk-option
            v-for="event in HOOK_EVENTS"
            :key="event"
            :label="HOOK_EVENT_LABELS[event]"
            :value="event"
          />
        </bk-select>
        <div
          v-if="form.hookEvent === 'beforeCreate'"
          class="mt-1.5 text-xs text-[#ff9c01] leading-5"
        >
          {{ t('此触发点下的 Hook 不能引用宿主创建后才产生的输出字段，因为宿主尚未创建。') }}
        </div>
      </bk-form-item>

      <bk-form-item
        :label="t('Hook 模板')"
        property="templateRef"
        required
      >
        <bk-select
          v-model="form.templateRef"
          :clearable="false"
          :disabled="templatesLoading || templateOptions.length === 0"
          :loading="templatesLoading"
          :placeholder="t('请选择 Hook 模板')"
          :popover-options="{ disableTeleport: true }"
          @change="onTemplateRefChange"
        >
          <bk-option
            v-for="opt in templateOptions"
            :key="opt.id"
            :label="opt.label"
            :value="opt.id"
          />
        </bk-select>
        <div
          v-if="!templatesLoading && templateOptions.length === 0"
          class="mt-1.5 text-xs text-[#ea3636] leading-5"
        >
          {{ t('未加载到可用模板，请确认后端已注册 Hook 模板') }}
        </div>
      </bk-form-item>

      <bk-form-item :label="t('是否必需')">
        <bk-switcher
          v-model="form.required"
          :disabled="isAfterDeleteEvent"
          :false-value="false"
          :true-value="true"
        />
        <span
          v-if="isAfterDeleteEvent"
          class="ml-2 text-xs text-[#ff9c01]"
        >
          {{
            t('删除后触发点的 Hook 不支持设为必需：一旦宿主资源已被删除，Hook 失败将无法恢复，且会阻止组件记录清理。')
          }}
        </span>
        <span
          v-else
          class="ml-2 text-xs text-[#979ba5]"
          >{{ t('必需 Hook 失败将阻断后续操作') }}</span
        >
      </bk-form-item>

      <bk-form-item :label="t('超时时间（秒）')">
        <bk-input
          v-model.number="form.timeoutSeconds"
          :min="1"
          :placeholder="t('默认 30 秒')"
          type="number"
        />
      </bk-form-item>

      <bk-form-item :label="t('重试次数')">
        <bk-input
          v-model.number="form.retryCount"
          :max="5"
          :min="0"
          :placeholder="t('默认 0（不重试）')"
          type="number"
        />
      </bk-form-item>

      <!--
        只要已选模板就展示参数区标题，避免编辑态模板列表异步返回前整块消失；
        schema 就绪后再挂载 BkSchemaForm（用 key 强制按模板重挂载，避免 bkui-form 残留状态）。
      -->
      <div
        v-if="localVisible && form.templateRef"
        class="mt-3"
      >
        <div class="mb-2 text-sm font-semibold text-title">{{ t('Hook 参数') }}</div>
        <div class="mb-3 text-xs text-[#63656e] leading-5">
          {{ hookParamTipText }}
        </div>
        <div
          v-if="!templatesFetched || templatesLoading"
          class="py-4 text-center text-xs text-[#979ba5]"
        >
          {{ t('正在加载 Hook 参数…') }}
        </div>
        <BkSchemaForm
          v-else-if="hookFormSchema"
          :key="`${form.templateRef}-${isEdit ? 'edit' : 'create'}`"
          ref="hookSchemaFormRef"
          v-model="hookFormConfig"
          :context="schemaFormContext"
          form-type="vertical"
          :http-adapter="formHttpAdapter"
          :schema="hookFormSchema"
        />
        <div
          v-else
          class="py-2 text-xs text-[#ea3636] leading-5"
        >
          {{ t('未加载到该模板的参数定义，请重新选择 Hook 模板或刷新后重试') }}
        </div>
      </div>
    </bk-form>
    <template #footer>
      <bk-button @click="localVisible = false">{{ t('取消') }}</bk-button>
      <bk-button
        class="ml-2"
        theme="primary"
        @click="handleConfirm"
      >
        {{ t('保存') }}
      </bk-button>
    </template>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { computed, nextTick, reactive, ref, watch } from 'vue';

  import createForm from '@blueking/bkui-form';
  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import {
    buildHookInputFormSchema,
    coerceHookInputForSchema,
    resolveContextExpressionsInArrayItems,
  } from './hookSchemaForm';
  import { generateHookName, HOOK_EVENT_LABELS, HOOK_EVENTS, validateHookTemplateBindings } from './lifecycleHook';
  import { findVisibleSchemaFormErrorTips } from './schemaFormErrors';
  import { ListLifecycleHookTemplates } from '@/api/environmentservice/api';
  import httpClient from '@/api/http-client';
  import { useUser } from '@/composables/useUser';

  import type { SchemaFormContext } from './configFormContext';

  import '@blueking/bkui-form/dist/style.css';

  const BkSchemaForm = createForm();

  const { t } = useI18n();

  const hookParamTipText = t('模板语法与组件配置一致：使用 {{ .组件名.变量名 }}，例如 {{ .cluster.cluster_id }}；');

  interface Props {
    /** 宿主组件类型（如 mysql、clb），用于拉取模板列表 */
    componentType: string;
    defaultEvent?: string;
    isEdit?: boolean;
    modelValue?: ComponentHookSpec | null;
    /** 与组件配置表单一致的上游变量提示等上下文 */
    schemaFormContext: SchemaFormContext;
    spaceId: string;
    visible: boolean;
  }

  const props = withDefaults(defineProps<Props>(), {
    defaultEvent: 'afterCreate',
    isEdit: false,
    modelValue: null,
  });

  const emit = defineEmits<{
    (e: 'update:visible', val: boolean): void;
    (e: 'save', hook: ComponentHookSpec): void;
  }>();

  const formRef = ref();
  const hookSchemaFormRef = ref<InstanceType<typeof BkSchemaForm> | null>(null);
  const localVisible = ref(props.visible);

  const templatesLoading = ref(false);
  /** 当前弹窗周期内是否已完成至少一次模板拉取（避免加载前闪错误提示） */
  const templatesFetched = ref(false);
  const templateList = ref<LifecycleHookTemplateItem[]>([]);

  watch(
    () => props.visible,
    val => {
      localVisible.value = val;
      if (val) {
        templatesFetched.value = false;
      }
    },
  );

  watch(localVisible, val => {
    emit('update:visible', val);
  });

  const form = reactive<ComponentHookSpec>({
    name: '',
    hookEvent: props.defaultEvent,
    displayName: '',
    templateRef: '',
    required: false,
    timeoutSeconds: 30,
    retryCount: 0,
    orderIndex: 0,
    inputConfig: {},
  });

  const hookFormConfig = ref<Record<string, unknown>>({});

  const formRules = {
    name: [
      { required: true, message: t('请输入 Hook 名称'), trigger: 'blur' },
      {
        validator: (val: string) => /^[a-z0-9][a-z0-9._-]{0,63}$/.test(val || ''),
        message: t('名称须匹配 ^[a-z0-9][a-z0-9._-]{0,63}$（小写字母/数字开头，最长 64）'),
        trigger: 'blur',
      },
    ],
    hookEvent: [{ required: true, message: t('请选择触发点'), trigger: 'change' }],
    templateRef: [{ required: true, message: t('请选择 Hook 模板'), trigger: 'change' }],
  };

  const isAfterDeleteEvent = computed(() => form.hookEvent === 'afterDelete');

  watch(isAfterDeleteEvent, isAfterDelete => {
    if (isAfterDelete) {
      form.required = false;
    }
  });

  const selectedTemplate = computed(() => templateList.value.find(t => t.name === form.templateRef) || null);

  const hookFormSchema = computed((): JSONSchema | null => {
    const base = buildHookInputFormSchema(selectedTemplate.value, true);
    // 预解析数组 items 内的 $context 表达式，规避 bkui-form 在数组行渲染时对 validate 的告警
    return resolveContextExpressionsInArrayItems(base, props.schemaFormContext as unknown as Record<string, unknown>);
  });

  const templateOptions = computed(() =>
    templateList.value.map(t => ({
      id: t.name || '',
      label: t.displayName ? `${t.displayName} (${t.name})` : (t.name as string),
    })),
  );

  // 通用能力：当前登录用户名，用于 injectCurrentUser 声明的远程请求参数注入。
  const { fetchCurrentUser, user } = useUser();
  let userLoadPromise: null | Promise<void> = null;

  const ensureCurrentUsername = async (): Promise<string> => {
    const current = user.value?.username?.trim();
    if (current) {
      return current;
    }
    // Schema init reaction 可能早于布局完成用户加载；等待同一份加载任务，禁止发送 operator=""。
    userLoadPromise ??= Promise.resolve(fetchCurrentUser()).finally(() => {
      userLoadPromise = null;
    });
    await userLoadPromise;
    const loaded = user.value?.username?.trim();
    if (!loaded) {
      throw new Error(t('无法获取当前登录用户，请刷新页面后重试'));
    }
    return loaded;
  };

  // remoteConfig.params 中形如 {{ $rootData.xxx }} 的表达式，其对应的表单字段名映射表。
  // 与 ConfigForm 一致：bkui-form 会原地把表达式替换为首次求值结果，切换依赖字段后需从当前表单数据重新取值。
  const remoteParamFieldMap = computed<Record<string, Record<string, string>>>(() => {
    const schema = hookFormSchema.value;
    const mapping: Record<string, Record<string, string>> = {};
    if (!schema?.properties) {
      return mapping;
    }
    for (const fieldDef of Object.values(schema.properties as Record<string, unknown>)) {
      const uiComp = (fieldDef as Record<string, unknown>)?.['ui:component'] as Record<string, unknown> | undefined;
      const rc = uiComp?.remoteConfig as Record<string, unknown> | undefined;
      const rcUrl = rc?.url as string | undefined;
      const rcParams = rc?.params as Record<string, unknown> | undefined;
      if (!rcUrl || !rcParams) {
        continue;
      }
      const paramToField: Record<string, string> = {};
      for (const [paramKey, expr] of Object.entries(rcParams)) {
        const m = typeof expr === 'string' ? expr.match(/\$rootData\.([\w.]+)/) : null;
        if (m) {
          paramToField[paramKey] = m[1];
        }
      }
      if (Object.keys(paramToField).length > 0) {
        // URL 可能含 query，用不带 query 的路径做匹配键
        mapping[rcUrl.split('?')[0]] = paramToField;
      }
    }
    return mapping;
  });

  // remoteConfig.injectCurrentUser：声明后以当前登录用户填充该请求参数（url → 参数名）。
  const remoteInjectUserMap = computed<Record<string, string>>(() => {
    const schema = hookFormSchema.value;
    const mapping: Record<string, string> = {};
    if (!schema?.properties) {
      return mapping;
    }
    for (const fieldDef of Object.values(schema.properties as Record<string, unknown>)) {
      const uiComp = (fieldDef as Record<string, unknown>)?.['ui:component'] as Record<string, unknown> | undefined;
      const rc = uiComp?.remoteConfig as Record<string, unknown> | undefined;
      const rcUrl = rc?.url as string | undefined;
      const injectKey = rc?.injectCurrentUser as string | undefined;
      if (rcUrl && injectKey) {
        mapping[rcUrl.split('?')[0]] = injectKey;
      }
    }
    return mapping;
  });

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

      // 依赖字段的最新值始终从当前 hookFormConfig 取，规避 bkui-form 原地改写 params 导致的旧值问题
      const currentData = hookFormConfig.value as Record<string, unknown>;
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

      // injectCurrentUser：以当前登录用户填充声明的请求参数（如 operator）
      const injectKey = Object.entries(remoteInjectUserMap.value).find(([key]) => url.includes(key))?.[1];
      if (injectKey) {
        filteredParams[injectKey] = await ensureCurrentUsername();
      }

      const response = await httpClient.request({
        url,
        method: (config?.method as string) || 'get',
        params: filteredParams,
      });
      const rawData = response.data;

      // dataMapping：将响应列表映射为 bkui-form select 需要的 [{label, value}]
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

  // ─────────── 通用能力：远程带出数组行（ui:component.remoteRows）───────────
  //
  // 声明式约定：任意 array（bfArray）字段可在 ui:component.remoteRows 声明数据源，
  // 前端据此在依赖字段就绪/变化时拉取远程列表，按 keyField 生成行并预填（保留已填同名值）。
  //   remoteRows: {
  //     url, method?,                       // 远程接口
  //     params: { p: "{{ $rootData.x }}" }, // 依赖表单字段的查询参数（支持 $rootData 表达式）
  //     dataKey,                            // 响应中列表字段名（默认 data）
  //     keyField,                           // 列表项中作为行主键的字段名（默认 key）
  //     rowKey?, valueField?                // 生成行的主键/值字段名（默认 key / value）
  //   }
  interface RemoteRowsConfig {
    dataKey?: string;
    /** 行字段 ← 远程返回字段的映射（只读带出，如 { key: 'key', name: 'name' }） */
    fieldMapping?: Record<string, string>;
    injectCurrentUser?: string;
    method?: string;
    params?: Record<string, unknown>;
    /** 用户可编辑、刷新时按 rowKey 保留已填值的字段（如 ['value']） */
    preserveFields?: string[];
    rowKey?: string;
    url: string;
  }

  const remoteRowFields = computed<Array<{ config: RemoteRowsConfig; deps: string[]; field: string }>>(() => {
    const schema = hookFormSchema.value;
    const out: Array<{ config: RemoteRowsConfig; deps: string[]; field: string }> = [];
    if (!schema?.properties) {
      return out;
    }
    for (const [field, def] of Object.entries(schema.properties as Record<string, unknown>)) {
      const uiComp = (def as Record<string, unknown>)?.['ui:component'] as Record<string, unknown> | undefined;
      const rr = uiComp?.remoteRows as RemoteRowsConfig | undefined;
      if (!rr?.url) {
        continue;
      }
      const deps: string[] = [];
      for (const expr of Object.values(rr.params || {})) {
        const m = typeof expr === 'string' ? expr.match(/\$rootData\.([\w.]+)/) : null;
        if (m) {
          deps.push(m[1]);
        }
      }
      out.push({ field, config: rr, deps });
    }
    return out;
  });

  // 记录每个字段上次成功加载所用的参数签名，避免重复请求 / 写回引发的循环。
  const remoteRowsSig = new Map<string, string>();

  // 按模板 schema 顶层 x:contextInjections 声明，将上下文值注入 input_config。
  // 声明形如 { "bk_biz_id": "bkBizId" }：把 $context.bkBizId 写入 input 的 bk_biz_id。
  // 若目标 schema 属性为 string，将 number/boolean 转为字符串，避免 JSON 数字触发 HOOK-VAL-001。
  function applyContextInjections(input: Record<string, unknown>): void {
    const schema = selectedTemplate.value?.inputSchema as Record<string, unknown> | undefined;
    const injections = schema?.['x:contextInjections'];
    if (!injections || typeof injections !== 'object') {
      return;
    }
    const properties = (schema?.properties || {}) as Record<string, Record<string, unknown>>;
    const ctx = props.schemaFormContext as unknown as Record<string, unknown>;
    for (const [field, ctxKey] of Object.entries(injections as Record<string, unknown>)) {
      if (typeof ctxKey !== 'string') {
        continue;
      }
      const value = ctx?.[ctxKey];
      if (value === undefined || value === null || value === '') {
        continue;
      }
      const propType = properties[field]?.type;
      if (propType === 'string' && (typeof value === 'number' || typeof value === 'boolean')) {
        input[field] = String(value);
      } else {
        input[field] = value;
      }
    }
  }

  function resolveRemoteParams(params: Record<string, unknown> | undefined): Record<string, unknown> {
    const cfg = hookFormConfig.value as Record<string, unknown>;
    const ctx = props.schemaFormContext as unknown as Record<string, unknown>;
    const resolved: Record<string, unknown> = {};
    for (const [key, expr] of Object.entries(params || {})) {
      if (typeof expr === 'string') {
        // 支持 $rootData（表单字段值）与 $context（表单上下文，如 bkBizId）两类声明式取值
        const rootMatch = expr.match(/\{\{\s*\$rootData\.([\w.]+)\s*\}\}/);
        const ctxMatch = expr.match(/\{\{\s*\$context\.([\w.]+)\s*\}\}/);
        if (rootMatch) {
          resolved[key] = cfg[rootMatch[1]];
        } else if (ctxMatch) {
          resolved[key] = ctx?.[ctxMatch[1]];
        } else {
          resolved[key] = expr;
        }
      } else {
        resolved[key] = expr;
      }
    }
    return resolved;
  }

  async function syncRemoteRowFields() {
    const cfg = hookFormConfig.value as Record<string, unknown>;
    let changed = false;
    for (const { field, config, deps } of remoteRowFields.value) {
      const params = resolveRemoteParams(config.params);
      // 依赖字段未就绪则跳过（不清空用户已填内容）
      if (deps.some(d => cfg[d] === undefined || cfg[d] === null || cfg[d] === '')) {
        continue;
      }
      // injectCurrentUser：以当前登录用户填充声明的请求参数（如 operator）
      if (config.injectCurrentUser) {
        params[config.injectCurrentUser] = await ensureCurrentUsername();
      }
      const sig = JSON.stringify(params);
      if (remoteRowsSig.get(field) === sig) {
        continue;
      }
      remoteRowsSig.set(field, sig);
      try {
        const res = await httpClient.request({ url: config.url, method: config.method || 'get', params });
        const list =
          ((res.data as Record<string, unknown>)?.[config.dataKey || 'data'] as
            | Record<string, unknown>[]
            | undefined) || [];
        const rowKey = config.rowKey || 'key';
        const mapping = config.fieldMapping || { key: 'key' };
        const preserve = config.preserveFields || ['value'];
        const existing = Array.isArray(cfg[field]) ? (cfg[field] as Array<Record<string, unknown>>) : [];
        const existingMap = new Map(existing.map(row => [String(row[rowKey] ?? ''), row]));
        cfg[field] = list.map(item => {
          const row: Record<string, unknown> = {};
          // 只读带出：按声明的字段映射从远程 item 取值
          for (const [rowField, remoteField] of Object.entries(mapping)) {
            row[rowField] = item[remoteField];
          }
          // 用户可编辑字段：按 rowKey 匹配，保留用户已填值（远程刷新不覆盖）
          const prev = existingMap.get(String(row[rowKey] ?? ''));
          for (const pf of preserve) {
            row[pf] = (prev as Record<string, unknown> | undefined)?.[pf] ?? '';
          }
          return row;
        });
        changed = true;
      } catch (e) {
        // 失败时清除签名以便下次依赖变化可重试
        remoteRowsSig.delete(field);
        Message({ theme: 'warning', message: (e as Error)?.message || t('加载远程参数失败') });
      }
    }
    // @blueking/bkui-form 只在 schema 变化时读取 modelValue，挂载后不再监听其外部变更。
    // 因此仅写回 hookFormConfig 无法让常量行渲染出来，需主动调用 initFormData()
    // 让表单把最新 modelValue 合并进内部 rootData（不重挂载，已加载的下拉数据源得以保留）。
    if (changed) {
      await nextTick();
      (hookSchemaFormRef.value as null | { initFormData?: () => void })?.initFormData?.();
    }
  }

  watch(
    () => hookFormConfig.value,
    () => syncRemoteRowFields(),
    { deep: true },
  );

  function applyDefaultsFromTemplate(templateName: string, preserve?: null | Record<string, unknown>) {
    const tpl = templateList.value.find(t => t.name === templateName);
    const defaults = (tpl?.defaultBindings || {}) as Record<string, unknown>;
    const merged = preserve ? { ...defaults, ...preserve } : { ...defaults };
    const schema = buildHookInputFormSchema(tpl, false);
    // 切换模板后重置远程行签名缓存，确保依赖就绪时会重新拉取
    remoteRowsSig.clear();
    hookFormConfig.value = coerceHookInputForSchema(schema, merged);
  }

  async function fetchTemplates() {
    if (!props.spaceId?.trim() || !props.componentType?.trim()) {
      templateList.value = [];
      templatesFetched.value = true;
      return;
    }
    templatesLoading.value = true;
    try {
      const res = await ListLifecycleHookTemplates({
        spaceId: props.spaceId,
        componentType: props.componentType,
        hookEvent: form.hookEvent,
      });
      templateList.value = res.templates || [];
      if (templateList.value.length === 0) {
        form.templateRef = '';
        return;
      }
      const stillValid = templateList.value.some(t => t.name === form.templateRef);
      if (!stillValid) {
        // 默认优先 http-hook：bksops-hook 依赖 plugin-server 配置，未配置时 init
        // 会请求 /plugin-resources/bksops/templates 并弹出 UNAVAILABLE。
        const preferred = templateList.value.find(t => t.name === 'http-hook') || templateList.value[0];
        form.templateRef = preferred.name || '';
      }
    } catch (e) {
      templateList.value = [];
      Message({ theme: 'error', message: (e as Error)?.message || t('加载 Hook 模板失败') });
    } finally {
      templatesLoading.value = false;
      templatesFetched.value = true;
    }
  }

  watch(
    () => [props.modelValue, props.defaultEvent] as const,
    ([hook]) => {
      remoteRowsSig.clear();
      if (hook) {
        Object.assign(form, hook);
        const tpl = templateList.value.find(t => t.name === hook.templateRef);
        const raw = { ...((hook.inputConfig as Record<string, unknown>) || {}) };
        hookFormConfig.value = coerceHookInputForSchema(buildHookInputFormSchema(tpl, false), raw);
      } else {
        Object.assign(form, {
          name: '',
          hookEvent: props.defaultEvent,
          displayName: '',
          templateRef: '',
          required: false,
          timeoutSeconds: 30,
          retryCount: 0,
          orderIndex: 0,
          inputConfig: {},
        });
        hookFormConfig.value = {};
      }
    },
    { immediate: true },
  );

  watch(
    () => props.defaultEvent,
    ev => {
      if (!props.modelValue && ev) {
        form.hookEvent = ev;
      }
    },
  );

  watch(
    () => [localVisible.value, props.spaceId, props.componentType, form.hookEvent] as const,
    async ([vis]) => {
      if (!vis) {
        return;
      }
      await fetchTemplates();
      if (props.modelValue?.templateRef) {
        form.templateRef = props.modelValue.templateRef;
        applyDefaultsFromTemplate(form.templateRef, (props.modelValue.inputConfig as Record<string, unknown>) || null);
      } else if (form.templateRef) {
        applyDefaultsFromTemplate(form.templateRef);
      }
    },
    { immediate: true },
  );

  function onTemplateRefChange() {
    remoteRowsSig.clear();
    if (props.isEdit && props.modelValue?.templateRef === form.templateRef) {
      const tpl = templateList.value.find(t => t.name === form.templateRef);
      const raw = { ...((props.modelValue.inputConfig as Record<string, unknown>) || {}) };
      hookFormConfig.value = coerceHookInputForSchema(buildHookInputFormSchema(tpl, false), raw);
      return;
    }
    applyDefaultsFromTemplate(form.templateRef);
  }

  /** 弹窗关闭后清除校验态，避免下次打开仍显示红框 */
  const onDialogClosed = () => {
    formRef.value?.clearValidate?.();
  };

  const handleClose = () => {
    localVisible.value = false;
    formRef.value?.clearValidate?.();
  };

  const handleConfirm = async () => {
    const rawValid = await formRef.value?.validate?.().catch(() => false);
    if (rawValid === false) {
      Message({ theme: 'warning', message: t('hook_form_validate_basic_failed') });
      return;
    }
    if (!form.templateRef || templateList.value.length === 0) {
      Message({ theme: 'error', message: t('请选择 Hook 模板') });
      return;
    }
    if (hookFormSchema.value && hookSchemaFormRef.value?.validateForm) {
      // validateForm() 是 @blueking/bkui-form 的模块级全局函数，会校验页面上所有已挂载的
      // BkSchemaForm 字段（包括组件配置 Tab 的表单）。因此不能只依赖其返回值来判断 hook
      // 参数是否有错——需额外检查 hook 表单自身 DOM 内是否存在错误提示，以避免组件参数
      // 未填写时误报"Hook 参数必填项缺失"。
      hookSchemaFormRef.value.validateForm();
      await nextTick();
      const root = hookSchemaFormRef.value?.$el as HTMLElement | undefined;
      const errorEl = findVisibleSchemaFormErrorTips(root);
      if (errorEl) {
        Message({ theme: 'warning', message: t('hook_form_validate_params_failed') });
        errorEl.closest('.bk-form-item')?.scrollIntoView({ behavior: 'smooth', block: 'center' });
        return;
      }
    }

    const inputConfig: Record<string, unknown> = { ...hookFormConfig.value };
    // 通用能力：按模板 schema 顶层声明的 x:contextInjections 从上下文注入字段值
    // （如业务 bk_biz_id ← $context.bkBizId），无需将其暴露为表单字段。
    applyContextInjections(inputConfig);
    const errors = validateHookTemplateBindings(inputConfig);
    if (errors.length > 0) {
      Message({ theme: 'error', message: errors[0] });
      return;
    }

    const saved: ComponentHookSpec = {
      ...form,
      // name 为稳定标识（hookName）；用户必填，编辑态不可改
      name: form.name?.trim() || generateHookName(),
      templateVersion: selectedTemplate.value?.version || form.templateVersion,
      inputConfig: inputConfig,
    };

    emit('save', saved);
    handleClose();
  };

  defineExpose({ form, hookFormConfig, handleConfirm });
</script>
