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
import { cancelPendingRequests } from '@/api/http-client';
import i18n from '@/i18n';
import { useUserStore } from '@/stores/user';
import { getLoginUrl, isLoginEnabled } from '@/utils/auth';

import type { Router } from 'vue-router';

/**
 * 注册全局路由守卫
 */
export function setupGuards(router: Router) {
  // 路由跳转取消请求守卫
  router.beforeEach(() => {
    cancelPendingRequests();
    return true;
  });

  // 登录守卫
  router.beforeEach(async to => {
    if (!isLoginEnabled()) {
      return true;
    }
    if (to.meta.public) {
      return true;
    }

    const store = useUserStore();
    if (store.state.user) {
      return true;
    }

    await store.fetchUser();
    if (!store.state.user) {
      const loginUrl = getLoginUrl();
      if (loginUrl) {
        window.location.href = loginUrl;
      }
      return false;
    }
    return true;
  });

  // 标题守卫
  router.afterEach(to => {
    const t = i18n.global.t;
    document.title = `${to.meta.title || t('首页')} - ${t('环境治理平台')}`;
  });
}
