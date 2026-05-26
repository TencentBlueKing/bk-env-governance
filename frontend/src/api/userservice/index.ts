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
import { httpClient } from '@/api/http-client';

export interface CurrentUserResponse {
  user: null | UserInfo;
}

export interface LoginUrlResponse {
  login_url: string;
}

export interface LogoutResponse {
  login_url: string;
  success: boolean;
}

export interface UserInfo {
  bk_uid: string;
  department?: string;
  /** 展示名（网关/登录态多为 camelCase） */
  displayName?: string;
  display_name: string;
  email?: string;
  username: string;
}

export const fetchLoginUrl = async (callbackUrl?: string): Promise<LoginUrlResponse> => {
  const response = await httpClient.get<LoginUrlResponse>('/api/v1/auth/loginUrl', {
    params: callbackUrl ? { callback_url: callbackUrl } : undefined,
  });
  return response.data;
};

export const fetchCurrentUser = async (): Promise<CurrentUserResponse> => {
  const response = await httpClient.get<CurrentUserResponse>('/api/v1/auth/userinfo');
  return response.data;
};

export const logoutUser = async (): Promise<LogoutResponse> => {
  const response = await httpClient.post<LogoutResponse>('/api/v1/auth/logout');
  return response.data;
};

export default {
  fetchLoginUrl,
  fetchCurrentUser,
  logoutUser,
};
