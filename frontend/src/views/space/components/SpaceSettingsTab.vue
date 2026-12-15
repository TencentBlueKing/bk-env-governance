<template>
  <div
    v-bkloading="{ loading }"
    class="flex flex-col h-full min-h-0"
  >
    <!-- 可滚动内容区域 -->
    <div class="flex-1 overflow-y-auto min-h-0 flex flex-col gap-3">
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-3">
        <BcsContent :title="t('基本信息')">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <!-- 空间名称 -->
            <InfoItem :label="t('空间名称')">
              <EditableSection
                ref="nameSectionRef"
                :editable="isSpaceAdmin"
                :saving="nameField.saving.value"
                @cancel="nameField.cancel"
                @edit="nameField.onEdit"
                @save="nameField.save"
              >
                <template #display>
                  <span class="text-xs text-title font-medium">{{ settingsForm.displayName || '-' }}</span>
                </template>
                <template #edit>
                  <bk-input
                    v-model="nameField.editValue.value"
                    clearable
                    type="text"
                  ></bk-input>
                </template>
              </EditableSection>
            </InfoItem>

            <!-- 空间类型（只读） -->
            <InfoItem :label="t('空间类型')">
              <bk-tag :theme="spaceType === 'personal' ? 'info' : 'success'">{{
                spaceType === 'personal' ? t('个人空间') : t('团队空间')
              }}</bk-tag>
            </InfoItem>

            <!-- 空间描述 -->
            <InfoItem
              class="sm:col-span-2"
              :label="t('空间描述')"
            >
              <EditableSection
                ref="descSectionRef"
                :editable="isSpaceAdmin"
                :saving="descField.saving.value"
                @cancel="descField.cancel"
                @edit="descField.onEdit"
                @save="descField.save"
              >
                <template #display>
                  <span class="text-xs">{{ settingsForm.description || '-' }}</span>
                </template>
                <template #edit>
                  <bk-input
                    v-model="descField.editValue.value"
                    :rows="3"
                    type="textarea"
                  ></bk-input>
                </template>
              </EditableSection>
            </InfoItem>
          </div>
        </BcsContent>

        <BcsContent :title="t('关联项目')">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <InfoItem
              data-testid="space-bk-biz-id"
              :label="t('CC 业务')"
            >
              <span class="text-xs text-title">{{ formattedBizDisplay }}</span>
            </InfoItem>
            <InfoItem
              data-testid="space-bcs-project-code"
              :label="t('容器项目')"
            >
              <div class="flex items-center gap-2 flex-wrap">
                <span class="text-xs font-mono text-title">{{ boundBcsProjectCodesText }}</span>
                <bk-button
                  v-if="isSpaceAdmin && space?.bkBizId"
                  data-testid="edit-space-bcs-project-btn"
                  size="small"
                  text
                  theme="primary"
                  @click="openBcsDialog"
                >
                  {{ hasBoundBcsProject ? t('更换') : t('补绑') }}
                </bk-button>
              </div>
            </InfoItem>
          </div>
        </BcsContent>
      </div>

      <BcsContent
        :show-edit-icon="isSpaceAdmin"
        :title="t('配额管理')"
        @edit="openQuotaDialog"
      >
        <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
          <div class="p-3.5 bg-panel-sub border border-line-soft rounded-[2px]">
            <div class="flex-between mb-2">
              <span class="text-xs text-content">{{ t('环境数量') }}</span>
              <span class="text-xs font-mono tabular-nums text-title"
                >{{ quotaInfo?.envCount?.used || 0 }} / {{ quotaInfo?.envCount?.total || 20 }} {{ t('个') }}</span
              >
            </div>
            <div class="h-[5px] bg-[#EAEBF0] rounded-[1px] overflow-hidden">
              <div
                class="h-full bg-primary"
                :style="{ width: getQuotaPercent(quotaInfo?.envCount) + '%' }"
              ></div>
            </div>
          </div>
          <div class="p-3.5 bg-panel-sub border border-line-soft rounded-[2px]">
            <div class="flex-between mb-2">
              <span class="text-xs text-content">{{ t('组件数量') }}</span>
              <span class="text-xs font-mono tabular-nums text-title"
                >{{ quotaInfo?.componentCount?.used || 0 }} / {{ quotaInfo?.componentCount?.total || 100 }}
                {{ t('个') }}</span
              >
            </div>
            <div class="h-[5px] bg-[#EAEBF0] rounded-[1px] overflow-hidden">
              <div
                class="h-full bg-primary"
                :style="{ width: getQuotaPercent(quotaInfo?.componentCount) + '%' }"
              ></div>
            </div>
          </div>
          <div class="p-3.5 bg-panel-sub border border-line-soft rounded-[2px]">
            <div class="flex-between mb-2">
              <span class="text-xs text-content">{{ t('成员数量') }}</span>
              <span class="text-xs font-mono tabular-nums text-title"
                >{{ quotaInfo?.memberCount?.used || 0 }} / {{ quotaInfo?.memberCount?.total || 50 }} {{ t('人') }}</span
              >
            </div>
            <div class="h-[5px] bg-[#EAEBF0] rounded-[1px] overflow-hidden">
              <div
                class="h-full bg-primary"
                :style="{ width: getQuotaPercent(quotaInfo?.memberCount) + '%' }"
              ></div>
            </div>
          </div>
        </div>
      </BcsContent>

      <!-- 场景配置包 -->
      <BcsContent :title="t('场景设置')">
        <div class="flex flex-col gap-3 max-w-[680px]">
          <div class="flex flex-col gap-1.5">
            <label class="text-[12px] font-semibold text-title">{{ t('场景配置包') }}</label>
            <bk-select
              v-model="sceneForm.packId"
              :clearable="false"
              :disabled="!isSpaceAdmin"
            >
              <bk-option
                v-for="pack in availablePacks"
                :key="pack.packId"
                :label="`${pack.name} (${pack.packId})`"
                :value="pack.packId"
              />
            </bk-select>
            <p
              v-if="selectedPack?.spec?.description"
              class="m-0 text-[12px] text-text-light"
            >
              {{ selectedPack.spec.description }}
            </p>
            <p
              v-if="selectedPackSupportsAvatar"
              class="m-0 text-[12px] text-text-light"
            >
              {{
                t(
                  '使用该场景包时空间默认进入 Avatar 工作台视图（按环境内实际组件展示沙箱实例、区表和进程操作）；空间管理员仍可在右上角临时切换回默认视图。',
                )
              }}
            </p>
          </div>

          <div>
            <bk-button
              :disabled="!isSpaceAdmin"
              :loading="sceneSaving"
              theme="primary"
              @click="saveSceneSettings"
            >
              {{ t('保存场景设置') }}
            </bk-button>
          </div>
        </div>
      </BcsContent>

      <SpaceNumberingPanel :space-id="spaceId" />
      <AvatarRepositorySettings
        v-if="workbenchConfig?.avatarView"
        :config="workbenchConfig"
        :space-id="spaceId"
      />

      <BcsContent :title="t('危险操作')">
        <div
          class="flex flex-wrap items-center justify-between gap-4 p-3.5 rounded-[2px] border border-danger-line bg-[#FFF9F9]"
        >
          <div class="min-w-0">
            <div class="text-[13px] font-semibold text-title">
              {{ space?.status === 'active' ? t('禁用或删除当前空间') : t('启用或删除当前空间') }}
            </div>
            <div class="text-xs text-text-light mt-1">
              {{ t('禁用空间后将无法发起新的环境变更；删除空间不可恢复，请谨慎操作。') }}
            </div>
          </div>
          <div class="flex items-center gap-2 shrink-0">
            <bk-button
              v-if="space?.status === 'active'"
              theme="warning"
              @click="emit('disable')"
            >
              {{ t('禁用空间') }}
            </bk-button>
            <bk-button
              v-else
              theme="primary"
              @click="emit('enable')"
            >
              {{ t('启用空间') }}
            </bk-button>
            <bk-button
              theme="danger"
              @click="emit('delete')"
            >
              {{ t('删除空间') }}
            </bk-button>
          </div>
        </div>
      </BcsContent>
    </div>
  </div>
  <bk-dialog
    v-model:is-show="showQuotaDialog"
    :loading="quotaSubmitting"
    :title="t('更新配额')"
    @confirm="submitQuota"
  >
    <div class="flex flex-col gap-5">
      <div>
        <label class="block text-sm mb-2 text-content">
          {{ t('最大环境数量') }}
          <span class="text-xs text-text-light ml-1">
            ({{ t('当前已使用') }}: {{ quotaInfo?.envCount?.used || 0 }})
          </span>
        </label>
        <bk-input
          v-model="quotaForm.maxEnvironments"
          :min="quotaInfo?.envCount?.used || 1"
          type="number"
        ></bk-input>
      </div>
      <div>
        <label class="block text-sm mb-2 text-content">
          {{ t('最大组件数量') }}
          <span class="text-xs text-text-light ml-1">
            ({{ t('当前已使用') }}: {{ quotaInfo?.componentCount?.used || 0 }})
          </span>
        </label>
        <bk-input
          v-model="quotaForm.maxComponents"
          :min="quotaInfo?.componentCount?.used || 1"
          type="number"
        ></bk-input>
      </div>
      <div>
        <label class="block text-sm mb-2 text-content">
          {{ t('最大成员数量') }}
          <span class="text-xs text-text-light ml-1">
            ({{ t('当前已使用') }}: {{ quotaInfo?.memberCount?.used || 0 }})
          </span>
        </label>
        <bk-input
          v-model="quotaForm.maxMembers"
          :min="quotaInfo?.memberCount?.used || 1"
          type="number"
        ></bk-input>
      </div>
    </div>
  </bk-dialog>
  <bk-dialog
    v-model:is-show="showBcsDialog"
    :loading="bcsSubmitting"
    :title="hasBoundBcsProject ? t('更换关联 BCS 容器项目') : t('补绑关联 BCS 容器项目')"
    width="560"
    @confirm="submitBcsProject"
  >
    <div class="flex flex-col gap-3">
      <bk-alert
        v-if="hasBoundBcsProject"
        theme="warning"
        :title="
          t('当前已关联：{codes}。若空间下已有环境绑定该 BCS 项目，需先清理相关环境后再更换。', {
            codes: boundBcsProjectCodesText,
          })
        "
      />
      <bk-form
        form-type="vertical"
        :model="bcsForm"
      >
        <bk-form-item :label="t('关联方式')">
          <bk-radio-group v-model="bcsForm.sourceType">
            <bk-radio label="bind">{{ t('绑定已有项目') }}</bk-radio>
            <bk-radio label="create">{{ t('新建 BCS 项目') }}</bk-radio>
          </bk-radio-group>
        </bk-form-item>

        <AuthorizedBcsProjectSelect
          v-if="bcsForm.sourceType === 'bind'"
          v-model="bcsForm.projectCode"
          :bk-biz-id="space?.bkBizId"
          required
        />

        <template v-else>
          <bk-form-item
            :label="t('项目英文标识')"
            required
          >
            <bk-input
              v-model="bcsForm.projectCode"
              clearable
              :placeholder="t('请输入 BCS 项目英文标识，如 bkenv-xxx')"
            />
          </bk-form-item>
          <bk-form-item :label="t('项目展示名')">
            <bk-input
              v-model="bcsForm.projectName"
              clearable
              :placeholder="t('留空默认使用空间显示名')"
            />
          </bk-form-item>
        </template>
      </bk-form>
    </div>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { type Ref, computed, defineAsyncComponent, reactive, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { CheckPermission } from '@/api/memberservice/api';
  import { SearchBkccBusinesses, UpdateSpace, UpdateSpaceQuota } from '@/api/spaceservice/api';
  import BcsContent from '@/components/common/BcsContent.vue';
  import EditableSection from '@/components/common/EditableSection.vue';
  import InfoItem from '@/components/common/InfoItem.vue';
  import { useSpaceWorkbench } from '@/composables/useSpaceWorkbench';
  import { useUser } from '@/composables/useUser';
  import AuthorizedBcsProjectSelect from '@/views/space/components/AuthorizedBcsProjectSelect.vue';
  import { getBusinessBizId, getBusinessName } from '@/views/space/components/createSpaceBusiness';
  import SpaceNumberingPanel from '@/views/space/components/SpaceNumberingPanel.vue';

  import type { SpaceDetail } from '@/api/spaceservice/types';

  const props = defineProps<{
    space: null | SpaceDetail;
    spaceId: string;
  }>();

  const emit = defineEmits<{
    delete: [];
    disable: [];
    enable: [];
    refresh: [];
  }>();

  const { t } = useI18n();
  const { user } = useUser();
  const workbench = useSpaceWorkbench();
  const businessName = ref('');
  const formattedBizDisplay = computed(() => {
    const bizId = props.space?.bkBizId ?? 0;
    if (bizId <= 0) return '-';
    return businessName.value ? `${businessName.value} (${bizId})` : String(bizId);
  });

  watch(
    () => props.space?.bkBizId,
    async bizId => {
      businessName.value = '';
      if (!bizId || bizId <= 0) return;
      try {
        const res = await SearchBkccBusinesses({ bkBizId: bizId });
        const matched = (res.businesses || []).find(item => getBusinessBizId(item) === bizId);
        businessName.value = matched ? getBusinessName(matched) : '';
      } catch {
        businessName.value = '';
      }
    },
    { immediate: true },
  );
  const AvatarRepositorySettings = defineAsyncComponent(
    () => import('@/views/workbench/components/AvatarRepositorySettings.vue'),
  );

  const sceneSaving = ref(false);
  const sceneForm = reactive({
    packId: 'scene-standard',
  });

  const workbenchConfig = computed(() => workbench.getConfigForSpace(props.spaceId));
  const availablePacks = computed(() => workbenchConfig.value?.availablePacks || []);
  const selectedPack = computed(
    () => availablePacks.value.find(p => p.packId === sceneForm.packId) ?? availablePacks.value[0] ?? null,
  );
  const selectedPackSupportsAvatar = computed(() => Boolean(selectedPack.value?.supportsAvatarView));

  watch(
    () => workbenchConfig.value,
    cfg => {
      if (!cfg) return;
      sceneForm.packId = cfg.packId || 'scene-standard';
    },
    { immediate: true },
  );

  const saveSceneSettings = async () => {
    if (!props.spaceId) return;
    sceneSaving.value = true;
    try {
      await workbench.saveConfig(props.spaceId, {
        packId: sceneForm.packId,
      });
      Message({ theme: 'success', message: t('空间场景设置已保存') });
    } catch (e) {
      console.error('保存场景设置失败:', e);
    } finally {
      sceneSaving.value = false;
    }
  };

  // 从 space 派生配额信息
  const quotaInfo = computed(() => {
    const s = props.space;
    if (!s) return null;
    const stats = s.statistics || {};
    const quota = s.quota || {};
    return {
      envCount: {
        used: stats.environmentCount || 0,
        total: quota.maxEnvironments || 20,
      },
      componentCount: {
        used: stats.componentCount || 0,
        total: quota.maxComponents || 100,
      },
      memberCount: {
        used: stats.memberCount || 0,
        total: quota.maxMembers || 50,
      },
    };
  });

  const spaceType = computed(() => {
    if (!props.space) return 'team';
    return props.space.labels?.type || (props.space.status === 'active' ? 'team' : 'personal');
  });

  const boundBcsProjectCodesText = computed(() => {
    const codes = (props.space?.bcsProjectCodes || []).filter(Boolean);
    return codes.length ? codes.join(', ') : '-';
  });
  const hasBoundBcsProject = computed(() => (props.space?.bcsProjectCodes || []).filter(Boolean).length > 0);

  const showBcsDialog = ref(false);
  const bcsSubmitting = ref(false);
  const bcsForm = reactive<{
    projectCode: string;
    projectName: string;
    sourceType: 'bind' | 'create';
  }>({
    sourceType: 'bind',
    projectCode: '',
    projectName: '',
  });

  const openBcsDialog = () => {
    bcsForm.sourceType = 'bind';
    bcsForm.projectCode = (props.space?.bcsProjectCodes || [])[0] || '';
    bcsForm.projectName = props.space?.displayName || props.space?.name || '';
    showBcsDialog.value = true;
  };

  watch(
    () => bcsForm.sourceType,
    mode => {
      if (mode === 'create' && !bcsForm.projectCode) {
        const spaceName = props.space?.name || '';
        bcsForm.projectCode = spaceName ? `bkenv-${spaceName}` : '';
        bcsForm.projectName = props.space?.displayName || spaceName;
      } else if (mode === 'bind') {
        bcsForm.projectCode = (props.space?.bcsProjectCodes || [])[0] || '';
      }
    },
  );

  const submitBcsProject = async () => {
    const code = bcsForm.projectCode.trim();
    if (!code) {
      Message({ theme: 'warning', message: t('请选择或输入 BCS 项目标识') });
      return;
    }
    bcsSubmitting.value = true;
    try {
      await UpdateSpace(
        {
          spaceId: props.spaceId,
          bcsProject: {
            sourceType: bcsForm.sourceType,
            projectCode: code,
            projectName: bcsForm.sourceType === 'create' ? bcsForm.projectName.trim() : undefined,
          },
        },
        bcsForm.sourceType === 'create' ? { timeout: 110_000, cancelOnRouteChange: false } : undefined,
      );
      Message({
        theme: 'success',
        message: hasBoundBcsProject.value ? t('容器项目已更换') : t('容器项目已补绑'),
      });
      showBcsDialog.value = false;
      emit('refresh');
    } catch (e) {
      console.error('更新空间 BCS 项目失败:', e);
    } finally {
      bcsSubmitting.value = false;
    }
  };

  // 表单状态
  const settingsForm = reactive({
    displayName: '',
    description: '',
  });

  // ---- 可编辑字段通用逻辑 ----
  type FormKey = keyof typeof settingsForm;

  const useEditableField = (formKey: FormKey, sectionRef: Ref<InstanceType<typeof EditableSection> | undefined>) => {
    const editValue = ref('');
    const saving = ref(false);

    const onEdit = () => {
      editValue.value = settingsForm[formKey];
    };

    const save = async () => {
      saving.value = true;
      try {
        await UpdateSpace({
          spaceId: props.spaceId,
          displayName: formKey === 'displayName' ? editValue.value : settingsForm.displayName,
          description: formKey === 'description' ? editValue.value : settingsForm.description,
        });
        settingsForm[formKey] = editValue.value;
        sectionRef.value?.toggleEditing(false);
        Message({ theme: 'success', message: t('操作成功') });
        emit('refresh');
      } catch (e) {
        console.error(e);
      } finally {
        saving.value = false;
      }
    };

    const cancel = () => {
      editValue.value = settingsForm[formKey];
    };

    return { editValue, saving, onEdit, save, cancel };
  };

  // 空间名称
  const nameSectionRef = ref<InstanceType<typeof EditableSection>>();
  const nameField = useEditableField('displayName', nameSectionRef);

  // 空间描述
  const descSectionRef = ref<InstanceType<typeof EditableSection>>();
  const descField = useEditableField('description', descSectionRef);
  const loading = ref(false);

  const isSpaceAdmin = ref(false);
  const showQuotaDialog = ref(false);
  const quotaSubmitting = ref(false);
  const quotaForm = reactive({
    maxEnvironments: 20,
    maxComponents: 100,
    maxMembers: 50,
  });

  // 监听 space 变化初始化表单
  watch(
    () => props.space,
    (val: null | Space) => {
      if (val) {
        settingsForm.displayName = val.displayName || '';
        settingsForm.description = val.description || '';
      }
    },
    { immediate: true },
  );

  watch(
    () => [props.spaceId, user.value] as const,
    async ([spaceId, currentUser]) => {
      if (!spaceId || !currentUser?.username) {
        isSpaceAdmin.value = false;
        return;
      }
      try {
        loading.value = true;
        const resp = await CheckPermission({
          spaceId: spaceId,
          userId: currentUser.username,
          permission: 'space:update',
        });
        isSpaceAdmin.value = !!resp.allowed;
      } catch {
        isSpaceAdmin.value = false;
      } finally {
        loading.value = false;
      }
    },
    { immediate: true },
  );

  const openQuotaDialog = () => {
    const q = quotaInfo.value;
    quotaForm.maxEnvironments = q?.envCount?.total || 20;
    quotaForm.maxComponents = q?.componentCount?.total || 100;
    quotaForm.maxMembers = q?.memberCount?.total || 50;
    showQuotaDialog.value = true;
  };

  const submitQuota = async () => {
    const q = quotaInfo.value;
    const envUsed = q?.envCount?.used || 0;
    const compUsed = q?.componentCount?.used || 0;
    const memberUsed = q?.memberCount?.used || 0;

    if (
      quotaForm.maxEnvironments < envUsed ||
      quotaForm.maxComponents < compUsed ||
      quotaForm.maxMembers < memberUsed
    ) {
      Message({ theme: 'error', message: t('配额值不能小于当前已使用量') });
      return;
    }

    quotaSubmitting.value = true;
    try {
      await UpdateSpaceQuota({
        spaceId: props.spaceId,
        quota: {
          maxEnvironments: Number(quotaForm.maxEnvironments),
          maxComponents: Number(quotaForm.maxComponents),
          maxMembers: Number(quotaForm.maxMembers),
        },
      });
      Message({ theme: 'success', message: t('操作成功') });
      showQuotaDialog.value = false;
      emit('refresh');
    } catch (e) {
      console.error('更新配额失败:', e);
    } finally {
      quotaSubmitting.value = false;
    }
  };

  const getQuotaPercent = (quota: undefined | { total: number; used: number }) => {
    if (!quota || !quota.total || quota.total === 0) return 0;
    return Math.min(Math.round((quota.used / quota.total) * 100), 100);
  };
</script>
