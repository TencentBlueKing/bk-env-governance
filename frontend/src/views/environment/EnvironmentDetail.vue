<template>
  <AvatarEnvDetail
    v-if="workbench.isAvatarView.value"
    :env-id="envId"
    :space-id="spaceId"
  />
  <div
    v-else
    v-bkloading="{ loading }"
    class="px-5 py-4 gap-3 h-[calc(100%-52px)] flex flex-col min-h-0 min-w-0"
  >
    <div class="shrink-0">
      <div class="flex flex-wrap items-center justify-between gap-3 min-h-[40px]">
        <div class="flex flex-wrap items-center gap-2.5 min-w-0 max-w-full">
          <h1 class="text-[17px] font-semibold text-title m-0 leading-[1.3] break-all min-w-0">
            {{ env?.displayName || env?.name }}
          </h1>
          <span
            v-if="env?.name"
            class="inline-flex items-center px-1.5 py-0.5 rounded-[2px] bg-btn-secondary text-content font-mono text-[11px]"
          >
            {{ env.name }}
          </span>
          <StatusDot
            :message="getEnvStatusTooltip()"
            :status="env?.status"
            :text-map="STATUS_TEXT_MAP"
            :theme-map="STATUS_THEME_MAP"
          />
          <bk-tag
            v-if="env?.numbering"
            data-testid="env-numbering-badge"
            :theme="env.numbering.status === 'BOUND' ? 'info' : 'warning'"
          >
            <template v-if="env.numbering.status === 'BOUND'">
              {{ $t('环境主编号') }}: {{ env.numbering.number }}
              <span v-if="(env.numbering.numbers?.length || 0) > 1">
                （{{ $t('共 {n} 个', { n: env.numbering.numbers?.length }) }}）
              </span>
            </template>
            <template v-else>
              {{ $t('编号待分配（申请 {n} 个）', { n: env.numbering.requested_count }) }}
            </template>
          </bk-tag>
        </div>
        <div class="flex flex-wrap items-center gap-2 shrink-0">
          <bk-button
            v-bk-tooltips="{
              content: editDisabledReason ? t(editDisabledReason) : '',
              disabled: !editDisabledReason,
            }"
            data-testid="env-edit-entry"
            :disabled="!env || loading || !!editDisabledReason"
            :theme="isEmptyEnv ? 'primary' : ''"
            @click="goToEditor"
          >
            {{ $t('编排') }}
          </bk-button>
          <bk-button
            data-testid="env-export-yaml"
            :disabled="!env || loading"
            @click="showExportDialog = true"
          >
            {{ $t('导出 YAML') }}
          </bk-button>
          <bk-button
            v-bk-tooltips="{
              content: deployDisabledReason,
              disabled: !deployDisabledReason,
            }"
            :disabled="!env || loading || isDeploying || isEmptyEnv"
            :theme="isEmptyEnv ? '' : 'primary'"
            @click="showDeployDialog = true"
            >{{ $t('发布环境') }}</bk-button
          >
          <bk-button
            v-if="env?.status === 'stopped'"
            @click="handleStart"
            >{{ $t('启动') }}</bk-button
          >
          <bk-button
            v-bk-tooltips="{
              content: deleteDisabledReason,
              disabled: !deleteDisabledReason,
            }"
            class="ml-1"
            :disabled="!env || loading || !!deleteDisabledReason"
            outline
            theme="danger"
            @click="showDeleteDialog = true"
            >{{ $t('删除') }}</bk-button
          >
        </div>
      </div>
    </div>

    <div
      v-if="loadError"
      class="flex flex-wrap items-center gap-3 text-xs text-danger"
      role="alert"
    >
      <span class="break-all">{{ loadError }}</span>
      <bk-button
        data-testid="retry-environment"
        :loading="loading"
        @click="fetchData()"
        >{{ $t('重试') }}</bk-button
      >
    </div>

    <!-- deleted_with_hook_failure 警告条 -->
    <div
      v-if="hasHookFailedComponents"
      class="flex items-center gap-2.5 px-3 py-2.5 rounded-[2px] bg-danger-bg border border-danger-line text-[12px] text-[#a71d1d]"
    >
      <span class="text-4 shrink-0">⚠</span>
      <span>
        {{
          $t(
            '此环境下存在组件：外部资源已被清理，但 afterDelete Hook 失败，平台仍保留组件记录。点击重新部署可重试 Hook 串。',
          )
        }}
      </span>
    </div>

    <div class="gov-panel min-h-0 min-w-0 flex-1 flex flex-col overflow-hidden">
      <bk-tab
        v-model:active="activeTabModel"
        class="flex-1 flex flex-col min-h-0 min-w-0"
        type="unborder-card"
      >
        <!-- Components Tab -->
        <bk-tab-panel
          :label="$t('组件列表')"
          name="components"
        >
          <ComponentList
            :active="activeTab === 'components'"
            :env-id="envId"
            :space-id="spaceId"
            @hook-failed-change="hasHookFailedComponents = $event"
            @open-config="handleOpenComponentConfig"
          />
        </bk-tab-panel>

        <!-- Topology Tab -->
        <bk-tab-panel
          :label="$t('拓扑')"
          name="topology"
        >
          <TopologyViewer
            ref="dagEditorRef"
            :bcs-project-code="env?.bcsProjectCode"
            :bk-biz-id="space?.bkBizId"
            :environment-id="envId"
            :space-id="spaceId"
          />
        </bk-tab-panel>

        <!-- Logs Tab -->
        <bk-tab-panel
          :label="$t('审计日志')"
          name="logs"
          render-directive="if"
        >
          <AuditLogs
            :active="activeTab === 'logs'"
            class="!p-0 !h-full"
            :env-name="currentEnvName"
          />
        </bk-tab-panel>

        <bk-tab-panel
          :label="$t('环境设置')"
          name="settings"
          render-directive="if"
        >
          <EnvSettingsTab :env="env" />
        </bk-tab-panel>
      </bk-tab>
    </div>

    <!-- Delete Dialog -->
    <bk-dialog
      v-model:is-show="showDeleteDialog"
      header-align="left"
      :quick-close="false"
      theme="danger"
      :title="$t('删除环境')"
      :width="520"
    >
      <div class="bg-[#FFF3E1] border border-warning rounded-sm p-4 mb-5">
        <p class="m-0 mb-2">
          {{ $t('您正在删除环境') }} <strong>{{ env?.name }}</strong>
        </p>
        <p class="text-xs text-sub m-0">
          {{ $t('删除前请先自行移除该环境下的全部组件并重新部署，完成后方可删除环境。') }}
        </p>
      </div>
      <div class="mb-5">
        <label class="block text-sm mb-2">{{ $t('确认删除') }}</label>
        <p class="text-xs text-sub mb-2">
          {{ $t('请输入环境名称') }} <strong>{{ env?.name }}</strong> {{ $t('以确认删除') }}
        </p>
        <input
          v-model="deleteForm.confirmName"
          class="w-full px-3 py-2 border border-border rounded-sm text-sm"
          :placeholder="$t('请输入环境名称')"
          type="text"
        />
      </div>
      <template #footer>
        <bk-button @click="showDeleteDialog = false">{{ $t('取消') }}</bk-button>
        <bk-button
          class="ml-2"
          :disabled="deleteForm.confirmName !== env?.name"
          theme="danger"
          @click="handleDelete"
          >{{ $t('确认删除') }}</bk-button
        >
      </template>
    </bk-dialog>

    <DeployConfirmDialog
      v-model="showDeployDialog"
      :env-name="env?.displayName || env?.name || ''"
      :environment-id="envId"
      :space-id="spaceId"
      @error="onDeployError"
      @submitted="onDeploySubmitted"
      @success="onDeploySuccess"
    />

    <TaskStepDialog
      v-model:is-show="showDeployTaskDialog"
      :task-id="deployTaskId"
    />

    <ExportYamlDialog
      v-model:is-show="showExportDialog"
      :environment-id="envId"
      :environment-name="env?.name || envId"
      :space-id="spaceId"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onActivated, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';

  import ComponentList from './components/ComponentList.vue';
  import EnvSettingsTab from './components/EnvSettingsTab.vue';
  import { getEditDisabledReason } from './editAvailability';
  import { ComponentInstance } from '@/api/componentservice/types';
  import { DeleteEnvironment, GetEnvironment, RestartEnvironment } from '@/api/environmentservice/api';
  import { GetSpace } from '@/api/spaceservice/api';
  import DeployConfirmDialog from '@/components/common/DeployConfirmDialog.vue';
  import { StatusTheme } from '@/components/common/status';
  import StatusDot from '@/components/common/StatusDot.vue';
  import { TopologyViewer } from '@/components/dag-editor';
  import ExportYamlDialog from '@/components/environment/ExportYamlDialog.vue';
  import { clearBreadcrumbData, setBreadcrumbData } from '@/composables/useBreadcrumb';
  import { usePolling } from '@/composables/usePolling';
  import { useSpaceWorkbench } from '@/composables/useSpaceWorkbench';
  import { ROUTE_NAMES, routePaths } from '@/router/constants';
  import AuditLogs from '@/views/audit/AuditLog.vue';
  import TaskStepDialog from '@/views/audit/components/TaskStepDialog.vue';
  import AvatarEnvDetail from '@/views/workbench/AvatarEnvDetail.vue';

  import type { Environment } from '@/api/environmentservice/types';
  import type { Space } from '@/api/spaceservice/types';

  type DagEditorInstance = InstanceType<typeof TopologyViewer>;

  defineOptions({ name: 'EnvironmentDetail' });

  /** 从 unknown 错误中提取消息字符串 */
  const getErrorMessage = (e: unknown, fallback = ''): string => {
    if (e instanceof Error) return e.message;
    if (typeof e === 'string') return e;
    if (e && typeof e === 'object' && 'message' in e) return String((e as { message: unknown }).message);
    return fallback;
  };

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const workbench = useSpaceWorkbench();
  // 路由参数
  const spaceId = computed(() => String(route.params.spaceId || ''));
  const envId = computed(() => String(route.params.envId || ''));
  const ENV_DETAIL_TABS = ['components', 'topology', 'logs', 'settings'] as const;
  const DEFAULT_TAB = 'components';
  const tabIdSet = new Set<string>(ENV_DETAIL_TABS);
  const activeTab = computed(() => {
    const currentTab = String(route.params.tab || DEFAULT_TAB);
    return tabIdSet.has(currentTab) ? currentTab : DEFAULT_TAB;
  });

  // 加载状态
  const loading = ref(false);
  const loadError = ref('');
  let requestVersion = 0;

  /** 环境存在删除 Hook 失败的实例时显示警告。 */
  const hasHookFailedComponents = ref(false);

  // API 数据
  const env = ref<Environment | null>(null);
  const space = ref<null | Space>(null);
  const deployFailureReason = ref('');
  const dagEditorRef = ref<DagEditorInstance | null>(null);

  // Dialogs
  const showDeleteDialog = ref(false);

  const deleteForm = reactive({
    confirmName: '',
  });

  // 当前环境名，设置到全局面包屑数据
  const currentEnvName = computed(() => {
    const currentEnv = env.value;
    return currentEnv?.displayName || currentEnv?.name || '';
  });
  watch(currentEnvName, name => setBreadcrumbData({ envName: name }), { immediate: true });
  onBeforeUnmount(() => {
    requestVersion++;
    clearBreadcrumbData();
  });

  const isDeploying = computed(() => env.value?.status === 'deploying');
  const isEmptyEnv = computed(() => !!env.value && (env.value.statistics?.totalComponents ?? 0) === 0);
  const editDisabledReason = computed(() => getEditDisabledReason(env.value?.status));
  const deployDisabledReason = computed(() => {
    if (isDeploying.value) return t('环境正在发布中，请稍候');
    if (isEmptyEnv.value) return t('环境暂无组件，请先点击「编排」添加组件');
    return '';
  });
  const deleteDisabledReason = computed(() => {
    if (isDeploying.value) return t('环境正在发布，无法删除');
    if ((env.value?.statistics?.totalComponents ?? 0) > 0) return t('环境下存在组件，无法删除');
    return '';
  });

  const isRequestCanceled = (err: unknown): boolean => {
    if (!err || typeof err !== 'object') return false;
    const e = err as { code?: string; message?: string; name?: string };
    return (
      e.code === 'ERR_CANCELED' ||
      e.name === 'CanceledError' ||
      e.name === 'AbortError' ||
      e.message?.toLowerCase() === 'canceled'
    );
  };

  // 获取数据
  const fetchData = async (options?: { silent?: boolean }) => {
    const silent = options?.silent ?? false;
    if (silent && loading.value) return;
    const version = ++requestVersion;
    const currentSpaceId = spaceId.value;
    const currentEnvId = envId.value;
    const isCurrent = () =>
      version === requestVersion && currentSpaceId === spaceId.value && currentEnvId === envId.value;
    // 参数验证
    if (!currentSpaceId || currentSpaceId === 'undefined') {
      console.error('Invalid spaceId:', currentSpaceId);
      return;
    }
    if (!currentEnvId || currentEnvId === 'undefined') {
      console.error('Invalid envId:', currentEnvId);
      return;
    }

    if (!silent) {
      loading.value = true;
    }
    loadError.value = '';

    try {
      const [spaceRes, envRes] = await Promise.all([
        GetSpace({ spaceId: currentSpaceId }),
        GetEnvironment({ spaceId: currentSpaceId, environmentId: currentEnvId }),
      ]);
      if (!isCurrent()) return;
      if (!envRes.environment) throw new Error(t('加载失败'));
      space.value = spaceRes.space ?? null;
      env.value = envRes.environment ?? null;
    } catch (e: unknown) {
      if (!isCurrent() || isRequestCanceled(e)) return;
      env.value = null;
      space.value = null;
      loadError.value = getErrorMessage(e, t('加载失败'));
    } finally {
      if (isCurrent()) loading.value = false;
    }
  };

  const firstValidText = (...values: unknown[]): string => {
    for (const value of values) {
      if (value === undefined || value === null) continue;
      const text = String(value).trim();
      if (text) return text;
    }
    return '';
  };

  const getEnvFailureReason = (): string => {
    const currentEnv = env.value;
    if (!currentEnv) return deployFailureReason.value;
    const labels = currentEnv.labels || {};
    const annotations = currentEnv.annotations || {};
    return firstValidText(
      labels?.failureReason,
      labels?.lastError,
      annotations?.failureReason,
      annotations?.lastError,
      deployFailureReason.value,
    );
  };

  const getEnvStatusTooltip = (): string => {
    const status = String(env.value?.status || '').toLowerCase();
    if (!['failed', 'error', 'canceled', 'cancelled'].includes(status)) {
      return '';
    }
    return getEnvFailureReason() || t('任务执行失败');
  };

  const handleTabChange = (tabId: string) => {
    if (!tabIdSet.has(tabId) || tabId === activeTab.value) {
      return;
    }
    router.push(routePaths.envDetail(spaceId.value, envId.value, tabId));
  };

  const activeTabModel = computed({
    get: () => activeTab.value,
    set: (tabId: string) => handleTabChange(tabId),
  });

  onMounted(() => {
    fetchData();
  });

  watch(
    () => [route.params.spaceId, route.params.envId],
    ([newSpaceId, newEnvId], [oldSpaceId, oldEnvId]) => {
      if (route.name === ROUTE_NAMES.ENV_DETAIL && (newSpaceId !== oldSpaceId || newEnvId !== oldEnvId)) {
        requestVersion++;
        env.value = null;
        space.value = null;
        loadError.value = '';
        deployFailureReason.value = '';
        hasHookFailedComponents.value = false;
        showDeleteDialog.value = false;
        showDeployDialog.value = false;
        deleteForm.confirmName = '';
        fetchData();
      }
    },
  );

  // 拓扑 tab 激活时轮询（同时刷新环境状态 + 画布拓扑数据）
  usePolling(
    async () => {
      await dagEditorRef.value?.reloadTopology?.();
    },
    {
      interval: 5000,
      enabled: computed(() => activeTab.value === 'topology'),
    },
  );

  usePolling(
    async () => {
      if (!loadError.value) await fetchData({ silent: true });
    },
    {
      interval: 5000,
      enabled: computed(() => route.name === ROUTE_NAMES.ENV_DETAIL),
    },
  );

  // 组件被 keep-alive 缓存时，重新激活后按当前路由参数拉取最新环境数据
  onActivated(() => {
    if (route.name === ROUTE_NAMES.ENV_DETAIL) {
      fetchData();
    }
  });

  const STATUS_TEXT_MAP: Record<string, string> = {
    creating: t('创建中'),
    deploying: t('部署中'),
    running: t('运行中'),
    partial_running: t('部分运行'),
    stopped: t('已停止'),
    failed: t('失败'),
    deleting: t('删除中'),
    archived: t('已归档'),
    undeployed: t('未部署'),
    out_of_sync: t('未同步'),
    deployed: t('已部署'),
    error: t('异常'),
    pending: t('待部署'),
    unknown: t('未知'),
  };

  const STATUS_THEME_MAP: Record<string, StatusTheme> = {
    creating: 'warning',
    deploying: 'warning',
    running: 'success',
    partial_running: 'warning',
    stopped: '',
    failed: 'danger',
    deleting: 'warning',
    archived: '',
    undeployed: 'info',
    out_of_sync: 'warning',
    deployed: 'success',
    error: 'danger',
    pending: 'info',
    unknown: 'info',
  };

  const handleStart = async () => {
    try {
      await RestartEnvironment({ spaceId: spaceId.value, environmentId: envId.value });
      Message({ theme: 'success', message: t('环境启动成功') });
      fetchData();
    } catch (e: unknown) {
      console.error(t('启动失败:'), e);
    }
  };

  const showDeployDialog = ref(false);
  const showDeployTaskDialog = ref(false);
  const deployTaskId = ref('');
  const showExportDialog = ref(false);

  const goToEditor = () => {
    if (!env.value || editDisabledReason.value) return;
    router.push(routePaths.envEdit(spaceId.value, envId.value));
  };
  const onDeploySubmitted = async (payload: { taskId: string }) => {
    if (payload.taskId) {
      deployTaskId.value = payload.taskId;
      showDeployTaskDialog.value = true;
    }
    await fetchData({ silent: true });
  };
  const onDeploySuccess = async () => {
    await fetchData();
  };
  const onDeployError = async (payload: { failureReason: string }) => {
    deployFailureReason.value = payload.failureReason;
    Message({ theme: 'error', message: payload.failureReason });
    await fetchData();
  };

  const handleDelete = async () => {
    try {
      await DeleteEnvironment({
        spaceId: spaceId.value,
        environmentId: envId.value,
      });
      Message({ theme: 'success', message: t('环境已删除') });
      window.dispatchEvent(new CustomEvent('space-stats-refresh'));
      showDeleteDialog.value = false;
      router.push(routePaths.spaceDetail(spaceId.value));
    } catch (e: unknown) {
      console.error(t('删除失败:'), e);
    }
  };

  /** 点击组件名称，通过 DAG 编辑器的 ConfigForm 打开组件配置侧滑 */
  const handleOpenComponentConfig = (row: ComponentInstance) => {
    const nodeId = row.componentId;
    if (!nodeId) return;
    window.dispatchEvent(new CustomEvent('dag-node-open-config', { detail: { nodeId } }));
  };
</script>

<style scoped>
  :deep(.bk-tab-header) {
    min-height: 44px;
    flex-shrink: 0;
  }
  :deep(.bk-tab-header-item) {
    min-height: 44px;
    line-height: 44px;
  }
  :deep(.bk-tab-content) {
    flex: 1;
    overflow-y: auto;
    min-height: 0;
    min-width: 0;
    padding: 16px 24px;
  }

  :deep(.bk-nested-loading) {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
    height: 100%;
  }
</style>
