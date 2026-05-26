import { describe, expect, it } from 'vitest';
import { buildCreateSchemaSections, normalizeTemplateDetail } from '@/views/market/componentDetail.utils';

describe('componentDetail utils', () => {
  it('应提取 provide 类型的 create 入参与出参', () => {
    const rawTemplate = {
      template_id: 'tpl-1',
      provider: 'system',
      instance_types: {
        provide: {
          title: '供给实例',
          lifecycle: {
            create: {
              input_schema: {
                type: 'object',
                properties: {
                  cluster_id: { type: 'string', description: '集群 ID' },
                },
              },
              output_schema: {
                type: 'object',
                properties: {
                  endpoint: { type: 'string', description: '访问地址' },
                },
              },
            },
          },
        },
      },
    };

    const template = normalizeTemplateDetail(rawTemplate);
    const sections = buildCreateSchemaSections(template);

    expect(sections).toHaveLength(1);
    expect(sections[0].instanceType).toBe('provide');
    expect(sections[0].title).toBe('供给实例');
    expect((sections[0].inputSchema?.properties as Record<string, any>).cluster_id).toBeTruthy();
    expect((sections[0].outputSchema?.properties as Record<string, any>).endpoint).toBeTruthy();
  });

  it('无 instance_types 时应回退使用模板顶层 schema', () => {
    const rawTemplate = {
      template_id: 'tpl-2',
      input_schema: {
        type: 'object',
        properties: {
          name: { type: 'string' },
        },
      },
      output_schema: {
        type: 'object',
        properties: {
          status: { type: 'string' },
        },
      },
    };

    const template = normalizeTemplateDetail(rawTemplate);
    const sections = buildCreateSchemaSections(template);

    expect(sections).toHaveLength(1);
    expect(sections[0].instanceType).toBe('default');
    expect((sections[0].inputSchema?.properties as Record<string, any>).name).toBeTruthy();
    expect((sections[0].outputSchema?.properties as Record<string, any>).status).toBeTruthy();
  });
});
