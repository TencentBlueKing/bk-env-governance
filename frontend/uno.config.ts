import { defineConfig, presetWind4 } from 'unocss';
import transformerDirectives from '@unocss/transformer-directives';
import transformerVariantGroup from '@unocss/transformer-variant-group';

export default defineConfig({
  presets: [
    presetWind4({
      preflights: {
        reset: true,
      },
    }),
  ],
  transformers: [transformerDirectives(), transformerVariantGroup()],
  // 默认管道不扫描 ts/js，而部分类名映射表定义在 .ts 中（如成员角色标签配色）
  content: {
    pipeline: {
      include: [/\.(vue|html)($|\?)/, /\.[jt]sx?($|\?)/],
      exclude: [/node_modules/, /dist/],
    },
  },
  theme: {
    colors: {
      primary: '#3A84FF',
      'primary-hover': '#5B9BFF',
      'primary-light': '#F0F5FF',
      'primary-tag': '#E1ECFF',
      success: '#14A568',
      'success-dot': '#2DCB56',
      'success-bg': '#E4FAF0',
      warning: '#FF9C01',
      'warn-text': '#CC7A00',
      'warn-bg': '#FFF3E1',
      info: '#699DF4',
      danger: '#EA3636',
      'danger-bg': '#FEEEEE',
      'danger-line': '#F5B5B5',
      title: '#313238',
      content: '#63656E',
      'text-light': '#979BA5',
      placeholder: '#C4C6CC',
      border: '#DCDEE5',
      'line-soft': '#EAEBF0',
      divider: '#DCDEE5',
      bg: '#F5F7FA',
      'panel-sub': '#FAFBFD',
      'table-header': '#F0F1F5',
      'btn-secondary': '#F0F1F5',
      // 成员角色标签配色：浅底深字，各角色可区分
      role: {
        admin: '#299E56',
        'admin-bg': '#DAF6E5',
        env: '#E38B02',
        'env-bg': '#FDEED8',
        dev: '#1768EF',
        'dev-bg': '#E1ECFF',
        ops: '#428499',
        'ops-bg': '#D6F0F9',
      },
      nav: {
        bg: '#182132',
        hover: '#243147',
        line: '#314059',
        text: '#FFFFFF',
        menu: '#96A2B9',
        divider: '#3D4D66',
      },
      sub: '#979BA5',
    },
    font: {
      sans: '"PingFang SC", "Microsoft YaHei", "Helvetica Neue", Arial, sans-serif',
      mono: '"SFMono-Regular", Consolas, "Liberation Mono", Menlo, monospace',
    },
    radius: {
      sm: '2px',
      md: '4px',
      lg: '10px',
    },
    shadow: {
      card: '0 1px 2px rgba(0, 0, 0, 0.05)',
    },
  },
  shortcuts: {
    'flex-center': 'flex items-center justify-center',
    'flex-between': 'flex items-center justify-between',
    'gov-panel': 'bg-white border border-border rounded-[4px]',
    'gov-toolbar': 'px-4 py-3 border-b border-line-soft flex items-center justify-between gap-2.5 flex-wrap',
  },
});
