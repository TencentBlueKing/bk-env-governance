<template>
  <bk-dialog
    v-model:is-show="isVisible"
    :quick-close="false"
    :title="t('创建空间')"
    :width="520"
    @hidden="handleReset"
  >
    <bk-form
      ref="formRef"
      form-type="vertical"
      :model="formData"
      :rules="formRules"
    >
      <bk-form-item
        :label="t('空间名称')"
        property="name"
        required
      >
        <bk-input
          v-model="formData.name"
          clearable
          :maxlength="50"
          :placeholder="t('请输入空间标识（英文、数字、中划线）')"
          @blur="syncDisplayName"
        />
        <p class="m-0 mt-1 text-[12px] text-[#979BA5]">{{ t('用于唯一标识空间，创建后不可修改') }}</p>
      </bk-form-item>
      <bk-form-item
        :label="t('显示名称')"
        property="displayName"
        required
      >
        <bk-input
          v-model="formData.displayName"
          clearable
          :maxlength="100"
          :placeholder="t('请输入显示名称')"
        />
      </bk-form-item>
      <bk-form-item
        :label="t('空间描述')"
        property="description"
      >
        <bk-input
          v-model="formData.description"
          :maxlength="200"
          :placeholder="t('请输入空间描述（选填）')"
          :rows="3"
          type="textarea"
        />
      </bk-form-item>
      <bk-form-item
        :label="t('关联业务')"
        property="bkBizId"
        required
      >
        <bk-select
          v-model="formData.bkBizId"
          clearable
          filterable
          :loading="businessLoading"
          :placeholder="t('请输入业务名称搜索')"
          :popover-options="{ disableTeleport: true }"
          :remote-method="handleBusinessSearch"
        >
          <bk-option
            v-for="option in businessOptions"
            :key="option.value"
            :label="option.label"
            :value="option.value"
          />
        </bk-select>
      </bk-form-item>
      <bk-form-item
        :label="t('空间类型')"
        property="labels.type"
        required
      >
        <div class="flex gap-3">
          <div
            :class="[
              'flex flex-1 cursor-pointer items-center gap-2 rounded-sm border px-4 py-2.5 transition-all hover:border-primary',
              formData.labels.type === 'personal' ? 'border border-primary bg-[#E1ECFF]' : 'border-border',
            ]"
            @click="formData.labels.type = 'personal'"
          >
            <span class="text-sm text-title">{{ t('个人空间') }}</span>
          </div>
          <div
            :class="[
              'flex flex-1 cursor-pointer items-center gap-2 rounded-sm border px-4 py-2.5 transition-all hover:border-primary',
              formData.labels.type === 'team' ? 'border border-primary bg-[#E1ECFF]' : 'border-border',
            ]"
            @click="formData.labels.type = 'team'"
          >
            <span class="text-sm text-title">{{ t('团队空间') }}</span>
          </div>
        </div>
      </bk-form-item>
    </bk-form>
    <template #footer>
      <bk-button @click="isVisible = false">{{ t('取消') }}</bk-button>
      <bk-button
        class="ml-2"
        :loading="isCreating"
        theme="primary"
        @click="handleConfirm"
      >
        {{ t('确定') }}
      </bk-button>
    </template>
  </bk-dialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { SearchBusinesses } from '@/api/pluginresourceservice/api';
  import { CreateSpace } from '@/api/spaceservice/api';
  import { useUser } from '@/composables/useUser';
  import { isLoginEnabled } from '@/utils/auth';
  import { type BusinessOption, mapBusinessOptions } from '@/views/space/components/createSpaceBusiness';

  import type { CreateSpaceRequest, CreateSpaceResponse } from '@/api/spaceservice/types';

  const { t } = useI18n();

  const isShow = defineModel<boolean>('isShow', { default: false });

  const emit = defineEmits<{
    success: [response: CreateSpaceResponse];
  }>();

  const { user } = useUser();

  const formRef = ref();
  const isCreating = ref(false);
  const businessLoading = ref(false);
  const businessOptions = ref<BusinessOption[]>([]);
  let latestBusinessSearchId = 0;

  const isVisible = computed({
    get: () => isShow.value,
    set: (val: boolean) => {
      isShow.value = val;
    },
  });

  const formData = reactive({
    bkBizId: undefined as number | undefined,
    name: '',
    displayName: '',
    description: '',
    owner: !isLoginEnabled() ? 'current-user' : user.value?.username,
    labels: {
      type: 'personal',
    },
  });

  const formRules = computed(() => ({
    name: [
      { required: true, message: t('请输入空间名称'), trigger: 'blur' },
      { pattern: /^[a-z][a-z0-9-]{1,61}[a-z0-9]$/, message: t('名称格式不正确'), trigger: 'blur' },
    ],
    displayName: [{ required: true, message: t('请输入显示名称'), trigger: 'blur' }],
    bkBizId: [{ required: true, message: t('请选择业务'), trigger: 'change' }],
  }));

  async function handleBusinessSearch(keyword: string) {
    const searchId = ++latestBusinessSearchId;
    businessLoading.value = true;
    try {
      const response = await SearchBusinesses({
        keyword: keyword.trim(),
        limit: 20,
        start: 0,
      });
      if (searchId !== latestBusinessSearchId) return;
      businessOptions.value = mapBusinessOptions(response.businesses);
    } catch (error) {
      if (searchId !== latestBusinessSearchId) return;
      businessOptions.value = [];
      console.error('查询业务失败:', error);
    } finally {
      if (searchId === latestBusinessSearchId) {
        businessLoading.value = false;
      }
    }
  }

  async function handleConfirm() {
    const valid = await formRef.value?.validate?.();
    if (!valid) return;

    isCreating.value = true;
    try {
      const request: CreateSpaceRequest = {
        name: formData.name,
        displayName: formData.displayName,
        description: formData.description,
        owner: formData.owner,
        labels: { ...formData.labels },
        bkBizId: formData.bkBizId,
      };
      const response = await CreateSpace(request);

      Message({ theme: 'success', message: t('空间 "{name}" 创建成功！', { name: formData.name }) });
      isVisible.value = false;
      handleReset();
      emit('success', response);
    } catch (error) {
      console.error('创建空间失败:', error);
    } finally {
      isCreating.value = false;
    }
  }

  function handleReset() {
    formData.bkBizId = undefined;
    formData.name = '';
    formData.displayName = '';
    formData.description = '';
    businessOptions.value = [];
    formData.labels.type = 'personal';
    formRef.value?.clearValidate?.();
  }

  function syncDisplayName() {
    if (!formData.displayName && formData.name) {
      formData.displayName = formData.name;
    }
  }

  watch(isVisible, visible => {
    if (visible) {
      void handleBusinessSearch('');
    }
  });
</script>
