<template>
  <div
    v-bkloading="{ loading }"
    class="px-5 py-4 flex flex-col gap-3 h-[calc(100%-52px)] overflow-auto text-[12px]"
  >
    <!-- 页头 -->
    <div class="flex flex-wrap items-center justify-between gap-3 min-h-[40px] shrink-0">
      <div class="flex flex-wrap items-center gap-2.5 min-w-0">
        <h1 class="text-[17px] font-semibold text-[#313238] m-0 leading-[1.3]">
          {{ envRow?.name || envId }}
        </h1>
        <span class="px-1.5 py-0.5 rounded-[2px] bg-[#f0f1f5] text-[#63656e] font-mono text-[11px]">
          {{ envId }}
        </span>
        <WorkbenchStatusBadge
          v-if="envRow"
          :label="envRow.health"
        />
      </div>
      <bk-button @click="router.push(routePaths.spaceDetail(spaceId, 'envs'))">
        {{ t('返回列表') }}
      </bk-button>
    </div>

    <template v-if="envRow">
      <!-- 操作栏 -->
      <section class="gov-panel px-4 py-3 flex items-center justify-between gap-3 flex-wrap shrink-0">
        <WorkbenchOpsBar
          :env="envRow"
          mode="btn"
          @action="openDrawer"
        />
        <span
          v-if="envRow.health === '执行中'"
          class="text-[12px] text-[#979ba5]"
        >
          {{ t('当前有任务执行中，完成后可继续操作。') }}
        </span>
      </section>

      <!-- 2 列信息卡片 -->
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-3 shrink-0">
        <section class="gov-panel">
          <div class="px-4 py-3 border-b border-[#eaebf0]">
            <h2 class="text-[14px] font-semibold text-[#313238] m-0">{{ t('环境与版本信息') }}</h2>
          </div>
          <div class="p-4">
            <dl class="grid grid-cols-2 gap-4 m-0">
              <div>
                <dt class="text-[12px] text-[#979ba5]">{{ t('已生效版本线') }}</dt>
                <dd class="m-0 mt-0.5 font-mono text-[13px] font-medium text-[#313238]">{{ envRow.version }}</dd>
              </div>
              <div>
                <dt class="text-[12px] text-[#979ba5]">{{ t('游戏构建版本') }}</dt>
                <dd class="m-0 mt-0.5 font-mono text-[13px] font-medium text-[#313238]">{{ envRow.build }}</dd>
              </div>
              <div
                v-if="envRow.releaseTarget || envRow.releaseSyncError"
                class="col-span-2"
              >
                <dt class="text-xs text-text-light">{{ t('最近发布目标') }}</dt>
                <dd
                  v-if="envRow.releaseTarget"
                  class="m-0 mt-1"
                >
                  {{ envRow.releaseTarget }} · {{ t(releaseStatusLabel(envRow.releaseStatus)) }}
                  <router-link
                    v-if="envRow.releaseTaskId"
                    :to="routePaths.taskDetail(spaceId, envId, envRow.releaseTaskId)"
                  >
                    {{ envRow.releaseTaskId }}
                  </router-link>
                </dd>
                <dd
                  v-if="envRow.releaseSyncError"
                  class="m-0 mt-1 text-xs text-[#cc7a00]"
                >
                  {{ envRow.releaseSyncError }}
                </dd>
              </div>
              <div>
                <dt class="text-[12px] text-[#979ba5]">{{ t('维护人') }}</dt>
                <dd class="m-0 mt-0.5 text-[13px] font-medium text-[#313238]">{{ envRow.owner }}</dd>
              </div>
              <div>
                <dt class="text-[12px] text-[#979ba5]">{{ t('最近发布时间') }}</dt>
                <dd class="m-0 mt-0.5 font-mono text-[13px] font-medium text-[#313238]">
                  {{ formatTime(envRow.updated) }}
                </dd>
              </div>
              <div class="col-span-2">
                <dt class="text-[12px] text-[#979ba5]">{{ t('业务标签') }}</dt>
                <dd class="m-0 mt-1 flex flex-wrap gap-1.5">
                  <span
                    v-for="tag in envRow.tags"
                    :key="tag"
                    class="px-1.5 py-0.5 rounded-[2px] bg-[#f0f1f5] text-[#63656e] text-[11px]"
                  >
                    {{ tag }}
                  </span>
                  <span
                    v-if="!envRow.tags.length"
                    class="text-[#979ba5]"
                    >{{ t('无') }}</span
                  >
                </dd>
              </div>
            </dl>
          </div>
        </section>

        <section class="gov-panel">
          <div class="px-4 py-3 border-b border-[#eaebf0] flex items-center justify-between gap-2">
            <h2 class="text-[14px] font-semibold text-[#313238] m-0">{{ t('Tcaplus 区表') }}</h2>
            <button
              class="text-[#3a84ff] bg-transparent border-0 text-[12px] cursor-pointer hover:underline"
              type="button"
              @click="router.push(routePaths.spaceDetail(spaceId, 'zones'))"
            >
              {{ t('在区表清单中查看') }}
            </button>
          </div>
          <div class="p-4">
            <dl
              v-if="envRow.zone !== '-' || envRow.appId > 0"
              class="grid grid-cols-2 gap-4 m-0"
            >
              <div>
                <dt class="text-[12px] text-[#979ba5]">AppID / SetID / ZoneID</dt>
                <dd class="m-0 mt-0.5 font-mono text-[13px] font-medium text-[#313238]">
                  {{ envRow.appId }} / {{ envRow.setId }} / {{ envRow.zone }}
                </dd>
              </div>
              <div>
                <dt class="text-[12px] text-[#979ba5]">{{ t('区表规模') }}</dt>
                <dd class="m-0 mt-0.5 font-mono text-[13px] font-medium text-[#313238]">
                  {{ envRow.tableCount > 0 ? t('{n} 张已生效表', { n: envRow.tableCount }) : '-' }}
                </dd>
              </div>
              <div class="col-span-2">
                <dt class="text-[12px] text-[#979ba5]">{{ t('bkrepo 表结构包路径') }}</dt>
                <dd class="m-0 mt-0.5 font-mono text-[12px] text-[#313238] break-all">
                  {{ currentSchemaPath || '-' }}
                </dd>
              </div>
            </dl>
            <div
              v-else
              class="text-[#979ba5]"
            >
              {{ t('当前环境未绑定 Tcaplus 区表组件。') }}
            </div>
          </div>
        </section>
      </div>

      <!-- 实例列表 -->
      <section class="gov-panel shrink-0">
        <div class="px-4 py-3 border-b border-[#eaebf0] flex items-center justify-between gap-2 flex-wrap">
          <h2 class="text-[14px] font-semibold text-[#313238] m-0">
            {{ t('实例 ({n} 台)', { n: envRow.hosts.length }) }}
          </h2>
          <span class="text-[12px] text-[#979ba5]">{{ t('顶部操作默认作用于全部实例；在此可只操作单台') }}</span>
        </div>
        <div class="overflow-x-auto">
          <table class="wb-table">
            <thead>
              <tr>
                <th>{{ t('主机名') }}</th>
                <th>{{ t('实例 IP') }}</th>
                <th>{{ t('规格') }}</th>
                <th>{{ t('实例状态') }}</th>
                <th>{{ t('单台操作') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!envRow.hosts.length">
                <td
                  class="text-center py-6 text-[#979ba5]"
                  colspan="5"
                >
                  {{ t('暂无已上报的沙箱或主机实例。') }}
                </td>
              </tr>
              <tr
                v-for="(h, idx) in envRow.hosts"
                :key="h.ip"
              >
                <td class="font-mono font-semibold text-[#313238]">{{ h.name }}</td>
                <td class="font-mono">
                  {{ h.ip }}
                  <button
                    class="wb-copy-btn ml-1"
                    :title="t('复制 IP')"
                    type="button"
                    @click="copyText(h.ip)"
                  >
                    <Copy :size="12" />
                  </button>
                </td>
                <td class="font-mono">{{ envRow.specLabel || '-' }}</td>
                <td>
                  <WorkbenchStatusBadge :label="h.bad ? '进程异常' : '运行中'" />
                </td>
                <td>
                  <div class="inline-flex items-center gap-1.5">
                    <bk-button
                      size="small"
                      @click="openDrawer({ type: 'console', env: envRow, hostIndex: idx })"
                    >
                      {{ t('登录') }}
                    </bk-button>
                    <bk-button
                      v-if="envRow.hasGameApp"
                      :disabled="envRow.health === '执行中'"
                      size="small"
                      @click="openDrawer({ type: 'script', env: envRow, hostIndex: idx })"
                    >
                      {{ t('执行脚本') }}
                    </bk-button>
                    <bk-button
                      v-if="envRow.hasGameApp"
                      :disabled="envRow.health === '执行中'"
                      size="small"
                      :theme="h.bad ? 'warning' : undefined"
                      @click="
                        openDrawer({
                          type: 'process',
                          env: envRow,
                          hostIndex: idx,
                          action: h.bad ? 'restart' : 'reload',
                        })
                      "
                    >
                      {{ t('进程操作') }}
                    </bk-button>
                    <bk-button
                      v-if="h.fileComponentId"
                      size="small"
                      @click="openDrawer({ type: 'files', env: envRow, hostIndex: idx })"
                    >
                      {{ t('文件') }}
                    </bk-button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 最近任务 -->
      <section class="gov-panel shrink-0">
        <div class="px-4 py-3 border-b border-[#eaebf0] flex items-center justify-between gap-2">
          <h2 class="text-[14px] font-semibold text-[#313238] m-0">{{ t('最近任务') }}</h2>
          <button
            class="text-[#3a84ff] bg-transparent border-0 text-[12px] cursor-pointer hover:underline"
            type="button"
            @click="router.push(routePaths.spaceDetail(spaceId, 'tasks'))"
          >
            {{ t('进入任务中心 ▸') }}
          </button>
        </div>
        <div
          v-if="!recentTasks.length"
          class="p-4 text-[#979ba5]"
        >
          {{ t('该环境暂无任务记录。') }}
        </div>
        <div
          v-else
          class="overflow-x-auto"
        >
          <table class="wb-table">
            <thead>
              <tr>
                <th>{{ t('任务编号') }}</th>
                <th>{{ t('任务名称') }}</th>
                <th>{{ t('状态') }}</th>
                <th>{{ t('提交人 / 时间') }}</th>
                <th>{{ t('操作') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="task in recentTasks"
                :key="task.taskId"
              >
                <td class="font-mono">{{ task.taskId }}</td>
                <td class="font-medium text-[#313238]">{{ task.name || task.type || '-' }}</td>
                <td>
                  <WorkbenchStatusBadge :label="mapTaskStatus(task.status)" />
                </td>
                <td>
                  {{ task.createdBy || '-' }} ·
                  <span class="font-mono text-[#979ba5]">{{ task.createdAt ? formatTime(task.createdAt) : '-' }}</span>
                </td>
                <td>
                  <router-link
                    class="text-[#3a84ff] no-underline hover:underline"
                    :to="routePaths.taskDetail(spaceId, envId, task.taskId || '')"
                  >
                    {{ t('查看步骤与日志') }}
                  </router-link>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>

    <WorkbenchActionDrawer
      :config="workbenchConfig"
      :is-show="drawerShow"
      :payload="drawerPayload"
      :space-id="spaceId"
      @close="drawerShow = false"
      @submitted="fetchData"
    />

    <RunScriptDialog
      v-model="runScriptShow"
      allow-post-process-action
      :component="runScriptComponent"
      :extra-host-ips="runScriptExtraHosts"
      :initial-target-ips="runScriptInitialHosts"
      :space-id="spaceId"
      :submit-action="handleRunScriptSubmit"
      @submitted="handleRunScriptSubmitted"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { Copy } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';

  import WorkbenchActionDrawer from './components/WorkbenchActionDrawer.vue';
  import WorkbenchOpsBar from './components/WorkbenchOpsBar.vue';
  import WorkbenchStatusBadge from './components/WorkbenchStatusBadge.vue';
  import { openWorkbenchEnvConsole } from './console';
  import { submitWorkbenchScript } from './script';
  import { type WorkbenchDrawerPayload, type WorkbenchEnvRow, buildWorkbenchEnvRow, releaseStatusLabel } from './types';
  import { GetEnvironment } from '@/api/environmentservice/api';
  import { type EnvExtension, listEnvExtensions } from '@/api/saas-client';
  import { ListTasks } from '@/api/taskservice/api';
  import { useSpaceWorkbench } from '@/composables/useSpaceWorkbench';
  import { routePaths } from '@/router/constants';
  import { loadEnvironmentInstances } from '@/services/componentCatalog';
  import { formatTime } from '@/utils/time';
  import RunScriptDialog, { type RunScriptSubmitPayload } from '@/views/environment/components/RunScriptDialog.vue';

  import type { ComponentInstance } from '@/api/componentservice/types';
  import type { Task } from '@/api/taskservice/types';

  const props = defineProps<{
    envId: string;
    spaceId: string;
  }>();

  const { t } = useI18n();
  const router = useRouter();
  const workbench = useSpaceWorkbench();
  const workbenchConfig = computed(() => workbench.getConfigForSpace(props.spaceId));

  const loading = ref(false);
  const envRow = ref<null | WorkbenchEnvRow>(null);
  const recentTasks = ref<Task[]>([]);
  const drawerShow = ref(false);
  const drawerPayload = ref<null | WorkbenchDrawerPayload>(null);
  const runScriptShow = ref(false);
  const runScriptComponent = ref<ComponentInstance | null>(null);
  const runScriptExtraHosts = ref<string[]>([]);
  const runScriptInitialHosts = ref<string[]>([]);

  const currentSchemaPath = computed(() => envRow.value?.schemaPath || '');

  function copyText(text: string) {
    navigator.clipboard?.writeText(text).then(
      () => Message({ theme: 'success', message: t('已复制 {text}', { text }) }),
      () => Message({ theme: 'warning', message: t('复制失败，请手动复制') }),
    );
  }

  async function fetchData() {
    if (!props.spaceId || !props.envId) return;
    loading.value = true;
    try {
      const [envRes, comps, exts, tasksRes] = await Promise.all([
        GetEnvironment({ spaceId: props.spaceId, environmentId: props.envId }),
        loadEnvironmentInstances(props.spaceId, props.envId).catch(() => []),
        listEnvExtensions(props.spaceId).catch(() => [] as EnvExtension[]),
        ListTasks({ spaceId: props.spaceId, environmentId: props.envId, page: 1, pageSize: 5 }).catch(() => ({
          tasks: [],
        })),
      ]);
      if (envRes.environment) {
        const ext = exts.find(e => e.envId === props.envId);
        envRow.value = buildWorkbenchEnvRow(envRes.environment, comps, ext);
      }
      recentTasks.value = tasksRes.tasks || [];
    } finally {
      loading.value = false;
    }
  }

  async function handleRunScriptSubmit(payload: RunScriptSubmitPayload): Promise<string> {
    const componentId = runScriptComponent.value?.componentId;
    if (!componentId) return '';
    return submitWorkbenchScript(props.spaceId, props.envId, componentId, payload);
  }

  function handleRunScriptSubmitted(taskId: string) {
    Message({ theme: 'success', message: t('已提交脚本执行任务 {id}', { id: taskId || '' }) });
    void fetchData();
  }

  function mapTaskStatus(status?: string): string {
    const s = String(status || '').toLowerCase();
    if (['succeeded', 'success', 'completed', 'done'].includes(s)) return '已完成';
    if (['failed', 'error', 'cancelled', 'canceled'].includes(s)) return '失败';
    if (['running', 'pending', 'in_progress', 'init', 'starting'].includes(s)) return '执行中';
    return status || '-';
  }

  async function openDrawer(payload: WorkbenchDrawerPayload) {
    if (payload.type === 'console' && payload.env) {
      const result = await openWorkbenchEnvConsole(props.spaceId, payload.env, payload.hostIndex);
      if (result !== 'select_instance') return;
    }
    if (payload.type === 'script' && payload.env) {
      if (!payload.env.gameComponent) {
        Message({ theme: 'warning', message: t('当前环境未绑定游戏应用组件（binary-app）') });
        return;
      }
      runScriptComponent.value = payload.env.gameComponent;
      runScriptExtraHosts.value = payload.env.hosts.map(h => h.ip).filter(Boolean);
      const targetIp = typeof payload.hostIndex === 'number' ? payload.env.hosts[payload.hostIndex]?.ip : undefined;
      runScriptInitialHosts.value = targetIp ? [targetIp] : [];
      runScriptShow.value = true;
      return;
    }
    drawerPayload.value = payload;
    drawerShow.value = true;
  }

  watch(
    () => [props.spaceId, props.envId] as const,
    () => {
      void fetchData();
    },
    { immediate: true },
  );
</script>

<style scoped>
  .wb-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12px;
    text-align: left;
  }
  .wb-table th {
    padding: 9px 12px;
    background: #f0f1f5;
    color: #313238;
    font-weight: 600;
    border-bottom: 1px solid #dcdee5;
    white-space: nowrap;
  }
  .wb-table td {
    padding: 10px 12px;
    border-bottom: 1px solid #eaebf0;
    vertical-align: middle;
    color: #63656e;
  }
  .wb-copy-btn {
    border: 0;
    background: transparent;
    padding: 2px 4px;
    border-radius: 2px;
    color: #979ba5;
    display: inline-flex;
    align-items: center;
    cursor: pointer;
  }
  .wb-copy-btn:hover {
    background: #e1ecff;
    color: #3a84ff;
  }
</style>
