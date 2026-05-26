/// <reference types="vitest" />
import { defineConfig, loadEnv } from 'vite';
import vue from '@vitejs/plugin-vue';
import UnoCSS from 'unocss/vite';
import { fileURLToPath, URL } from 'node:url';

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '');

  return {
    plugins: [UnoCSS(), vue()],
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url)),
      },
    },
    server: {
      host: env.VITE_DEV_HOST || 'localhost',
      port: Number(env.VITE_DEV_PORT) || 3000,
      allowedHosts: (env.VITE_DEV_ALLOWED_HOSTS || '')
        .split(',')
        .map(item => item.trim())
        .filter(Boolean),
      open: true,
      proxy: {
        '/api': {
          target: env.VITE_API_TARGET || 'http://localhost:8080',
          changeOrigin: true,
          secure: false,
        },
        '/bk-user-api': {
          target: env.VITE_BK_USER_WEB_URL,
          changeOrigin: true,
          secure: false,
          rewrite: path => path.replace(/^\/bk-user-api/, ''),
          configure: proxy => {
            proxy.on('proxyReq', proxyReq => {
              const target = env.VITE_BK_USER_WEB_URL || '';
              proxyReq.setHeader('Origin', target);
              proxyReq.setHeader('Referer', `${target}/`);
              proxyReq.setHeader('Sec-Fetch-Dest', 'empty');
              proxyReq.setHeader('Sec-Fetch-Mode', 'cors');
              proxyReq.setHeader('Sec-Fetch-Site', 'same-site');
            });
          },
        },
      },
    },
    test: {
      environment: 'jsdom',
      globals: true,
    },
  };
});
