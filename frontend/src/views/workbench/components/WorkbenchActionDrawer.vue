<template>
  <bk-sideslider
    :is-show="isShow"
    quick-close
    :title="drawerTitle"
    :width="isWide ? 720 : 620"
    @closed="handleClose"
  >
    <template #default>
      <div class="p-5 flex flex-col gap-3.5 text-[13px] text-[#63656e]">
        <div
          v-if="errorMsg"
          class="wb-alert wb-alert-danger"
        >
          {{ errorMsg }}
        </div>

        <!-- 版本线联动更新 -->
        <template v-if="isRelease && targetEnv">
          <div class="wb-alert wb-alert-info">
            <div>
              {{ t('当前环境') }} <strong>{{ targetEnv.name }}</strong
              >（Zone <span class="font-mono">{{ targetEnv.zone }}</span
              >），{{ t('已生效版本线') }} <span class="font-mono">{{ targetEnv.version }}</span>
            </div>
          </div>

          <AvatarArtifactPicker
            v-if="isShow"
            :key="`${spaceId}/${targetEnv.id}/${payload?.type}`"
            :config="config"
            :space-id="spaceId"
            @selected="selectManifest"
          />
          <label
            v-for="role in ambiguousRoles"
            :key="role"
            class="wb-field"
          >
            {{ t('选择目标组件') }} · {{ roleLabel(role) }}
            <bk-select
              v-model="selectedTargets[role]"
              :clearable="false"
              filterable
            >
              <bk-option
                v-for="c in roleCandidates[role]"
                :key="c.componentId"
                :label="`${c.displayName || c.name} (${c.componentId})`"
                :value="c.componentId"
              />
            </bk-select>
          </label>
          <label
            v-if="needsArtifact"
            class="wb-field"
            >{{ t('本次分发的业务包') }}
            <bk-select
              v-model="releaseForm.artifactName"
              :clearable="false"
              filterable
            >
              <bk-option
                v-for="file in packageFiles"
                :key="file.name"
                :label="file.name"
                :value="file.name"
              />
            </bk-select>
          </label>
          <div
            v-if="manifest && (targetEnv.packageSource || usesImage)"
            class="text-xs text-content"
          >
            {{ t('本次交付方式') }} · <code>{{ deliveryModeLabel(targetEnv.packageSource || 'image') }}</code>
          </div>
          <div
            v-if="
              usesImage &&
              !config?.imagePullCredentialId &&
              !targetEnv.sandboxComponent?.inputConfig?.image_pull_credential_id
            "
            class="wb-alert wb-alert-info"
          >
            {{ t('拉取私有镜像需绑定凭证：请先在「凭证管理」新建通用密钥，再于「空间设置」绑定。') }}
            <router-link :to="routePaths.spaceDetail(spaceId, 'credentials')">{{ t('凭证管理') }}</router-link>
            · <router-link :to="routePaths.spaceDetail(spaceId, 'settings')">{{ t('空间设置') }}</router-link>
          </div>
          <label
            v-if="resetImage"
            class="wb-check-row"
          >
            <input
              v-model="releaseForm.confirmRootReset"
              type="checkbox"
            />
            {{ t('我确认使用新镜像重置沙箱根盘。根盘数据将被清除，数据盘保留，实例 IP 可能变化。') }}
          </label>

          <label
            v-if="targetEnv.gameComponent"
            class="wb-check-row"
          >
            <input
              v-model="releaseForm.stopBeforeUpdate"
              type="checkbox"
            />
            <span>{{
              manifest?.tcaplus && targetEnv.tcaplusComponent
                ? t('停服改表：更新表结构前先停止游戏服进程，完成后重新启动。')
                : t('停服更新：发布前先停止游戏服进程，完成后重新启动。')
            }}</span>
          </label>
          <label
            v-if="manifest?.tcaplus && targetEnv.tcaplusComponent"
            class="wb-check-row"
          >
            <input
              v-model="releaseForm.truncate"
              type="checkbox"
            />
            <span>{{ t('更新时清档：清空 Zone {zone} 全部已生效表的数据。', { zone: targetEnv.zone }) }}</span>
          </label>
          <details v-if="manifest?.tcaplus && targetEnv.tcaplusComponent">
            <summary class="text-[12px] text-[#979ba5] cursor-pointer">{{ t('高级选项') }}</summary>
            <label class="wb-check-row mt-2">
              <input
                v-model="releaseForm.allowRecreate"
                type="checkbox"
              />
              <span>{{ t('允许重建不兼容的表。重建会删除受影响表中的数据。') }}</span>
            </label>
          </details>
          <label
            v-if="releaseForm.truncate || releaseForm.allowRecreate"
            class="wb-check-row"
          >
            <input
              v-model="confirmChecked"
              type="checkbox"
            />
            <span>{{ t('我确认可删除 Zone {zone} 相关表的数据。', { zone: targetEnv.zone }) }}</span>
          </label>
          <label
            v-if="payload?.type === 'rebuild-env'"
            class="wb-check-row"
          >
            <input
              v-model="rebuildConfirmed"
              type="checkbox"
            />
            {{ t('我确认按所选构建重新部署 {name}', { name: targetEnv.name }) }}
          </label>
        </template>

        <!-- 进程操作 -->
        <template v-else-if="payload?.type === 'process' && targetEnv">
          <div class="wb-field">
            <label class="wb-label">{{ t('目标实例') }}</label>
            <bk-select
              v-if="targetEnv.hosts.length > 1"
              v-model="processForm.target"
              :clearable="false"
            >
              <bk-option
                :label="t('全部实例（{n} 台）', { n: targetEnv.hosts.length })"
                value="all"
              />
              <bk-option
                v-for="(h, idx) in targetEnv.hosts"
                :key="h.ip"
                :label="`${h.name} (${h.ip})${h.bad ? ' · 进程异常' : ''}`"
                :value="String(idx)"
              />
            </bk-select>
            <div
              v-else-if="targetEnv.hosts.length === 1"
              class="text-[12px] text-[#979ba5]"
            >
              <span class="font-mono">{{ targetEnv.hosts[0].name }} ({{ targetEnv.hosts[0].ip }})</span>
            </div>
            <div
              v-else
              class="text-[12px] text-[#979ba5]"
            >
              {{ t('当前环境全部游戏服组件实例') }}
            </div>
          </div>

          <div class="wb-field">
            <label class="wb-label">{{ t('操作') }}</label>
            <div class="flex flex-col gap-1.5">
              <label
                v-for="(meta, key) in PROC_ACTIONS"
                :key="key"
                class="wb-check-row"
              >
                <input
                  v-model="processForm.action"
                  name="wb-proc-action"
                  type="radio"
                  :value="key"
                />
                <span>
                  <strong class="text-[#313238]">{{ meta.label }}</strong>
                  <span class="text-[12px] text-[#979ba5] ml-1.5">{{ meta.desc }}</span>
                </span>
              </label>
            </div>
          </div>
        </template>

        <!-- 执行脚本 -->
        <template v-else-if="payload?.type === 'script' && targetEnv">
          <div class="wb-field">
            <label class="wb-label">{{ t('目标实例') }}</label>
            <bk-select
              v-if="targetEnv.hosts.length > 1"
              v-model="scriptForm.target"
              :clearable="false"
            >
              <bk-option
                :label="t('全部实例（{n} 台）', { n: targetEnv.hosts.length })"
                value="all"
              />
              <bk-option
                v-for="(h, idx) in targetEnv.hosts"
                :key="h.ip"
                :label="`${h.name} (${h.ip})`"
                :value="String(idx)"
              />
            </bk-select>
            <div
              v-else
              class="text-[12px] text-[#979ba5]"
            >
              {{ targetEnv.hosts[0] ? `${targetEnv.hosts[0].name} (${targetEnv.hosts[0].ip})` : t('全部实例') }}
            </div>
          </div>

          <div
            v-if="opsScripts.length"
            class="wb-field"
          >
            <label class="wb-label">{{ t('脚本') }}</label>
            <bk-select
              v-model="scriptForm.scriptKey"
              allow-create
              :clearable="false"
              filterable
            >
              <bk-option
                v-for="s in opsScripts"
                :key="s.key"
                :label="s.label"
                :value="s.key"
              />
            </bk-select>
          </div>
          <template v-else>
            <div class="wb-field">
              <label class="wb-label">{{ t('配置集名称 (configset)') }}</label>
              <bk-input
                v-model="scriptForm.configset"
                :placeholder="t('输入空间配置集名称')"
              />
            </div>
            <div class="wb-field">
              <label class="wb-label">{{ t('脚本文件 (file)') }}</label>
              <bk-input
                v-model="scriptForm.scriptKey"
                :placeholder="t('输入配置集中的脚本文件名，如 reload.sh')"
              />
            </div>
          </template>
          <div
            v-if="selectedScript"
            class="wb-code-block"
          >
            $ {{ selectedScript.cmd }}
          </div>
          <div class="wb-field">
            <label class="wb-label">{{ t('执行完成后（可选）') }}</label>
            <bk-select
              v-model="scriptForm.after"
              :clearable="false"
            >
              <bk-option
                :label="t('不操作进程')"
                value=""
              />
              <bk-option
                :label="t('重载进程')"
                value="reload"
              />
              <bk-option
                :label="t('重启进程')"
                value="restart"
              />
            </bk-select>
          </div>
        </template>

        <!-- 清档 / 重建区表 -->
        <template v-else-if="(payload?.type === 'clear' || payload?.type === 'rebuild') && targetEnv">
          <div class="wb-alert wb-alert-warn">
            {{
              payload.type === 'clear'
                ? t('清档将清空 Zone {zone} 的全部已生效表数据，保留区号和表结构。', { zone: targetEnv.zone })
                : t('重建区表将按当前绑定表结构包重建 Zone {zone} 全部表并清空数据，不更换 ZoneID。', {
                    zone: targetEnv.zone,
                  })
            }}
          </div>
          <label class="wb-check-row">
            <input
              v-model="confirmChecked"
              type="checkbox"
            />
            <span>
              {{
                t('我已确认对 {name} (Zone {zone}) 执行「{op}」，允许删除该区已有数据。', {
                  name: targetEnv.name,
                  zone: targetEnv.zone,
                  op: payload.type === 'clear' ? t('清档') : t('重建区表'),
                })
              }}
            </span>
          </label>
        </template>

        <!-- 编辑环境资料 -->
        <template v-else-if="payload?.type === 'edit' && targetEnv">
          <div class="wb-field">
            <label class="wb-label">{{ t('环境名称') }} *</label>
            <bk-input v-model="editForm.displayName" />
          </div>
          <div class="wb-field">
            <label class="wb-label">{{ t('业务标签（逗号分隔）') }}</label>
            <bk-input
              v-model="editForm.tags"
              :placeholder="t('如：版本验证, 战斗测试')"
            />
          </div>
        </template>

        <!-- 销毁环境 -->
        <template v-else-if="payload?.type === 'destroy' && targetEnv">
          <div class="wb-alert wb-alert-danger">
            {{ t('销毁后将回收计算资源，测试人员将无法继续访问此环境。') }}
          </div>
          <div
            v-if="targetEnv.hasTcaplus && targetEnv.zone && targetEnv.zone !== '-'"
            class="wb-field"
          >
            <label class="wb-label">{{ t('如何处理 Zone {zone} 的区表数据？', { zone: targetEnv.zone }) }}</label>
            <bk-select
              v-model="destroyForm.disposition"
              :clearable="false"
            >
              <bk-option
                :label="t('保留区表和数据，供以后使用')"
                value="retain"
              />
              <bk-option
                :label="t('永久删除区表和数据')"
                value="delete"
              />
            </bk-select>
          </div>
          <label class="wb-check-row">
            <input
              v-model="confirmChecked"
              type="checkbox"
            />
            <span>
              {{ t('我确认销毁环境') }} <strong>{{ targetEnv.name }} ({{ targetEnv.id }})</strong>
            </span>
          </label>
        </template>

        <!-- 调整规格 -->
        <template v-else-if="payload?.type === 'resize' && targetEnv">
          <div class="wb-field">
            <label class="wb-label">
              {{ t('目标内存规格（当前 {spec}）', { spec: targetEnv.specLabel || '-' }) }}
            </label>
            <bk-select
              v-model="resizeForm.memory"
              :clearable="false"
            >
              <bk-option
                v-for="mem in [4, 8, 16, 32, 64].filter(n => n !== targetEnv?.memory)"
                :key="mem"
                :label="`${mem} GiB`"
                :value="mem"
              />
            </bk-select>
          </div>
        </template>

        <!-- 登录 WebConsole -->
        <template v-else-if="payload?.type === 'console' && targetEnv">
          <div
            v-if="targetEnv.hosts.length > 1"
            class="wb-field"
          >
            <label class="wb-label">{{ t('登录实例') }}</label>
            <bk-select
              v-model="selectedHostIndex"
              :clearable="false"
            >
              <bk-option
                v-for="(h, idx) in targetEnv.hosts"
                :key="h.ip"
                :label="`${h.name} (${h.ip})`"
                :value="idx"
              />
            </bk-select>
          </div>
          <div class="border border-[#dcdee5] rounded-[4px] bg-[#fafbfd] p-3.5">
            <dl class="grid grid-cols-2 gap-3 m-0 text-[12px]">
              <div>
                <dt class="text-[#979ba5]">{{ t('实例主机名') }}</dt>
                <dd class="m-0 mt-0.5 font-mono text-[#313238]">{{ activeHost?.name || '-' }}</dd>
              </div>
              <div>
                <dt class="text-[#979ba5]">{{ t('实例 IP') }}</dt>
                <dd class="m-0 mt-0.5 font-mono text-[#313238]">{{ activeHost?.ip || '-' }}</dd>
              </div>
              <div>
                <dt class="text-[#979ba5]">{{ t('实例状态') }}</dt>
                <dd class="m-0 mt-0.5 text-[#313238]">{{ activeHost?.status || '-' }}</dd>
              </div>
              <div>
                <dt class="text-[#979ba5]">{{ t('规格') }}</dt>
                <dd class="m-0 mt-0.5 font-mono text-[#313238]">{{ targetEnv.specLabel || '-' }}</dd>
              </div>
            </dl>
          </div>
          <div class="wb-alert wb-alert-info">
            {{ t('点击下方按钮将在新标签页直连该沙箱实例的交互式 WebConsole，并自动记录登录操作审计。') }}
          </div>
        </template>

        <!-- 文件浏览 -->
        <template v-else-if="payload?.type === 'files' && targetEnv">
          <div class="wb-field">
            <label class="wb-label">{{ t('实例') }}</label>
            <bk-select
              v-model="selectedHostIndex"
              :clearable="false"
            >
              <bk-option
                v-for="{ host, index } in fileHosts"
                :key="`${host.fileComponentId}/${host.name}`"
                :label="`${host.name} (${host.ip})`"
                :value="index"
              />
            </bk-select>
          </div>
          <SandboxFileBrowser
            v-if="isShow && activeHost?.fileComponentId"
            :key="`${spaceId}/${targetEnv.id}/${activeHost.fileComponentId}/${activeHost.name}`"
            :component-id="activeHost.fileComponentId"
            :env-id="targetEnv.id"
            :instance-name="activeHost.name"
            :space-id="spaceId"
          />
        </template>

        <!-- 编辑默认区表分配范围 -->
        <template v-else-if="payload?.type === 'edit-zone-range'">
          <div class="wb-alert wb-alert-info">
            {{ t('仅影响后续新建空区，不改变存量环境的 Zone ID。') }}
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div class="wb-field">
              <label class="wb-label">App ID</label>
              <bk-input
                v-model="zoneRangeForm.appId"
                type="number"
              />
            </div>
            <div class="wb-field">
              <label class="wb-label">Set ID</label>
              <bk-input
                v-model="zoneRangeForm.setId"
                type="number"
              />
            </div>
            <div class="wb-field">
              <label class="wb-label">{{ t('起始 Zone ID') }}</label>
              <bk-input
                v-model="zoneRangeForm.min"
                type="number"
              />
            </div>
            <div class="wb-field">
              <label class="wb-label">{{ t('结束 Zone ID') }}</label>
              <bk-input
                v-model="zoneRangeForm.max"
                type="number"
              />
            </div>
          </div>
        </template>

        <!-- 步骤预览 -->
        <div
          v-if="stepPreviews.length"
          class="border border-[#dcdee5] rounded-[4px] p-3.5 bg-white"
        >
          <div class="font-semibold text-[#313238] mb-2">{{ t('本次操作') }}</div>
          <ol class="m-0 pl-5 flex flex-col gap-1 text-[12px] text-[#63656e]">
            <li
              v-for="(step, idx) in stepPreviews"
              :key="idx"
            >
              {{ step }}
            </li>
          </ol>
        </div>
      </div>
    </template>

    <template #footer>
      <div class="w-full flex items-center justify-end gap-2 px-5 py-3 border-t border-[#dcdee5] bg-[#fafbfd]">
        <bk-button @click="handleClose">{{ payload?.type === 'files' ? t('关闭') : t('取消') }}</bk-button>
        <bk-button
          v-if="showSubmitBtn"
          :disabled="submitDisabled"
          :loading="submitting"
          :theme="submitTheme"
          @click="handleSubmit"
        >
          {{ submitLabel }}
        </bk-button>
      </div>
    </template>
  </bk-sideslider>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';

  import { openSandboxConsole } from '../console';
  import { type AvatarConfig, type AvatarManifest, releaseErrorMessage, submitAvatarRelease } from '../release';
  import { type WorkbenchDrawerPayload, normalizeComponentType, PROC_ACTIONS } from '../types';
  import AvatarArtifactPicker from './AvatarArtifactPicker.vue';
  import SandboxFileBrowser from './SandboxFileBrowser.vue';
  import { DeleteEnvironment, UpdateEnvironment } from '@/api/environmentservice/api';
  import { createZoneReservation, executeWorkbenchAction, upsertEnvExtension } from '@/api/saas-client';
  import { useSpaceWorkbench } from '@/composables/useSpaceWorkbench';
  import { routePaths } from '@/router/constants';

  const props = defineProps<{
    config: AvatarConfig | null;
    isShow: boolean;
    payload: null | WorkbenchDrawerPayload;
    spaceId: string;
  }>();

  const emit = defineEmits<{
    close: [];
    submitted: [taskId?: string];
  }>();

  const { t } = useI18n();
  const router = useRouter();
  const workbench = useSpaceWorkbench();

  const submitting = ref(false);
  const errorMsg = ref('');
  const confirmChecked = ref(false);
  const selectedHostIndex = ref(0);

  const releaseForm = reactive({
    artifactName: '',
    confirmRootReset: false,
    stopBeforeUpdate: true,
    truncate: false,
    allowRecreate: false,
  });

  const processForm = reactive<{
    action: 'reload' | 'restart' | 'start' | 'stop';
    target: string;
  }>({
    target: 'all',
    action: 'reload',
  });

  const scriptForm = reactive({
    target: 'all',
    configset: '',
    scriptKey: '',
    after: '',
  });

  const editForm = reactive({
    displayName: '',
    tags: '',
  });

  const destroyForm = reactive({
    disposition: 'retain' as 'delete' | 'retain',
  });

  const rebuildConfirmed = ref(false);

  const resizeForm = reactive({
    memory: 16,
  });

  const zoneRangeForm = reactive({
    appId: 2001,
    setId: 3001,
    min: 2001,
    max: 2099,
  });

  const isRelease = computed(() => props.payload?.type === 'release' || props.payload?.type === 'rebuild-env');
  const manifest = ref<AvatarManifest | null>(null);
  const roles = ['binary_app', 'sandbox', 'tcaplus'] as const;
  type Role = (typeof roles)[number];
  const selectedTargets = reactive<Record<Role, string>>({ binary_app: '', sandbox: '', tcaplus: '' });
  const roleCandidates = computed(() => {
    const components = props.payload?.env?.components || [];
    const binaryApps = components.filter(c => normalizeComponentType(c) === 'binary_app');
    const game =
      binaryApps.length === 1 ? binaryApps[0] : binaryApps.find(c => c.componentId === selectedTargets.binary_app);
    const carrier = game?.inputConfig?.carrier?.name;
    return {
      binary_app: binaryApps,
      sandbox: components.filter(c => normalizeComponentType(c) === 'sandbox' && (!carrier || c.name === carrier)),
      tcaplus: components.filter(c => normalizeComponentType(c) === 'tcaplus'),
    };
  });
  const targetEnv = computed(() => {
    const env = props.payload?.env;
    if (!env || !isRelease.value) return env ?? null;
    function choose(role: Role) {
      const candidates = roleCandidates.value[role];
      return candidates.length === 1 ? candidates[0] : candidates.find(c => c.componentId === selectedTargets[role]);
    }
    const game = choose('binary_app');
    return {
      ...env,
      gameComponent: game,
      sandboxComponent: choose('sandbox'),
      tcaplusComponent: choose('tcaplus'),
      packageSource: game?.inputConfig?.package?.source || '',
    };
  });
  const ambiguousRoles = computed(() =>
    roles.filter(
      role =>
        roleCandidates.value[role].length > 1 &&
        (role === 'binary_app' ||
          (role === 'tcaplus' && manifest.value?.tcaplus) ||
          (role === 'sandbox' &&
            manifest.value?.image &&
            (!roleCandidates.value.binary_app.length || targetEnv.value?.packageSource === 'image'))),
    ),
  );
  watch(selectedTargets, () => {
    releaseForm.confirmRootReset = false;
    releaseForm.artifactName = '';
    confirmChecked.value = false;
  });
  const packageFiles = computed(() => manifest.value?.package?.artifacts?.filter(file => file.bkrepo_path) || []);
  const needsArtifact = computed(() => targetEnv.value?.packageSource === 'bkrepo' && packageFiles.value.length > 1);
  const usesImage = computed(() =>
    Boolean(
      manifest.value?.image &&
      targetEnv.value?.sandboxComponent &&
      (targetEnv.value.packageSource === 'image' || !targetEnv.value.gameComponent),
    ),
  );
  const resetImage = computed(
    () => usesImage.value && manifest.value?.image?.url !== targetEnv.value?.sandboxComponent?.inputConfig?.image,
  );
  function selectManifest(value: AvatarManifest | null) {
    manifest.value = value;
    releaseForm.artifactName = '';
    releaseForm.confirmRootReset = false;
    releaseForm.allowRecreate = false;
    releaseForm.truncate = false;
    confirmChecked.value = false;
    rebuildConfirmed.value = false;
  }
  const opsScripts = computed(() => props.config?.opsScripts || []);
  const selectedScript = computed(() => opsScripts.value.find(s => s.key === scriptForm.scriptKey));
  const activeHost = computed(() => targetEnv.value?.hosts[selectedHostIndex.value] ?? targetEnv.value?.hosts[0]);
  const fileHosts = computed(() =>
    (targetEnv.value?.hosts ?? []).map((host, index) => ({ host, index })).filter(({ host }) => host.fileComponentId),
  );

  const isWide = computed(() => ['files', 'console', 'release'].includes(props.payload?.type || ''));

  function deliveryModeLabel(source: string) {
    const map: Record<string, string> = {
      bkrepo: t('BKRepo 业务包'),
      cfs: t('CFS 共享目录'),
      image: t('沙箱镜像'),
    };
    return map[source] || source;
  }

  function roleLabel(role: Role) {
    const map: Record<Role, string> = {
      binary_app: t('游戏应用'),
      sandbox: t('沙箱载体'),
      tcaplus: t('Tcaplus 区表'),
    };
    return map[role];
  }

  const drawerTitle = computed(() => {
    const map: Record<string, string> = {
      release: t('更新版本'),
      process: t('进程操作'),
      script: t('执行脚本'),
      clear: t('清档'),
      rebuild: t('重建区表'),
      edit: t('编辑环境资料'),
      destroy: t('销毁环境'),
      'rebuild-env': t('重新部署'),
      resize: t('调整规格'),
      console: t('登录'),
      files: t('文件'),
      'edit-zone-range': t('编辑默认分配范围'),
    };
    return map[props.payload?.type || ''] || '';
  });

  const stepPreviews = computed<string[]>(() => {
    const e = targetEnv.value;
    const type = props.payload?.type;
    if (!e || !type) return [];
    if (isRelease.value) {
      if (!manifest.value) return [];
      const steps: string[] = [];
      if (releaseForm.stopBeforeUpdate && e.gameComponent) steps.push(t('停止当前游戏服进程'));
      if (manifest.value.tcaplus && e.tcaplusComponent)
        steps.push(
          releaseForm.allowRecreate
            ? t('更新 Zone {zone} 的表结构，允许重建不兼容的表', { zone: e.zone })
            : t('更新 Zone {zone} 的表结构，遇到不兼容变更时停止发布', { zone: e.zone }),
        );
      if (releaseForm.truncate) steps.push(t('清空 Zone {zone} 全部已生效表的数据', { zone: e.zone }));
      if (usesImage.value) steps.push(t('更新沙箱镜像并等待实例就绪'));
      if (e.gameComponent) steps.push(t('部署游戏服至 {ver}', { ver: manifest.value.version }));
      return steps;
    }
    if (type === 'process') {
      const act = PROC_ACTIONS[processForm.action];
      return [t('{op}目标实例上的游戏进程', { op: act.label })];
    }
    if (type === 'script') {
      const steps = [t('在目标实例上执行脚本 {script}', { script: scriptForm.scriptKey })];
      if (scriptForm.after) {
        const afterMeta = PROC_ACTIONS[scriptForm.after as 'reload' | 'restart'];
        if (afterMeta) steps.push(t('脚本完成后{op}游戏进程', { op: afterMeta.label }));
      }
      return steps;
    }
    if (type === 'clear') return [t('清空 Zone {zone} 已生效表的数据，保留表结构', { zone: e.zone })];
    if (type === 'rebuild') return [t('按当前表结构包重建 Zone {zone} 的区表，删除原有数据', { zone: e.zone })];
    if (type === 'destroy') {
      const steps = [t('停止应用并回收计算资源')];
      if (e.zone && e.zone !== '-') {
        steps.push(
          destroyForm.disposition === 'retain'
            ? t('保留 Zone {zone} 的区表和数据，供创建环境时选择', { zone: e.zone })
            : t('永久删除 Zone {zone} 及其中的数据', { zone: e.zone }),
        );
      }
      steps.push(t('删除/归档环境记录'));
      return steps;
    }
    if (type === 'resize') {
      return [t('调整规格至 {mem} GiB，实例可能短暂中断', { mem: resizeForm.memory })];
    }
    return [];
  });

  const showSubmitBtn = computed(() => props.payload?.type !== 'files');

  const submitTheme = computed<'danger' | 'primary'>(() => {
    const type = props.payload?.type;
    if (type === 'clear' || type === 'rebuild' || type === 'destroy') return 'danger';
    if (type === 'process' && processForm.action === 'stop') return 'danger';
    return 'primary';
  });

  const submitLabel = computed(() => {
    const type = props.payload?.type;
    if (type === 'release') return t('提交更新');
    if (type === 'process') return `${PROC_ACTIONS[processForm.action].label}${t('进程')}`;
    if (type === 'script') return t('执行脚本');
    if (type === 'clear') return t('提交清档');
    if (type === 'rebuild') return t('提交重建');
    if (type === 'edit') return t('保存资料');
    if (type === 'destroy') return t('销毁环境');
    if (type === 'rebuild-env') return t('提交重新部署');
    if (type === 'resize') return t('前往配置调整');
    if (type === 'console') return t('打开终端');
    if (type === 'edit-zone-range') return t('保存范围');
    return t('确认');
  });

  const submitDisabled = computed(() => {
    const type = props.payload?.type;
    if (isRelease.value) {
      return (
        !manifest.value ||
        ambiguousRoles.value.some(
          role => !roleCandidates.value[role].some(c => c.componentId === selectedTargets[role]),
        ) ||
        (type === 'rebuild-env' && !rebuildConfirmed.value) ||
        (needsArtifact.value && !releaseForm.artifactName) ||
        (resetImage.value && !releaseForm.confirmRootReset) ||
        ((releaseForm.truncate || releaseForm.allowRecreate) && !confirmChecked.value)
      );
    }
    if (type === 'script') {
      return !scriptForm.scriptKey.trim();
    }
    if (type === 'clear' || type === 'rebuild' || type === 'destroy' || type === 'rebuild-env') {
      return !confirmChecked.value;
    }
    return false;
  });

  watch(
    () => [props.isShow, props.payload] as const,
    ([show, payload]) => {
      if (!show || !payload) return;
      errorMsg.value = '';
      confirmChecked.value = false;
      const e = payload.env;
      if (isRelease.value) {
        for (const role of roles) selectedTargets[role] = '';
        selectManifest(null);
        releaseForm.stopBeforeUpdate = Boolean(e?.gameComponent);
      } else if (payload.type === 'process') {
        processForm.target =
          payload.hostIndex === undefined || payload.hostIndex === 'all' ? 'all' : String(payload.hostIndex);
        processForm.action = payload.action || (e?.hosts.some(h => h.bad) ? 'restart' : 'reload');
      } else if (payload.type === 'script') {
        scriptForm.target =
          payload.hostIndex === undefined || payload.hostIndex === 'all' ? 'all' : String(payload.hostIndex);
        scriptForm.configset = '';
        scriptForm.scriptKey = opsScripts.value[0]?.key || '';
        scriptForm.after = '';
      } else if (payload.type === 'edit' && e) {
        editForm.displayName = e.name;
        editForm.tags = e.tags.join(', ');
      } else if (payload.type === 'destroy') {
        destroyForm.disposition = 'retain';
      } else if (payload.type === 'resize' && e) {
        resizeForm.memory = e.memory === 8 ? 16 : 8;
      } else if (payload.type === 'console' || payload.type === 'files') {
        selectedHostIndex.value = typeof payload.hostIndex === 'number' ? payload.hostIndex : 0;
      } else if (payload.type === 'edit-zone-range') {
        const tpl = props.config?.tcaplusTemplate || { appId: 2001, setId: 3001, min: 2001, max: 2099 };
        zoneRangeForm.appId = tpl.appId;
        zoneRangeForm.setId = tpl.setId;
        zoneRangeForm.min = tpl.min;
        zoneRangeForm.max = tpl.max;
      }
    },
    { immediate: true },
  );

  function handleClose() {
    emit('close');
  }

  async function handleSubmit() {
    if (!props.payload || submitting.value || submitDisabled.value) return;
    errorMsg.value = '';
    const type = props.payload.type;
    const e = targetEnv.value;

    if (type === 'resize') {
      if (e) {
        router.push(routePaths.envDetail(props.spaceId, e.id));
      }
      handleClose();
      return;
    }

    if (type === 'console') {
      if (!e?.sandboxComponent?.componentId) {
        errorMsg.value = t('当前环境未绑定托管沙箱组件，无法直连 WebConsole');
        return;
      }
      submitting.value = true;
      try {
        const ok = await openSandboxConsole({
          spaceId: props.spaceId,
          componentId: e.sandboxComponent.componentId,
          environmentId: e.id,
          instanceName: activeHost.value?.name,
        });
        if (ok) {
          handleClose();
        }
      } finally {
        submitting.value = false;
      }
      return;
    }

    submitting.value = true;
    try {
      if (type === 'edit-zone-range') {
        const appId = Number(zoneRangeForm.appId);
        const setId = Number(zoneRangeForm.setId);
        const min = Number(zoneRangeForm.min);
        const max = Number(zoneRangeForm.max);
        if (!Number.isInteger(appId) || appId < 1 || !Number.isInteger(setId) || setId < 1 || min < 1 || min > max) {
          errorMsg.value = t('请输入合法的正整数 App ID、Set ID 与 Zone ID 范围');
          return;
        }
        await workbench.saveConfig(props.spaceId, {
          packId: props.config?.packId || 'scene-game-sandbox',
          destroyKeepZoneDefault: props.config?.destroyKeepZoneDefault ?? true,
          tcaplusTemplate: { appId, setId, min, max },
        });
        Message({ theme: 'success', message: t('Tcaplus 分配范围已更新') });
        emit('submitted');
        handleClose();
        return;
      }

      if (!e) return;

      if (type === 'edit') {
        const displayName = editForm.displayName.trim();
        if (!displayName) {
          errorMsg.value = t('请填写环境名称');
          return;
        }
        const tags = editForm.tags
          .split(/[,，]/)
          .map(s => s.trim())
          .filter(Boolean);
        await UpdateEnvironment({
          spaceId: props.spaceId,
          environmentId: e.id,
          displayName,
        });
        await upsertEnvExtension(props.spaceId, e.id, {
          bizEnvKey: displayName,
          tags,
        });
        Message({ theme: 'success', message: t('环境资料已保存') });
        emit('submitted');
        handleClose();
        return;
      }

      if (isRelease.value && manifest.value) {
        if (!e.gameComponent?.componentId && !e.tcaplusComponent?.componentId && !e.sandboxComponent?.componentId) {
          errorMsg.value = t('当前环境没有可发布的组件');
          return;
        }
        const res = await submitAvatarRelease(props.spaceId, e.id, {
          branch: manifest.value.branch,
          version: manifest.value.version,
          artifactName: releaseForm.artifactName || undefined,
          confirmRootReset: releaseForm.confirmRootReset,
          sandboxComponentId: e.sandboxComponent?.componentId,
          gameComponentId: e.gameComponent?.componentId,
          tcaplusComponentId: e.tcaplusComponent?.componentId,
          stopBeforeUpdate: releaseForm.stopBeforeUpdate,
          truncate: releaseForm.truncate,
          allowRecreate: releaseForm.allowRecreate,
        });
        const accepted = t('已提交版本线更新任务 {id}', { id: res.taskId });
        Message({
          theme: res.warning ? 'warning' : 'success',
          message: res.warning ? `${accepted}。${res.warning}` : accepted,
        });
        emit('submitted', res.taskId);
        handleClose();
        return;
      }

      if (type === 'clear' || type === 'rebuild') {
        if (!e.tcaplusComponent?.componentId) {
          errorMsg.value = t('当前环境未绑定 Tcaplus 组件');
          return;
        }
        const res = await executeWorkbenchAction(props.spaceId, e.id, {
          actionType: type,
          componentId: e.tcaplusComponent.componentId,
        });
        Message({
          theme: 'success',
          message: t('已提交{op}任务 {id}', { op: type === 'clear' ? t('清档') : t('重建区表'), id: res.taskId || '' }),
        });
        emit('submitted', res.taskId);
        handleClose();
        return;
      }

      if (type === 'process') {
        if (!e.gameComponent?.componentId) {
          errorMsg.value = t('当前环境未绑定游戏应用组件（binary-app）');
          return;
        }
        const res = await executeWorkbenchAction(props.spaceId, e.id, {
          actionType: 'process',
          actionName: processForm.action,
          componentId: e.gameComponent.componentId,
        });
        Message({
          theme: 'success',
          message: t('已提交{op}进程任务 {id}', { op: PROC_ACTIONS[processForm.action].label, id: res.taskId || '' }),
        });
        emit('submitted', res.taskId);
        handleClose();
        return;
      }

      if (type === 'script') {
        if (!e.gameComponent?.componentId) {
          errorMsg.value = t('当前环境未绑定游戏应用组件（binary-app）');
          return;
        }
        const params: Record<string, unknown> = {
          file: scriptForm.scriptKey.trim(),
        };
        if (scriptForm.configset.trim()) {
          params.configset = scriptForm.configset.trim();
        }
        if (scriptForm.target !== 'all') {
          const targetHost = e.hosts[Number(scriptForm.target)];
          if (targetHost?.ip) params.target_ips = [targetHost.ip];
        }
        const res = await executeWorkbenchAction(props.spaceId, e.id, {
          actionType: 'script',
          componentId: e.gameComponent.componentId,
          params,
        });
        Message({ theme: 'success', message: t('已提交脚本执行任务 {id}', { id: res.taskId || '' }) });
        emit('submitted', res.taskId);
        handleClose();
        return;
      }

      if (type === 'destroy') {
        if (destroyForm.disposition === 'retain' && e.zone && e.zone !== '-' && e.appId > 0 && e.setId > 0) {
          await createZoneReservation(props.spaceId, {
            bizEnvKey: e.name,
            sourceEnvId: e.id,
            appId: e.appId,
            setId: e.setId,
            zoneId: Number(e.zone),
            schemaMeta: `${e.version} (${e.tableCount} 张表)`,
          });
        }
        await DeleteEnvironment({ spaceId: props.spaceId, environmentId: e.id });
        Message({ theme: 'success', message: t('环境 {name} 已销毁', { name: e.name }) });
        emit('submitted');
        handleClose();
        return;
      }
    } catch (err) {
      errorMsg.value = releaseErrorMessage(err);
    } finally {
      submitting.value = false;
    }
  }
</script>

<style scoped>
  .wb-field {
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .wb-label {
    font-size: 12px;
    font-weight: 600;
    color: #313238;
  }
  .wb-check-row {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    padding: 8px 10px;
    border: 1px solid #eaebf0;
    border-radius: 2px;
    background: #fafbfd;
    cursor: pointer;
    font-size: 12px;
    color: #313238;
  }
  .wb-check-row:hover {
    border-color: #c4c6cc;
  }
  .wb-alert {
    padding: 9px 12px;
    border-radius: 2px;
    font-size: 12px;
    border: 1px solid #b8d3ff;
    background: #f0f5ff;
    color: #313238;
  }
  .wb-alert-warn {
    border-color: #f3d098;
    background: #fff3e1;
    color: #7d4a00;
  }
  .wb-alert-danger {
    border-color: #f5b5b5;
    background: #feeeee;
    color: #a71d1d;
  }
  .wb-code-block {
    background: #1b2432;
    color: #d6e2f0;
    padding: 12px;
    border-radius: 2px;
    font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
    font-size: 12px;
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
