<template>
  <div class="p-6 pb-0 flex flex-col h-[calc(100%-52px)] overflow-y-auto">
    <!-- 404 状态 -->
    <div
      v-if="notFound"
      class="py-15 text-center"
    >
      <bk-exception
        scene="part"
        type="404"
      >
        <span>{{ t('组件不存在或已被删除') }}</span>
      </bk-exception>
    </div>

    <!-- 加载错误 -->
    <div
      v-else-if="errorMsg"
      class="py-15 text-center"
    >
      <p>{{ errorMsg }}</p>
      <button
        class="px-4 py-2 rounded-sm text-sm cursor-pointer border border-primary bg-primary text-white hover:opacity-90"
        @click="fetchDetail"
      >
        {{ t('重试') }}
      </button>
    </div>

    <!-- 详情内容 -->
    <template v-else-if="template">
      <!-- 页头 -->
      <div class="bg-white border border-border rounded-sm p-6 mb-6">
        <div class="flex items-center gap-4 mb-4">
          <div class="w-10 h-10 bg-[#f0f5ff] text-primary flex-center rounded-md text-xl">
            <img
              v-if="template.icon"
              :alt="template.displayName || template.name"
              class="w-full h-full object-cover rounded-md"
              :src="template.icon"
            />
            <span v-else>{{ (template.name || '').charAt(0).toUpperCase() || '' }}</span>
          </div>
          <div class="flex-1">
            <h1 class="text-xl font-semibold text-title mb-2">{{ template.displayName || template.name }}</h1>
            <div class="flex gap-2">
              <span class="text-xs px-2 py-0.5 rounded-sm bg-btn-secondary text-sub">{{ template.version }}</span>
              <span class="text-xs px-2 py-0.5 rounded-sm bg-[#e1ecff] text-primary">{{
                categoryLabel(template.category)
              }}</span>
              <span class="text-xs px-2 py-0.5 rounded-sm bg-btn-secondary text-content">{{
                template.componentType
              }}</span>
            </div>
          </div>
        </div>

        <p class="text-sm text-content leading-relaxed mb-4">{{ template.description }}</p>

        <!-- 标签 -->
        <div
          v-if="template.tags && template.tags.length"
          class="flex flex-wrap gap-1.5 mb-3"
        >
          <span
            v-for="tag in template.tags"
            :key="tag"
            class="text-xs bg-btn-secondary text-sub px-2 py-0.5 rounded-sm"
            >{{ tag }}</span
          >
        </div>
      </div>

      <div class="mb-4">
        <h2 class="m-0 text-base font-semibold text-title">
          {{ t('提供方：{provider}', { provider: template.provider || '-' }) }}
        </h2>
      </div>

      <!-- 入参/出参（按实例类型展示） -->
      <div
        v-for="section in createSchemaSections"
        :key="section.instanceType"
        class="bg-white border border-border rounded-sm p-6 mb-6"
      >
        <div class="flex items-center gap-2 mb-4">
          <h3 class="m-0 text-[15px] font-semibold text-title">{{ section.title }}</h3>
        </div>
        <schema-table
          :schema="section.inputSchema"
          :title="t('输入参数')"
        />
        <h4 class="text-sm font-semibold text-title mb-3 mt-4">{{ t('输出参数') }}</h4>
        <schema-table :schema="section.outputSchema" />
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { computed, onActivated, onBeforeUnmount, onMounted, ref, watch } from 'vue';

  import { useI18n } from 'vue-i18n';
  import { useRoute } from 'vue-router';

  import { buildCreateSchemaSections } from './componentDetail.utils';
  import { GetTemplate } from '@/api/componentservice/api';
  import { ComponentTemplate } from '@/api/componentservice/types';
  import SchemaTable from '@/components/common/SchemaTable.vue';
  import { clearBreadcrumbData, setBreadcrumbData } from '@/composables/useBreadcrumb';
  import { ROUTE_NAMES } from '@/router/constants';

  const { t } = useI18n();
  const route = useRoute();
  const loading = ref(false);
  const notFound = ref(false);
  const errorMsg = ref('');
  const template = ref<ComponentTemplate | null>(null);
  const hasActivated = ref(false);

  const componentBreadcrumbName = computed(() => {
    const tpl = template.value;
    return tpl?.displayName || tpl?.name || t('组件详情');
  });

  // 设置组件名到全局面包屑数据
  watch(componentBreadcrumbName, (name: string) => setBreadcrumbData({ componentName: name }), { immediate: true });
  onBeforeUnmount(() => clearBreadcrumbData());

  const fetchDetail = async () => {
    const templateId = route.params.componentId as string;
    if (!templateId) {
      notFound.value = true;
      return;
    }

    loading.value = true;
    notFound.value = false;
    errorMsg.value = '';

    try {
      const res = await GetTemplate({ templateId: templateId });
      if (!res.template) {
        notFound.value = true;
        return;
      }
      template.value = res.template;
    } catch (e: unknown) {
      const err = e as { message?: string; response?: { status?: number } };
      if (err?.response?.status === 404 || err?.message?.includes('not found') || err?.message?.includes('Not Found')) {
        notFound.value = true;
      } else {
        errorMsg.value = err?.message || t('加载组件详情失败');
      }
    } finally {
      loading.value = false;
    }
  };

  const categoryLabel = (category: string) => {
    const map: Record<string, string> = {
      infrastructure: t('基础设施'),
      middleware: t('中间件'),
      config: t('配置'),
      access: t('接入层'),
      observability: t('可观测'),
      application: t('应用'),
    };
    return map[category] || category;
  };

  const createSchemaSections = computed(() => buildCreateSchemaSections(template.value));

  onMounted(() => {
    if (!hasActivated.value) {
      fetchDetail();
    }
  });

  // 组件详情页被 keep-alive 缓存时，重新进入页面后强制刷新详情
  onActivated(() => {
    if (route.name === ROUTE_NAMES.MARKET_DETAIL) {
      if (hasActivated.value) {
        fetchDetail();
      } else {
        hasActivated.value = true;
      }
    }
  });

  watch(
    () => route.params.componentId,
    (newComponentId, oldComponentId) => {
      if (route.name === ROUTE_NAMES.MARKET_DETAIL && newComponentId && newComponentId !== oldComponentId) {
        fetchDetail();
      }
    },
  );
</script>
