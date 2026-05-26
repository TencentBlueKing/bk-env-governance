<template>
  <div
    v-bkloading="{ loading }"
    class="px-0 py-6 h-[calc(100%-52px)] flex flex-col"
  >
    <div class="mb-6 shrink-0">
      <div class="flex-between px-6">
        <div class="flex items-center gap-4">
          <h1 class="text-xl font-semibold text-title m-0">{{ env?.displayName || env?.name }}</h1>
          <StatusDot
            :message="getEnvStatusTooltip()"
            :status="env?.status"
            :text-map="STATUS_TEXT_MAP"
            :theme-map="STATUS_THEME_MAP"
          />
          <div class="flex items-center gap-1 text-sm">
            <span>{{ $t('健康评分') }}:</span>
            <span
              class="font-semibold"
              :style="{ color: getHealthColor(displayHealthScore) }"
              >{{ displayHealthScore }}</span
            >
          </div>
        </div>
        <div class="flex gap-3">
          <bk-button
            :disabled="isDeploying"
            theme="primary"
            @click="showDeployDialog = true"
            >{{ $t('发布') }}</bk-button
          >
          <bk-button
            :disabled="isDeploying"
            @click="handleEditCanvas"
            >{{ $t('编排') }}</bk-button
          >
          <bk-button
            v-if="env?.status === 'stopped'"
            @click="handleStart"
            >{{ $t('启动') }}</bk-button
          >
          <bk-button
            v-bk-tooltips="{
              content:
                env?.statistics?.totalComponents > 0 ? $t('环境下存在组件，无法删除') : $t('环境正在发布，无法删除'),
              disabled: env?.statistics?.totalComponents === 0 && !isDeploying,
            }"
            :disabled="env?.statistics?.totalComponents > 0 || isDeploying"
            theme="danger"
            @click="showDeleteDialog = true"
            >{{ $t('删除') }}</bk-button
          >
        </div>
      </div>
    </div>

    <div class="bg-white border border-border rounded-sm min-h-125 flex-1 flex flex-col mx-6">
      <bk-tab
        :active="activeTab"
        class="env-detail-tab"
        type="unborder-card"
        @change="handleTabChange"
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
          />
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
      @success="onDeploySuccess"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onActivated, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';

  import ComponentList from './components/ComponentList.vue';
  import { ComponentInstance } from '@/api/componentservice/types';
  import {
    DeleteEnvironment,
    GetEnvironment,
    // ListEnvironmentComponents,
    RestartEnvironment,
  } from '@/api/environmentservice/api';
  import { GetSpace } from '@/api/spaceservice/api';
  import DeployConfirmDialog from '@/components/common/DeployConfirmDialog.vue';
  import { StatusTheme } from '@/components/common/status';
  import StatusDot from '@/components/common/StatusDot.vue';
  import { TopologyViewer } from '@/components/dag-editor';
  import { clearBreadcrumbData, setBreadcrumbData } from '@/composables/useBreadcrumb';
  import { usePolling } from '@/composables/usePolling';
  import { ROUTE_NAMES, routePaths } from '@/router/constants';
  import AuditLogs from '@/views/audit/AuditLog.vue';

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
  // 路由参数
  const spaceId = computed(() => String(route.params.spaceId || ''));
  const envId = computed(() => String(route.params.envId || ''));
  const tabs = [
    { id: 'components', name: t('组件列表') },
    { id: 'topology', name: t('拓扑') },
    { id: 'config', name: t('配置管理') },
    { id: 'health', name: t('健康监控') },
    { id: 'healing', name: t('自愈管理') },
    { id: 'collaborators', name: t('协作者') },
    { id: 'logs', name: t('操作日志') },
  ];
  const DEFAULT_TAB = 'components';
  const tabIdSet = new Set(tabs.map(tab => tab.id));
  const activeTab = computed(() => {
    const currentTab = String(route.params.tab || DEFAULT_TAB);
    return tabIdSet.has(currentTab) ? currentTab : DEFAULT_TAB;
  });

  // 加载状态
  const loading = ref(false);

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
  onBeforeUnmount(() => clearBreadcrumbData());

  const isDeploying = computed(() => env.value?.status === 'deploying');

  const displayHealthScore = computed(() => {
    const rawScore = env.value?.statistics?.healthScore ?? 100;
    const score = Number(rawScore);
    if (!Number.isFinite(score)) return 100;
    return Math.max(0, Math.min(100, score));
  });

  // 获取数据
  const fetchData = async (options?: { silent?: boolean }) => {
    const silent = options?.silent ?? false;
    const currentSpaceId = spaceId.value;
    const currentEnvId = envId.value;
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
      deployFailureReason.value = '';
    }

    try {
      const [spaceRes, envRes] = await Promise.all([
        GetSpace({ spaceId: currentSpaceId }),
        GetEnvironment({ spaceId: currentSpaceId, environmentId: currentEnvId }),
      ]);
      space.value = spaceRes.space ?? null;
      env.value = envRes.environment ?? null;
    } catch (e: unknown) {
      console.error(t('获取环境数据失败:'), e);
      if (!silent) {
        const errorMsg = getErrorMessage(e, t('加载失败'));
        Message({ theme: 'error', message: errorMsg });
      }
    } finally {
      if (!silent) loading.value = false;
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

  onMounted(() => {
    fetchData();
  });

  watch(
    () => [route.params.spaceId, route.params.envId],
    ([newSpaceId, newEnvId], [oldSpaceId, oldEnvId]) => {
      if (route.name === ROUTE_NAMES.ENV_DETAIL && (newSpaceId !== oldSpaceId || newEnvId !== oldEnvId)) {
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
      await fetchData({ silent: true });
    },
    {
      immediate: true,
      interval: 5000,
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

  const getHealthColor = (score: number): string => {
    if (score > 90) return '#2DCB8D';
    if (score > 70) return '#3A84FF';
    if (score > 50) return '#FF9C01';
    return '#EA3636';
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
      showDeleteDialog.value = false;
      router.push(routePaths.spaceDetail(spaceId.value));
    } catch (e: unknown) {
      console.error(t('删除失败:'), e);
    }
  };

  const handleEditCanvas = () => {
    router.push(routePaths.envEdit(spaceId.value, envId.value));
  };

  /** 点击组件名称，通过 DAG 编辑器的 ConfigForm 打开组件配置侧滑 */
  const handleOpenComponentConfig = (row: ComponentInstance) => {
    const nodeId = row.componentId;
    if (!nodeId) return;
    window.dispatchEvent(new CustomEvent('dag-node-open-config', { detail: { nodeId } }));
  };
</script>

<style scoped>
  .env-detail-tab {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }

  .env-detail-tab :deep(.bk-tab-content) {
    flex: 1;
    overflow-y: auto;
    min-height: 0;
  }

  :deep(.bk-nested-loading) {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
    height: 100%;
  }
</style>
