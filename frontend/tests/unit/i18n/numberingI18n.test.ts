import { describe, expect, it } from 'vitest';
import { createI18n } from 'vue-i18n';

import enUS from '@/i18n/en-US';
import zhCN from '@/i18n/zh-CN';

describe('environment numbering i18n interpolation', () => {
  const i18n = createI18n({
    legacy: false,
    locale: 'zh-CN',
    fallbackLocale: 'zh-CN',
    messages: { 'zh-CN': zhCN, 'en-US': enUS },
  });

  it('中文 locale 下正确插值渲染环境编号占位符，不残留 {n}/{max}', () => {
    i18n.global.locale.value = 'zh-CN';
    expect(i18n.global.t('共 {n} 个', { n: 2 })).toBe('共 2 个');
    expect(i18n.global.t('编号待分配（申请 {n} 个）', { n: 4 })).toBe('编号待分配（申请 4 个）');
    expect(i18n.global.t('首次有效发布时一次性分配，当前最大连续可用长度：{max}', { max: 20 })).toBe(
      '首次有效发布时一次性分配，当前最大连续可用长度：20',
    );
    expect(i18n.global.t('范围 1 ~ {max}；第 0 项为主编号（GAME_ENV_ID），创建后不可修改', { max: 32 })).toBe(
      '范围 1 ~ 32；第 0 项为主编号（GAME_ENV_ID），创建后不可修改',
    );
  });

  it('英文 locale 下正确插值渲染环境编号占位符', () => {
    i18n.global.locale.value = 'en-US';
    expect(i18n.global.t('共 {n} 个', { n: 2 })).toBe('2 total');
    expect(i18n.global.t('编号待分配（申请 {n} 个）', { n: 4 })).toBe('Pending Numbering (4 requested)');
    expect(i18n.global.t('首次有效发布时一次性分配，当前最大连续可用长度：{max}', { max: 20 })).toContain('20');
    expect(i18n.global.t('范围 1 ~ {max}；第 0 项为主编号（GAME_ENV_ID），创建后不可修改', { max: 32 })).toContain(
      '32',
    );
  });
});
