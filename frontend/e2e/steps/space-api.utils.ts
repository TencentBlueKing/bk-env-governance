const API_BASE = 'http://127.0.0.1:8080';

const DEFAULT_SPACE_READY_TIMEOUT_MS = 90000;
const DEFAULT_RETRY_INTERVAL_MS = 500;
const preferredSpaceIds = new Map<string, string>();
const createReadySpaceIds = new Set<string>();

function safeTime(value: any): number {
  if (!value) return 0;
  const t = Date.parse(value);
  return Number.isNaN(t) ? 0 : t;
}

/** 列表/详情中的环境对象：业务 ID 优先，否则用内部 id */
function envRowId(env: any): string {
  return env?.environmentId || env?.id || '';
}

/** POST 创建环境响应（`{ data: CreateEnvironmentResponse }`）解析环境 ID */
function envIdFromCreateResponse(body: any): string {
  return envRowId(body?.data?.environment);
}

function sortByLatest(items: any[]): any[] {
  return [...items].sort((a, b) => {
    const aTime = Math.max(
      safeTime(a.updatedAt),
      safeTime(a.updated_at),
      safeTime(a.modifiedAt),
      safeTime(a.modified_at),
      safeTime(a.createdAt),
      safeTime(a.created_at),
    );
    const bTime = Math.max(
      safeTime(b.updatedAt),
      safeTime(b.updated_at),
      safeTime(b.modifiedAt),
      safeTime(b.modified_at),
      safeTime(b.createdAt),
      safeTime(b.created_at),
    );
    return bTime - aTime;
  });
}

export function toSpaceName(displayName: string): string {
  const slug = displayName
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
  if (/^[a-z][a-z0-9-]{1,61}[a-z0-9]$/.test(slug)) {
    return slug;
  }
  let hash = 0;
  for (let i = 0; i < displayName.length; i++) {
    hash = ((hash << 5) - hash + displayName.charCodeAt(i)) | 0;
  }
  return `e2e-${(hash >>> 0).toString(36).padStart(6, '0')}`;
}

export function uniqueSpaceName(displayName: string): string {
  const base = toSpaceName(displayName);
  const suffix = Date.now().toString(36).slice(-6);
  const maxBaseLen = 63 - 1 - suffix.length;
  const safeBase = base.slice(0, Math.max(2, maxBaseLen)).replace(/-+$/g, '');
  return `${safeBase}-${suffix}`;
}

export function extractSpaceId(space: any): string {
  return space?.spaceId || space?.space_id || '';
}

export function rememberPreferredSpaceId(spaceName: string, spaceId: string) {
  if (spaceName && spaceId) {
    preferredSpaceIds.set(spaceName, spaceId);
  }
}

export function getPreferredSpaceId(spaceName: string): string {
  return preferredSpaceIds.get(spaceName) || '';
}

export function isSpaceNameMatched(space: any, spaceName: string): boolean {
  return (space?.displayName || space?.display_name) === spaceName || space?.name === spaceName;
}

export async function fetchSpaces(pageSize = 500): Promise<any[]> {
  const listResp = await fetch(`${API_BASE}/api/v1/spaces?page=1&pageSize=${pageSize}`);
  if (!listResp.ok) {
    const body = await listResp.text();
    throw new Error(`获取空间列表失败: ${listResp.status} ${body}`);
  }
  const listData = await listResp.json();
  return listData.data?.spaces || [];
}

export async function isSpaceReachable(spaceId: string): Promise<boolean> {
  if (!spaceId) return false;
  if (createReadySpaceIds.has(spaceId)) return true;
  try {
    const detailResp = await fetch(`${API_BASE}/api/v1/spaces/${spaceId}`);
    if (!detailResp.ok) return false;
    const probeName = `ready-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`.slice(0, 30);
    const createResp = await fetch(`${API_BASE}/api/v1/spaces/${spaceId}/environments`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        name: probeName,
        display_name: 'readiness probe',
        description: 'e2e space readiness probe',
      }),
    });
    if (!createResp.ok) {
      const createBody = await createResp.text();
      if (createResp.status === 404 && createBody.includes('ENV-NF-002')) {
        return false;
      }
      if (createResp.status >= 500) return false;
      return false;
    }
    const createData = await createResp.json().catch(() => ({}));
    const envId = envIdFromCreateResponse(createData);
    if (envId) {
      await fetch(`${API_BASE}/api/v1/spaces/${spaceId}/environments/${envId}`, {
        method: 'DELETE',
      }).catch(() => undefined);
    }
    createReadySpaceIds.add(spaceId);
    return true;
  } catch {
    return false;
  }
}

export async function waitForEnvironmentReadyByName(
  spaceId: string,
  envName: string,
  timeoutMs = 60000,
  retryIntervalMs = DEFAULT_RETRY_INTERVAL_MS,
): Promise<any> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const listResp = await fetch(`${API_BASE}/api/v1/spaces/${spaceId}/environments?page=1&pageSize=200`);
      if (listResp.ok) {
        const listData = await listResp.json();
        const envs = listData.data?.environments || [];
        const env = envs.find((e: any) => e.name === envName || (e.displayName || e.display_name) === envName);
        if (env) {
          const envId = envRowId(env);
          if (envId) {
            const detailResp = await fetch(`${API_BASE}/api/v1/spaces/${spaceId}/environments/${envId}`);
            if (detailResp.ok) {
              return env;
            }
          }
        }
      }
    } catch {
      // ignore and retry
    }
    await new Promise(resolve => setTimeout(resolve, retryIntervalMs));
  }
  throw new Error(`环境 "${envName}" 在空间 "${spaceId}" 下未在 ${timeoutMs}ms 内就绪`);
}

export async function fetchEnvList(spaceId: string, pageSize = 200): Promise<any[]> {
  const envsResp = await fetch(`${API_BASE}/api/v1/spaces/${spaceId}/environments?page=1&pageSize=${pageSize}`);
  if (!envsResp.ok) {
    const body = await envsResp.text();
    throw new Error(`获取环境列表失败: ${envsResp.status} ${body}`);
  }
  const envsData = await envsResp.json();
  return envsData.data?.environments || [];
}

export async function canOpenEnvironment(spaceId: string, envId: string): Promise<boolean> {
  try {
    const detailResp = await fetch(`${API_BASE}/api/v1/spaces/${spaceId}/environments/${envId}`);
    return detailResp.ok;
  } catch {
    return false;
  }
}

export async function findEnvironmentByName(spaceId: string, envName: string): Promise<any | null> {
  const envs = await fetchEnvList(spaceId);
  return envs.find((e: any) => e.name === envName || (e.displayName || e.display_name) === envName) || null;
}

export async function findOpenableEnvironmentByName(spaceId: string, envName: string): Promise<any | null> {
  const env = await findEnvironmentByName(spaceId, envName);
  if (!env) return null;
  const envId = envRowId(env);
  if (!envId) return null;
  return (await canOpenEnvironment(spaceId, envId)) ? env : null;
}

export async function waitForSpaceAndEnvReady(
  spaceName: string,
  envName: string,
  timeoutMs = 20000,
): Promise<{ space: any; env: any }> {
  const space = await waitForReachableSpaceByName(spaceName, timeoutMs);
  const spaceId = extractSpaceId(space);
  const env = await waitForEnvironmentReadyByName(spaceId, envName, timeoutMs);
  return { space, env };
}

export async function isSpaceDetailAndEnvListReachable(spaceId: string): Promise<boolean> {
  if (!spaceId) return false;
  try {
    const [detailResp, envListResp] = await Promise.all([
      fetch(`${API_BASE}/api/v1/spaces/${spaceId}`),
      fetch(`${API_BASE}/api/v1/spaces/${spaceId}/environments?page=1&pageSize=1`),
    ]);
    return detailResp.ok && envListResp.ok;
  } catch {
    return false;
  }
}

export async function findReachableSpaceByName(spaceName: string): Promise<any | null> {
  const preferredSpaceId = getPreferredSpaceId(spaceName);
  if (preferredSpaceId && (await isSpaceReachable(preferredSpaceId))) {
    return {
      spaceId: preferredSpaceId,
      displayName: spaceName,
      name: spaceName,
    };
  }
  const spaces = await fetchSpaces();
  const matchedSpaces = sortByLatest(spaces.filter((s: any) => isSpaceNameMatched(s, spaceName)));
  for (const space of matchedSpaces) {
    const spaceId = extractSpaceId(space);
    if (await isSpaceReachable(spaceId)) {
      return space;
    }
  }
  return null;
}

export async function waitForReachableSpaceByName(
  spaceName: string,
  timeoutMs = DEFAULT_SPACE_READY_TIMEOUT_MS,
  retryIntervalMs = DEFAULT_RETRY_INTERVAL_MS,
): Promise<any> {
  const deadline = Date.now() + timeoutMs;
  let lastError = '';
  while (Date.now() < deadline) {
    try {
      const space = await findReachableSpaceByName(spaceName);
      if (space) return space;
      lastError = `空间 "${spaceName}" 不存在或不可访问`;
    } catch (err: any) {
      lastError = err?.message || String(err);
    }
    await new Promise(resolve => setTimeout(resolve, retryIntervalMs));
  }
  throw new Error(`空间 "${spaceName}" 在 ${timeoutMs}ms 内未就绪` + `${lastError ? `: ${lastError}` : ''}`);
}
