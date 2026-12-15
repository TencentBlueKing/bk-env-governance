/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
export interface AvatarTemplateBlueprint {
  description: string;
  displayName: string;
  enabled: boolean;
  extraComponents?: string[];
  name: string;
  unmappedWarnings?: string[];
  version: string;
  binaryApp: {
    bkrepoFileSourceCode: string;
    bkrepoPath?: string;
    cfsIp: string;
    cfsSubFolder: string;
    configFiles: AvatarTemplateConfigFile[];
    packageSource: 'bkrepo' | 'cfs' | 'image';
    packageVersion?: string;
    scripts: { configSetRef?: string; deploy: string; reload: string; start: string; stop: string };
    targetDir: string;
  };
  clb: {
    enabled: boolean;
    rules: { listenerPort: number; protocol: string; targetPort: number }[];
    sourceComponent?: string;
  };
  sandbox: {
    cpu: number;
    dataDisks: { mountPath?: string; name?: string; size: number }[];
    image: string;
    imagePullCredentialId: string;
    imageUpdatePolicy: string;
    memory: number;
    replicas: number;
    rootDiskSize: number;
  };
  tcaplus: {
    appId: string;
    bkBizId: string;
    createMode: 'none' | 'schema';
    enabled: boolean;
    omsCredentialId?: string;
    schemaArtifact?: string;
    schemaBranch?: string;
    schemaVersion?: string;
    setId: string;
    zoneCount: number;
  };
}

export interface AvatarTemplateConfigFile {
  content?: string;
  targetPath: string;
}

export function createAvatarTemplateBlueprint(): AvatarTemplateBlueprint {
  return {
    name: '',
    displayName: '',
    version: '1.0.0',
    description: '',
    enabled: true,
    sandbox: {
      replicas: 1,
      cpu: 4,
      memory: 8,
      rootDiskSize: 100,
      dataDisks: [],
      image: '',
      imageUpdatePolicy: 'reset',
      imagePullCredentialId: '',
    },
    tcaplus: {
      enabled: false,
      zoneCount: 1,
      createMode: 'none',
      bkBizId: '',
      appId: '',
      setId: '',
    },
    clb: { enabled: false, rules: [] },
    binaryApp: {
      packageSource: 'image',
      bkrepoFileSourceCode: '',
      cfsIp: '',
      cfsSubFolder: '',
      targetDir: '',
      configFiles: [],
      scripts: { deploy: '', start: '', stop: '', reload: '' },
    },
  };
}

const positiveInt = (value: number) => Number.isSafeInteger(value) && value > 0;
const validPort = (value: number) => positiveInt(value) && value <= 65535;

export function validateAvatarTemplate(blueprint: AvatarTemplateBlueprint): string {
  const { name, displayName, version, sandbox, tcaplus, clb, binaryApp } = blueprint;
  if (!name.trim() || !displayName.trim() || !version.trim()) {
    return '请填写模板标识、显示名称和版本';
  }
  if (
    ![sandbox.replicas, sandbox.cpu, sandbox.memory, sandbox.rootDiskSize].every(positiveInt) ||
    sandbox.replicas > 20 ||
    sandbox.dataDisks.some(disk => !positiveInt(disk.size)) ||
    !sandbox.image.trim()
  ) {
    return '请填写完整的基础镜像与正整数资源规格，实例数量须在 1 至 20 之间';
  }
  if (binaryApp.packageSource === 'image' && sandbox.imageUpdatePolicy !== 'reset') {
    return '镜像交付要求镜像更新策略为重置根盘';
  }
  if (
    tcaplus.enabled &&
    (!positiveInt(tcaplus.zoneCount) || tcaplus.zoneCount > 20 || !tcaplus.omsCredentialId?.trim())
  ) {
    return '请填写有效的游戏区数量（1 至 20）并选择 OMS 凭证';
  }
  if (
    tcaplus.enabled &&
    tcaplus.createMode === 'schema' &&
    ![tcaplus.schemaBranch, tcaplus.schemaVersion, tcaplus.schemaArtifact].every(value => value?.trim())
  ) {
    return '从库表文件创建时，请填写表结构包分支、版本和文件名';
  }
  if (
    clb.enabled &&
    (!clb.sourceComponent?.trim() ||
      !clb.rules.length ||
      clb.rules.some(
        rule => !['TCP', 'UDP'].includes(rule.protocol) || !validPort(rule.listenerPort) || !validPort(rule.targetPort),
      ))
  ) {
    return '启用端口暴露须选择空间公共 CLB 并至少配置一条有效的 TCP/UDP 转发规则';
  }
  if (
    binaryApp.packageSource === 'bkrepo' &&
    (!binaryApp.bkrepoFileSourceCode.trim() || !binaryApp.bkrepoPath?.trim())
  ) {
    return '请填写 JOB 文件源编码与制品文件路径';
  }
  if (binaryApp.packageSource === 'cfs' && !binaryApp.cfsIp.trim()) {
    return '请填写 CFS IP';
  }
  if (binaryApp.packageSource !== 'image' && !binaryApp.targetDir.trim()) {
    return '请填写制品目标路径';
  }
  if (binaryApp.configFiles.some(file => !file.targetPath.trim())) {
    return '请填写配置文件的目标路径';
  }
  return '';
}
