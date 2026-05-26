<template>
  <div
    v-bkloading="{ loading }"
    class="flex flex-col h-full min-h-0"
  >
    <!-- 可滚动内容区域 -->
    <div class="flex-1 overflow-y-auto min-h-0">
      <BcsContent
        class="mb-2"
        :title="t('基本信息')"
      >
        <div class="grid grid-cols-2 gap-4 max-w-250">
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
                <span class="text-xs">{{ settingsForm.displayName || '-' }}</span>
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

          <!-- 空间描述 -->
          <InfoItem :label="t('空间描述')">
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

          <!-- 空间类型（只读） -->
          <InfoItem :label="t('空间类型')">
            <bk-tag :theme="spaceType === 'personal' ? 'info' : 'success'">{{
              spaceType === 'personal' ? t('个人空间') : t('团队空间')
            }}</bk-tag>
          </InfoItem>
        </div>
      </BcsContent>

      <BcsContent
        :show-edit-icon="isSpaceAdmin"
        :title="t('配额管理')"
        @edit="openQuotaDialog"
      >
        <div class="grid grid-cols-2 gap-4 mb-4 max-w-250">
          <div class="p-4 bg-table-header border border-border rounded-sm">
            <div class="flex-between mb-2">
              <span class="text-sm text-content">{{ t('环境数量') }}</span>
              <span class="text-xs text-text-light"
                >{{ quotaInfo?.envCount?.used || 0 }} / {{ quotaInfo?.envCount?.total || 20 }} {{ t('个') }}</span
              >
            </div>
            <div class="h-1.5 bg-[#E9EBF0] rounded-sm overflow-hidden">
              <div
                class="h-full bg-primary"
                :style="{ width: getQuotaPercent(quotaInfo?.envCount) + '%' }"
              ></div>
            </div>
          </div>
          <div class="p-4 bg-table-header border border-border rounded-sm">
            <div class="flex-between mb-2">
              <span class="text-sm text-content">{{ t('组件数量') }}</span>
              <span class="text-xs text-text-light"
                >{{ quotaInfo?.componentCount?.used || 0 }} / {{ quotaInfo?.componentCount?.total || 100 }}
                {{ t('个') }}</span
              >
            </div>
            <div class="h-1.5 bg-[#E9EBF0] rounded-sm overflow-hidden">
              <div
                class="h-full bg-primary"
                :style="{ width: getQuotaPercent(quotaInfo?.componentCount) + '%' }"
              ></div>
            </div>
          </div>
          <div class="p-4 bg-table-header border border-border rounded-sm">
            <div class="flex-between mb-2">
              <span class="text-sm text-content">{{ t('成员数量') }}</span>
              <span class="text-xs text-text-light"
                >{{ quotaInfo?.memberCount?.used || 0 }} / {{ quotaInfo?.memberCount?.total || 50 }} {{ t('人') }}</span
              >
            </div>
            <div class="h-1.5 bg-[#E9EBF0] rounded-sm overflow-hidden">
              <div
                class="h-full bg-primary"
                :style="{ width: getQuotaPercent(quotaInfo?.memberCount) + '%' }"
              ></div>
            </div>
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
</template>

<script setup lang="ts">
  import { type Ref, computed, reactive, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { CheckPermission } from '@/api/memberservice/api';
  import { UpdateSpace, UpdateSpaceQuota } from '@/api/spaceservice/api';
  import BcsContent from '@/components/common/BcsContent.vue';
  import EditableSection from '@/components/common/EditableSection.vue';
  import InfoItem from '@/components/common/InfoItem.vue';
  import { useUser } from '@/composables/useUser';

  import type { Space } from '@/api/spaceservice/types';

  const props = defineProps<{
    space: null | Space;
    spaceId: string;
  }>();

  const emit = defineEmits<{
    refresh: [];
  }>();

  const { t } = useI18n();
  const { user } = useUser();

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
