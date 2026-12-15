import { describe, expect, it } from 'vitest';

import { buildCreateSchemaSections } from '@/views/market/componentDetail.utils';

describe('componentDetail utils', () => {
  it('应提取 provide 类型的 create 入参与出参', () => {
    const sections = buildCreateSchemaSections({
      templateId: 'tpl-1',
      provider: 'system',
      instanceTypes: {
        provide: {
          title: '供给实例',
          lifecycle: {
            create: {
              inputSchema: {
                type: 'object',
                properties: {
                  cluster_id: { type: 'string', description: '集群 ID' },
                },
              },
              outputSchema: {
                type: 'object',
                properties: {
                  endpoint: { type: 'string', description: '访问地址' },
                },
              },
            },
          },
        },
      },
    });

    expect(sections).toHaveLength(1);
    expect(sections[0].instanceType).toBe('provide');
    expect(sections[0].title).toBe('供给实例');
    expect((sections[0].inputSchema?.properties as Record<string, any>).cluster_id).toBeTruthy();
    expect((sections[0].outputSchema?.properties as Record<string, any>).endpoint).toBeTruthy();
  });

  it('无 instanceTypes 时应回退使用模板顶层 schema', () => {
    const sections = buildCreateSchemaSections({
      templateId: 'tpl-2',
      inputSchema: {
        type: 'object',
        properties: {
          name: { type: 'string' },
        },
      },
      outputSchema: {
        type: 'object',
        properties: {
          status: { type: 'string' },
        },
      },
    });

    expect(sections).toHaveLength(1);
    expect(sections[0].instanceType).toBe('default');
    expect((sections[0].inputSchema?.properties as Record<string, any>).name).toBeTruthy();
    expect((sections[0].outputSchema?.properties as Record<string, any>).status).toBeTruthy();
  });
});
