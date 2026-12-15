<template>
  <bk-form-item
    :label="t('容器项目')"
    property="bcsProjectCode"
    :required="required"
  >
    <bk-select
      v-model="selectedCode"
      clearable
      data-testid="bcs-project-select"
      :disabled="!bkBizId"
      filterable
      :loading="loading"
      :placeholder="bkBizId ? t('请选择') : t('请先选择关联业务')"
      :popover-options="{ disableTeleport: true }"
    >
      <bk-option
        v-for="project in projects"
        :key="project.projectCode"
        :label="formatBcsProjectLabel(project)"
        :value="project.projectCode"
      />
    </bk-select>

    <div
      v-if="bkBizId"
      class="mt-1.5 flex items-center justify-between gap-2 text-xs"
    >
      <span
        v-if="errorMessage"
        class="text-danger leading-normal flex-1"
      >
        {{ errorMessage }}
      </span>
      <span
        v-else-if="verifiedLabel"
        class="text-success leading-normal flex-1"
      >
        {{ t('已校验') }}：{{ verifiedLabel }}
      </span>
      <span
        v-else
        class="text-text-light"
      >
        {{ t('列表未找到或项目过多？') }}
      </span>
      <bk-button
        data-testid="bcs-project-exact-toggle"
        size="small"
        text
        theme="primary"
        @click="showExactLookup = !showExactLookup"
      >
        {{ showExactLookup ? t('收起精确查询') : t('按项目标识精确查询') }}
      </bk-button>
    </div>

    <div
      v-if="bkBizId && showExactLookup"
      class="mt-2 p-2.5 rounded-[2px] bg-[#FAFBFD] border border-line-soft flex flex-col gap-1.5"
    >
      <div class="flex items-center gap-2">
        <bk-input
          v-model="manualCode"
          clearable
          data-testid="bcs-project-exact-input"
          :placeholder="t('输入 BCS 项目英文标识（projectCode），按单项目接口校验')"
          @enter="lookupByProjectCode"
        />
        <bk-button
          data-testid="bcs-project-exact-submit"
          :disabled="!manualCode.trim()"
          :loading="lookupLoading"
          outline
          theme="primary"
          @click="lookupByProjectCode"
        >
          {{ t('查询校验') }}
        </bk-button>
      </div>
      <p
        v-if="lookupError"
        class="m-0 text-xs text-danger leading-normal"
      >
        {{ lookupError }}
      </p>
    </div>
  </bk-form-item>
</template>

<script setup lang="ts">
  import { ref, watch } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { extractErrorMessage } from '@/api/errors';
  import { ListAuthorizedBcsProjects } from '@/api/spaceservice/api';

  import type { BcsProject } from '@/api/spaceservice/types';

  const props = defineProps<{
    bkBizId?: number;
    required?: boolean;
  }>();

  const selectedCode = defineModel<string>({ default: '' });

  const { t } = useI18n();

  const projects = ref<BcsProject[]>([]);
  const loading = ref(false);
  const errorMessage = ref('');
  const showExactLookup = ref(false);
  const manualCode = ref('');
  const lookupLoading = ref(false);
  const lookupError = ref('');
  const verifiedLabel = ref('');
  // 业务可被快速切换，用序号丢弃过期响应，避免旧业务的项目列表覆盖新业务
  let latestFetchId = 0;

  const formatBcsProjectLabel = (project: BcsProject) => `${project.projectName || ''} (${project.projectCode || ''})`;

  const fetchAuthorizedProjects = async (bkBizId: number) => {
    const fetchId = ++latestFetchId;
    errorMessage.value = '';
    loading.value = true;
    try {
      const res = await ListAuthorizedBcsProjects({ bkBizId });
      if (fetchId !== latestFetchId) return;
      projects.value = res.projects || [];
    } catch (e: unknown) {
      if (fetchId !== latestFetchId) return;
      projects.value = [];
      errorMessage.value = extractErrorMessage(e);
      // 列表拉取失败（如权限项目过多触发 gRPC 50MB 上限）时自动展开按 projectCode 精确校验入口
      showExactLookup.value = true;
    } finally {
      if (fetchId === latestFetchId) {
        loading.value = false;
      }
    }
  };

  const lookupByProjectCode = async () => {
    const code = manualCode.value.trim();
    if (!props.bkBizId || !code) return;
    lookupLoading.value = true;
    lookupError.value = '';
    try {
      const res = await ListAuthorizedBcsProjects({
        bkBizId: props.bkBizId,
        projectCode: code,
      });
      const matched = (res.projects || [])[0];
      if (!matched || !matched.projectCode) {
        lookupError.value = t('未找到匹配的 BCS 项目，请检查项目英文标识');
        return;
      }
      if (!projects.value.some(p => p.projectCode === matched.projectCode)) {
        projects.value = [matched, ...projects.value];
      }
      selectedCode.value = matched.projectCode;
      errorMessage.value = '';
      verifiedLabel.value = formatBcsProjectLabel(matched);
    } catch (e: unknown) {
      lookupError.value = extractErrorMessage(e);
    } finally {
      lookupLoading.value = false;
    }
  };

  watch(
    () => props.bkBizId,
    (bkBizId, previousBkBizId) => {
      // 项目归属业务，业务变了原选中值必然失效
      if (previousBkBizId !== undefined && bkBizId !== previousBkBizId) {
        selectedCode.value = '';
      }
      verifiedLabel.value = '';
      lookupError.value = '';
      if (!bkBizId) {
        latestFetchId += 1;
        projects.value = [];
        errorMessage.value = '';
        showExactLookup.value = false;
        return;
      }
      fetchAuthorizedProjects(bkBizId);
    },
    { immediate: true },
  );
</script>
