<template>
  <bk-sideslider
    :close-icon="!saving"
    :esc-close="!saving"
    :is-show="isShow"
    :quick-close="false"
    :title="templateId ? t('编辑环境模板') : t('新建环境模板')"
    width="min(840px, 100vw)"
    @update:is-show="setOpen"
  >
    <div
      v-bkloading="{ loading: detailLoading }"
      :aria-busy="detailLoading"
      class="min-h-32 p-6"
    >
      <bk-alert
        v-if="loadError"
        class="mb-4"
        type="error"
      >
        <span role="alert">{{ loadError }}</span>
        <template #action>
          <bk-button
            text
            theme="primary"
            @click="load"
          >
            {{ t('重试') }}
          </bk-button>
        </template>
      </bk-alert>
      <template v-if="form">
        <bk-alert
          v-if="requiresStandard"
          class="mb-4"
          type="warning"
        >
          <p class="m-0">
            {{ t('该模板包含当前表单未覆盖的组件或高级配置，请切换为标准编辑查看与修改。') }}
          </p>
          <p
            v-if="form.extraComponents?.length"
            class="m-0"
          >
            {{ t('其他组件') }}：{{ form.extraComponents.join('、') }}
          </p>
          <ul
            v-if="form.unmappedWarnings?.length"
            class="mb-0 mt-1 pl-4"
          >
            <li
              v-for="(warning, index) in form.unmappedWarnings"
              :key="index"
            >
              {{ warning }}
            </li>
          </ul>
        </bk-alert>

        <bk-form
          v-if="!requiresStandard"
          form-type="vertical"
          :model="form"
          @submit.prevent
        >
          <section class="mb-5">
            <h3 class="mb-3 text-sm text-title">{{ t('基本信息') }}</h3>
            <div class="grid grid-cols-1 gap-x-4 sm:grid-cols-2">
              <bk-form-item
                :label="t('模板标识')"
                required
              >
                <bk-input
                  v-model="form.name"
                  :placeholder="t('小写字母、数字与中划线')"
                />
              </bk-form-item>
              <bk-form-item
                :label="t('显示名称')"
                required
              >
                <bk-input
                  v-model="form.displayName"
                  :maxlength="256"
                />
              </bk-form-item>
              <bk-form-item
                :label="t('版本')"
                required
              >
                <bk-input
                  v-model="form.version"
                  :maxlength="32"
                />
              </bk-form-item>
              <bk-form-item :label="t('启用')">
                <bk-switcher v-model="form.enabled" />
              </bk-form-item>
            </div>
            <bk-form-item :label="t('描述')">
              <bk-input
                v-model="form.description"
                type="textarea"
              />
            </bk-form-item>
          </section>

          <section class="mb-5 border-t border-solid border-divider pt-4">
            <h3 class="mb-3 text-sm text-title">{{ t('运行实例（沙箱）') }}</h3>
            <div class="grid grid-cols-1 gap-x-4 sm:grid-cols-2">
              <bk-form-item
                v-for="field in sandboxSizes"
                :key="field.key"
                :label="t(field.label)"
                required
              >
                <bk-input
                  :max="field.key === 'replicas' ? 20 : undefined"
                  :min="1"
                  :model-value="numericDisplay(form.sandbox[field.key])"
                  type="number"
                  @update:model-value="form.sandbox[field.key] = numericValue($event)"
                />
              </bk-form-item>
              <bk-form-item
                :label="t('基础镜像')"
                required
              >
                <bk-input v-model="form.sandbox.image" />
              </bk-form-item>
              <bk-form-item :label="t('镜像拉取凭证')">
                <bk-select
                  v-model="form.sandbox.imagePullCredentialId"
                  allow-create
                  clearable
                  filterable
                  :placeholder="t('留空继承空间默认镜像凭证')"
                >
                  <bk-option
                    v-for="cred in credentials"
                    :id="cred.id"
                    :key="cred.id"
                    :name="cred.label"
                  />
                </bk-select>
              </bk-form-item>
              <bk-form-item :label="t('镜像更新策略')">
                <bk-select
                  v-model="form.sandbox.imageUpdatePolicy"
                  :clearable="false"
                >
                  <bk-option
                    id="reset"
                    :name="t('重置根盘')"
                  />
                  <bk-option
                    id="keep"
                    :name="t('保留根盘')"
                  />
                </bk-select>
              </bk-form-item>
            </div>
            <div
              v-for="(disk, index) in form.sandbox.dataDisks"
              :key="index"
              class="mb-3 grid grid-cols-1 gap-x-4 rounded-sm bg-[#f5f7fa] p-3 sm:grid-cols-3"
            >
              <bk-form-item
                :label="t('数据盘大小 (GiB)')"
                required
              >
                <bk-input
                  :min="1"
                  :model-value="numericDisplay(disk.size)"
                  type="number"
                  @update:model-value="disk.size = numericValue($event)"
                />
              </bk-form-item>
              <bk-form-item :label="t('数据盘名称（可选）')">
                <bk-input v-model="disk.name" />
              </bk-form-item>
              <bk-form-item :label="t('挂载路径（可选）')">
                <bk-input v-model="disk.mountPath" />
              </bk-form-item>
              <bk-button
                class="justify-self-start"
                text
                theme="danger"
                @click="form.sandbox.dataDisks.splice(index, 1)"
              >
                {{ t('删除数据盘') }}
              </bk-button>
            </div>
            <bk-button
              text
              theme="primary"
              @click="form.sandbox.dataDisks.push({ size: 100 })"
            >
              {{ t('添加数据盘') }}
            </bk-button>
          </section>

          <section class="mb-5 border-t border-solid border-divider pt-4">
            <h3 class="mb-3 text-sm text-title">{{ t('游戏区表（Tcaplus）') }}</h3>
            <bk-form-item :label="t('启用 Tcaplus')">
              <bk-switcher v-model="form.tcaplus.enabled" />
            </bk-form-item>
            <div
              v-if="form.tcaplus.enabled"
              class="grid grid-cols-1 gap-x-4 sm:grid-cols-2"
            >
              <bk-form-item
                :label="t('游戏区数量')"
                required
              >
                <bk-input
                  :max="20"
                  :min="1"
                  :model-value="numericDisplay(form.tcaplus.zoneCount)"
                  type="number"
                  @update:model-value="form.tcaplus.zoneCount = numericValue($event)"
                />
              </bk-form-item>
              <bk-form-item :label="t('建表方式')">
                <bk-select
                  v-model="form.tcaplus.createMode"
                  :clearable="false"
                >
                  <bk-option
                    v-for="item in zoneModes"
                    :id="item.id"
                    :key="item.id"
                    :name="t(item.label)"
                  />
                </bk-select>
              </bk-form-item>
              <bk-form-item
                v-for="field in zoneIds"
                :key="field.key"
                :label="t(field.label)"
              >
                <bk-input
                  v-model="form.tcaplus[field.key]"
                  inputmode="numeric"
                  :placeholder="t('留空继承空间设置')"
                />
              </bk-form-item>
              <bk-form-item
                :label="t('OMS 凭证')"
                required
              >
                <bk-select
                  v-model="form.tcaplus.omsCredentialId"
                  allow-create
                  filterable
                  :placeholder="t('请选择空间通用凭证')"
                >
                  <bk-option
                    v-for="cred in credentials"
                    :id="cred.id"
                    :key="cred.id"
                    :name="cred.label"
                  />
                </bk-select>
              </bk-form-item>
              <template v-if="form.tcaplus.createMode === 'schema'">
                <bk-form-item
                  v-for="field in schemaFields"
                  :key="field.key"
                  :label="t(field.label)"
                  required
                >
                  <bk-input v-model="form.tcaplus[field.key]" />
                </bk-form-item>
              </template>
            </div>
          </section>

          <section class="mb-5 border-t border-solid border-divider pt-4">
            <h3 class="mb-3 text-sm text-title">{{ t('端口暴露（CLB）') }}</h3>
            <bk-form-item :label="t('启用 CLB')">
              <bk-switcher v-model="form.clb.enabled" />
            </bk-form-item>
            <template v-if="form.clb.enabled">
              <bk-form-item
                :label="t('空间公共 CLB')"
                required
              >
                <bk-select
                  v-model="form.clb.sourceComponent"
                  allow-create
                  filterable
                  :placeholder="t('请选择空间公共 CLB 实例')"
                >
                  <bk-option
                    v-for="item in spaceClbs"
                    :id="item.id"
                    :key="item.id"
                    :name="item.label"
                  />
                </bk-select>
              </bk-form-item>
              <div
                v-for="(rule, index) in form.clb.rules"
                :key="index"
                class="mb-3 rounded-sm bg-[#f5f7fa] p-3"
              >
                <div class="grid grid-cols-1 gap-x-4 sm:grid-cols-3">
                  <bk-form-item
                    :label="t('协议')"
                    required
                  >
                    <bk-select
                      v-model="rule.protocol"
                      :clearable="false"
                    >
                      <bk-option
                        id="TCP"
                        name="TCP"
                      />
                      <bk-option
                        id="UDP"
                        name="UDP"
                      />
                    </bk-select>
                  </bk-form-item>
                  <bk-form-item
                    :label="t('监听端口')"
                    required
                  >
                    <bk-input
                      :max="65535"
                      :min="1"
                      :model-value="numericDisplay(rule.listenerPort)"
                      type="number"
                      @update:model-value="rule.listenerPort = numericValue($event)"
                    />
                  </bk-form-item>
                  <bk-form-item
                    :label="t('目标端口')"
                    required
                  >
                    <bk-input
                      :max="65535"
                      :min="1"
                      :model-value="numericDisplay(rule.targetPort)"
                      type="number"
                      @update:model-value="rule.targetPort = numericValue($event)"
                    />
                  </bk-form-item>
                </div>
                <bk-button
                  text
                  theme="danger"
                  @click="form.clb.rules.splice(index, 1)"
                >
                  {{ t('删除转发规则') }}
                </bk-button>
              </div>
              <bk-button
                text
                theme="primary"
                @click="addRule"
              >
                {{ t('添加转发规则') }}
              </bk-button>
            </template>
          </section>

          <section class="border-t border-solid border-divider pt-4">
            <h3 class="mb-3 text-sm text-title">{{ t('游戏应用与脚本') }}</h3>
            <div class="grid grid-cols-1 gap-x-4 sm:grid-cols-2">
              <bk-form-item :label="t('制品来源')">
                <bk-select
                  v-model="form.binaryApp.packageSource"
                  :clearable="false"
                >
                  <bk-option
                    id="image"
                    :name="t('镜像')"
                  />
                  <bk-option
                    id="bkrepo"
                    name="BKRepo"
                  />
                  <bk-option
                    id="cfs"
                    name="CFS"
                  />
                </bk-select>
              </bk-form-item>
              <bk-form-item :label="t('制品版本（可选）')">
                <bk-input
                  v-model="form.binaryApp.packageVersion"
                  :placeholder="t('留空使用模板版本')"
                />
              </bk-form-item>
              <template v-if="form.binaryApp.packageSource === 'bkrepo'">
                <bk-form-item
                  :label="t('JOB 文件源编码')"
                  required
                >
                  <bk-input v-model="form.binaryApp.bkrepoFileSourceCode" />
                </bk-form-item>
                <bk-form-item
                  :label="t('制品文件路径')"
                  required
                >
                  <bk-input v-model="form.binaryApp.bkrepoPath" />
                </bk-form-item>
              </template>
              <template v-if="form.binaryApp.packageSource === 'cfs'">
                <bk-form-item
                  label="CFS IP"
                  required
                >
                  <bk-input v-model="form.binaryApp.cfsIp" />
                </bk-form-item>
                <bk-form-item :label="t('CFS 导出子目录')">
                  <bk-input v-model="form.binaryApp.cfsSubFolder" />
                </bk-form-item>
              </template>
              <bk-form-item
                v-if="form.binaryApp.packageSource !== 'image'"
                :label="t('制品目标路径')"
                required
              >
                <bk-input v-model="form.binaryApp.targetDir" />
              </bk-form-item>
            </div>
            <div
              v-for="(file, index) in form.binaryApp.configFiles"
              :key="index"
              class="mb-3 rounded-sm bg-[#f5f7fa] p-3"
            >
              <bk-form-item
                :label="t('目标路径')"
                required
              >
                <bk-input
                  v-model="file.targetPath"
                  :placeholder="t('例如 /data/game/server.xml')"
                />
              </bk-form-item>
              <bk-form-item :label="t('配置文件内容')">
                <bk-input
                  v-model="file.content"
                  type="textarea"
                />
              </bk-form-item>
              <bk-button
                text
                theme="danger"
                @click="form.binaryApp.configFiles.splice(index, 1)"
              >
                {{ t('删除配置文件') }}
              </bk-button>
            </div>
            <bk-button
              text
              theme="primary"
              @click="form.binaryApp.configFiles.push({ targetPath: '', content: '' })"
            >
              {{ t('添加配置文件') }}
            </bk-button>
            <div class="mt-4 grid grid-cols-1 gap-x-4 sm:grid-cols-2">
              <bk-form-item :label="t('脚本配置集（可选）')">
                <bk-select
                  v-model="form.binaryApp.scripts.configSetRef"
                  allow-create
                  clearable
                  filterable
                  :placeholder="t('留空直接填写脚本正文，选择后下方填写文件名')"
                >
                  <bk-option
                    v-for="item in configSets"
                    :id="item.id"
                    :key="item.id"
                    :name="item.label"
                  />
                </bk-select>
              </bk-form-item>
              <bk-form-item
                v-for="field in scriptFields"
                :key="field.key"
                :label="t(field.label)"
              >
                <bk-input
                  v-model="form.binaryApp.scripts[field.key]"
                  type="textarea"
                />
              </bk-form-item>
            </div>
          </section>
        </bk-form>
        <bk-alert
          v-if="saveError"
          class="mt-4"
          type="error"
        >
          <span role="alert">{{ saveError }}</span>
        </bk-alert>
      </template>
    </div>
    <template #footer>
      <div class="flex flex-wrap items-center gap-2">
        <bk-button
          :disabled="!form || detailLoading || requiresStandard || saving"
          :loading="saving"
          theme="primary"
          @click="save"
        >
          {{ t('保存') }}
        </bk-button>
        <bk-button
          :disabled="saving"
          @click="setOpen(false)"
        >
          {{ t('取消') }}
        </bk-button>
        <bk-button
          :disabled="saving"
          text
          theme="primary"
          @click="emit('use-yaml')"
        >
          {{ t('切换为标准编辑') }}
        </bk-button>
      </div>
    </template>
  </bk-sideslider>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, ref, watch } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { ListConfigSets } from '@/api/configsetservice/api';
  import { ListCredentials } from '@/api/credentialservice/api';
  import { createAvatarTemplate, getAvatarTemplate, updateAvatarTemplate } from '@/api/saas-client';
  import { loadSpaceScopedInstances } from '@/services/componentCatalog';
  import {
    type AvatarTemplateBlueprint,
    createAvatarTemplateBlueprint,
    validateAvatarTemplate,
  } from '@/views/workbench/avatarTemplate';
  import { releaseErrorMessage } from '@/views/workbench/release';

  interface OptionItem {
    id: string;
    label: string;
  }

  const props = defineProps<{ spaceId: string; templateId?: string }>();
  const emit = defineEmits<{ saved: []; 'use-yaml': [] }>();
  const isShow = defineModel<boolean>('isShow', { required: true });
  const { t } = useI18n();

  const sandboxSizes = [
    { key: 'replicas', label: '实例数量' },
    { key: 'cpu', label: 'CPU 核数' },
    { key: 'memory', label: '内存 (GiB)' },
    { key: 'rootDiskSize', label: '根盘大小 (GiB)' },
  ] as const;
  const zoneIds = [
    { key: 'bkBizId', label: '业务 ID' },
    { key: 'appId', label: 'App ID' },
    { key: 'setId', label: 'Set ID' },
  ] as const;
  const zoneModes = [
    { id: 'none', label: '不建表' },
    { id: 'schema', label: '从库表文件创建' },
  ] as const;
  const schemaFields = [
    { key: 'schemaBranch', label: '表结构包分支' },
    { key: 'schemaVersion', label: '表结构包版本' },
    { key: 'schemaArtifact', label: '表结构包文件名' },
  ] as const;
  const scriptFields = [
    { key: 'deploy', label: '部署脚本' },
    { key: 'start', label: '启动脚本' },
    { key: 'stop', label: '停止脚本' },
    { key: 'reload', label: '重载脚本' },
  ] as const;

  const form = ref<AvatarTemplateBlueprint>();
  const credentials = ref<OptionItem[]>([]);
  const spaceClbs = ref<OptionItem[]>([]);
  const configSets = ref<OptionItem[]>([]);
  const detailLoading = ref(false);
  const saving = ref(false);
  const loadError = ref('');
  const saveError = ref('');
  const requiresStandard = computed(() =>
    Boolean(form.value?.unmappedWarnings?.length || form.value?.extraComponents?.length),
  );
  let generation = 0;

  async function load() {
    const request = ++generation;
    form.value = undefined;
    loadError.value = '';
    saveError.value = '';
    detailLoading.value = false;
    saving.value = false;
    if (!isShow.value) return;
    const { spaceId, templateId } = props;
    void loadOptions(spaceId, request);
    if (!templateId) {
      form.value = createAvatarTemplateBlueprint();
      return;
    }

    detailLoading.value = true;
    try {
      const { blueprint } = await getAvatarTemplate(spaceId, templateId);
      if (request !== generation) return;
      if (!blueprint?.sandbox || !blueprint?.tcaplus || !blueprint?.clb || !blueprint?.binaryApp) {
        loadError.value = t('无法读取环境模板详情');
        return;
      }
      const { tcaplus } = blueprint;
      form.value = {
        ...blueprint,
        sandbox: { ...blueprint.sandbox, dataDisks: blueprint.sandbox.dataDisks ?? [] },
        tcaplus: tcaplus.enabled
          ? tcaplus
          : { ...tcaplus, zoneCount: tcaplus.zoneCount || 1, createMode: tcaplus.createMode || 'none' },
        clb: { ...blueprint.clb, rules: blueprint.clb.rules ?? [] },
        binaryApp: { ...blueprint.binaryApp, configFiles: blueprint.binaryApp.configFiles ?? [] },
      };
    } catch (error) {
      if (request === generation) loadError.value = releaseErrorMessage(error);
    } finally {
      if (request === generation) detailLoading.value = false;
    }
  }

  async function loadOptions(spaceId: string, request: number) {
    const [credRes, clbRes, csRes] = await Promise.allSettled([
      ListCredentials({ spaceId, type: 'generic', status: 'active', pageSize: 100 }),
      loadSpaceScopedInstances(spaceId),
      ListConfigSets({ spaceId, page: 1, pageSize: 100 }),
    ]);
    if (request !== generation) return;
    if (credRes.status === 'fulfilled') {
      credentials.value = (credRes.value.credentials ?? [])
        .filter(c => c.id)
        .map(c => ({ id: String(c.id), label: c.name ? `${c.name} (#${c.id})` : String(c.id) }));
    }
    if (clbRes.status === 'fulfilled') {
      spaceClbs.value = clbRes.value
        .filter(item => item.componentType === 'clb' && item.name)
        .map(item => ({
          id: item.name,
          label: item.displayName ? `${item.displayName} (${item.name})` : item.name,
        }));
    }
    if (csRes.status === 'fulfilled') {
      configSets.value = (csRes.value.configSets ?? [])
        .filter(cs => cs.name)
        .map(cs => ({ id: cs.name, label: cs.displayName ? `${cs.displayName} (${cs.name})` : cs.name }));
    }
  }

  function setOpen(open: boolean) {
    if (!saving.value) isShow.value = open;
  }

  watch([isShow, () => props.spaceId, () => props.templateId], load, { immediate: true });
  onBeforeUnmount(() => {
    generation++;
  });

  function addRule() {
    form.value?.clb.rules.push({ protocol: 'TCP', listenerPort: 80, targetPort: 80 });
  }

  function numericDisplay(value: number) {
    return Number.isNaN(value) ? '' : value;
  }

  function numericValue(value: number | string) {
    return String(value).trim() ? Number(value) : NaN;
  }

  async function save() {
    const current = form.value;
    if (!current || requiresStandard.value || saving.value || detailLoading.value) return;
    const payload: AvatarTemplateBlueprint = {
      name: current.name.trim(),
      displayName: current.displayName.trim(),
      version: current.version.trim(),
      description: current.description,
      enabled: current.enabled,
      sandbox: {
        ...current.sandbox,
        image: current.sandbox.image.trim(),
        imagePullCredentialId: current.sandbox.imagePullCredentialId.trim(),
        dataDisks: current.sandbox.dataDisks.map(disk => ({
          size: disk.size,
          ...(disk.name?.trim() ? { name: disk.name.trim() } : {}),
          ...(disk.mountPath?.trim() ? { mountPath: disk.mountPath.trim() } : {}),
        })),
      },
      tcaplus: {
        ...current.tcaplus,
        bkBizId: current.tcaplus.bkBizId.trim(),
        appId: current.tcaplus.appId.trim(),
        setId: current.tcaplus.setId.trim(),
        omsCredentialId: current.tcaplus.omsCredentialId?.trim() || '',
        schemaBranch: current.tcaplus.schemaBranch?.trim() || '',
        schemaVersion: current.tcaplus.schemaVersion?.trim() || '',
        schemaArtifact: current.tcaplus.schemaArtifact?.trim() || '',
      },
      clb: {
        enabled: current.clb.enabled,
        sourceComponent: current.clb.sourceComponent?.trim() || '',
        rules: current.clb.rules.map(rule => ({
          protocol: rule.protocol,
          listenerPort: rule.listenerPort,
          targetPort: rule.targetPort,
        })),
      },
      binaryApp: {
        ...current.binaryApp,
        packageVersion: current.binaryApp.packageVersion?.trim() || '',
        bkrepoFileSourceCode: current.binaryApp.bkrepoFileSourceCode.trim(),
        bkrepoPath: current.binaryApp.bkrepoPath?.trim() || '',
        cfsIp: current.binaryApp.cfsIp.trim(),
        cfsSubFolder: current.binaryApp.cfsSubFolder.trim(),
        targetDir: current.binaryApp.targetDir.trim(),
        configFiles: current.binaryApp.configFiles.map(file => ({
          targetPath: file.targetPath.trim(),
          content: file.content ?? '',
        })),
        scripts: {
          ...current.binaryApp.scripts,
          configSetRef: current.binaryApp.scripts.configSetRef?.trim() || '',
        },
      },
    };
    const invalid = validateAvatarTemplate(payload);
    if (invalid) {
      saveError.value = t(invalid);
      return;
    }

    saving.value = true;
    saveError.value = '';
    const request = generation;
    try {
      if (props.templateId) {
        await updateAvatarTemplate(props.spaceId, props.templateId, payload);
      } else {
        await createAvatarTemplate(props.spaceId, payload);
      }
      if (request !== generation) return;
      isShow.value = false;
      emit('saved');
    } catch (error) {
      if (request === generation) saveError.value = releaseErrorMessage(error);
    } finally {
      if (request === generation) saving.value = false;
    }
  }
</script>
