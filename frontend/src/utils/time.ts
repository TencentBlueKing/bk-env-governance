/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 *
 * License for 蓝鲸智云PaaS平台 (BlueKing PaaS):
 *
 * ---------------------------------------------------
 * Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated
 * documentation files (the "Software"), to deal in the Software without restriction, including without limitation
 * the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and
 * to permit persons to whom the Software is furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in all copies or substantial portions of
 * the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO
 * THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF
 * CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
 * IN THE SOFTWARE.
 */
import dayjs from 'dayjs';

import i18n from '@/i18n';

type TimeAgoUnit = [threshold: number, divisor: number, labelKey: string];

const UNITS: TimeAgoUnit[] = [
  [60, 1, '{n} 秒前'],
  [3600, 60, '{n} 分钟前'],
  [86400, 3600, '{n} 小时前'],
  [2592000, 86400, '{n} 天前'],
  [31536000, 2592000, '{n} 个月前'],
  [Infinity, 31536000, '{n} 年前'],
];

export function formatTime(input?: Date | number | string, pattern = 'YYYY-MM-DD HH:mm:ss'): string {
  if (!input) return '-';
  const d = dayjs(input);
  return d.isValid() ? d.format(pattern) : '-';
}

export function formatTimeAgo(input: Date | number | string): string {
  const date = input instanceof Date ? input : new Date(input);
  if (Number.isNaN(date.getTime())) return '';

  const { t } = i18n.global;
  const seconds = Math.floor((Date.now() - date.getTime()) / 1000);
  if (seconds < 10) return t('刚刚');

  for (const [threshold, divisor, labelKey] of UNITS) {
    if (seconds < threshold) {
      return t(labelKey, { n: Math.floor(seconds / divisor) });
    }
  }

  return '';
}
