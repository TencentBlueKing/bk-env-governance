<template>
  <bk-form-item
    :label="t('容器项目')"
    :required="required"
  >
    <bk-select
      v-model="selectedCode"
      clearable
      data-testid="bcs-project-select"
      filterable
      :loading="loading"
      :placeholder="t('请选择')"
      :popover-options="{ disableTeleport: true }"
    >
      <bk-option
        v-for="project in projects"
        :key="project.projectCode"
        :label="formatBcsProjectLabel(project)"
        :value="project.projectCode"
      />
    </bk-select>
    <p
      v-if="errorMessage"
      class="mt-1 text-xs text-danger leading-normal"
    >
      {{ errorMessage }}
    </p>
  </bk-form-item>
</template>

<script setup lang="ts">
  import { ref, watch } from 'vue';

  import { useI18n } from 'vue-i18n';

  import { ListBcsProjects } from '@/api/environmentservice/api';
  import { extractErrorMessage } from '@/api/errors';

  import type { BcsProject } from '@/api/environmentservice/types';

  const props = defineProps<{
    required?: boolean;
    spaceId: string;
  }>();

  const selectedCode = defineModel<string>({ default: '' });

  const { t } = useI18n();

  const projects = ref<BcsProject[]>([]);
  const loading = ref(false);
  const errorMessage = ref('');

  const formatBcsProjectLabel = (project: BcsProject) => `${project.projectName || ''} (${project.projectCode || ''})`;

  const fetchBcsProjects = async () => {
    errorMessage.value = '';
    loading.value = true;
    try {
      const res = await ListBcsProjects({ spaceId: props.spaceId });
      projects.value = res.projects || [];
    } catch (e: unknown) {
      projects.value = [];
      errorMessage.value = extractErrorMessage(e);
    } finally {
      loading.value = false;
    }
  };

  watch(
    () => props.spaceId,
    spaceId => {
      if (!spaceId) {
        projects.value = [];
        errorMessage.value = '';
        return;
      }
      fetchBcsProjects();
    },
    { immediate: true },
  );
</script>
