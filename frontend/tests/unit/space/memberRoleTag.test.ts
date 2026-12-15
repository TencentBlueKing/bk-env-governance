import { describe, expect, it } from 'vitest';

import { getRoleTagClass } from '@/views/space/components/memberRoleTag';

describe('getRoleTagClass', () => {
  it('空间管理员使用绿色标签而非危险红色', () => {
    expect(getRoleTagClass('space_admin')).toBe('bg-role-admin-bg text-role-admin');
  });

  it('各角色使用可区分的浅色标签', () => {
    expect(getRoleTagClass('env_admin')).toBe('bg-role-env-bg text-role-env');
    expect(getRoleTagClass('developer')).toBe('bg-role-dev-bg text-role-dev');
    expect(getRoleTagClass('operator')).toBe('bg-role-ops-bg text-role-ops');
    expect(getRoleTagClass('viewer')).toBe('bg-btn-secondary text-content');
  });

  it('未知角色回退为默认样式', () => {
    expect(getRoleTagClass('unknown')).toBe('');
  });
});
