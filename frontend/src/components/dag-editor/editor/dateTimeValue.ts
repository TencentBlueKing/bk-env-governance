/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */

export type DatePickerValue = Array<DatePickerSingleValue> | Date | null | number | string | undefined;

type DatePickerSingleValue = Date | null | number | string;

const padDatePart = (value: number) => String(value).padStart(2, '0');

export const formatDateTimeValue = (value: DatePickerValue): DatePickerValue => {
  if (value === null || value === undefined) return '';
  if (value instanceof Date) {
    return `${value.getFullYear()}-${padDatePart(value.getMonth() + 1)}-${padDatePart(value.getDate())} ${padDatePart(
      value.getHours(),
    )}:${padDatePart(value.getMinutes())}:${padDatePart(value.getSeconds())}`;
  }
  if (Array.isArray(value)) {
    return value.map(item => formatDateTimeValue(item) as DatePickerSingleValue);
  }
  return value;
};
