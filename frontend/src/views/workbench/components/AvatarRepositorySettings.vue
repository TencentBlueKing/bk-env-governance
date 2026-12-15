<template>
  <BcsContent :title="t('Avatar 制品仓库')">
    <form
      class="grid grid-cols-1 sm:grid-cols-2 gap-3.5 max-w-[680px] text-xs"
      @submit.prevent="save"
    >
      <div class="flex flex-col gap-1">
        <div class="flex items-center justify-between gap-2">
          <span class="font-medium text-title">{{ t('BKRepo 凭证') }}</span>
          <router-link
            class="text-[#3a84ff] no-underline hover:underline"
            :to="routePaths.spaceDetail(spaceId, 'credentials')"
            >{{ t('前往凭证管理') }}</router-link
          >
        </div>
        <bk-select
          v-model="credentialId"
          :disabled="!config.isSpaceAdmin"
          filterable
        >
          <bk-option
            v-for="item in credentials.filter(c => c.type === 'generic')"
            :key="item.id"
            :label="item.displayName || item.name"
            :value="item.id"
          />
        </bk-select>
        <span class="text-[11px] text-text-light leading-relaxed">
          {{ t('新建「通用密钥」：密钥名填 OA 账号，密钥值填蓝盾制品库「个人令牌」。') }}
        </span>
      </div>
      <div class="flex flex-col gap-1">
        <span class="font-medium text-title">{{ t('业务 ID') }}</span>
        <bk-input
          v-model="bkBizId"
          :disabled="!config.isSpaceAdmin"
          :min="1"
          :placeholder="t('如 100148')"
          type="number"
        />
      </div>
      <div class="flex flex-col gap-1">
        <span class="font-medium text-title">{{ t('BKRepo 项目标识（project）') }}</span>
        <bk-input
          v-model="project"
          :disabled="!config.isSpaceAdmin"
          :placeholder="t('如 bkenv')"
        />
        <span class="text-[11px] text-text-light leading-relaxed">
          {{ t('填英文项目 ID，见蓝盾「项目管理」或 URL 中 /repo/{项目ID}。') }}
        </span>
      </div>
      <div class="flex flex-col gap-1">
        <span class="font-medium text-title">{{ t('通用仓库名称（repo）') }}</span>
        <bk-input
          v-model="repo"
          :disabled="!config.isSpaceAdmin"
          :placeholder="t('如 custom')"
        />
        <span class="text-[11px] text-text-light leading-relaxed">
          {{ t('填仓库英文名（自定义仓库填 custom），见 URL 中 repoName 参数。') }}
        </span>
      </div>
      <div class="flex flex-col gap-1 sm:col-span-2">
        <div class="flex items-center justify-between gap-2">
          <span class="font-medium text-title">{{ t('默认镜像拉取凭证（可选）') }}</span>
          <router-link
            class="text-[#3a84ff] no-underline hover:underline"
            :to="routePaths.spaceDetail(spaceId, 'credentials')"
            >{{ t('前往凭证管理') }}</router-link
          >
        </div>
        <bk-select
          v-model="imageCredential"
          :disabled="!config.isSpaceAdmin"
          filterable
        >
          <bk-option
            v-for="item in credentials.filter(c => c.type === 'generic')"
            :key="item.id"
            :label="item.displayName || item.name"
            :value="item.id"
          />
        </bk-select>
        <span class="text-[11px] text-text-light leading-relaxed">
          {{
            t('新建「通用密钥」：密钥名与密钥值取自腾讯软件源「我的 → 公共账户 / 我的token」（mirrors.tencent.com）。')
          }}
        </span>
      </div>
      <p
        v-if="!config.isSpaceAdmin"
        class="sm:col-span-2 m-0 text-text-light"
      >
        {{ t('仅空间管理员可修改仓库绑定配置。') }}
      </p>
      <p
        v-if="error"
        class="text-danger sm:col-span-2 m-0"
        role="alert"
      >
        {{ error }}
      </p>
      <div v-if="config.isSpaceAdmin">
        <bk-button
          :loading="saving"
          theme="primary"
          @click="save"
          >{{ t('保存仓库绑定') }}</bk-button
        >
      </div>
    </form>
  </BcsContent>
</template>

<script setup lang="ts">
  import { ref, watch } from 'vue';

  import { Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';

  import { type AvatarConfig, releaseErrorMessage } from '../release';
  import { ListCredentials } from '@/api/credentialservice/api';
  import BcsContent from '@/components/common/BcsContent.vue';
  import { useSpaceWorkbench } from '@/composables/useSpaceWorkbench';
  import { routePaths } from '@/router/constants';

  import type { Credential } from '@/api/credentialservice/types';

  const props = defineProps<{ config: AvatarConfig; spaceId: string }>();
  const { t } = useI18n();
  const workbench = useSpaceWorkbench();
  const credentials = ref<Credential[]>([]);
  const saving = ref(false);
  const error = ref('');
  const credentialId = ref('');
  const project = ref('');
  const repo = ref('');
  const bkBizId = ref('');
  const imageCredential = ref('');
  watch(
    () => props.config,
    cfg => {
      credentialId.value = cfg.bkrepo?.credentialId || '';
      project.value = cfg.bkrepo?.project || '';
      repo.value = cfg.bkrepo?.repo || '';
      bkBizId.value = String(cfg.bkrepo?.bkBizId || '');
      imageCredential.value = cfg.imagePullCredentialId || '';
    },
    { immediate: true },
  );

  watch(
    () => [props.spaceId, props.config.isSpaceAdmin] as const,
    async ([spaceId, admin], _, onCleanup) => {
      credentials.value = [];
      error.value = '';
      if (!admin) return;
      const request = new AbortController();
      onCleanup(() => request.abort());
      try {
        const items: Credential[] = [];
        for (let page = 1; ; page++) {
          const result = await ListCredentials(
            { spaceId, page, pageSize: 100, status: 'active' },
            { signal: request.signal },
          );
          if (request.signal.aborted) return;
          items.push(...(result.credentials || []));
          if (!result.credentials?.length || items.length >= Number(result.total || 0)) break;
        }
        credentials.value = items;
      } catch (err) {
        if (!request.signal.aborted) error.value = releaseErrorMessage(err);
      }
    },
    { immediate: true },
  );

  async function save() {
    if (saving.value || !props.config.isSpaceAdmin) return;
    const binding = {
      credentialId: credentialId.value || '',
      project: project.value.trim(),
      repo: repo.value.trim(),
      bkBizId: Number(bkBizId.value),
    };
    if (
      Object.values(binding).some(Boolean) &&
      (!binding.credentialId ||
        !binding.project ||
        !binding.repo ||
        !Number.isSafeInteger(binding.bkBizId) ||
        binding.bkBizId <= 0)
    ) {
      error.value = t('请完整填写 BKRepo 凭证、项目标识、仓库名称和正整数业务 ID');
      return;
    }
    saving.value = true;
    error.value = '';
    try {
      await workbench.saveConfig(props.spaceId, {
        packId: props.config.packId,
        bkrepo: binding,
        imagePullCredentialId: imageCredential.value || '',
      });
      Message({ theme: 'success', message: t('仓库绑定已保存') });
    } catch (err) {
      error.value = releaseErrorMessage(err);
    } finally {
      saving.value = false;
    }
  }
</script>
