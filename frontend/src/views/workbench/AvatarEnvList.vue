<template>
  <div
    v-bkloading="{ loading }"
    class="flex-1 min-h-0 flex flex-col gap-3"
  >
    <!-- 4 KPI 卡片 -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 shrink-0">
      <button
        :class="['wb-kpi-card', statusFilter === '全部' ? 'is-active' : '']"
        type="button"
        @click="statusFilter = '全部'"
      >
        <div class="wb-kpi-label">{{ t('环境总数') }}</div>
        <div class="wb-kpi-val">{{ rows.length }}</div>
        <div class="wb-kpi-sub truncate">{{ spaceName || spaceId }}</div>
      </button>
      <div class="wb-kpi-card">
        <div class="wb-kpi-label">{{ t('实例总数') }}</div>
        <div class="wb-kpi-val">{{ totalHosts }}</div>
        <div class="wb-kpi-sub">{{ t('当前空间') }}</div>
      </div>
      <button
        :class="['wb-kpi-card', statusFilter === '进程异常' ? 'is-active' : '']"
        type="button"
        @click="statusFilter = '进程异常'"
      >
        <div class="wb-kpi-label">{{ t('运行异常') }}</div>
        <div :class="['wb-kpi-val', abnormalCount > 0 ? 'warn' : '']">{{ abnormalCount }}</div>
        <div class="wb-kpi-sub">
          {{ abnormalCount > 0 ? t('点击过滤异常环境') : t('暂无已报告的异常') }}
        </div>
      </button>
      <button
        class="wb-kpi-card"
        type="button"
        @click="router.push(routePaths.spaceDetail(spaceId, 'tasks'))"
      >
        <div class="wb-kpi-label">{{ t('进行中任务') }}</div>
        <div class="wb-kpi-val primary">{{ busyCount }}</div>
        <div class="wb-kpi-sub">{{ t('查看任务进度') }}</div>
      </button>
    </div>

    <!-- 主表格面板 -->
    <section class="gov-panel flex-1 min-h-0 flex flex-col overflow-hidden">
      <div class="wb-toolbar shrink-0">
        <div class="flex items-center flex-wrap gap-2">
          <div
            :aria-label="t('状态筛选')"
            class="wb-segment"
            role="group"
          >
            <button
              v-for="s in ['全部', '运行中', '进程异常', '执行中']"
              :key="s"
              :aria-pressed="statusFilter === s"
              class="wb-segment-btn"
              type="button"
              @click="statusFilter = s"
            >
              {{ s }}
            </button>
          </div>

          <bk-select
            v-model="versionFilter"
            class="w-[150px]"
            :clearable="false"
            size="small"
          >
            <bk-option
              :label="t('全部版本线')"
              value="全部"
            />
            <bk-option
              v-for="v in availableVersions"
              :key="v"
              :label="v"
              :value="v"
            />
          </bk-select>

          <bk-button
            size="small"
            @click="showCreateFromTemplate = true"
          >
            {{ t('从模板创建') }}
          </bk-button>
        </div>

        <bk-input
          v-model="keyword"
          class="!w-[260px] max-w-full"
          clearable
          :placeholder="t('搜索环境名 / ID / IP / ZoneID / 维护人')"
          size="small"
        >
          <template #prefix>
            <span class="flex items-center pl-2 text-[#979ba5]">
              <Search :size="13" />
            </span>
          </template>
        </bk-input>
      </div>

      <div class="flex-1 min-h-0 overflow-auto">
        <div
          v-if="!loading && !filteredRows.length"
          class="py-10 px-4 text-center text-[#979ba5]"
        >
          <p class="mb-2.5">
            {{ hasFilters ? t('当前筛选条件下暂无匹配环境。') : t('暂无环境，点击右上角创建环境。') }}
          </p>
          <bk-button
            v-if="hasFilters"
            size="small"
            @click="resetFilters"
          >
            {{ t('清空筛选条件') }}
          </bk-button>
        </div>

        <table
          v-else
          class="wb-table"
        >
          <thead>
            <tr>
              <th>{{ t('环境名称 / ID') }}</th>
              <th>{{ t('状态') }}</th>
              <th>{{ t('实例 IP / 规格') }}</th>
              <th>{{ t('版本线 / 构建版本') }}</th>
              <th>{{ t('Tcaplus 区表') }}</th>
              <th>{{ t('维护人 / 操作时间') }}</th>
              <th>{{ t('操作') }}</th>
            </tr>
          </thead>
          <tbody>
            <template
              v-for="row in filteredRows"
              :key="row.id"
            >
              <tr :class="['wb-main-row', expandedEnvId === row.id ? 'is-expanded' : '']">
                <td>
                  <div class="flex items-start gap-2">
                    <button
                      :aria-expanded="expandedEnvId === row.id"
                      class="wb-expand-btn"
                      :title="expandedEnvId === row.id ? t('收起实例') : t('展开实例')"
                      type="button"
                      @click="toggleExpand(row.id)"
                    >
                      <ChevronDown
                        v-if="expandedEnvId === row.id"
                        :size="12"
                      />
                      <ChevronRight
                        v-else
                        :size="12"
                      />
                    </button>
                    <div class="flex flex-col gap-0.5 min-w-0">
                      <div class="flex items-center gap-1.5 flex-wrap">
                        <router-link
                          class="text-[#3a84ff] text-[13px] font-semibold no-underline hover:underline"
                          :to="routePaths.envDetail(spaceId, row.id)"
                        >
                          {{ row.name }}
                        </router-link>
                        <span
                          v-for="tag in row.tags"
                          :key="tag"
                          class="wb-tag"
                        >
                          {{ tag }}
                        </span>
                      </div>
                      <span class="font-mono text-[11px] text-[#979ba5]">{{ row.id }}</span>
                    </div>
                  </div>
                </td>

                <td>
                  <div class="flex flex-col gap-1 items-start">
                    <WorkbenchStatusBadge :label="row.health" />
                    <button
                      v-if="row.health === '执行中' && row.activeTaskId"
                      class="wb-task-link font-mono"
                      type="button"
                      @click="router.push(routePaths.spaceDetail(spaceId, 'tasks'))"
                    >
                      {{ row.activeTaskId }} ▸
                    </button>
                  </div>
                </td>

                <td>
                  <div class="flex flex-col gap-0.5">
                    <div class="flex items-center gap-1">
                      <span class="font-mono text-[#313238]">{{ row.hosts[0]?.ip || '-' }}</span>
                      <button
                        v-if="row.hosts[0]?.ip"
                        class="wb-copy-btn"
                        :title="t('复制 IP')"
                        type="button"
                        @click="copyText(row.hosts[0].ip)"
                      >
                        <Copy :size="12" />
                      </button>
                    </div>
                    <span class="font-mono text-[11px] text-[#979ba5]">
                      {{ row.hosts.length }} {{ t('台') }}{{ row.specLabel ? ` · ${row.specLabel}` : '' }}
                    </span>
                  </div>
                </td>

                <td>
                  <div class="flex flex-col gap-0.5">
                    <span class="font-mono font-medium text-[#313238]">{{ row.version }}</span>
                    <span class="font-mono text-[11px] text-[#979ba5]">{{ row.build }}</span>
                    <span
                      v-if="row.releaseTarget"
                      class="text-[11px] text-content"
                      >{{ t('发布目标') }} {{ row.releaseTarget }} ·
                      {{ t(releaseStatusLabel(row.releaseStatus)) }}</span
                    >
                    <span
                      v-if="row.releaseSyncError"
                      class="text-[11px] text-[#cc7a00]"
                      >{{ row.releaseSyncError }}</span
                    >
                  </div>
                </td>

                <td>
                  <div class="flex flex-col gap-0.5">
                    <span class="font-mono font-medium text-[#313238]">
                      {{ row.zone !== '-' ? `Zone ${row.zone}` : '-' }}
                    </span>
                    <span
                      v-if="row.appId > 0 || row.setId > 0"
                      class="font-mono text-[11px] text-[#979ba5]"
                    >
                      App {{ row.appId }} / Set {{ row.setId }}
                    </span>
                  </div>
                </td>

                <td>
                  <div class="flex flex-col gap-0.5">
                    <span>{{ row.owner }}</span>
                    <span class="font-mono text-[11px] text-[#979ba5]">{{ formatShortTime(row.operated) }}</span>
                  </div>
                </td>

                <td>
                  <WorkbenchOpsBar
                    :env="row"
                    mode="link"
                    @action="openDrawer"
                  />
                </td>
              </tr>

              <!-- 展开实例子表 -->
              <tr
                v-if="expandedEnvId === row.id"
                class="wb-sub-row"
              >
                <td colspan="7">
                  <div class="flex items-center justify-between mb-2">
                    <span class="text-[12px] font-semibold text-[#313238]">
                      {{ t('实例 ({n} 台)', { n: row.hosts.length }) }}
                    </span>
                    <span class="text-[12px] text-[#979ba5]">
                      {{ t('行操作默认作用于全部实例；在此可只操作单台') }}
                    </span>
                  </div>
                  <div
                    v-if="!row.hosts.length"
                    class="py-4 px-3 bg-white border border-[#dcdee5] rounded-[2px] text-[12px] text-[#979ba5]"
                  >
                    {{ t('暂无已上报的沙箱或主机实例 IP。') }}
                  </div>
                  <table
                    v-else
                    class="wb-sub-table"
                  >
                    <thead>
                      <tr>
                        <th>{{ t('主机名') }}</th>
                        <th>{{ t('实例 IP') }}</th>
                        <th>{{ t('实例状态') }}</th>
                        <th>{{ t('规格') }}</th>
                        <th>{{ t('单台操作') }}</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr
                        v-for="(host, idx) in row.hosts"
                        :key="host.ip"
                      >
                        <td class="font-mono font-semibold text-[#313238]">{{ host.name }}</td>
                        <td>
                          <span class="font-mono">{{ host.ip }}</span>
                          <button
                            class="wb-copy-btn ml-1"
                            :title="t('复制 IP')"
                            type="button"
                            @click="copyText(host.ip)"
                          >
                            <Copy :size="12" />
                          </button>
                        </td>
                        <td>
                          <WorkbenchStatusBadge :label="host.bad ? '进程异常' : '运行中'" />
                        </td>
                        <td class="font-mono">{{ row.specLabel || '-' }}</td>
                        <td>
                          <div class="inline-flex items-center gap-2">
                            <button
                              class="wb-sub-link"
                              type="button"
                              @click="openDrawer({ type: 'console', env: row, hostIndex: idx })"
                            >
                              {{ t('登录') }}
                            </button>
                            <button
                              v-if="row.hasGameApp"
                              class="wb-sub-link"
                              :disabled="row.health === '执行中'"
                              type="button"
                              @click="openDrawer({ type: 'script', env: row, hostIndex: idx })"
                            >
                              {{ t('执行脚本') }}
                            </button>
                            <button
                              v-if="row.hasGameApp"
                              :class="['wb-sub-link', host.bad ? 'warn' : '']"
                              :disabled="row.health === '执行中'"
                              type="button"
                              @click="
                                openDrawer({
                                  type: 'process',
                                  env: row,
                                  hostIndex: idx,
                                  action: host.bad ? 'restart' : 'reload',
                                })
                              "
                            >
                              {{ t('进程操作') }}
                            </button>
                            <button
                              v-if="host.fileComponentId"
                              class="wb-sub-link"
                              type="button"
                              @click="openDrawer({ type: 'files', env: row, hostIndex: idx })"
                            >
                              {{ t('文件') }}
                            </button>
                          </div>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </section>

    <WorkbenchActionDrawer
      :config="workbenchConfig"
      :is-show="drawerShow"
      :payload="drawerPayload"
      :space-id="spaceId"
      @close="drawerShow = false"
      @submitted="handleDrawerSubmitted"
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

    <CreateEnvironmentFromTemplateSideSlider
      v-model:is-show="showCreateFromTemplate"
      :space-id="spaceId"
      @created="handleEnvChanged"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { ChevronDown, ChevronRight, Copy, Search } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';

  import WorkbenchActionDrawer from './components/WorkbenchActionDrawer.vue';
  import WorkbenchOpsBar from './components/WorkbenchOpsBar.vue';
  import WorkbenchStatusBadge from './components/WorkbenchStatusBadge.vue';
  import { openWorkbenchEnvConsole } from './console';
  import { submitWorkbenchScript } from './script';
  import { type WorkbenchDrawerPayload, type WorkbenchEnvRow, buildWorkbenchEnvRow, releaseStatusLabel } from './types';
  import { ListEnvironments } from '@/api/environmentservice/api';
  import { type EnvExtension, listEnvExtensions } from '@/api/saas-client';
  import { usePolling } from '@/composables/usePolling';
  import { useSpaceWorkbench } from '@/composables/useSpaceWorkbench';
  import { routePaths } from '@/router/constants';
  import { loadEnvironmentInstances } from '@/services/componentCatalog';
  import { formatTime } from '@/utils/time';
  import RunScriptDialog, { type RunScriptSubmitPayload } from '@/views/environment/components/RunScriptDialog.vue';
  import CreateEnvironmentFromTemplateSideSlider from '@/views/space/components/CreateEnvironmentFromTemplateSideSlider.vue';

  import type { ComponentInstance } from '@/api/componentservice/types';

  const props = defineProps<{
    active: boolean;
    spaceId: string;
    spaceName?: string;
  }>();

  const emit = defineEmits<{
    refresh: [];
  }>();

  const { t } = useI18n();
  const router = useRouter();
  const workbench = useSpaceWorkbench();
  const workbenchConfig = computed(() => workbench.getConfigForSpace(props.spaceId));

  const loading = ref(false);
  const rows = ref<WorkbenchEnvRow[]>([]);
  const expandedEnvId = ref('');
  const statusFilter = ref('全部');
  const versionFilter = ref('全部');
  const keyword = ref('');
  const showCreateFromTemplate = ref(false);

  const drawerShow = ref(false);
  const drawerPayload = ref<null | WorkbenchDrawerPayload>(null);
  const runScriptShow = ref(false);
  const runScriptEnvId = ref('');
  const runScriptComponent = ref<ComponentInstance | null>(null);
  const runScriptExtraHosts = ref<string[]>([]);
  const runScriptInitialHosts = ref<string[]>([]);

  const totalHosts = computed(() => rows.value.reduce((n, r) => n + r.hosts.length, 0));
  const abnormalCount = computed(() => rows.value.filter(r => r.health === '进程异常').length);
  const busyCount = computed(() => rows.value.filter(r => r.health === '执行中').length);

  const availableVersions = computed(() => {
    const set = new Set<string>();
    rows.value.forEach(r => {
      if (r.version && r.version !== '-') set.add(r.version);
    });
    return [...set];
  });

  const hasFilters = computed(
    () => statusFilter.value !== '全部' || versionFilter.value !== '全部' || keyword.value.trim() !== '',
  );

  const filteredRows = computed(() => {
    const q = keyword.value.trim().toLowerCase();
    return rows.value.filter(r => {
      if (statusFilter.value !== '全部' && r.health !== statusFilter.value) return false;
      if (versionFilter.value !== '全部' && r.version !== versionFilter.value) return false;
      if (q) {
        const hay = [r.name, r.id, r.owner, r.version, r.zone, ...r.tags, ...r.hosts.flatMap(h => [h.name, h.ip])]
          .join(' ')
          .toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  });

  let reqSeq = 0;

  function copyText(text: string) {
    navigator.clipboard?.writeText(text).then(
      () => Message({ theme: 'success', message: t('已复制 {text}', { text }) }),
      () => Message({ theme: 'warning', message: t('复制失败，请手动复制') }),
    );
  }

  async function fetchData(silent = false) {
    const sid = props.spaceId;
    if (!sid) return;
    const seq = ++reqSeq;
    if (!silent) loading.value = true;
    try {
      const [envRes, extList] = await Promise.all([
        ListEnvironments({ spaceId: sid, page: 1, pageSize: 100 }),
        listEnvExtensions(sid).catch(() => [] as EnvExtension[]),
      ]);
      if (seq !== reqSeq) return;
      const extMap = new Map(extList.map(e => [e.envId, e]));
      const envs = envRes.environments || [];
      const built = await Promise.all(
        envs.map(async env => {
          const eid = env.environmentId || env.id || '';
          const comps = eid ? await loadEnvironmentInstances(sid, eid).catch(() => []) : [];
          return buildWorkbenchEnvRow(env, comps, extMap.get(eid));
        }),
      );
      if (seq !== reqSeq) return;
      rows.value = built;
    } catch (e) {
      if (!silent) console.error('加载场景工作台环境列表失败:', e);
    } finally {
      if (seq === reqSeq) loading.value = false;
    }
  }

  function formatShortTime(val: string) {
    if (!val || val === '-') return '-';
    return formatTime(val);
  }

  function handleDrawerSubmitted() {
    void fetchData();
    emit('refresh');
  }

  function handleEnvChanged() {
    void fetchData();
    emit('refresh');
  }

  async function handleRunScriptSubmit(payload: RunScriptSubmitPayload): Promise<string> {
    const componentId = runScriptComponent.value?.componentId;
    const envId = runScriptEnvId.value;
    if (!componentId || !envId) return '';
    return submitWorkbenchScript(props.spaceId, envId, componentId, payload);
  }

  function handleRunScriptSubmitted(taskId: string) {
    Message({ theme: 'success', message: t('已提交脚本执行任务 {id}', { id: taskId || '' }) });
    void fetchData();
    emit('refresh');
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
      runScriptEnvId.value = payload.env.id;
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

  function resetFilters() {
    statusFilter.value = '全部';
    versionFilter.value = '全部';
    keyword.value = '';
  }

  function toggleExpand(envId: string) {
    expandedEnvId.value = expandedEnvId.value === envId ? '' : envId;
  }

  watch(
    () => props.spaceId,
    () => {
      expandedEnvId.value = '';
      resetFilters();
      void fetchData();
    },
    { immediate: true },
  );

  usePolling(async () => await fetchData(true), {
    interval: 8000,
    enabled: computed(() => props.active),
  });
</script>

<style scoped>
  .wb-kpi-card {
    background: #ffffff;
    border: 1px solid #dcdee5;
    border-radius: 4px;
    padding: 11px 14px;
    display: flex;
    flex-direction: column;
    gap: 4px;
    text-align: left;
    transition: border-color 0.12s;
  }
  button.wb-kpi-card {
    cursor: pointer;
    width: 100%;
  }
  button.wb-kpi-card:hover {
    border-color: #3a84ff;
  }
  .wb-kpi-card.is-active {
    border-color: #3a84ff;
    background: #f0f5ff;
  }
  .wb-kpi-label {
    font-size: 12px;
    color: #979ba5;
  }
  .wb-kpi-val {
    font-size: 20px;
    font-weight: 600;
    color: #313238;
    font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
    font-variant-numeric: tabular-nums;
    line-height: 1.25;
  }
  .wb-kpi-val.warn {
    color: #cc7a00;
  }
  .wb-kpi-val.primary {
    color: #3a84ff;
  }
  .wb-kpi-sub {
    font-size: 12px;
    color: #63656e;
  }

  .wb-toolbar {
    padding: 12px 16px;
    border-bottom: 1px solid #eaebf0;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    flex-wrap: wrap;
  }
  .wb-segment {
    display: inline-flex;
    border-radius: 2px;
  }
  .wb-segment-btn {
    height: 30px;
    padding: 0 10px;
    border: 1px solid #dcdee5;
    background: #ffffff;
    color: #63656e;
    font-size: 12px;
    margin-left: -1px;
    cursor: pointer;
  }
  .wb-segment-btn:first-child {
    margin-left: 0;
    border-radius: 2px 0 0 2px;
  }
  .wb-segment-btn:last-child {
    border-radius: 0 2px 2px 0;
  }
  .wb-segment-btn[aria-pressed='true'] {
    position: relative;
    z-index: 1;
    border-color: #3a84ff;
    background: #f0f5ff;
    color: #3a84ff;
    font-weight: 500;
  }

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
  .wb-main-row:hover {
    background: #f5f7fa;
  }
  .wb-main-row.is-expanded {
    background: #f8faff;
  }
  .wb-sub-row > td {
    padding: 10px 16px 14px 40px;
    background: #fafbfd;
    border-bottom: 1px solid #dcdee5;
  }
  .wb-sub-table {
    width: 100%;
    border-collapse: collapse;
    background: #ffffff;
    border: 1px solid #dcdee5;
    border-radius: 2px;
  }
  .wb-sub-table th {
    background: #f5f7fa;
    padding: 7px 10px;
    font-size: 11px;
  }
  .wb-sub-table td {
    padding: 8px 10px;
    font-size: 12px;
  }

  .wb-expand-btn {
    width: 20px;
    height: 20px;
    padding: 0;
    border: 1px solid #dcdee5;
    border-radius: 2px;
    background: #ffffff;
    color: #63656e;
    display: inline-grid;
    place-items: center;
    flex-shrink: 0;
    cursor: pointer;
    margin-top: 2px;
  }
  .wb-expand-btn:hover {
    border-color: #3a84ff;
    color: #3a84ff;
  }
  .wb-tag {
    display: inline-flex;
    align-items: center;
    padding: 1px 6px;
    border-radius: 2px;
    background: #f0f1f5;
    color: #63656e;
    font-size: 11px;
    white-space: nowrap;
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
  .wb-task-link {
    border: 0;
    background: transparent;
    padding: 0;
    color: #3a84ff;
    font-size: 11px;
    cursor: pointer;
  }
  .wb-task-link:hover {
    text-decoration: underline;
  }
  .wb-sub-link {
    border: 0;
    background: transparent;
    padding: 2px 4px;
    color: #3a84ff;
    font-size: 12px;
    cursor: pointer;
  }
  .wb-sub-link:hover:not(:disabled) {
    text-decoration: underline;
  }
  .wb-sub-link.warn {
    color: #cc7a00;
  }
  .wb-sub-link:disabled {
    color: #979ba5;
    cursor: not-allowed;
    opacity: 0.6;
  }
</style>
