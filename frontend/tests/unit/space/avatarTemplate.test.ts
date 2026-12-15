import { beforeEach, describe, expect, it, vi } from 'vitest';

import { createAvatarTemplate, getAvatarTemplate, saasClient, updateAvatarTemplate } from '@/api/saas-client';
import { createAvatarTemplateBlueprint, validateAvatarTemplate } from '@/views/workbench/avatarTemplate';

vi.mock('@/utils/auth', () => ({ handleUnauthorized: vi.fn() }));

function validBlueprint() {
  const blueprint = createAvatarTemplateBlueprint();
  blueprint.name = 'avatar-demo';
  blueprint.displayName = 'Avatar 模板';
  blueprint.sandbox.image = 'registry.example/avatar:v1';
  return blueprint;
}

beforeEach(() => vi.resetAllMocks());

describe('Avatar 模板协议', () => {
  it('使用共享 SaaS 客户端，保留详情的模板元信息和长整型 ID', async () => {
    const blueprint = validBlueprint();
    blueprint.tcaplus.bkBizId = '9007199254740993';
    const detail = { blueprint, template: { templateId: 'tpl / 1', custom: { revision: 3 } } };
    const response = { data: { data: detail } };
    vi.spyOn(saasClient, 'get').mockResolvedValue(response);
    vi.spyOn(saasClient, 'post').mockResolvedValue(response);
    vi.spyOn(saasClient, 'put').mockResolvedValue(response);

    await expect(getAvatarTemplate('game / dev', 'tpl / 1')).resolves.toEqual(detail);
    await expect(createAvatarTemplate('game / dev', blueprint)).resolves.toEqual(detail);
    await expect(updateAvatarTemplate('game / dev', 'tpl / 1', blueprint)).resolves.toEqual(detail);
    const path = '/saas-api/v1/spaces/game%20%2F%20dev/workbench/templates';
    expect(saasClient.get).toHaveBeenCalledWith(`${path}/tpl%20%2F%201`, expect.any(Object));
    expect(saasClient.post).toHaveBeenCalledWith(path, blueprint, expect.any(Object));
    expect(saasClient.put).toHaveBeenCalledWith(`${path}/tpl%20%2F%201`, blueprint, expect.any(Object));
  });
});

describe('Avatar 模板输入校验', () => {
  it('校验基础字段、正数资源规格及端口范围', () => {
    const blueprint = validBlueprint();
    expect(validateAvatarTemplate(blueprint)).toBe('');
    blueprint.sandbox.replicas = 1.5;
    expect(validateAvatarTemplate(blueprint)).not.toBe('');
    blueprint.sandbox.replicas = 1;
    blueprint.clb = {
      enabled: true,
      sourceComponent: '',
      rules: [{ listenerPort: 65535, protocol: 'TCP', targetPort: 80 }],
    };
    expect(validateAvatarTemplate(blueprint)).not.toBe('');
    blueprint.clb.sourceComponent = 'shared_clb';
    expect(validateAvatarTemplate(blueprint)).toBe('');
    blueprint.clb.rules[0].listenerPort = 65536;
    expect(validateAvatarTemplate(blueprint)).not.toBe('');
  });

  it('Tcaplus 支持继承空间 ID，只对启用的组件和所选制品来源进行校验', () => {
    const blueprint = validBlueprint();
    blueprint.tcaplus.enabled = true;
    expect(validateAvatarTemplate(blueprint)).not.toBe('');
    blueprint.tcaplus.omsCredentialId = 'oms-cred';
    expect(validateAvatarTemplate(blueprint)).toBe('');
    blueprint.tcaplus.createMode = 'schema';
    expect(validateAvatarTemplate(blueprint)).not.toBe('');
    blueprint.tcaplus.schemaBranch = 'main';
    blueprint.tcaplus.schemaVersion = 'v1';
    blueprint.tcaplus.schemaArtifact = 'schema.tgz';
    expect(validateAvatarTemplate(blueprint)).toBe('');
    blueprint.tcaplus.createMode = 'none';
    blueprint.binaryApp.packageSource = 'bkrepo';
    blueprint.binaryApp.bkrepoFileSourceCode = 'file-source';
    blueprint.binaryApp.targetDir = '/data/app/app.tgz';
    expect(validateAvatarTemplate(blueprint)).not.toBe('');
    blueprint.binaryApp.bkrepoPath = '/release/{version}/app.tgz';
    expect(validateAvatarTemplate(blueprint)).toBe('');
    blueprint.binaryApp.packageSource = 'cfs';
    expect(validateAvatarTemplate(blueprint)).not.toBe('');
    blueprint.binaryApp.cfsIp = '192.0.2.1';
    blueprint.binaryApp.cfsSubFolder = '/packages';
    blueprint.binaryApp.targetDir = '/app';
    expect(validateAvatarTemplate(blueprint)).toBe('');
  });
});
