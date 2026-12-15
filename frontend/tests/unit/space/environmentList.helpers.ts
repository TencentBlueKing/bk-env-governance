import { defineComponent, h } from 'vue';

import type { Environment } from '@/api/environmentservice/types';

export function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  void promise.catch(() => {});
  return { promise, resolve, reject };
}

export const environment = (id = 'env-1', status = 'running'): Environment => ({
  environmentId: id,
  name: id,
  displayName: `环境 ${id}`,
  status,
  createdBy: 'tester',
  createdAt: new Date('2026-11-01T08:00:00Z'),
  updatedAt: new Date('2026-11-05T08:00:00Z'),
});

// 只替代表格渲染边界，保留业务组件提供的列配置、单元格和空态插槽。
export const TableStub = defineComponent({
  name: 'Table',
  props: ['data', 'loading', 'pagination'],
  emits: ['page-change'],
  setup(props, { slots }) {
    return () => {
      const columns = slots.default?.() || [];
      return h('section', [
        h('table', [
          h('thead', h('tr', columns.map(column => h('th', column.props?.title)))),
          h('tbody', (props.data || []).map((row: Environment) => h('tr', { 'data-env': row.environmentId || row.id },
            columns.map(column => h('td', { 'data-column': column.props?.colKey || column.props?.['col-key'] },
              typeof column.children === 'object' && column.children?.default
                ? column.children.default({ row })
                : String(row[(column.props?.colKey || column.props?.['col-key']) as keyof Environment] || '--'),
            )),
          ))),
        ]),
        !props.loading && !props.data?.length ? slots.empty?.() : null,
      ]);
    };
  },
});

export const controlStubs = {
  BkProgress: true,
  BkButton: {
    props: ['disabled', 'loading'],
    template: '<button :disabled="disabled || loading"><slot /></button>',
  },
  BkInput: {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
  },
  BkSelect: {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>',
  },
  BkOption: {
    props: ['value', 'label'],
    template: '<option :value="value">{{ label }}</option>',
  },
  BkDialog: {
    props: ['isShow'],
    template: '<section v-if="isShow"><slot /><slot name="footer" /></section>',
  },
};
