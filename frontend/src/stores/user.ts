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
import { reactive } from 'vue';

import { type UserInfo, fetchCurrentUser } from '@/api/userservice';
import { getLogoutUrl, isLoginEnabled } from '@/utils/auth';

interface UserState {
  isLoading: boolean;
  user: null | UserInfo;
}

const state = reactive<UserState>({
  user: null,
  isLoading: false,
});

export const useUserStore = () => {
  const buildLocalUser = (): UserInfo => ({
    bk_uid: 'local',
    username: 'local',
    display_name: '本地调试',
  });

  const fetchUser = async () => {
    state.isLoading = true;
    if (!isLoginEnabled()) {
      state.user = buildLocalUser();
      state.isLoading = false;
      return;
    }
    try {
      const response = await fetchCurrentUser();
      state.user = response.user;
    } catch (_error) {
      state.user = null;
    } finally {
      state.isLoading = false;
    }
  };

  const logout = () => {
    if (!isLoginEnabled()) {
      state.user = buildLocalUser();
      return;
    }
    state.user = null;
    const logoutUrl = getLogoutUrl();
    if (logoutUrl) {
      window.location.href = logoutUrl;
    }
  };

  return {
    state,
    fetchUser,
    logout,
  };
};
