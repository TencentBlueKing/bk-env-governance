import { describe, expect, it } from 'vitest';

import { resolveComponentDisplayStatus } from '@/views/environment/components/componentStatus';

describe('componentStatus', () => {
  it('pendingChangeType 为 remove 且原状态为 running 时应展示待删除', () => {
    expect(
      resolveComponentDisplayStatus({
        status: 'running',
        pending_change_type: 'remove',
      }),
    ).toBe('pending_remove');
  });

  it('pendingChangeType 为 remove 且原状态为 deleting 时应继续展示删除中', () => {
    expect(
      resolveComponentDisplayStatus({
        status: 'deleting',
        pending_change_type: 'remove',
      }),
    ).toBe('deleting');
  });

  it('pendingChangeType 为 remove 且原状态为 failed 时应展示删除失败', () => {
    expect(
      resolveComponentDisplayStatus({
        status: 'failed',
        pending_change_type: 'remove',
      }),
    ).toBe('delete_failed');
  });
});
