import bkuiLint from '@blueking/bkui-lint/eslint.mjs';

export default [
  ...bkuiLint,
  {
    ignores: [
      'src/api/**',
      'e2e/**',
      '.features-gen/**',
      'tests/**',
      'playwright.config.ts',
      'uno.config.ts',
      'vite.config.js',
      'src/mock/**',
      'src/__tests__/**',
    ],
  },
  {
    rules: {
      '@typescript-eslint/naming-convention': 'off',
      '@typescript-eslint/member-ordering': 'off',
    },
  },
];
