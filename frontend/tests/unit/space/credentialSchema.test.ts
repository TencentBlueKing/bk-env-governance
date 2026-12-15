import { describe, expect, it } from 'vitest';

import { buildCredentialData, parseCredentialFields } from '@/views/space/components/credentialSchema';

const genericSchema = {
  type: 'object',
  required: ['value'],
  properties: {
    key: { type: 'string', title: '密钥名', description: '密钥标识名称' },
    value: { type: 'string', title: '密钥值', description: '密钥值', sensitive: true },
  },
};

describe('parseCredentialFields', () => {
  it('按 schema 声明顺序解析字段，标记必填与敏感', () => {
    expect(parseCredentialFields(genericSchema)).toEqual([
      { key: 'key', title: '密钥名', description: '密钥标识名称', required: false, sensitive: false },
      { key: 'value', title: '密钥值', description: '密钥值', required: true, sensitive: true },
    ]);
  });

  it('缺少 title 时回退为字段名', () => {
    expect(parseCredentialFields({ properties: { token: { type: 'string' } } })).toEqual([
      { key: 'token', title: 'token', description: '', required: false, sensitive: false },
    ]);
  });

  it('schema 为空或不含 properties 时返回空列表', () => {
    expect(parseCredentialFields(undefined)).toEqual([]);
    expect(parseCredentialFields({ type: 'object' })).toEqual([]);
  });
});

describe('buildCredentialData', () => {
  const fields = parseCredentialFields(genericSchema);

  it('去除首尾空白并丢弃未填写的选填字段', () => {
    expect(buildCredentialData(fields, { key: '  ', value: ' secret ' })).toEqual({ value: 'secret' });
  });

  it('保留全部已填写字段', () => {
    expect(buildCredentialData(fields, { key: 'reader', value: 'token' })).toEqual({
      key: 'reader',
      value: 'token',
    });
  });

  it('忽略 schema 之外的字段', () => {
    expect(buildCredentialData(fields, { value: 'v', extra: 'x' })).toEqual({ value: 'v' });
  });
});
