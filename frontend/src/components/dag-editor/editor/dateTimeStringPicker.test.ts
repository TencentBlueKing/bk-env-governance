/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { describe, expect, it } from 'vitest';

import { formatDateTimeValue } from './dateTimeValue';

describe('dateTimeStringPicker', () => {
  it('应将 DatePicker 输出的 Date 转为后端 schema 需要的字符串', () => {
    const value = new Date(2026, 4, 2, 12, 30, 45);

    expect(formatDateTimeValue(value)).toBe('2026-05-02 12:30:45');
  });

  it('应保留字符串和清空值，避免破坏已保存配置', () => {
    expect(formatDateTimeValue('2026-05-02 12:30:45')).toBe('2026-05-02 12:30:45');
    expect(formatDateTimeValue('')).toBe('');
    expect(formatDateTimeValue(null)).toBe('');
  });
});
