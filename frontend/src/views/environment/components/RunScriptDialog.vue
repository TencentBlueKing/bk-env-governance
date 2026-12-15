<template>
  <bk-dialog
    :is-show="modelValue"
    :quick-close="false"
    :title="dialogTitle"
    :width="680"
    @closed="handleClose"
    @update:is-show="$emit('update:modelValue', $event)"
  >
    <bk-form
      form-type="vertical"
      :model="form"
    >
      <div class="grid grid-cols-2 gap-x-4">
        <bk-form-item
          :label="t('配置集')"
          required
        >
          <bk-select
            v-model="form.configset"
            data-testid="run-script-configset"
            filterable
            :loading="configSetsLoading"
            :placeholder="t('请选择空间配置集')"
          >
            <bk-option
              v-for="cs in configSets"
              :id="cs.name"
              :key="cs.name"
              :name="cs.displayName ? `${cs.name} (${cs.displayName})` : cs.name"
            />
          </bk-select>
        </bk-form-item>

        <bk-form-item
          :label="t('脚本文件')"
          required
        >
          <bk-select
            v-model="form.file"
            data-testid="run-script-file"
            :disabled="!form.configset"
            filterable
            :loading="filesLoading"
            :placeholder="t('请先选择配置集')"
          >
            <bk-option
              v-for="item in files"
              :id="item.name"
              :key="item.name"
              :name="item.group ? `${item.group} / ${item.name}` : item.name"
            />
          </bk-select>
        </bk-form-item>
      </div>

      <div
        v-if="selectedFile"
        class="mb-4 px-3 py-2 rounded-[2px] bg-[#F5F7FA] border border-border text-xs"
      >
        <div class="flex items-center justify-between gap-2">
          <span class="text-content">
            {{ selectedFile.description || t('暂无文件说明') }}
          </span>
          <bk-button
            data-testid="run-script-toggle-preview"
            text
            theme="primary"
            @click="showPreview = !showPreview"
          >
            {{ showPreview ? t('收起脚本') : t('预览脚本') }}
          </bk-button>
        </div>
        <pre
          v-if="showPreview"
          class="mt-2 p-2.5 max-h-[180px] overflow-auto bg-white border border-border rounded-[2px] font-mono text-xs text-content m-0 whitespace-pre-wrap break-all"
          data-testid="run-script-preview"
          >{{ selectedFile.content || '' }}</pre
        >
      </div>

      <bk-form-item :label="t('目标主机')">
        <bk-select
          v-model="form.targetIps"
          data-testid="run-script-hosts"
          filterable
          multiple
          multiple-mode="tag"
          :placeholder="hostPlaceholder"
        >
          <bk-option
            v-for="ip in availableHostIPs"
            :id="ip"
            :key="ip"
            :name="ip"
          />
        </bk-select>
      </bk-form-item>

      <bk-form-item :label="t('脚本参数')">
        <div class="flex flex-col gap-2">
          <div
            v-for="(_, index) in form.args"
            :key="index"
            class="flex items-center gap-2"
          >
            <span class="text-xs text-sub w-8 shrink-0">${{ index + 1 }}</span>
            <bk-input
              v-model="form.args[index]"
              class="flex-1"
              :placeholder="t('输入位置参数值')"
            />
            <bk-button
              text
              theme="danger"
              @click="removeArg(index)"
            >
              {{ t('删除') }}
            </bk-button>
          </div>
          <div>
            <bk-button
              data-testid="run-script-add-arg"
              size="small"
              @click="addArg"
            >
              {{ t('添加参数') }}
            </bk-button>
          </div>
        </div>
      </bk-form-item>

      <bk-form-item :label="t('环境变量')">
        <div class="flex flex-col gap-2">
          <div
            v-for="(item, index) in form.envRows"
            :key="index"
            class="flex items-center gap-2"
          >
            <bk-input
              v-model="item.key"
              class="w-[200px]"
              :placeholder="t('变量名，如 DRY_RUN')"
            />
            <bk-input
              v-model="item.value"
              class="flex-1"
              :placeholder="t('变量值')"
            />
            <bk-button
              text
              theme="danger"
              @click="removeEnv(index)"
            >
              {{ t('删除') }}
            </bk-button>
          </div>
          <div>
            <bk-button
              data-testid="run-script-add-env"
              size="small"
              @click="addEnv"
            >
              {{ t('添加环境变量') }}
            </bk-button>
          </div>
        </div>
      </bk-form-item>

      <bk-form-item :label="t('超时时间（秒）')">
        <bk-input
          v-model="form.timeoutSeconds"
          class="!w-[180px]"
          :max="3600"
          :min="30"
          type="number"
        />
      </bk-form-item>

      <bk-form-item
        v-if="allowPostProcessAction"
        :label="t('脚本执行后联动进程')"
      >
        <bk-radio-group
          v-model="form.postAction"
          data-testid="run-script-post-action"
        >
          <bk-radio label="">{{ t('不联动') }}</bk-radio>
          <bk-radio label="reload">{{ t('重载进程') }}</bk-radio>
          <bk-radio label="restart">{{ t('重启进程') }}</bk-radio>
        </bk-radio-group>
        <div class="text-xs text-sub mt-1">
          {{ t('脚本执行失败时将自动中止后续进程操作') }}
        </div>
      </bk-form-item>

      <div
        v-if="validationError"
        class="text-xs text-danger mt-1"
        role="alert"
      >
        {{ validationError }}
      </div>
    </bk-form>

    <template #footer>
      <bk-button @click="handleClose">{{ t('取消') }}</bk-button>
      <bk-button
        class="ml-2"
        data-testid="run-script-submit"
        :disabled="!canSubmit"
        :loading="submitting"
        theme="primary"
        @click="handleSubmit"
      >
        {{ t('执行') }}
      </bk-button>
    </template>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { extractComponentHostIPs, validateEnvVarKey } from './customActions';
  import { ExecuteAction } from '@/api/componentservice/api';
  import { GetConfigSet, ListConfigSets } from '@/api/configsetservice/api';

  import type { ComponentInstance } from '@/api/componentservice/types';
  import type { ConfigSet, ConfigSetFile } from '@/api/environmentservice/types';

  export type RunScriptPostAction = '' | 'reload' | 'restart';

  export interface RunScriptSubmitPayload {
    inputParams: Record<string, unknown>;
    postAction?: 'reload' | 'restart';
  }

  interface EnvRow {
    key: string;
    value: string;
  }

  defineOptions({ name: 'RunScriptDialog' });

  const props = defineProps<{
    allowPostProcessAction?: boolean;
    component: ComponentInstance | null;
    extraHostIps?: string[];
    initialTargetIps?: string[];
    modelValue: boolean;
    spaceId: string;
    submitAction?: (payload: RunScriptSubmitPayload) => Promise<string>;
  }>();

  const emit = defineEmits<{
    submitted: [taskId: string];
    'update:modelValue': [value: boolean];
  }>();

  const { t } = useI18n();

  const configSetsLoading = ref(false);
  const filesLoading = ref(false);
  const submitting = ref(false);
  const showPreview = ref(false);
  const validationError = ref('');
  const configSets = ref<ConfigSet[]>([]);
  const files = ref<ConfigSetFile[]>([]);

  const form = reactive({
    configset: '',
    file: '',
    targetIps: [] as string[],
    args: [] as string[],
    envRows: [] as EnvRow[],
    timeoutSeconds: 600,
    postAction: '' as RunScriptPostAction,
  });

  const dialogTitle = computed(() => {
    const name = props.component?.displayName || props.component?.name || '';
    return name ? `${t('执行脚本')} - ${name}` : t('执行脚本');
  });

  const availableHostIPs = computed(() => {
    const merged = new Set<string>(extractComponentHostIPs(props.component));
    (props.extraHostIps || []).forEach(ip => {
      const trimmed = ip.trim();
      if (trimmed) merged.add(trimmed);
    });
    return [...merged];
  });
  const hostPlaceholder = computed(() => {
    const count = availableHostIPs.value.length;
    if (count === 0) return t('未检测到可用载体主机');
    return `${t('默认在全部主机执行')}（${count} ${t('台')}）`;
  });

  const selectedFile = computed(() => files.value.find(item => item.name === form.file) ?? null);
  const canSubmit = computed(() => Boolean(form.configset && form.file && !submitting.value));

  const resetForm = () => {
    form.configset = '';
    form.file = '';
    form.targetIps = [...(props.initialTargetIps || [])].filter(Boolean);
    form.args = [];
    form.envRows = [];
    form.timeoutSeconds = 600;
    form.postAction = '';
    files.value = [];
    showPreview.value = false;
    validationError.value = '';
  };

  const loadSpaceConfigSets = async () => {
    if (!props.spaceId) return;
    configSetsLoading.value = true;
    try {
      const all: ConfigSet[] = [];
      for (let page = 1; page <= 20; page++) {
        const res = await ListConfigSets({ spaceId: props.spaceId, page, pageSize: 100 });
        const list = res.configSets || [];
        all.push(...list);
        if (list.length < 100 || (res.total !== undefined && all.length >= Number(res.total))) {
          break;
        }
      }
      configSets.value = all;
    } catch {
      configSets.value = [];
    } finally {
      configSetsLoading.value = false;
    }
  };

  watch(
    () => props.modelValue,
    open => {
      if (open) {
        resetForm();
        loadSpaceConfigSets();
      }
    },
  );

  watch(
    () => form.configset,
    async name => {
      form.file = '';
      files.value = [];
      showPreview.value = false;
      if (!name || !props.spaceId) return;
      filesLoading.value = true;
      try {
        const res = await GetConfigSet({ spaceId: props.spaceId, name });
        files.value = res.configSet?.files || [];
      } catch {
        files.value = [];
      } finally {
        filesLoading.value = false;
      }
    },
  );

  const addArg = () => {
    if (form.args.length < 64) form.args.push('');
  };
  const removeArg = (index: number) => {
    form.args.splice(index, 1);
  };
  const addEnv = () => {
    if (form.envRows.length < 32) form.envRows.push({ key: '', value: '' });
  };
  const removeEnv = (index: number) => {
    form.envRows.splice(index, 1);
  };

  const buildInputParams = (): null | Record<string, unknown> => {
    validationError.value = '';
    if (!form.configset || !form.file) {
      validationError.value = t('请选择配置集与脚本文件');
      return null;
    }
    const timeout = Number(form.timeoutSeconds);
    if (!Number.isInteger(timeout) || timeout < 30 || timeout > 3600) {
      validationError.value = t('超时时间须为 30 ~ 3600 的整数秒');
      return null;
    }
    const env: Record<string, string> = {};
    for (const row of form.envRows) {
      const k = row.key.trim();
      if (!k && !row.value) continue;
      if (!k) {
        validationError.value = t('环境变量名不能为空');
        return null;
      }
      const err = validateEnvVarKey(k);
      if (err) {
        validationError.value = err;
        return null;
      }
      if (k in env) {
        validationError.value = `${t('环境变量名重复')}: ${k}`;
        return null;
      }
      env[k] = row.value;
    }

    const params: Record<string, unknown> = {
      configset: form.configset,
      file: form.file,
      timeout_seconds: timeout,
    };
    const args = form.args.filter(item => item !== '');
    if (args.length > 0) params.args = args;
    if (Object.keys(env).length > 0) params.env = env;
    if (form.targetIps.length > 0) params.target_ips = form.targetIps;
    return params;
  };

  const handleClose = () => {
    emit('update:modelValue', false);
  };

  const handleSubmit = async () => {
    const componentId = props.component?.componentId;
    if (!componentId) return;
    const inputParams = buildInputParams();
    if (!inputParams) return;

    submitting.value = true;
    try {
      let taskId = '';
      if (props.submitAction) {
        const postAction = props.allowPostProcessAction && form.postAction ? form.postAction : undefined;
        taskId = await props.submitAction({ inputParams, postAction });
      } else {
        const resp = await ExecuteAction({
          spaceId: props.spaceId,
          componentId,
          actionName: 'run_script',
          inputParams,
        });
        taskId = resp.taskId || '';
      }
      handleClose();
      emit('submitted', taskId);
    } catch (error: unknown) {
      validationError.value = error instanceof Error ? error.message : t('触发脚本执行失败');
    } finally {
      submitting.value = false;
    }
  };
</script>
