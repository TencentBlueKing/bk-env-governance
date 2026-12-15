<template>
  <bk-sideslider
    :is-show="isShow"
    :quick-close="false"
    :title="isEdit ? t('编辑凭证') : t('新建凭证')"
    :width="640"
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
            :label="t('凭证名称')"
            property="name"
            required
          >
            <bk-input
              v-model="formData.name"
              clearable
              :disabled="isEdit"
              :placeholder="t('小写字母、数字、中划线，以字母开头')"
            />
          </bk-form-item>

          <bk-form-item :label="t('显示名称')">
            <bk-input
              v-model="formData.displayName"
              clearable
              :placeholder="t('选填，不填时展示凭证名称')"
            />
          </bk-form-item>

          <bk-form-item :label="t('描述')">
            <bk-input
              v-model="formData.description"
              :maxlength="256"
              :placeholder="t('请输入描述')"
              type="textarea"
            />
          </bk-form-item>

          <bk-form-item
            :label="t('凭证类型')"
            property="type"
            required
          >
            <bk-select
              v-model="formData.type"
              :clearable="false"
              :disabled="isEdit"
              :loading="typesLoading"
            >
              <bk-option
                v-for="item in types"
                :id="item.code"
                :key="item.code"
                :name="item.name || item.code"
              />
            </bk-select>
            <p
              v-if="formData.type === GENERIC_TYPE"
              class="m-0 mt-1 text-xs text-text-light"
            >
              {{ t('用于账号密码类凭证（如 BKRepo）时，密钥名填写用户名，密钥值填写密码或 Token') }}
            </p>
          </bk-form-item>

          <bk-form-item
            v-if="isEdit"
            :label="t('更新密钥')"
          >
            <bk-switcher
              v-model="formData.updateData"
              theme="primary"
            />
            <p class="m-0 mt-1 text-xs text-text-light">
              {{ t('密钥不可回显；开启后需重新填写全部密钥字段，保存时整体覆盖') }}
            </p>
          </bk-form-item>

          <template v-if="showDataFields">
            <bk-form-item
              v-for="field in fields"
              :key="field.key"
              :description="field.description"
              :label="field.title"
              :property="`data.${field.key}`"
              :required="field.required"
            >
              <bk-input
                v-model="formData.data[field.key]"
                autocomplete="new-password"
                :placeholder="field.description"
                :type="field.sensitive ? 'password' : 'text'"
              />
            </bk-form-item>
          </template>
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
  import { computed, reactive, ref, watch } from 'vue';

  import { type Form, Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { buildCredentialData, parseCredentialFields } from './credentialSchema';
  import { CreateCredential, UpdateCredential } from '@/api/credentialservice/api';

  import type { Credential, CredentialType } from '@/api/credentialservice/types';

  const props = defineProps<{
    /** 编辑的凭证；为空时为新建 */
    credential?: Credential | null;
    isShow: boolean;
    spaceId: string;
    types: CredentialType[];
    typesLoading?: boolean;
  }>();

  const emit = defineEmits<{
    success: [];
    'update:isShow': [value: boolean];
  }>();

  const GENERIC_TYPE = 'generic';
  const NAME_PATTERN = /^[a-z][a-z0-9-]{0,61}[a-z0-9]$/;

  const { t } = useI18n();

  const formRef = ref<InstanceType<typeof Form> | null>(null);
  const submitLoading = ref(false);

  const formData = reactive({
    name: '',
    displayName: '',
    description: '',
    type: '',
    updateData: false,
    data: {} as Record<string, string>,
  });

  const isEdit = computed(() => !!props.credential?.id);
  const showDataFields = computed(() => !isEdit.value || formData.updateData);

  const fields = computed(() => {
    const type = props.types.find(item => item.code === formData.type);
    return parseCredentialFields(type?.schema);
  });

  const formRules = computed(() => {
    const rules: Record<string, unknown[]> = {
      name: [
        { required: true, message: t('请输入凭证名称'), trigger: 'blur' },
        {
          validator: (value: string) => NAME_PATTERN.test(value),
          message: t('名称须为 2-63 位小写字母、数字或中划线，以字母开头、字母或数字结尾'),
          trigger: 'blur',
        },
      ],
      type: [{ required: true, message: t('请选择凭证类型'), trigger: 'change' }],
    };
    if (showDataFields.value) {
      for (const field of fields.value.filter(item => item.required)) {
        rules[`data.${field.key}`] = [
          {
            validator: () => !!(formData.data[field.key] ?? '').trim(),
            message: t('请输入{field}', { field: field.title }),
            trigger: 'blur',
          },
        ];
      }
    }
    return rules;
  });

  const resetForm = () => {
    const cred = props.credential;
    formData.name = cred?.name || '';
    formData.displayName = cred?.displayName || '';
    formData.description = cred?.description || '';
    formData.type = cred?.type || props.types.find(item => item.code === GENERIC_TYPE)?.code || '';
    formData.updateData = false;
    formData.data = {};
    formRef.value?.clearValidate?.();
  };

  watch(
    () => props.isShow,
    show => {
      if (show) resetForm();
    },
  );

  watch(
    () => formData.type,
    () => {
      formData.data = {};
    },
  );

  const handleClose = () => {
    emit('update:isShow', false);
  };

  const submit = () => {
    const data = showDataFields.value ? buildCredentialData(fields.value, formData.data) : undefined;
    if (isEdit.value) {
      return UpdateCredential({
        spaceId: props.spaceId,
        credentialId: props.credential!.id,
        displayName: formData.displayName.trim(),
        description: formData.description.trim(),
        data,
      });
    }
    return CreateCredential({
      spaceId: props.spaceId,
      name: formData.name.trim(),
      displayName: formData.displayName.trim() || undefined,
      description: formData.description.trim() || undefined,
      type: formData.type,
      data,
      scope: { type: 'space' },
    });
  };

  const handleSubmit = async () => {
    const valid = await formRef.value?.validate?.().catch(() => false);
    if (!valid) return;

    submitLoading.value = true;
    await submit()
      .then(() => {
        Message({ theme: 'success', message: isEdit.value ? t('凭证已更新') : t('凭证已创建') });
        emit('success');
        handleClose();
      })
      .catch(() => {})
      .finally(() => {
        submitLoading.value = false;
      });
  };
</script>
