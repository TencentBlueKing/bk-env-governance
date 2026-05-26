/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 */
import type { ComponentTemplate, InstanceTypeOption, JSONSchema } from '../types';

export const resolveInputSchemaForConfigForm = ({
  activeTemplate,
  canUseCreate,
  instanceTypeData,
  isReadonly,
}: {
  activeTemplate: ComponentTemplate | null;
  canUseCreate: boolean;
  instanceTypeData: InstanceTypeOption | null;
  isReadonly: boolean;
}): JSONSchema | null => {
  if (!instanceTypeData) return activeTemplate?.inputSchema || null;

  if (canUseCreate) {
    return instanceTypeData.inputSchema || activeTemplate?.inputSchema || null;
  }

  if (isReadonly) {
    return instanceTypeData.inputSchema || instanceTypeData.getInputSchema || activeTemplate?.inputSchema || null;
  }

  if (instanceTypeData.updateInputSchema) {
    return instanceTypeData.updateInputSchema;
  }

  return null;
};
