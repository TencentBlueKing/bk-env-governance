<template>
  <div
    v-if="!config?.bkrepo"
    class="wb-alert wb-alert-warn"
  >
    {{ t('当前空间尚未绑定 BKRepo 制品仓库，请由空间管理员前往配置。') }}
    <router-link :to="routePaths.spaceDetail(spaceId, 'credentials')">{{ t('凭证管理') }}</router-link>
    · <router-link :to="routePaths.spaceDetail(spaceId, 'settings')">{{ t('空间设置') }}</router-link>
  </div>
  <template v-else>
    <div class="grid grid-cols-2 gap-3">
      <label
        >{{ t('分支') }}
        <bk-select
          v-model="branch"
          :clearable="false"
          filterable
          :loading="branchList.loading.value"
        >
          <bk-option
            v-for="name in branchList.data.value"
            :key="name"
            :label="name"
            :value="name"
          />
        </bk-select>
      </label>
      <label
        >{{ t('构建版本') }}
        <bk-select
          v-model="version"
          :clearable="false"
          :disabled="!branch"
          filterable
          :loading="versionList.loading.value"
        >
          <bk-option
            v-for="name in versionList.data.value"
            :key="name"
            :label="name"
            :value="name"
          />
        </bk-select>
      </label>
    </div>
    <div
      v-if="error"
      class="text-danger"
      role="alert"
    >
      {{ error }}
      <bk-button
        text
        theme="primary"
        @click="reload++"
        >{{ t('重新加载') }}</bk-button
      >
    </div>
    <p
      v-else-if="detail.loading.value"
      class="text-text-light"
    >
      {{ t('正在读取版本清单…') }}
    </p>
    <dl
      v-if="manifest"
      class="grid gap-1.5 m-0 text-xs break-all"
    >
      <div>
        {{ t('版本清单') }}
        <code>/packages/{{ manifest.bk_biz_id }}/{{ manifest.branch }}/{{ manifest.version }}/manifest.json</code>
      </div>
      <div v-if="manifest.remark">{{ t('变更说明') }} · {{ manifest.remark }}</div>
      <div v-if="manifest.git_commit">
        Git commit · <code>{{ manifest.git_commit }}</code>
      </div>
      <div v-if="manifest.tcaplus">
        Tcaplus · <code>{{ manifest.tcaplus.bkrepo_path }}</code>
      </div>
      <div
        v-for="file in packageFiles"
        :key="file.name"
      >
        BKRepo · <code>{{ file.bkrepo_path }}</code>
      </div>
      <div v-if="manifest.package?.cfs_path">
        CFS · <code>{{ manifest.package.cfs_path }}</code>
      </div>
      <div v-if="manifest.image">
        {{ t('镜像') }} · <code>{{ manifest.image.url }}</code>
      </div>
    </dl>
  </template>
</template>

<script setup lang="ts">
  import { computed, ref, shallowRef, watch } from 'vue';

  import { useI18n } from 'vue-i18n';

  import {
    type ArtifactBindings,
    type AvatarManifest,
    getArtifactManifest,
    listArtifactNames,
    releaseErrorMessage,
  } from '../release';
  import { routePaths } from '@/router/constants';

  const props = defineProps<{ config: ArtifactBindings | null; spaceId: string }>();
  const emit = defineEmits<{ selected: [value: AvatarManifest | null] }>();
  const { t } = useI18n();
  const branch = ref('');
  const version = ref('');
  const reload = ref(0);
  const scope = computed(() => (props.config?.bkrepo ? props.spaceId : ''));

  function useArtifactQuery<T>(key: () => string[], empty: T, fetch: (signal: AbortSignal) => Promise<T>) {
    const data = shallowRef(empty);
    const error = ref('');
    const loading = ref(false);
    watch(
      () => [reload.value, props.config?.bkrepo, ...key()],
      async (_, __, onCleanup) => {
        const request = new AbortController();
        onCleanup(() => request.abort());
        data.value = empty;
        error.value = '';
        loading.value = key().every(Boolean);
        if (!loading.value) return;
        try {
          const result = await fetch(request.signal);
          if (!request.signal.aborted) data.value = result;
        } catch (err) {
          if (!request.signal.aborted) error.value = releaseErrorMessage(err);
        } finally {
          if (!request.signal.aborted) loading.value = false;
        }
      },
      { immediate: true },
    );
    return { data, error, loading };
  }

  watch([scope, () => props.config?.bkrepo], () => {
    branch.value = '';
  });
  watch(branch, () => {
    version.value = '';
  });
  const branchList = useArtifactQuery(
    () => [scope.value],
    [] as string[],
    signal => listArtifactNames(scope.value, undefined, signal),
  );
  const versionList = useArtifactQuery(
    () => [scope.value, branch.value],
    [] as string[],
    signal => listArtifactNames(scope.value, branch.value, signal),
  );
  const detail = useArtifactQuery<AvatarManifest | null>(
    () => [scope.value, branch.value, version.value],
    null,
    signal => getArtifactManifest(scope.value, branch.value, version.value, signal),
  );
  const manifest = detail.data;
  const packageFiles = computed(() => manifest.value?.package?.artifacts?.filter(file => file.bkrepo_path) || []);
  const error = computed(() => branchList.error.value || versionList.error.value || detail.error.value);
  watch(manifest, value => emit('selected', value));
</script>
