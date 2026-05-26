/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import { computed, defineComponent, h, resolveComponent } from 'vue';

import { formatDateTimeValue } from './dateTimeValue';

import type { DatePickerValue } from './dateTimeValue';

const DateTimeStringPicker = defineComponent({
  name: 'DateTimeStringPicker',
  inheritAttrs: false,
  props: {
    modelValue: {
      type: [Date, String, Number, Array],
      default: '',
    },
  },
  emits: ['update:modelValue', 'change'],
  setup(props, { attrs, emit }) {
    const pickerValue = computed(() => props.modelValue);
    const handleUpdate = (value: DatePickerValue) => {
      emit('update:modelValue', formatDateTimeValue(value));
    };
    const handleChange = (value: DatePickerValue, type?: string) => {
      emit('change', formatDateTimeValue(value), type);
    };

    return () =>
      h(resolveComponent('bk-date-picker'), {
        ...attrs,
        modelValue: pickerValue.value,
        'onUpdate:modelValue': handleUpdate,
        onChange: handleChange,
      });
  },
});

export default DateTimeStringPicker;
