<template>
  <div class="inline-flex items-center gap-1.5 whitespace-nowrap">
    <button
      :class="primaryBtnClass"
      :disabled="isBusy || !canRelease"
      :title="isBusy ? t('请等待当前任务结束') : !canRelease ? t('当前环境没有可发布的组件') : undefined"
      type="button"
      @click="emit('action', { type: 'release', env })"
    >
      {{ t('更新') }}
    </button>
    <button
      v-if="env.hasSandbox || env.hosts.length"
      :class="normalBtnClass"
      type="button"
      @click="emit('action', { type: 'console', env })"
    >
      {{ t('登录') }}
    </button>
    <button
      v-if="env.hasGameApp"
      :class="normalBtnClass"
      :disabled="isBusy"
      :title="isBusy ? t('请等待当前任务结束') : undefined"
      type="button"
      @click="emit('action', { type: 'script', env, hostIndex: 'all' })"
    >
      {{ t('执行脚本') }}
    </button>

    <bk-popover
      v-if="env.hasGameApp"
      :arrow="false"
      ext-cls="!p-0"
      placement="bottom-end"
      theme="light"
      trigger="click"
    >
      <button
        :class="[normalBtnClass, anyBad ? 'wb-warn-btn' : '']"
        :disabled="isBusy"
        type="button"
      >
        {{ t('进程 ▾') }}
      </button>
      <template #content>
        <div
          class="wb-menu min-w-[200px]"
          role="menu"
        >
          <button
            v-for="(meta, key) in PROC_ACTIONS"
            :key="key"
            class="wb-menu-item"
            role="menuitem"
            type="button"
            @click="emit('action', { type: 'process', env, hostIndex: 'all', action: key })"
          >
            <span>{{ meta.label }}</span>
          </button>
        </div>
      </template>
    </bk-popover>

    <bk-popover
      :arrow="false"
      ext-cls="!p-0"
      placement="bottom-end"
      theme="light"
      trigger="click"
    >
      <button
        :class="normalBtnClass"
        type="button"
      >
        {{ t('更多 ▾') }}
      </button>
      <template #content>
        <div
          class="wb-menu min-w-[164px]"
          role="menu"
        >
          <button
            v-if="firstFileHost >= 0"
            class="wb-menu-item"
            role="menuitem"
            type="button"
            @click="emit('action', { type: 'files', env, hostIndex: firstFileHost })"
          >
            {{ t('文件') }}
          </button>
          <template v-if="env.hasTcaplus">
            <hr class="wb-menu-sep" />
            <div class="px-3 pt-1.5 pb-1 text-[11px] text-[#979ba5]">
              {{ t('区表数据') }}{{ env.zone !== '-' ? ` · Zone ${env.zone}` : '' }}
            </div>
            <button
              class="wb-menu-item"
              :disabled="isBusy"
              role="menuitem"
              type="button"
              @click="emit('action', { type: 'clear', env })"
            >
              {{ t('清档') }}
            </button>
            <button
              class="wb-menu-item"
              :disabled="isBusy"
              role="menuitem"
              type="button"
              @click="emit('action', { type: 'rebuild', env })"
            >
              {{ t('重建区表') }}
            </button>
          </template>
          <hr class="wb-menu-sep" />
          <button
            v-if="canRelease"
            class="wb-menu-item"
            :disabled="isBusy"
            role="menuitem"
            type="button"
            @click="emit('action', { type: 'rebuild-env', env })"
          >
            {{ t('重新部署') }}
          </button>
          <button
            class="wb-menu-item"
            :disabled="isBusy"
            role="menuitem"
            type="button"
            @click="emit('action', { type: 'edit', env })"
          >
            {{ t('编辑') }}
          </button>
          <button
            v-if="env.hasSandbox"
            class="wb-menu-item"
            :disabled="isBusy"
            role="menuitem"
            type="button"
            @click="emit('action', { type: 'resize', env })"
          >
            {{ t('调整规格') }}
          </button>
          <hr class="wb-menu-sep" />
          <button
            class="wb-menu-item wb-menu-danger"
            :disabled="isBusy"
            role="menuitem"
            type="button"
            @click="emit('action', { type: 'destroy', env })"
          >
            {{ t('销毁') }}
          </button>
        </div>
      </template>
    </bk-popover>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { type WorkbenchDrawerPayload, type WorkbenchEnvRow, PROC_ACTIONS } from '../types';

  const props = withDefaults(
    defineProps<{
      env: WorkbenchEnvRow;
      mode?: 'btn' | 'link';
    }>(),
    {
      mode: 'link',
    },
  );

  const emit = defineEmits<{
    action: [payload: WorkbenchDrawerPayload];
  }>();

  const { t } = useI18n();

  const isBusy = computed(() => props.env.health === '执行中');
  const firstFileHost = computed(() => props.env.hosts.findIndex(host => host.fileComponentId));
  const canRelease = computed(() =>
    Boolean(props.env.hasGameApp || props.env.hasTcaplus || props.env.sandboxComponent),
  );
  const anyBad = computed(() => props.env.hosts.some(h => h.bad) || props.env.health === '进程异常');

  const normalBtnClass = computed(() => (props.mode === 'btn' ? 'wb-btn' : 'wb-link-btn'));
  const primaryBtnClass = computed(() => (props.mode === 'btn' ? 'wb-btn wb-btn-primary' : 'wb-link-btn'));
</script>

<style scoped>
  .wb-link-btn {
    border: 0;
    background: transparent;
    padding: 2px 4px;
    color: #3a84ff;
    font-size: 12px;
    cursor: pointer;
    white-space: nowrap;
  }
  .wb-link-btn:hover:not(:disabled) {
    text-decoration: underline;
  }
  .wb-link-btn.wb-warn-btn {
    color: #cc7a00;
  }
  .wb-link-btn:disabled {
    color: #979ba5;
    cursor: not-allowed;
    opacity: 0.6;
  }

  .wb-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    height: 32px;
    padding: 0 12px;
    border: 1px solid #c4c6cc;
    border-radius: 2px;
    background: #ffffff;
    color: #313238;
    font-size: 13px;
    cursor: pointer;
    white-space: nowrap;
    transition:
      border-color 0.12s,
      background-color 0.12s,
      color 0.12s;
  }
  .wb-btn:hover:not(:disabled) {
    border-color: #3a84ff;
    color: #3a84ff;
  }
  .wb-btn-primary {
    background: #3a84ff;
    border-color: #3a84ff;
    color: #ffffff;
  }
  .wb-btn-primary:hover:not(:disabled) {
    background: #5b9bff;
    border-color: #5b9bff;
    color: #ffffff;
  }
  .wb-btn.wb-warn-btn {
    color: #cc7a00;
    border-color: #ebc280;
  }
  .wb-btn:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }

  .wb-menu {
    padding: 4px 0;
    background: #ffffff;
    display: flex;
    flex-direction: column;
  }
  .wb-menu-item {
    width: 100%;
    padding: 7px 12px;
    border: 0;
    background: transparent;
    text-align: left;
    font-size: 12px;
    color: #313238;
    cursor: pointer;
  }
  .wb-menu-item:hover:not(:disabled) {
    background: #f0f5ff;
    color: #3a84ff;
  }
  .wb-menu-item.wb-menu-danger {
    color: #ea3636;
  }
  .wb-menu-item.wb-menu-danger:hover:not(:disabled) {
    background: #feeeee;
    color: #ea3636;
  }
  .wb-menu-item:disabled {
    color: #979ba5;
    cursor: not-allowed;
  }
  .wb-menu-sep {
    border: 0;
    border-top: 1px solid #eaebf0;
    margin: 4px 0;
  }
</style>
