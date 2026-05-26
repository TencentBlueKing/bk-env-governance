<template>
  <bk-sideslider
    :is-show="isShow"
    :quick-close="false"
    :title="t('新增成员')"
    :width="960"
    @closed="handleClose"
    @update:is-show="$emit('update:isShow', $event)"
  >
    <template #default>
      <div class="pt-5 px-6 pb-3">
        <bk-form
          ref="formRef"
          form-type="vertical"
          :model="formData"
          :rules="formRules"
        >
          <bk-form-item
            :label="t('用户 ID')"
            property="userId"
            required
          >
            <UserSelector
              v-model="formData.userId"
              @change="handleUserChange"
            />
          </bk-form-item>

          <bk-form-item
            :label="t('用户名称')"
            property="userName"
            required
          >
            <bk-input
              v-model="formData.userName"
              clearable
              :placeholder="t('请输入用户名称')"
            />
          </bk-form-item>

          <bk-form-item :label="t('用户邮箱')">
            <bk-input
              v-model="formData.userEmail"
              clearable
              :placeholder="t('请输入用户邮箱')"
              type="email"
            />
          </bk-form-item>

          <bk-form-item
            :label="t('角色')"
            property="role"
            required
          >
            <bk-radio-group v-model="formData.role">
              <bk-radio
                v-for="role in roles"
                :key="role.code"
                :label="role.code"
              >
                {{ role.name }}
              </bk-radio>
            </bk-radio-group>
            <PermissionModel
              v-model:roles="roles"
              :active-role="formData.role"
              class="!p-0"
              @change="handleRoleChange"
            />
          </bk-form-item>
        </bk-form>
      </div>
    </template>
    <template #footer>
      <div class="flex justify-end gap-3">
        <bk-button @click="handleClose">{{ t('取消') }}</bk-button>
        <bk-button
          :loading="submitLoading"
          theme="primary"
          @click="handleSubmit"
        >
          {{ t('确认') }}
        </bk-button>
      </div>
    </template>
  </bk-sideslider>
</template>

<script setup lang="ts">
  import { computed, reactive, ref } from 'vue';

  import { type Form, Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import PermissionModel from './PermissionModel.vue';
  import { AddMember } from '@/api/memberservice/api';
  import { Role } from '@/api/memberservice/types';
  import UserSelector from '@/components/common/UserSelector.vue';

  interface User {
    bk_username: string;
    data_source_type: string;
    display_name: string;
    full_name: string;
    id: string;
    login_name: string;
    name: string;
    owner_tenant_id: string;
    status: string;
    tenantId: string;
    type: string;
  }

  const props = defineProps<{
    isShow: boolean;
    spaceId: string;
  }>();

  const emit = defineEmits<{
    success: [];
    'update:isShow': [value: boolean];
  }>();

  const { t } = useI18n();

  const formRef = ref<InstanceType<typeof Form> | null>(null);
  const submitLoading = ref(false);
  const roles = ref<Role[]>([]);

  const ENVIRONMENT_SCOPE_ROLES = new Set(['env_admin', 'developer', 'operator']);

  const formData = reactive({
    userId: '',
    userName: '',
    userEmail: '',
    role: 'space_admin',
  });

  const formRules = computed(() => ({
    userId: [{ required: true, message: t('请输入用户ID'), trigger: 'blur' }],
    userName: [{ required: true, message: t('请输入用户名称'), trigger: 'blur' }],
    role: [{ required: true, message: t('请选择角色'), trigger: 'change' }],
  }));

  const needEnvironmentScope = computed(() => {
    return ENVIRONMENT_SCOPE_ROLES.has(formData.role);
  });

  const handleRoleChange = (role: string) => {
    formData.role = role;
  };

  const resetForm = () => {
    formData.userId = '';
    formData.userName = '';
    formData.userEmail = '';
    formData.role = 'space_admin';
  };

  const handleClose = () => {
    emit('update:isShow', false);
    resetForm();
  };

  const ERROR_MESSAGE_MAP = computed<Record<string, string>>(() => ({
    'MBR-VAL-001': t('参数校验失败，请检查输入'),
    'MBR-VAL-002': t('无效的角色，请刷新后重试'),
    'MBR-VAL-004': t('无效的权限范围配置'),
    'MBR-CONF-001': t('该用户已是空间成员'),
    'MBR-QUOTA-001': t('成员数量已达上限'),
    'MBR-PERM-001': t('无权限执行该操作'),
  }));

  const handleSubmit = async () => {
    const valid = await formRef.value?.validate?.().catch(() => false);
    if (!valid) return;

    submitLoading.value = true;
    const scopeType = needEnvironmentScope.value ? 'environment' : 'space';

    await AddMember({
      spaceId: props.spaceId,
      userId: formData.userId,
      userName: formData.userName,
      userEmail: formData.userEmail || undefined,
      role: formData.role,
      scope: {
        type: scopeType,
        environmentIds: [],
      },
    })
      .then(() => {
        Message({ theme: 'success', message: t('成员添加成功') });
        emit('success');
        handleClose();
      })
      .catch((e: unknown) => {
        const errorCode =
          (e as { message?: string; response?: { data?: { message?: string } } })?.response?.data?.message ||
          (e as Error)?.message ||
          '';
        const friendlyMessage = ERROR_MESSAGE_MAP.value[errorCode];
        Message({ theme: 'error', message: friendlyMessage || errorCode || t('添加失败') });
      })
      .finally(() => {
        submitLoading.value = false;
      });
  };

  const handleUserChange = (user: User) => {
    if (!formData.userName && formData.userId) {
      formData.userName = user.name;
    }
  };
</script>
