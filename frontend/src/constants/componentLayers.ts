/*
 * Tencent is pleased to support the open source community by making
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) available.
 *
 * Copyright (C) 2021 THL A29 Limited, a Tencent company.  All rights reserved.
 *
 * 蓝鲸智云PaaS平台 (BlueKing PaaS) is licensed under the MIT License.
 *
 * License for 蓝鲸智云PaaS平台 (BlueKing PaaS):
 *
 * ---------------------------------------------------
 * Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated
 * documentation files (the "Software"), to deal in the Software without restriction, including without limitation
 * the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and
 * to permit persons to whom the Software is furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in all copies or substantial portions of
 * the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO
 * THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF
 * CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
 * IN THE SOFTWARE.
 */
import { AppWindow, Boxes, CircleHelp, Server } from 'lucide-vue-next';

export const COMPONENT_LAYERS = {
  resource: { label: '资源', color: '#087F8C', background: '#EAF7F8', icon: Server },
  component: { label: '组件', color: '#2468D6', background: '#EDF3FF', icon: Boxes },
  application: { label: '应用', color: '#7652B8', background: '#F3EFFA', icon: AppWindow },
  unclassified: { label: '待分类', color: '#63656E', background: '#F0F1F5', icon: CircleHelp },
} as const;

export type ComponentLayer = keyof typeof COMPONENT_LAYERS;
export type LayerFilterValue = 'all' | ComponentLayer;

export function resolveComponentLayer(value?: string): ComponentLayer {
  return value === 'resource' || value === 'component' || value === 'application' ? value : 'unclassified';
}
