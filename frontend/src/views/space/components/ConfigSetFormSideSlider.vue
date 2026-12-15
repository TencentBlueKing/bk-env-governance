<template>
  <bk-sideslider
    :is-show="isShow"
    :quick-close="false"
    :title="title"
    :width="960"
    @closed="handleClose"
    @update:is-show="$emit('update:isShow', $event)"
  >
    <template #default>
      <div
        v-bkloading="{ loading: detailLoading }"
        class="pt-5 px-6 pb-3 flex flex-col gap-4"
      >
        <bk-form
          ref="formRef"
          form-type="vertical"
          :model="formData"
          :rules="formRules"
        >
          <div class="grid grid-cols-2 gap-x-4">
            <bk-form-item
              :label="t('配置集名称')"
              property="name"
              required
            >
              <bk-input
                v-model="formData.name"
                data-testid="configset-name"
                :disabled="isEdit"
                :placeholder="t('小写字母、数字与中划线，例如 kingswar-game')"
              />
            </bk-form-item>
            <bk-form-item :label="t('显示名称')">
              <bk-input
                v-model="formData.displayName"
                :disabled="readonly"
                :maxlength="256"
              />
            </bk-form-item>
          </div>
          <bk-form-item :label="t('描述')">
            <bk-input
              v-model="formData.description"
              :disabled="readonly"
              type="textarea"
            />
          </bk-form-item>
          <bk-form-item
            v-if="!readonly"
            :label="t('变更说明')"
          >
            <bk-input
              v-model="formData.memo"
              :maxlength="512"
              :placeholder="t('选填，记录在审计日志中')"
            />
          </bk-form-item>
        </bk-form>

        <div class="flex gap-4 min-h-[420px]">
          <div class="w-[260px] shrink-0 flex flex-col border border-border rounded-[2px]">
            <div class="flex items-center justify-between px-3 h-[36px] bg-[#F5F7FA] text-title">
              <span>{{ t('文件') }}（{{ formData.files.length }}）</span>
              <div
                v-if="!readonly"
                class="flex items-center gap-2"
              >
                <bk-button
                  data-testid="configset-add-group"
                  text
                  theme="primary"
                  @click="startAddGroup"
                >
                  {{ t('新增分组') }}
                </bk-button>
                <bk-button
                  data-testid="configset-add-file"
                  text
                  theme="primary"
                  @click="addFile()"
                >
                  {{ t('新增文件') }}
                </bk-button>
              </div>
            </div>
            <div
              v-if="addingGroup && !readonly"
              class="flex items-center gap-1.5 px-2 py-1.5 bg-[#FAFBFD] border-b border-border"
            >
              <bk-input
                v-model="newGroupName"
                class="flex-1"
                data-testid="configset-new-group-input"
                :maxlength="MAX_CONFIG_SET_GROUP_LENGTH"
                :placeholder="t('输入分组名称，回车确认')"
                @enter="confirmAddGroup"
              />
              <bk-button
                data-testid="configset-confirm-add-group"
                text
                theme="primary"
                @click="confirmAddGroup"
              >
                {{ t('确定') }}
              </bk-button>
              <bk-button
                data-testid="configset-cancel-add-group"
                text
                @click="cancelAddGroup"
              >
                {{ t('取消') }}
              </bk-button>
            </div>
            <div class="flex-1 overflow-auto">
              <div
                v-for="section in fileGroups"
                :key="section.key || '__ungrouped__'"
                class="border-b border-[#F0F1F5] last:border-b-0"
                data-testid="configset-group-section"
              >
                <div
                  class="flex items-center justify-between px-3 h-[30px] bg-[#FAFBFD] hover:bg-[#F0F1F5] select-none text-xs text-title font-medium"
                >
                  <div
                    class="flex items-center gap-1 min-w-0 flex-1 cursor-pointer h-full"
                    data-testid="configset-group-header"
                    @click="toggleGroupCollapse(section.key)"
                  >
                    <span class="text-sub w-3 inline-block text-center">{{
                      isGroupCollapsed(section.key) ? '▸' : '▾'
                    }}</span>
                    <span class="truncate">{{ section.label }}</span>
                    <span class="text-sub shrink-0">（{{ section.items.length }}）</span>
                  </div>
                  <bk-button
                    v-if="!readonly"
                    data-testid="configset-group-add-file"
                    text
                    theme="primary"
                    @click="addFile(section.key)"
                  >
                    +
                  </bk-button>
                </div>
                <ul
                  v-show="!isGroupCollapsed(section.key)"
                  class="m-0 p-0 list-none"
                >
                  <li
                    v-for="item in section.items"
                    :key="item.index"
                    :class="[
                      'flex items-center justify-between pl-6 pr-3 h-[32px] cursor-pointer text-xs',
                      item.index === activeIndex ? 'bg-[#E1ECFF] text-primary' : 'hover:bg-[#F5F7FA]',
                    ]"
                    data-testid="configset-file-item"
                    @click="selectFile(item.index)"
                  >
                    <span class="truncate">{{ item.file.name || t('未命名文件') }}</span>
                    <bk-button
                      v-if="!readonly"
                      text
                      theme="primary"
                      @click.stop="removeFile(item.index)"
                    >
                      {{ t('删除') }}
                    </bk-button>
                  </li>
                </ul>
              </div>
            </div>
          </div>

          <div
            v-if="activeFile"
            class="flex-1 min-w-0 flex flex-col gap-2"
          >
            <div class="flex gap-3">
              <bk-input
                v-model="activeFile.name"
                class="!w-[220px]"
                data-testid="configset-file-name"
                :disabled="readonly"
                :placeholder="t('文件名，如 start.sh')"
              />
              <bk-input
                v-model="activeFile.group"
                class="!w-[180px]"
                data-testid="configset-file-group"
                :disabled="readonly"
                :maxlength="MAX_CONFIG_SET_GROUP_LENGTH"
                :placeholder="t('所属分组（选填）')"
              />
              <bk-input
                v-model="activeFile.description"
                class="flex-1"
                :disabled="readonly"
                :placeholder="t('文件描述（选填）')"
              />
            </div>
            <div
              v-if="!readonly && availableGroups.length"
              class="flex flex-wrap items-center gap-1.5 text-xs text-sub"
              data-testid="configset-group-quick-bar"
            >
              <span>{{ t('切换分组') }}：</span>
              <button
                v-for="groupName in availableGroups"
                :key="groupName"
                :class="[
                  'px-2 py-0.5 rounded-[2px] border text-xs cursor-pointer bg-transparent',
                  activeFile.group?.trim() === groupName
                    ? 'border-primary text-primary bg-[#E1ECFF]'
                    : 'border-border text-content hover:border-primary hover:text-primary',
                ]"
                data-testid="configset-group-chip"
                type="button"
                @click="assignActiveFileGroup(groupName)"
              >
                {{ groupName }}
              </button>
              <button
                v-if="activeFile.group?.trim()"
                class="px-2 py-0.5 rounded-[2px] border border-border text-xs text-sub cursor-pointer bg-transparent hover:text-primary"
                data-testid="configset-group-clear"
                type="button"
                @click="assignActiveFileGroup('')"
              >
                {{ t('未分组') }}
              </button>
            </div>
            <div class="flex items-center justify-between text-xs text-sub">
              <span class="font-mono truncate">{{ activeExpression }}</span>
              <bk-button
                v-if="formData.name && activeFile.name"
                text
                theme="primary"
                @click="copyExpression"
              >
                {{ t('复制引用') }}
              </bk-button>
            </div>
            <textarea
              v-model="activeFile.content"
              class="configset-editor flex-1 min-h-[360px] w-full p-3 font-mono text-xs leading-5 border border-border rounded-[2px] resize-none outline-none focus:border-primary"
              data-testid="configset-file-content"
              :readonly="readonly"
              spellcheck="false"
            />
          </div>
          <div
            v-else
            class="flex-1 flex-center text-sub"
          >
            {{ t('请新增文件') }}
          </div>
        </div>

        <div
          v-if="isEdit"
          class="flex flex-col gap-2"
        >
          <span class="text-title font-bold"
            >{{ t('引用方')
            }}<template v-if="!referenceError && !detailLoading">（{{ references.length }}）</template></span
          >
          <div
            v-if="referenceError"
            class="text-sub text-xs"
          >
            {{ t('引用信息加载失败') }}
            <bk-button
              text
              theme="primary"
              @click="loadReferences"
              >{{ t('重试') }}</bk-button
            >
          </div>
          <div
            v-else-if="!detailLoading && !references.length"
            class="text-sub text-xs"
          >
            {{ t('暂无引用') }}
          </div>
          <ul
            v-else
            class="m-0 p-0 list-none text-xs flex flex-col gap-1"
            data-testid="configset-references"
          >
            <li
              v-for="item in references"
              :key="item.componentId"
            >
              {{ item.environmentName || t('公共组件') }} / {{ item.componentName }}
            </li>
          </ul>
        </div>
      </div>
    </template>
    <template #footer>
      <div class="flex items-center justify-between gap-6">
        <span
          v-if="isEdit"
          class="text-xs text-sub truncate"
        >
          {{ t('保存后在组件下次发布时生效') }}
        </span>
        <span v-else />
        <div class="flex gap-3">
          <bk-button @click="handleClose">{{ readonly ? t('关闭') : t('取消') }}</bk-button>
          <bk-button
            v-if="!readonly"
            data-testid="configset-submit"
            :loading="submitLoading"
            theme="primary"
            @click="handleSubmit"
          >
            {{ t('保存') }}
          </bk-button>
        </div>
      </div>
    </template>
  </bk-sideslider>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';

  import { useClipboard } from '@vueuse/core';
  import { type Form, Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import {
    type ConfigSetFileDraft,
    collectConfigSetGroups,
    CONFIG_SET_NAME_PATTERN,
    configSetFileExpression,
    groupConfigSetFiles,
    MAX_CONFIG_SET_GROUP_LENGTH,
    validateConfigSetFiles,
  } from './configSetForm';
  import { CreateConfigSet, GetConfigSet, ListConfigSetReferences, UpdateConfigSet } from '@/api/configsetservice/api';

  import type { ConfigSetReference } from '@/api/environmentservice/types';

  const props = defineProps<{
    /** 编辑的配置集名称；为空时为新建 */
    configSetName?: string;
    isShow: boolean;
    readonly?: boolean;
    spaceId: string;
  }>();

  const emit = defineEmits<{
    success: [];
    'update:isShow': [value: boolean];
  }>();

  const { t } = useI18n();
  const { copy } = useClipboard({ legacy: true });

  const formRef = ref<InstanceType<typeof Form> | null>(null);
  const submitLoading = ref(false);
  const detailLoading = ref(false);
  // 编辑时读取到的内部版本号，仅用于并发冲突检测，不向用户展示
  const baseVersion = ref(0);
  const referenceError = ref(false);
  const references = ref<ConfigSetReference[]>([]);
  const activeIndex = ref(0);
  const customGroups = ref<string[]>([]);
  const collapsedGroups = ref<Set<string>>(new Set());
  const addingGroup = ref(false);
  const newGroupName = ref('');

  const formData = reactive({
    name: '',
    displayName: '',
    description: '',
    memo: '',
    files: [] as ConfigSetFileDraft[],
  });

  const isEdit = computed(() => !!props.configSetName);
  const title = computed(() => {
    if (!isEdit.value) return t('新建配置集');
    return props.readonly ? t('查看配置集') : t('编辑配置集');
  });
  const activeFile = computed(() => formData.files[activeIndex.value]);
  const activeExpression = computed(() =>
    formData.name && activeFile.value?.name ? configSetFileExpression(formData.name, activeFile.value.name) : '',
  );
  const availableGroups = computed(() => collectConfigSetGroups(formData.files, customGroups.value));
  const fileGroups = computed(() => groupConfigSetFiles(formData.files, t('未分组'), customGroups.value));

  const formRules = computed(() => ({
    name: [
      { required: true, message: t('请输入配置集名称'), trigger: 'blur' },
      {
        validator: (value: string) => CONFIG_SET_NAME_PATTERN.test(value),
        message: t('名称须为小写字母、数字或中划线，以字母或数字开头和结尾'),
        trigger: 'blur',
      },
    ],
  }));

  const reset = () => {
    formData.name = props.configSetName || '';
    formData.displayName = '';
    formData.description = '';
    formData.memo = '';
    formData.files = isEdit.value ? [] : [{ name: '', content: '', description: '', group: '' }];
    activeIndex.value = 0;
    baseVersion.value = 0;
    referenceError.value = false;
    references.value = [];
    customGroups.value = [];
    collapsedGroups.value = new Set();
    addingGroup.value = false;
    newGroupName.value = '';
    formRef.value?.clearValidate?.();
  };

  const loadReferences = async () => {
    if (!props.configSetName) return;
    try {
      const result = await ListConfigSetReferences({ spaceId: props.spaceId, name: props.configSetName });
      references.value = result.references || [];
      referenceError.value = false;
    } catch {
      referenceError.value = true;
    }
  };

  const loadDetail = async () => {
    if (!props.configSetName) return;
    detailLoading.value = true;
    try {
      const [detail] = await Promise.all([
        GetConfigSet({ spaceId: props.spaceId, name: props.configSetName }),
        loadReferences(),
      ]);
      const configSet = detail.configSet || {};
      formData.displayName = configSet.displayName || '';
      formData.description = configSet.description || '';
      formData.files = (configSet.files || []).map(file => ({
        name: file.name || '',
        content: file.content || '',
        description: file.description || '',
        group: file.group || '',
      }));
      baseVersion.value = configSet.latestVersion || 0;
    } catch {
      // 错误由 http-client 统一提示
    } finally {
      detailLoading.value = false;
    }
  };

  watch(
    () => props.isShow,
    show => {
      if (!show) return;
      reset();
      loadDetail();
    },
    { immediate: true },
  );

  const isGroupCollapsed = (groupKey: string) => collapsedGroups.value.has(groupKey);

  const toggleGroupCollapse = (groupKey: string) => {
    const next = new Set(collapsedGroups.value);
    if (next.has(groupKey)) {
      next.delete(groupKey);
    } else {
      next.add(groupKey);
    }
    collapsedGroups.value = next;
  };

  const ensureGroupExpanded = (groupKey: string) => {
    if (!collapsedGroups.value.has(groupKey)) return;
    const next = new Set(collapsedGroups.value);
    next.delete(groupKey);
    collapsedGroups.value = next;
  };

  const selectFile = (index: number) => {
    activeIndex.value = index;
    const groupKey = formData.files[index]?.group?.trim() || '';
    ensureGroupExpanded(groupKey);
  };

  const startAddGroup = () => {
    addingGroup.value = true;
    newGroupName.value = '';
  };

  const cancelAddGroup = () => {
    addingGroup.value = false;
    newGroupName.value = '';
  };

  const confirmAddGroup = () => {
    const trimmed = newGroupName.value.trim();
    if (!trimmed) {
      Message({ theme: 'warning', message: t('请输入分组名称') });
      return;
    }
    if (!customGroups.value.includes(trimmed)) {
      customGroups.value.push(trimmed);
    }
    ensureGroupExpanded(trimmed);
    if (activeFile.value && !activeFile.value.group?.trim()) {
      activeFile.value.group = trimmed;
    }
    addingGroup.value = false;
    newGroupName.value = '';
  };

  const assignActiveFileGroup = (groupName: string) => {
    if (!activeFile.value) return;
    activeFile.value.group = groupName;
    ensureGroupExpanded(groupName.trim());
  };

  const addFile = (group?: string) => {
    const targetGroup = typeof group === 'string' ? group.trim() : activeFile.value?.group?.trim() || '';
    formData.files.push({ name: '', content: '', description: '', group: targetGroup });
    activeIndex.value = formData.files.length - 1;
    ensureGroupExpanded(targetGroup);
  };

  const removeFile = (index: number) => {
    formData.files.splice(index, 1);
    activeIndex.value = Math.min(activeIndex.value, Math.max(0, formData.files.length - 1));
  };

  const copyExpression = async () => {
    if (!activeExpression.value) return;
    await copy(activeExpression.value);
    Message({ theme: 'success', message: t('引用已复制') });
  };

  const handleClose = () => emit('update:isShow', false);

  const handleSubmit = async () => {
    const valid = await formRef.value?.validate?.().catch(() => false);
    if (valid === false) return;
    const fileError = validateConfigSetFiles(formData.files);
    if (fileError) {
      Message({ theme: 'error', message: t(fileError.key, fileError.params || {}) });
      return;
    }
    const files = formData.files.map(file => {
      const group = file.group?.trim();
      return {
        name: file.name,
        content: file.content,
        description: file.description || undefined,
        ...(group ? { group } : {}),
      };
    });
    submitLoading.value = true;
    try {
      if (isEdit.value) {
        const resp = await UpdateConfigSet({
          spaceId: props.spaceId,
          name: formData.name,
          expectedVersion: baseVersion.value,
          displayName: formData.displayName.trim(),
          description: formData.description,
          memo: formData.memo.trim() || undefined,
          files,
        });
        Message({
          theme: 'success',
          message: resp.versionCreated ? t('配置集已保存') : t('文件无变化，仅更新基本信息'),
        });
      } else {
        await CreateConfigSet({
          spaceId: props.spaceId,
          name: formData.name.trim(),
          displayName: formData.displayName.trim() || undefined,
          description: formData.description || undefined,
          memo: formData.memo.trim() || undefined,
          files,
        });
        Message({ theme: 'success', message: t('配置集已创建') });
      }
      emit('success');
      handleClose();
    } catch {
      // 错误由 http-client 统一提示（含版本冲突）
    } finally {
      submitLoading.value = false;
    }
  };
</script>

<style scoped>
  .configset-editor {
    tab-size: 2;
  }
</style>
