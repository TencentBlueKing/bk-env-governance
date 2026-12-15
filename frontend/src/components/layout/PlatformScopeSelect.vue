<template>
  <label class="inline-flex min-w-0 items-center gap-2 text-sm text-content">
    <span class="shrink-0">{{ t('查询范围') }}</span>
    <select
      class="h-8 min-w-32 max-w-65 border border-border rounded-sm bg-white px-2 text-content"
      :value="spaceId"
      @change="changeScope"
    >
      <option
        :disabled="!globalTemplates"
        value=""
      >
        {{ t(globalTemplates ? '平台模板' : '选择空间') }}
      </option>
      <option
        v-if="spaceId && !spaces.some(space => space.spaceId === spaceId)"
        :value="spaceId"
      >
        {{ spaceId }}
      </option>
      <option
        v-for="space in spaces"
        :key="space.spaceId"
        :value="space.spaceId"
      >
        {{ space.displayName || space.name || space.spaceId }}
      </option>
    </select>
  </label>
</template>

<script setup lang="ts">
  import { type Ref, inject, ref } from 'vue';

  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';

  import type { Space } from '@/api/spaceservice/types';

  defineProps<{ globalTemplates?: boolean; spaceId: string }>();
  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const spaces = inject<Ref<Space[]>>('availableSpaces', ref([]));

  function changeScope(event: Event) {
    const spaceId = (event.target as HTMLSelectElement).value;
    router.push({ path: route.path, query: { ...route.query, spaceId: spaceId || undefined } });
  }
</script>
