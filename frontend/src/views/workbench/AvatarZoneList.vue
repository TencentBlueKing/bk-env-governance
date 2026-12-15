<template>
  <div
    v-bkloading="{ loading }"
    class="flex-1 min-h-0 flex flex-col gap-3"
  >
    <!-- 默认创建模板与纳管统计 -->
    <section class="gov-panel shrink-0">
      <div class="px-4 py-3 border-b border-[#eaebf0] flex items-center justify-between gap-3">
        <h2 class="text-[14px] font-semibold text-[#313238] m-0">{{ t('默认创建模板与纳管统计') }}</h2>
        <bk-button
          v-if="workbenchConfig?.isSpaceAdmin"
          size="small"
          @click="openEditRange"
        >
          {{ t('编辑默认范围') }}
        </bk-button>
      </div>
      <div class="p-4 flex flex-col gap-2.5">
        <dl class="grid grid-cols-2 sm:grid-cols-5 gap-4 m-0">
          <div>
            <dt class="text-[12px] text-[#979ba5]">App ID / Set ID</dt>
            <dd class="m-0 mt-0.5 text-[13px] font-medium font-mono text-[#313238]">
              {{ templateRange.appId }} / {{ templateRange.setId }}
            </dd>
          </div>
          <div>
            <dt class="text-[12px] text-[#979ba5]">{{ t('默认 Zone ID 范围') }}</dt>
            <dd class="m-0 mt-0.5 text-[13px] font-medium font-mono text-[#313238]">
              {{ templateRange.min }} ~ {{ templateRange.max }}（{{ t('共 {n}', { n: rangeSize }) }}）
            </dd>
          </div>
          <div>
            <dt class="text-[12px] text-[#979ba5]">{{ t('使用中') }}</dt>
            <dd class="m-0 mt-0.5 text-[13px] font-medium font-mono text-[#313238]">{{ stats.inUse }}</dd>
          </div>
          <div>
            <dt class="text-[12px] text-[#979ba5]">{{ t('绑定中') }}</dt>
            <dd class="m-0 mt-0.5 text-[13px] font-medium font-mono text-[#313238]">{{ stats.binding }}</dd>
          </div>
          <div>
            <dt class="text-[12px] text-[#979ba5]">{{ t('已保留') }}</dt>
            <dd class="m-0 mt-0.5 text-[13px] font-medium font-mono text-[#313238]">{{ stats.retained }}</dd>
          </div>
        </dl>
        <p class="text-[12px] text-[#979ba5] m-0">
          {{
            t(
              '默认范围仅对新建空区生效，修改不影响存量环境。创建时由 Tcaplus 插件实时查询 OMS，在范围内分配该 App 未占用的最小 Zone ID；此处仅统计本工作台已纳管与已保留的区表。',
            )
          }}
        </p>
      </div>
    </section>

    <!-- 区表清单 -->
    <section class="gov-panel flex-1 min-h-0 flex flex-col overflow-hidden">
      <div class="px-4 py-3 border-b border-[#eaebf0] flex items-center justify-between gap-2.5 flex-wrap shrink-0">
        <div
          class="wb-segment"
          role="group"
        >
          <button
            v-for="s in ['全部', '使用中', '绑定中', '已保留']"
            :key="s"
            :aria-pressed="statusFilter === s"
            class="wb-segment-btn"
            type="button"
            @click="statusFilter = s"
          >
            {{ s }}
          </button>
        </div>

        <bk-input
          v-model="search"
          class="!w-[250px] max-w-full"
          clearable
          :placeholder="t('App / Set / Zone ID 或环境')"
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
        <table class="wb-table">
          <thead>
            <tr>
              <th>App ID</th>
              <th>Set ID</th>
              <th>Zone ID</th>
              <th>{{ t('状态') }}</th>
              <th>{{ t('当前环境') }}</th>
              <th>{{ t('操作') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="!filteredRows.length">
              <td
                class="text-center py-8 text-[#979ba5]"
                colspan="6"
              >
                {{ t('没有匹配的区表。') }}
                <button
                  v-if="statusFilter !== '全部' || search"
                  class="text-[#3a84ff] bg-transparent border-0 cursor-pointer hover:underline ml-1"
                  type="button"
                  @click="resetFilters"
                >
                  {{ t('清除筛选') }}
                </button>
              </td>
            </tr>
            <tr
              v-for="row in filteredRows"
              :key="`${row.appId}-${row.setId}-${row.zone}-${row.reservationId}`"
            >
              <td class="font-mono">{{ row.appId }}</td>
              <td class="font-mono">{{ row.setId }}</td>
              <td class="font-mono font-semibold text-[#313238]">{{ row.zone }}</td>
              <td>
                <WorkbenchStatusBadge :label="row.status" />
              </td>
              <td>
                <div
                  v-if="row.env"
                  class="flex flex-col gap-0.5"
                >
                  <router-link
                    class="text-[#3a84ff] font-semibold no-underline hover:underline"
                    :to="routePaths.envDetail(spaceId, row.env.id)"
                  >
                    {{ row.env.name }}
                  </router-link>
                  <span class="font-mono text-[11px] text-[#979ba5]">{{ row.env.id }}</span>
                </div>
                <span
                  v-else
                  class="text-[#979ba5]"
                  >-</span
                >
              </td>
              <td>
                <bk-button
                  v-if="row.reservationId"
                  size="small"
                  text
                  theme="danger"
                  @click="confirmRelease(row)"
                >
                  {{ t('删除区表') }}
                </bk-button>
                <span
                  v-else
                  class="text-[#979ba5]"
                  >-</span
                >
              </td>
            </tr>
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
      @submitted="fetchData"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { InfoBox, Message } from 'bkui-vue';
  import { Search } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import WorkbenchActionDrawer from './components/WorkbenchActionDrawer.vue';
  import WorkbenchStatusBadge from './components/WorkbenchStatusBadge.vue';
  import { type WorkbenchDrawerPayload, buildWorkbenchEnvRow } from './types';
  import { ListEnvironments } from '@/api/environmentservice/api';
  import { type ZoneReservation, listZoneReservations, releaseZoneReservation } from '@/api/saas-client';
  import { useSpaceWorkbench } from '@/composables/useSpaceWorkbench';
  import { routePaths } from '@/router/constants';
  import { loadEnvironmentInstances } from '@/services/componentCatalog';

  interface ZoneTableRow {
    appId: number;
    env: null | { id: string; name: string };
    reservationId: string;
    setId: number;
    status: '使用中' | '已保留' | '绑定中';
    zone: string;
  }

  const props = defineProps<{
    spaceId: string;
  }>();

  const { t } = useI18n();
  const workbench = useSpaceWorkbench();
  const workbenchConfig = computed(() => workbench.getConfigForSpace(props.spaceId));

  const loading = ref(false);
  const statusFilter = ref('全部');
  const search = ref('');
  const allRows = ref<ZoneTableRow[]>([]);
  const drawerShow = ref(false);
  const drawerPayload = ref<null | WorkbenchDrawerPayload>(null);

  const templateRange = computed(
    () => workbenchConfig.value?.tcaplusTemplate || { appId: 2001, setId: 3001, min: 2001, max: 2099 },
  );
  const rangeSize = computed(() => Math.max(0, templateRange.value.max - templateRange.value.min + 1));

  const stats = computed(() => ({
    inUse: allRows.value.filter(r => r.status === '使用中').length,
    binding: allRows.value.filter(r => r.status === '绑定中').length,
    retained: allRows.value.filter(r => r.status === '已保留').length,
  }));

  const filteredRows = computed(() => {
    const q = search.value.trim().toLowerCase();
    return allRows.value
      .filter(row => {
        if (statusFilter.value !== '全部' && row.status !== statusFilter.value) return false;
        if (!q) return true;
        const hay =
          `${row.appId} ${row.setId} ${row.zone} ${row.env ? `${row.env.name} ${row.env.id}` : ''}`.toLowerCase();
        return q
          .split(/[\s/]+/)
          .filter(Boolean)
          .every(term => hay.includes(term));
      })
      .sort((a, b) => a.appId - b.appId || a.setId - b.setId || Number(a.zone) - Number(b.zone));
  });

  function confirmRelease(row: ZoneTableRow) {
    InfoBox({
      title: t('删除保留区表'),
      subTitle: t('确认释放 Zone {zone}（App {app} / Set {set}）的保留登记？', {
        zone: row.zone,
        app: row.appId,
        set: row.setId,
      }),
      confirmText: t('确认删除'),
      cancelText: t('取消'),
      onConfirm: async () => {
        await releaseZoneReservation(props.spaceId, row.reservationId);
        Message({ theme: 'success', message: t('已释放保留区表 Zone {zone}', { zone: row.zone }) });
        await fetchData();
      },
    });
  }

  async function fetchData() {
    const sid = props.spaceId;
    if (!sid) return;
    loading.value = true;
    try {
      const [envRes, reservations] = await Promise.all([
        ListEnvironments({ spaceId: sid, page: 1, pageSize: 100 }),
        listZoneReservations(sid).catch(() => [] as ZoneReservation[]),
      ]);
      const envs = envRes.environments || [];
      const envRows = await Promise.all(
        envs.map(async env => {
          const eid = env.environmentId || env.id || '';
          const comps = eid ? await loadEnvironmentInstances(sid, eid).catch(() => []) : [];
          return buildWorkbenchEnvRow(env, comps);
        }),
      );

      const bound: ZoneTableRow[] = envRows
        .filter(e => e.zone && e.zone !== '-')
        .map(e => ({
          appId: e.appId,
          setId: e.setId,
          zone: e.zone,
          status: e.health === '执行中' ? '绑定中' : '使用中',
          env: { id: e.id, name: e.name },
          reservationId: '',
        }));

      const retained: ZoneTableRow[] = reservations.map(r => ({
        appId: r.app_id,
        setId: r.set_id,
        zone: String(r.zone_id),
        status: '已保留',
        env: null,
        reservationId: r.reservation_id,
      }));

      allRows.value = [...bound, ...retained];
    } finally {
      loading.value = false;
    }
  }

  function openEditRange() {
    drawerPayload.value = { type: 'edit-zone-range' };
    drawerShow.value = true;
  }

  function resetFilters() {
    statusFilter.value = '全部';
    search.value = '';
  }

  watch(
    () => props.spaceId,
    () => {
      void fetchData();
    },
    { immediate: true },
  );
</script>

<style scoped>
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
  .wb-table tbody tr:hover {
    background: #f5f7fa;
  }
</style>
