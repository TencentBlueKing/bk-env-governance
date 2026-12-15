/// <reference types="vitest" />
import { defineConfig, loadEnv, searchForWorkspaceRoot } from 'vite';
import vue from '@vitejs/plugin-vue';
import UnoCSS from 'unocss/vite';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, URL } from 'node:url';

function expandHome(value) {
  if (!value) return '';
  if (value.startsWith('~/')) return path.join(os.homedir(), value.slice(2));
  if (value.startsWith('$HOME/')) return path.join(os.homedir(), value.slice(6));
  return value;
}

function localHttps(env) {
  if (env.VITE_DEV_HTTPS !== 'true') return undefined;
  const cert = expandHome(env.VITE_DEV_HTTPS_CERT);
  const key = expandHome(env.VITE_DEV_HTTPS_KEY);
  if (!cert || !key) return undefined;
  return { cert: fs.readFileSync(cert), key: fs.readFileSync(key) };
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '');

  return {
    plugins: [UnoCSS(), vue()],
    resolve: {
      alias: [
        {
          find: '@',
          replacement: fileURLToPath(new URL('./src', import.meta.url)),
        },
        {
          find: /^bkui-vue$/,
          replacement: fileURLToPath(new URL('./node_modules/bkui-vue/lib/index.js', import.meta.url)),
        },
      ],
    },
    server: {
      // 工作树可复用项目依赖；只放行该依赖的真实路径，避免样式请求被拒绝。
      fs: {
        allow: [searchForWorkspaceRoot(process.cwd()), fs.realpathSync(new URL('./node_modules', import.meta.url))],
      },
      host: env.VITE_DEV_HOST || 'localhost',
      port: Number(env.VITE_DEV_PORT) || 3000,
      https: localHttps(env),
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
        '/saas-api': {
          target: env.VITE_SAAS_API_TARGET || 'http://127.0.0.1:3001',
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
      // e2e 及 playwright-bdd 由 .feature 生成的 spec 交由 Playwright 运行，不进单测
      exclude: ['**/node_modules/**', '**/dist/**', '.features-gen/**', 'e2e/**'],
    },
  };
});
