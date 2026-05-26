const HEALTH_URL = 'http://127.0.0.1:8080/health';

export default async function globalSetup() {
  // 数据库重置由 make db-reset-docker 在测试启动前完成
  // 此处仅通过 /health 接口等待后端就绪
  console.log('[globalSetup] Waiting for backend health check...');
  try {
    await waitForHealthy(HEALTH_URL, 10000);
    console.log('[globalSetup] Backend ready!');
  } catch {
    console.warn('[globalSetup] Backend not available, tests requiring API will fail');
  }
}

async function waitForHealthy(url: string, timeoutMs: number): Promise<void> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    try {
      const resp = await fetch(url);
      if (resp.ok) return;
    } catch {
      // 连接失败，继续重试
    }
    await new Promise(r => setTimeout(r, 1000));
  }
  throw new Error(`Backend health check failed after ${timeoutMs}ms`);
}
