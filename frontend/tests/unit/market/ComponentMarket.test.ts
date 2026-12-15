import { flushPromises, mount } from '@vue/test-utils';
import Button from 'bkui-vue/lib/button';
import Exception from 'bkui-vue/lib/exception';
import Input from 'bkui-vue/lib/input';
import Menu from 'bkui-vue/lib/menu';
import Pagination from 'bkui-vue/lib/pagination';
import Radio from 'bkui-vue/lib/radio';
import Tag from 'bkui-vue/lib/tag';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { reactive } from 'vue';

import { ListTemplates } from '@/api/componentservice/api';
import { ROUTE_NAMES } from '@/router/constants';
import ComponentMarket from '@/views/market/ComponentMarket.vue';

import type { ComponentTemplate } from '@/api/componentservice/types';

const { push } = vi.hoisted(() => ({ push: vi.fn() }));
const route = reactive({ query: { spaceId: 'space-a' } });

vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({ push }) }));
vi.mock('@/api/componentservice/api', () => ({ ListTemplates: vi.fn(), GetTemplate: vi.fn(), ListInstances: vi.fn() }));
vi.mock('vue-i18n', () => {
  const t = (key: string, params?: Record<string, string | number>) =>
    key.replace(/\{(\w+)\}/g, (match, name: string) => String(params?.[name] ?? match));
  return { useI18n: () => ({ t }), createI18n: () => ({ global: { t }, install: () => {} }) };
});

function template(overrides: Partial<ComponentTemplate> = {}): ComponentTemplate {
  return {
    id: 'revision-mysql',
    templateId: 'tpl-mysql',
    name: 'mysql_main',
    displayName: '主数据库',
    description: '账号与授权',
    version: 'v2.3.1',
    category: 'database',
    layer: 'component',
    status: 'published',
    enabled: true,
    ...overrides,
  };
}

const catalog = () => [
  template(),
  template({
    id: 'revision-db-host',
    templateId: 'tpl-db-host',
    name: 'database_host',
    displayName: '数据库载体',
    description: '主机载体',
    layer: 'resource',
  }),
  template({
    id: 'revision-app',
    templateId: 'tpl-app',
    name: 'app_web',
    displayName: '门户应用',
    description: 'Helm Chart；载体 Namespace',
    category: 'application',
    layer: 'application',
  }),
  template({
    id: 'revision-legacy',
    templateId: 'tpl-legacy',
    name: 'legacy_db',
    displayName: '旧数据库',
    description: '存量模板',
    layer: undefined,
  }),
  template({
    id: 'revision-unknown',
    templateId: 'tpl-unknown',
    name: 'unknown',
    displayName: '未知声明',
    description: '未知模板',
    layer: 'database',
  }),
];

function respond(templates = catalog()) {
  vi.mocked(ListTemplates).mockResolvedValue({ templates, total: templates.length });
}

const largeCatalog = (count: number) => Array.from({ length: count }, (_, index) => template({
  id: `revision-${index}`,
  templateId: `tpl-${index}`,
  name: `template_${index}`,
  displayName: `模板-${index}`,
}));

const wrappers: ReturnType<typeof mount>[] = [];
function mountMarket() {
  const wrapper = mount(ComponentMarket, {
    global: {
      components: {
        BkButton: Button,
        BkException: Exception,
        BkInput: Input,
        BkMenu: Menu,
        BkMenuItem: Menu.Item,
        BkPagination: Pagination,
        BkRadioButton: Radio.Button,
        BkRadioGroup: Radio.Group,
        BkTag: Tag,
      },
      directives: { bkloading: () => {}, 'bk-tooltips': () => {} },
    },
  });
  wrappers.push(wrapper);
  return wrapper;
}

type MarketWrapper = ReturnType<typeof mountMarket>;
const cards = (wrapper: MarketWrapper) => wrapper.findAll('[role="button"][tabindex]');
const cardNames = (wrapper: MarketWrapper) => cards(wrapper).map(card => card.get('h3').text());
async function chooseLayer(wrapper: MarketWrapper, label: string) {
  const option = wrapper.findAllComponents(Radio.Button).find(button => button.props('label') === label);
  expect(option, '层级筛选必须提供对应选项').toBeDefined();
  await option!.get('input[type="radio"]').setValue(true);
  await flushPromises();
}
function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

describe('模板市场', () => {
  beforeEach(() => {
    vi.mocked(ListTemplates).mockReset();
    push.mockReset();
    route.query.spaceId = 'space-a';
    respond();
  });
  afterEach(() => {
    wrappers.splice(0).forEach(wrapper => wrapper.unmount());
  });

  it('内容区顶部展示组件市场页标题', async () => {
    const wrapper = mountMarket();
    await flushPromises();
    expect(wrapper.find('h1').exists()).toBe(true);
    expect(wrapper.get('h1').text()).toBe('组件市场');
    expect(wrapper.get('select').element.value).toBe('space-a');
  });

  it('从完整目录加载所有分页并展示当前结果数量', async () => {
    const templates = catalog();
    vi.mocked(ListTemplates)
      .mockResolvedValueOnce({ templates: templates.slice(0, 2), total: 5 })
      .mockResolvedValueOnce({ templates: templates.slice(2), total: 5 });
    const wrapper = mountMarket();
    await flushPromises();
    expect(ListTemplates).toHaveBeenLastCalledWith({
      spaceId: 'space-a',
      status: 'published',
      enabled: true,
      page: 2,
      pageSize: 200,
    });
    expect(cards(wrapper)).toHaveLength(5);
    expect(wrapper.get('[data-testid="market-result-count"]').text()).toBe('共 5 个模板');
  });

  it('61 个模板仅渲染第一页 60 个，第二页最后 1 个且总数保持完整', async () => {
    respond(largeCatalog(61));
    const wrapper = mountMarket();
    await flushPromises();
    expect(cards(wrapper)).toHaveLength(60);
    expect(cardNames(wrapper)).not.toContain('模板-60');
    expect(wrapper.get('[data-testid="market-result-count"]').text()).toBe('共 61 个模板');
    const pagination = wrapper.getComponent(Pagination);
    expect(pagination.props()).toMatchObject({ modelValue: 1, count: 61, limit: 60, showLimit: false, layout: ['list'] });
    const pageTwo = pagination.findAll('.bk-pagination-list-item').find(item => item.text() === '2');
    expect(pageTwo).toBeDefined();
    await pageTwo!.trigger('click');
    await flushPromises();
    expect(cardNames(wrapper)).toEqual(['模板-60']);
    expect(pagination.props('modelValue')).toBe(2);
    expect(wrapper.get('[data-testid="market-result-count"]').text()).toBe('共 61 个模板');
    expect(ListTemplates).toHaveBeenCalledTimes(1);
  });

  it.each([7, 60])('%s 个模板维持原网格，不显示分页控件', async count => {
    respond(largeCatalog(count));
    const wrapper = mountMarket();
    await flushPromises();
    expect(cards(wrapper)).toHaveLength(count);
    expect(wrapper.findComponent(Pagination).exists()).toBe(false);
  });

  it('搜索变化重置第一页且搜索完整目录，结果不超过 60 时隐藏分页', async () => {
    respond(largeCatalog(61));
    const wrapper = mountMarket();
    await flushPromises();
    wrapper.getComponent(Pagination).vm.$emit('update:modelValue', 2);
    await flushPromises();
    expect(cardNames(wrapper)).toEqual(['模板-60']);
    await wrapper.get('input[type="search"]').setValue('template_');
    await flushPromises();
    expect(wrapper.getComponent(Pagination).props('modelValue')).toBe(1);
    expect(cards(wrapper)).toHaveLength(60);
    expect(cardNames(wrapper)[0]).toBe('模板-0');
    await wrapper.get('input[type="search"]').setValue('template_60');
    await flushPromises();
    expect(cardNames(wrapper)).toEqual(['模板-60']);
    expect(wrapper.get('[data-testid="market-result-count"]').text()).toBe('共 1 个模板');
    expect(wrapper.findComponent(Pagination).exists()).toBe(false);
    await wrapper.get('input[type="search"]').setValue('');
    await flushPromises();
    expect(wrapper.getComponent(Pagination).props('modelValue')).toBe(1);
    expect(cards(wrapper)).toHaveLength(60);
    expect(ListTemplates).toHaveBeenCalledTimes(1);
  });

  it('技术类别和层级变化均重置第一页，不重新请求完整目录', async () => {
    respond(largeCatalog(61));
    const wrapper = mountMarket();
    await flushPromises();
    wrapper.getComponent(Pagination).vm.$emit('update:modelValue', 2);
    await wrapper.get('[data-testid="market-category-database"]').trigger('click');
    await flushPromises();
    expect(wrapper.getComponent(Pagination).props('modelValue')).toBe(1);
    expect(cardNames(wrapper)[0]).toBe('模板-0');
    wrapper.getComponent(Pagination).vm.$emit('update:modelValue', 2);
    await flushPromises();
    await chooseLayer(wrapper, 'component');
    expect(wrapper.getComponent(Pagination).props('modelValue')).toBe(1);
    expect(cards(wrapper)).toHaveLength(60);
    expect(ListTemplates).toHaveBeenCalledTimes(1);
  });

  it('空间切换重置第一页且加载期间不显示旧分页', async () => {
    respond(largeCatalog(61));
    const wrapper = mountMarket();
    await flushPromises();
    wrapper.getComponent(Pagination).vm.$emit('update:modelValue', 2);
    await flushPromises();
    const pending = deferred<{ templates: ComponentTemplate[]; total: number }>();
    vi.mocked(ListTemplates).mockReturnValueOnce(pending.promise);
    route.query.spaceId = 'space-b';
    await flushPromises();
    expect(cards(wrapper)).toHaveLength(0);
    expect(wrapper.findComponent(Pagination).exists()).toBe(false);
    pending.resolve({ templates: largeCatalog(61), total: 61 });
    await flushPromises();
    expect(wrapper.getComponent(Pagination).props('modelValue')).toBe(1);
    expect(cards(wrapper)).toHaveLength(60);
    expect(cardNames(wrapper)[0]).toBe('模板-0');
  });

  it('废弃、草稿、停用及未明确启用模板不进入市场，不能按名称硬编码排除', async () => {
    respond([
      template({ name: 'listener' }),
      template({ id: 'old', templateId: 'old', status: 'deprecated' }),
      template({ id: 'draft', templateId: 'draft', status: 'draft' }),
      template({ id: 'disabled', templateId: 'disabled', enabled: false }),
      template({ id: 'unspecified', templateId: 'unspecified', enabled: undefined }),
    ]);
    const wrapper = mountMarket();
    await flushPromises();
    expect(cards(wrapper)).toHaveLength(1);
  });

  it('技术类别与层级取交集，结果数量只统计当前结果', async () => {
    const wrapper = mountMarket();
    await flushPromises();
    await wrapper.get('[data-testid="market-category-database"]').trigger('click');
    expect(cards(wrapper)).toHaveLength(4);
    await chooseLayer(wrapper, 'component');
    expect(cardNames(wrapper)).toEqual(['主数据库']);
    expect(wrapper.get('[data-testid="market-result-count"]').text()).toBe('共 1 个模板');
    await chooseLayer(wrapper, 'resource');
    expect(cardNames(wrapper)).toEqual(['数据库载体']);
  });

  it.each(['MYSQL_MAIN', '主数据库', '账号与授权', 'TPL-MYSQL', '  mysql_main  '])(
    '搜索联合匹配名称、显示名、标识和描述：%s',
    async keyword => {
      const wrapper = mountMarket();
      await flushPromises();
      await wrapper.get('input[type="search"]').setValue(keyword);
      expect(cardNames(wrapper)).toEqual(['主数据库']);
    },
  );

  it('搜索与技术类别、层级取交集，不跨类别返回结果', async () => {
    const wrapper = mountMarket();
    await flushPromises();
    await wrapper.get('[data-testid="market-category-database"]').trigger('click');
    await chooseLayer(wrapper, 'component');
    await wrapper.get('input[type="search"]').setValue('Helm');
    expect(cards(wrapper)).toHaveLength(0);
    expect(wrapper.text()).toContain('未找到匹配的组件');
  });

  it('缺失和未知层级都显示待分类，不根据技术类别推断', async () => {
    const wrapper = mountMarket();
    await flushPromises();
    expect(cards(wrapper).filter(card => card.text().includes('待分类'))).toHaveLength(2);
    await chooseLayer(wrapper, 'component');
    expect(cardNames(wrapper)).toEqual(['主数据库']);
    await chooseLayer(wrapper, 'all');
    expect(cards(wrapper)).toHaveLength(5);
  });

  it('卡片展示真实图标、版本、描述和详情入口，长名称有完整提示', async () => {
    const name = '非常长的模板显示名称'.repeat(15);
    respond([template({ displayName: name, icon: '/assets/template-icon.png' })]);
    const wrapper = mountMarket();
    await flushPromises();
    const card = cards(wrapper)[0];
    expect(card.get('h3').text()).toBe(name);
    expect(card.get('h3').attributes('title')).toBe(name);
    expect(card.get('img').attributes('src')).toBe('/assets/template-icon.png');
    expect(card.text()).toContain('v2.3.1');
    expect(card.text()).toContain('账号与授权');
    expect(card.findAllComponents(Button).some(button => button.text() === '查看详情')).toBe(true);
    expect(card.text()).not.toContain('添加到环境');
  });

  it('缺少名称、版本、描述和图标时安全展示，不编造能力', async () => {
    respond([
      template({
        name: undefined,
        displayName: undefined,
        version: undefined,
        description: undefined,
        icon: undefined,
        layer: undefined,
      }),
    ]);
    const wrapper = mountMarket();
    await flushPromises();
    expect(cards(wrapper)[0].get('h3').text()).toBe('tpl-mysql');
    expect(cards(wrapper)[0].text()).toContain('暂无描述');
    expect(cards(wrapper)[0].text()).toContain('待分类');
    await wrapper.get('input[type="search"]').setValue('missing');
    expect(cards(wrapper)).toHaveLength(0);
  });

  it('图标加载失败后保留层级图标', async () => {
    respond([template({ icon: '/missing.png' })]);
    const wrapper = mountMarket();
    await flushPromises();
    await cards(wrapper)[0].get('img').trigger('error');
    expect(cards(wrapper)[0].find('img').exists()).toBe(false);
    expect(cards(wrapper)[0].find('[data-testid="market-template-icon"] svg').exists()).toBe(true);
  });

  it('完整市场的图片按需加载，避免同时请求所有模板图标', async () => {
    respond([template({ icon: '/template-icon.png' })]);
    const wrapper = mountMarket();
    await flushPromises();
    expect(cards(wrapper)[0].get('img').attributes('loading')).toBe('lazy');
  });

  it.each(['Enter', ' '])('技术类别支持键盘 %s 筛选', async key => {
    const wrapper = mountMarket();
    await flushPromises();
    await wrapper.get('[data-testid="market-category-application"]').trigger('keydown', { key });
    expect(cardNames(wrapper)).toEqual(['门户应用']);
    expect(wrapper.get('[data-testid="market-category-application"]').attributes('aria-checked')).toBe('true');
  });

  it('模板名称和描述中的 HTML 只展示文本，不解析为 DOM', async () => {
    const content = '<img src=x onerror="alert(1)"><script>alert(1)</script>';
    respond([template({ displayName: content, description: content })]);
    const wrapper = mountMarket();
    await flushPromises();
    expect(cards(wrapper)[0].get('h3').text()).toBe(content);
    expect(cards(wrapper)[0].get('p').text()).toBe(content);
    expect(cards(wrapper)[0].find('img, script').exists()).toBe(false);
  });

  it.each(['click', 'enter', 'space', 'detail'])('卡片 %s 仅跳转已有详情路由一次', async interaction => {
    const wrapper = mountMarket();
    await flushPromises();
    const card = cards(wrapper)[0];
    if (interaction === 'detail') {
      await card
        .findAllComponents(Button)
        .find(button => button.text() === '查看详情')!
        .trigger('click');
    } else if (interaction === 'click') {
      await card.trigger('click');
    } else {
      const event = new KeyboardEvent('keydown', {
        key: interaction === 'enter' ? 'Enter' : ' ',
        bubbles: true,
        cancelable: true,
      });
      card.element.dispatchEvent(event);
      expect(event.defaultPrevented).toBe(true);
    }
    expect(push).toHaveBeenCalledTimes(1);
    expect(push).toHaveBeenCalledWith({
      name: ROUTE_NAMES.MARKET_DETAIL,
      query: { spaceId: 'space-a' }, params: { componentId: 'tpl-mysql' },
    });
    expect(card.attributes('tabindex')).toBe('0');
  });

  it('详情按钮的键盘事件不会冒泡触发卡片重复跳转', async () => {
    const wrapper = mountMarket();
    await flushPromises();
    const button = cards(wrapper)[0]
      .findAllComponents(Button)
      .find(item => item.text() === '查看详情')!;
    await button.trigger('keydown', { key: 'Enter' });
    await button.trigger('click');
    expect(push).toHaveBeenCalledTimes(1);
  });

  it('缺少业务标识时回退已有 id，二者皆缺失时不导航', async () => {
    respond([template({ templateId: undefined })]);
    const wrapper = mountMarket();
    await flushPromises();
    await cards(wrapper)[0].trigger('click');
    expect(push).toHaveBeenLastCalledWith({
      name: ROUTE_NAMES.MARKET_DETAIL,
      query: { spaceId: 'space-a' }, params: { componentId: 'revision-mysql' },
    });
    respond([template({ templateId: undefined, id: undefined })]);
    route.query.spaceId = 'space-b';
    await flushPromises();
    push.mockClear();
    await cards(wrapper)[0].trigger('click');
    expect(push).not.toHaveBeenCalled();
    expect(cards(wrapper)[0].attributes('tabindex')).toBe('-1');
  });

  it('真实空市场与筛选无结果使用不同状态，清空筛选可恢复', async () => {
    const wrapper = mountMarket();
    await flushPromises();
    await chooseLayer(wrapper, 'application');
    await wrapper.get('input[type="search"]').setValue('missing');
    expect(wrapper.text()).toContain('未找到匹配的组件');
    await wrapper
      .findAllComponents(Button)
      .find(button => button.text() === '清空筛选')!
      .trigger('click');
    expect(cards(wrapper)).toHaveLength(5);
    expect(wrapper.get('input[type="search"]').element.value).toBe('');
    respond([]);
    route.query.spaceId = 'empty-space';
    await flushPromises();
    expect(wrapper.text()).toContain('暂无可用模板');
    expect(wrapper.text()).not.toContain('未找到匹配的组件');
    expect(wrapper.get('[data-testid="market-result-count"]').text()).toBe('共 0 个模板');
  });

  it('加载期间不展示伪零数量和空市场', async () => {
    const pending = deferred<{ templates: ComponentTemplate[]; total: number }>();
    vi.mocked(ListTemplates).mockReturnValueOnce(pending.promise);
    const wrapper = mountMarket();
    await flushPromises();
    expect(wrapper.attributes('aria-busy')).toBe('true');
    expect(wrapper.find('[data-testid="market-result-count"]').exists()).toBe(false);
    expect(wrapper.text()).not.toContain('暂无可用模板');
    pending.resolve({ templates: [template()], total: 1 });
    await flushPromises();
    expect(wrapper.attributes('aria-busy')).toBe('false');
    expect(cards(wrapper)).toHaveLength(1);
  });

  it('加载失败保留错误重试，不显示伪零结果', async () => {
    vi.mocked(ListTemplates).mockRejectedValueOnce(new Error('目录数据不完整，请重试'));
    const wrapper = mountMarket();
    await flushPromises();
    expect(wrapper.text()).toContain('目录数据不完整，请重试');
    expect(wrapper.find('[data-testid="market-result-count"]').exists()).toBe(false);
    expect(wrapper.text()).not.toContain('暂无可用模板');
    await wrapper
      .findAllComponents(Button)
      .find(button => button.text() === '重试')!
      .trigger('click');
    await flushPromises();
    expect(cards(wrapper)).toHaveLength(5);
    expect(wrapper.text()).not.toContain('目录数据不完整，请重试');
  });

  it('非 Error 异常仍显示通用错误提示', async () => {
    vi.mocked(ListTemplates).mockRejectedValueOnce(null);
    const wrapper = mountMarket();
    await flushPromises();
    expect(wrapper.text()).toContain('加载组件列表失败');
  });

  it.each(['resolve', 'reject'])('空间切换重新加载并忽略旧请求的 %s', async outcome => {
    const old = deferred<{ templates: ComponentTemplate[]; total: number }>();
    vi.mocked(ListTemplates).mockReturnValueOnce(old.promise);
    const wrapper = mountMarket();
    route.query.spaceId = 'space-b';
    await flushPromises();
    expect(ListTemplates).toHaveBeenLastCalledWith(expect.objectContaining({ spaceId: 'space-b' }));
    expect(cards(wrapper)).toHaveLength(5);
    if (outcome === 'resolve') old.resolve({ templates: [template({ displayName: '过期数据' })], total: 1 });
    else old.reject(new Error('过期错误'));
    await flushPromises();
    expect(cards(wrapper)).toHaveLength(5);
    expect(wrapper.text()).not.toContain('过期数据');
    expect(wrapper.text()).not.toContain('过期错误');
  });

  it('切换空间立即隐藏旧卡片及数量，避免以新空间打开旧模板', async () => {
    const wrapper = mountMarket();
    await flushPromises();
    const pending = deferred<{ templates: ComponentTemplate[]; total: number }>();
    vi.mocked(ListTemplates).mockReturnValueOnce(pending.promise);
    route.query.spaceId = 'space-b';
    await flushPromises();
    expect(cards(wrapper)).toHaveLength(0);
    expect(wrapper.find('[data-testid="market-result-count"]').exists()).toBe(false);
    pending.resolve({ templates: [], total: 0 });
    await flushPromises();
  });

  it('旧请求结束不能取消新空间尚未完成的加载状态', async () => {
    const old = deferred<{ templates: ComponentTemplate[]; total: number }>();
    const current = deferred<{ templates: ComponentTemplate[]; total: number }>();
    vi.mocked(ListTemplates).mockReturnValueOnce(old.promise).mockReturnValueOnce(current.promise);
    const wrapper = mountMarket();
    route.query.spaceId = 'space-b';
    await flushPromises();
    old.resolve({ templates: [template()], total: 1 });
    await flushPromises();
    expect(wrapper.attributes('aria-busy')).toBe('true');
    expect(cards(wrapper)).toHaveLength(0);
    expect(wrapper.find('[data-testid="market-result-count"]').exists()).toBe(false);
    current.resolve({ templates: [template()], total: 1 });
    await flushPromises();
    expect(wrapper.attributes('aria-busy')).toBe('false');
    expect(cards(wrapper)).toHaveLength(1);
  });
});
