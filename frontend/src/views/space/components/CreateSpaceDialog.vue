<template>
  <bk-dialog
    v-model:is-show="isVisible"
    :quick-close="false"
    :title="t('创建空间')"
    :width="560"
    @hidden="handleReset"
  >
    <div class="max-h-[65vh] overflow-y-auto pr-1">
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
            :placeholder="t('空间标识，由英文，数字和中划线组成。创建后不可修改')"
            @blur="syncDisplayName"
          />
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
          :label="t('管理员')"
          property="managers"
          required
        >
          <UserSelector
            v-model="formData.managers"
            multiple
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
            :placeholder="t('请选择')"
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
          :label="t('容器项目来源')"
          property="bcsSourceType"
          required
        >
          <bk-radio-group
            v-model="formData.bcsSourceType"
            class="flex flex-col gap-2"
          >
            <bk-radio
              class="!ml-0"
              :label="BCS_SOURCE_NONE"
            >
              <span class="inline-flex items-center">
                <span class="text-[13px]">{{ t('不指定') }}</span>
                <span class="ml-2 inline-flex items-center text-[11px] leading-none text-[#979BA5]">
                  <Info class="mr-1 h-3 w-3 shrink-0" />
                  {{ t('暂不关联容器项目') }}
                </span>
              </span>
            </bk-radio>
            <bk-radio
              class="!ml-0"
              :label="BCS_SOURCE_BIND"
            >
              <span class="inline-flex items-center">
                <span class="text-[13px]">{{ t('绑定已有项目') }}</span>
                <span class="ml-2 inline-flex items-center text-[11px] leading-none text-[#979BA5]">
                  <Info class="mr-1 h-3 w-3 shrink-0" />
                  {{ t('仅能绑定当前所选业务下、你有权限的容器项目') }}
                </span>
              </span>
            </bk-radio>
            <bk-radio
              class="!ml-0"
              :label="BCS_SOURCE_CREATE"
            >
              <span class="inline-flex items-center">
                <span class="text-[13px]">{{ t('新建') }}</span>
                <span class="ml-2 inline-flex items-center text-[11px] leading-none text-[#979BA5]">
                  <Info class="mr-1 h-3 w-3 shrink-0" />
                  {{ createBcsHint }}
                </span>
              </span>
            </bk-radio>
          </bk-radio-group>
        </bk-form-item>
        <AuthorizedBcsProjectSelect
          v-if="formData.bcsSourceType === BCS_SOURCE_BIND"
          v-model="formData.bcsProjectCode"
          :bk-biz-id="formData.bkBizId"
          required
        />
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
    </div>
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
  import { Info } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';

  import { SearchBkccBusinesses } from '@/api/spaceservice/api';
  import UserSelector from '@/components/common/UserSelector.vue';
  import { useUser } from '@/composables/useUser';
  import { BCS_SOURCE_BIND, BCS_SOURCE_CREATE, BCS_SOURCE_NONE } from '@/constants/bcs';
  import { isLoginEnabled } from '@/utils/auth';
  import AuthorizedBcsProjectSelect from '@/views/space/components/AuthorizedBcsProjectSelect.vue';
  import {
    buildCreatedBcsProjectCode,
    buildCreateSpaceBcsProject,
    submitCreateSpace,
  } from '@/views/space/components/createSpaceBcs';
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

  const currentUsername = computed(() => (!isLoginEnabled() ? 'current-user' : user.value?.username || ''));

  const formData = reactive({
    bkBizId: undefined as number | undefined,
    name: '',
    displayName: '',
    description: '',
    owner: !isLoginEnabled() ? 'current-user' : user.value?.username,
    labels: {
      type: 'personal',
    },
    bcsSourceType: BCS_SOURCE_NONE,
    bcsProjectCode: '',
    managers: currentUsername.value ? [currentUsername.value] : ([] as string[]),
  });

  const createBcsHint = computed(() =>
    t('平台自动创建容器项目 {code}', {
      code: buildCreatedBcsProjectCode(formData.name || '{空间标识}'),
    }),
  );

  const formRules = computed(() => ({
    name: [
      { required: true, message: t('请输入空间名称'), trigger: 'blur' },
      { pattern: /^[a-z][a-z0-9-]{1,61}[a-z0-9]$/, message: t('名称格式不正确'), trigger: 'blur' },
    ],
    displayName: [{ required: true, message: t('请输入显示名称'), trigger: 'blur' }],
    bkBizId: [{ required: true, message: t('请选择业务'), trigger: 'change' }],
    managers: [
      {
        validator: (val: string[]) => Array.isArray(val) && val.some(username => username.trim() !== ''),
        message: t('缺少管理员'),
        trigger: 'change',
      },
    ],
    bcsProjectCode:
      formData.bcsSourceType === BCS_SOURCE_BIND
        ? [{ required: true, message: t('请选择容器项目'), trigger: 'change' }]
        : [],
  }));

  async function handleBusinessSearch(keyword: string) {
    const searchId = ++latestBusinessSearchId;
    businessLoading.value = true;
    try {
      const response = await SearchBkccBusinesses({
        keyword: keyword.trim(),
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
    const valid = await formRef.value?.validate?.().catch(() => false);
    if (!valid) return;

    isCreating.value = true;
    try {
      const projectCode =
        formData.bcsSourceType === BCS_SOURCE_CREATE
          ? buildCreatedBcsProjectCode(formData.name)
          : formData.bcsProjectCode;
      const bcsProject = buildCreateSpaceBcsProject(formData.bcsSourceType, projectCode);
      const request: CreateSpaceRequest = {
        name: formData.name,
        displayName: formData.displayName,
        description: formData.description,
        owner: formData.owner,
        labels: { ...formData.labels },
        bkBizId: formData.bkBizId,
        managers: formData.managers,
        ...(bcsProject ? { bcsProject } : {}),
      };
      const response = await submitCreateSpace(request);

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
    formData.bcsSourceType = BCS_SOURCE_NONE;
    formData.bcsProjectCode = '';
    formData.managers = currentUsername.value ? [currentUsername.value] : [];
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
      // 当前用户可能在本组件挂载后才就绪，打开时补一次预填
      if (formData.managers.length === 0 && currentUsername.value) {
        formData.managers = [currentUsername.value];
      }
    }
  });

  watch(
    () => formData.bcsSourceType,
    sourceType => {
      if (sourceType !== BCS_SOURCE_BIND) {
        formData.bcsProjectCode = '';
      }
    },
  );
</script>

<style scoped>
  :deep(.bk-radio-label) {
    display: inline-flex;
    align-items: center;
    font-size: 13px;
    line-height: 18px;
  }
</style>
