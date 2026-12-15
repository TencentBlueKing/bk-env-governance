import { describe, expect, it } from 'vitest';

import { greetingByHour, greetingIconByHour } from '@/views/home/homeGreeting';

describe('greetingByHour', () => {
  it('0 点到 11 点为上午好', () => {
    expect(greetingByHour(0)).toBe('上午好');
    expect(greetingByHour(11)).toBe('上午好');
  });

  it('12 点到 17 点为下午好', () => {
    expect(greetingByHour(12)).toBe('下午好');
    expect(greetingByHour(17)).toBe('下午好');
  });

  it('18 点到 23 点为晚上好', () => {
    expect(greetingByHour(18)).toBe('晚上好');
    expect(greetingByHour(23)).toBe('晚上好');
  });
});

describe('greetingIconByHour', () => {
  it('18 点前使用太阳', () => {
    expect(greetingIconByHour(0)).toBe('sun');
    expect(greetingIconByHour(11)).toBe('sun');
    expect(greetingIconByHour(17)).toBe('sun');
  });

  it('18 点及以后使用月亮', () => {
    expect(greetingIconByHour(18)).toBe('moon');
    expect(greetingIconByHour(23)).toBe('moon');
  });
});
