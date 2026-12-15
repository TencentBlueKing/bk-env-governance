import { describe, expect, it } from 'vitest';

import {
  applySchemaAnnotations,
  collectCarrierCandidates,
  isRefForbidden,
} from '@/components/dag-editor/editor/schemaAnnotations';

import type { DagNode, JSONSchema } from '@/components/dag-editor/types';

const makeNode = (overrides: Partial<DagNode>): DagNode => ({
  id: 'node-1',
  templateId: 'tpl-1',
  refName: 'node_1',
  displayName: '节点 1',
  type: 'sandbox',
  config: {},
  position: { x: 0, y: 0 },
  size: { width: 200, height: 76 },
  status: 'running',
  topologyLevel: 0,
  ...overrides,
});

describe('schemaAnnotations', () => {
  it('识别 x-ref: forbid 字段', () => {
    expect(isRefForbidden({ type: 'string', 'x-ref': 'forbid' })).toBe(true);
    expect(isRefForbidden({ type: 'string' })).toBe(false);
    expect(isRefForbidden(undefined)).toBe(false);
  });

  it('已提交实例上 x-update: immutable 递归禁用字段并附提示，未提交实例不禁用', () => {
    const createSchema = (): JSONSchema => ({
      type: 'object',
      properties: {
        source_component: {
          type: 'string',
          description: '公共 CLB',
          'x-update': 'immutable',
        },
        carrier: {
          type: 'object',
          properties: {
            name: {
              type: 'string',
              'x-update': 'immutable',
            },
          },
        },
        image: {
          type: 'string',
          description: '镜像地址',
          'x-update': 'recreate',
        },
      },
    });

    const uncommitted = applySchemaAnnotations(createSchema(), { isCommitted: false, isReadonly: false });
    expect((uncommitted.properties?.source_component as Record<string, unknown>)['ui:component']).toBeUndefined();
    expect(uncommitted.properties?.image?.description).toBe('镜像地址');

    const committed = applySchemaAnnotations(createSchema(), { isCommitted: true, isReadonly: false });
    const srcUi = (committed.properties?.source_component as Record<string, unknown>)['ui:component'] as Record<
      string,
      unknown
    >;
    expect(srcUi?.disabled).toBe(true);
    expect(committed.properties?.source_component?.description).toContain('已部署后不可修改');

    const carrierProps = (committed.properties?.carrier as Record<string, unknown>).properties as Record<
      string,
      Record<string, unknown>
    >;
    expect((carrierProps.name['ui:component'] as Record<string, unknown>)?.disabled).toBe(true);
    expect(committed.properties?.image?.description).toContain('触发资源重建');
  });

  it('为应用层 carrier.name 注入同画布 cvm / sandbox 候选载体', () => {
    const nodes: DagNode[] = [
      makeNode({ id: 'n-sbx', refName: 'game_sandbox', displayName: '游戏服沙箱', type: 'sandbox' }),
      makeNode({ id: 'n-cvm', refName: 'worker_cvm', displayName: 'worker_cvm', type: 'cvm' }),
      makeNode({ id: 'n-clb', refName: 'gateway_clb', displayName: '接入 CLB', type: 'clb' }),
      makeNode({ id: 'n-app', refName: 'game_app', displayName: '游戏应用', type: 'binary-app' }),
    ];
    const candidates = collectCarrierCandidates(nodes, 'n-app');
    expect(candidates).toEqual([
      { label: '游戏服沙箱 (game_sandbox)', value: 'game_sandbox' },
      { label: 'worker_cvm', value: 'worker_cvm' },
    ]);

    const schema: JSONSchema = {
      type: 'object',
      properties: {
        carrier: {
          type: 'object',
          properties: {
            name: { type: 'string', 'x-update': 'immutable' },
          },
        },
      },
    };
    const enhanced = applySchemaAnnotations(schema, {
      isCommitted: false,
      isReadonly: false,
      carrierCandidates: candidates,
    });
    const carrierName = (
      (enhanced.properties?.carrier as Record<string, unknown>).properties as Record<string, Record<string, unknown>>
    ).name;
    expect((carrierName['ui:component'] as Record<string, unknown>)?.suggestions).toEqual(candidates);
  });
});
