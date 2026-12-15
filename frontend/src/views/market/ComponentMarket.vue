<template>
  <div
    v-bkloading="{ loading }"
    :aria-busy="loading"
    class="px-5 py-4 h-[calc(100%-52px)] flex flex-col gap-3 min-h-0 min-w-0 bg-bg text-[13px] text-content tracking-[0]"
  >
    <div class="flex flex-wrap items-center justify-between gap-3 min-h-[40px] shrink-0">
      <h1 class="m-0 text-[17px] font-semibold text-title leading-[1.3]">{{ t('组件市场') }}</h1>
      <PlatformScopeSelect
        global-templates
        :space-id="spaceId"
      />
    </div>
    <div class="flex-1 flex flex-col md:flex-row gap-3 min-h-0 min-w-0">
      <aside class="gov-panel w-full md:w-[200px] shrink-0 max-h-[168px] md:max-h-none md:h-full overflow-y-auto">
        <bk-menu
          v-model:active-key="activeCategory"
          :aria-label="t('技术类别')"
        >
          <bk-menu-item
            v-for="cat in sidebarCategories"
            :key="cat.id"
            :aria-checked="activeCategory === cat.id"
            :data-testid="`market-category-${cat.id}`"
            role="menuitemradio"
            tabindex="0"
            @keydown.enter.prevent="activeCategory = cat.id"
            @keydown.space.prevent="activeCategory = cat.id"
          >
            <template #icon>
              <component
                :is="cat.icon"
                aria-hidden="true"
                :size="16"
              />
            </template>
            {{ cat.name }}
          </bk-menu-item>
        </bk-menu>
      </aside>

      <main class="flex-1 min-h-0 min-w-0 flex flex-col">
        <div class="flex flex-wrap items-center justify-between gap-3 mb-4 shrink-0">
          <LayerFilter v-model="activeLayer" />
          <bk-input
            v-model="searchQuery"
            :aria-label="t('搜索模板名称、标识或描述')"
            class="!w-[360px] max-w-full"
            clearable
            :placeholder="t('搜索模板名称、标识或描述')"
            type="search"
          />
        </div>
        <div
          v-if="!loading && !error"
          class="mb-3 text-[12px] text-content shrink-0"
          data-testid="market-result-count"
          role="status"
        >
          {{ t('共 {count} 个模板', { count: filteredComponents.length }) }}
        </div>

        <div
          v-if="error"
          class="flex-1 min-h-0 overflow-y-auto py-12 text-center"
          role="alert"
        >
          <bk-exception
            scene="part"
            type="500"
          >
            <span>{{ t('加载组件列表失败') }}</span>
            <template #description>
              <p class="mb-4 text-[12px] text-content break-words">{{ error }}</p>
              <bk-button
                theme="primary"
                @click="fetchComponents"
              >
                {{ t('重试') }}
              </bk-button>
            </template>
          </bk-exception>
        </div>

        <div
          v-else-if="!loading && filteredComponents.length === 0"
          class="flex-1 min-h-0 overflow-y-auto py-12 text-center"
          role="status"
        >
          <bk-exception
            scene="part"
            :type="marketComponents.length ? 'search-empty' : 'empty'"
          >
            <span>{{ t(marketComponents.length ? '未找到匹配的组件' : '暂无可用模板') }}</span>
            <template
              v-if="marketComponents.length"
              #description
            >
              <bk-button
                text
                theme="primary"
                @click="clearFilters"
              >
                {{ t('清空筛选') }}
              </bk-button>
            </template>
          </bk-exception>
        </div>

        <div
          v-else
          class="flex-1 min-h-0 min-w-0 overflow-y-auto p-1 -m-1"
        >
          <div class="grid grid-cols-[repeat(auto-fill,minmax(min(260px,100%),1fr))] gap-5 pb-1">
            <article
              v-for="(comp, index) in pageComponents"
              :key="comp.templateId || comp.id || index"
              :aria-disabled="!templateId(comp)"
              :aria-label="`${templateName(comp)} ${t('查看详情')}`"
              class="bg-white border border-border rounded-[2px] p-5 min-w-0 min-h-[200px] flex flex-col cursor-pointer transition-colors hover:border-primary focus-visible:(outline-2 outline-primary outline-offset-2)"
              data-testid="market-template-card"
              role="button"
              :tabindex="templateId(comp) ? 0 : -1"
              @click="viewDetail(comp)"
              @keydown.enter.self.prevent="viewDetail(comp)"
              @keydown.space.self.prevent="viewDetail(comp)"
            >
              <div class="flex items-start gap-3 mb-4 min-w-0">
                <div
                  class="w-10 h-10 shrink-0 flex-center rounded-[2px] overflow-hidden"
                  data-testid="market-template-icon"
                  :style="{
                    color: COMPONENT_LAYERS[resolveComponentLayer(comp.layer)].color,
                    backgroundColor: COMPONENT_LAYERS[resolveComponentLayer(comp.layer)].background,
                  }"
                >
                  <img
                    v-if="comp.icon && !failedIcons.has(comp.icon)"
                    :alt="templateName(comp)"
                    class="w-full h-full object-contain"
                    loading="lazy"
                    :src="comp.icon"
                    @error="failedIcons.add(comp.icon)"
                  />
                  <component
                    :is="COMPONENT_LAYERS[resolveComponentLayer(comp.layer)].icon"
                    v-else
                    aria-hidden="true"
                    :size="24"
                  />
                </div>
                <div class="min-w-0 flex-1">
                  <h3
                    v-bk-tooltips="{ content: templateName(comp), placement: 'top' }"
                    class="text-[14px] text-title font-semibold leading-5 mb-2 truncate"
                    :title="templateName(comp)"
                  >
                    {{ templateName(comp) }}
                  </h3>
                  <div class="flex flex-wrap items-center gap-2 min-w-0">
                    <LayerTag :layer="comp.layer" />
                    <bk-tag
                      class="!m-0 !rounded-[2px] !text-[12px] max-w-full"
                      :title="`${t('模板版本')}: ${comp.version || '-'}`"
                    >
                      <span class="block max-w-full truncate">{{ comp.version || '-' }}</span>
                    </bk-tag>
                  </div>
                </div>
              </div>
              <p
                v-bk-tooltips="{ content: comp.description || t('暂无描述'), placement: 'top' }"
                class="text-[12px] text-content leading-5 h-10 line-clamp-2 break-words mb-4"
                :title="comp.description || t('暂无描述')"
              >
                {{ comp.description || t('暂无描述') }}
              </p>
              <div class="mt-auto flex justify-end">
                <bk-button
                  class="!text-[14px]"
                  :disabled="!templateId(comp)"
                  text
                  theme="primary"
                  @click.stop="viewDetail(comp)"
                  @keydown.stop
                >
                  {{ t('查看详情') }}
                </bk-button>
              </div>
            </article>
          </div>
        </div>
        <bk-pagination
          v-if="!loading && !error && filteredComponents.length > PAGE_SIZE"
          v-model="currentPage"
          align="right"
          class="mt-4 shrink-0"
          :count="filteredComponents.length"
          :layout="['list']"
          :limit="PAGE_SIZE"
          :limit-list="[PAGE_SIZE]"
          :show-limit="false"
        />
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, ref, watch } from 'vue';

  import { LayoutGrid } from 'lucide-vue-next';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';

  import LayerFilter from '@/components/common/LayerFilter.vue';
  import LayerTag from '@/components/common/LayerTag.vue';
  import PlatformScopeSelect from '@/components/layout/PlatformScopeSelect.vue';
  import { COMPONENT_CATEGORIES } from '@/constants/componentCategories';
  import { COMPONENT_LAYERS, resolveComponentLayer } from '@/constants/componentLayers';
  import { routePaths } from '@/router/constants';
  import { loadPublishedTemplates } from '@/services/componentCatalog';

  import type { ComponentTemplate } from '@/api/componentservice/types';
  import type { CategoryDef } from '@/constants/componentCategories';
  import type { LayerFilterValue } from '@/constants/componentLayers';

  const { t } = useI18n();
  const router = useRouter();
  const route = useRoute();

  const spaceId = computed(() => (typeof route.query.spaceId === 'string' ? route.query.spaceId : ''));
  const loading = ref(false);
  const error = ref<null | string>(null);
  const searchQuery = ref('');
  const activeCategory = ref('all');
  const activeLayer = ref<LayerFilterValue>('all');
  const PAGE_SIZE = 60;
  const currentPage = ref(1);
  const marketComponents = ref<ComponentTemplate[]>([]);
  const failedIcons = ref(new Set<string>());
  let requestId = 0;

  const sidebarCategories = computed<CategoryDef[]>(() => [
    { id: 'all', name: t('全部组件'), icon: LayoutGrid },
    ...COMPONENT_CATEGORIES,
  ]);

  const templateId = (comp: ComponentTemplate): string => comp.templateId || comp.id || '';
  const templateName = (comp: ComponentTemplate): string =>
    comp.displayName || comp.name || templateId(comp) || t('未命名模板');

  const fetchComponents = async (): Promise<void> => {
    const currentRequestId = ++requestId;
    loading.value = true;
    error.value = null;
    currentPage.value = 1;
    marketComponents.value = [];
    failedIcons.value.clear();
    try {
      const templates = await loadPublishedTemplates(spaceId.value);
      if (currentRequestId === requestId) marketComponents.value = templates;
    } catch (e: unknown) {
      if (currentRequestId === requestId) {
        error.value = e instanceof Error && e.message ? e.message : t('加载组件列表失败');
      }
    } finally {
      if (currentRequestId === requestId) loading.value = false;
    }
  };

  const filteredComponents = computed<ComponentTemplate[]>(() => {
    const query = searchQuery.value.trim().toLowerCase();
    return marketComponents.value.filter(comp => {
      const matchesSearch =
        !query ||
        [comp.name, comp.displayName, comp.templateId, comp.id, comp.description].some(value =>
          value?.toLowerCase().includes(query),
        );
      const matchesCategory = activeCategory.value === 'all' || comp.category === activeCategory.value;
      const matchesLayer = activeLayer.value === 'all' || resolveComponentLayer(comp.layer) === activeLayer.value;
      return matchesSearch && matchesCategory && matchesLayer;
    });
  });

  const pageComponents = computed<ComponentTemplate[]>(() => {
    const offset = (currentPage.value - 1) * PAGE_SIZE;
    return filteredComponents.value.slice(offset, offset + PAGE_SIZE);
  });
  watch(
    [searchQuery, activeCategory, activeLayer],
    () => {
      currentPage.value = 1;
    },
    { flush: 'sync' },
  );

  const clearFilters = (): void => {
    searchQuery.value = '';
    activeCategory.value = 'all';
    activeLayer.value = 'all';
  };

  const viewDetail = (comp: ComponentTemplate): void => {
    const componentId = templateId(comp);
    if (!componentId) return;
    router.push(routePaths.componentMarketDetail(spaceId.value, componentId));
  };

  // 空间切换先清空旧结果；过期请求不能覆盖新空间的卡片、错误或加载状态。
  watch(spaceId, fetchComponents, { immediate: true, flush: 'sync' });
  onBeforeUnmount(() => {
    requestId++;
  });
</script>

<style scoped>
  :deep(.bk-menu) {
    width: 100%;
    background: #fff;
  }

  :deep(.bk-menu-item) {
    font-size: 14px;
    letter-spacing: 0;
    color: #63656e;
  }

  :deep(.bk-menu-item:hover) {
    color: #3a84ff;
    background: #f5f7fa;
  }

  :deep(.bk-menu-item.is-active) {
    color: #3a84ff;
    background: #e1ecff;
  }

  :deep(.bk-menu-item:focus-visible) {
    outline: 2px solid #3a84ff;
    outline-offset: -2px;
  }

  :deep(.bk-menu-item .item-icon) {
    flex-basis: 44px;
  }

  :deep(.bk-input),
  :deep(.bk-button),
  :deep(.bk-radio-button) {
    border-radius: 2px;
  }

  :deep(.bk-radio-button-label) {
    font-size: 14px;
    letter-spacing: 0;
  }
</style>
