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
  theme: {
    colors: {
      primary: '#3A84FF',
      success: '#2DCB8D',
      warning: '#FF9C01',
      info: '#699DF4',
      danger: '#EA3636',
      title: '#313238',
      content: '#63656E',
      'text-light': '#979BA5',
      placeholder: '#C4C6CC',
      border: '#DCDEE5',
      divider: '#DCDEE5',
      bg: '#F5F7FA',
      'table-header': '#FAFBFD',
      'btn-secondary': '#F0F1F5',
      nav: {
        bg: '#182132',
        text: '#FFFFFF',
        menu: '#96A2B9',
        divider: '#3D4D66',
      },
      sub: '#979BA5',
    },
    font: {
      sans: '"Inter", "PingFang SC", "Microsoft YaHei", sans-serif',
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
  },
});
