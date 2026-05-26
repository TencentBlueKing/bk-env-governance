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
import { createApp } from 'vue';

import bkui from 'bkui-vue';
import { bkTooltips, clickoutside } from 'bkui-vue';
import tippy from 'tippy.js';

import App from './App.vue';
import i18n from './i18n';
import router from './router';

import './assets/styles/overrides.css';
import '@blueking/tdesign-ui/vue3/index.css';
import 'bkui-vue/dist/style.css';
import 'tdesign-vue-next/es/style/index.css';
import 'tippy.js/dist/tippy.css';
import 'tippy.js/themes/light.css';
import 'virtual:uno.css';
// TDesign 之定义主题色，需要在引入 TDesign 样式之后
// eslint-disable-next-line perfectionist/sort-imports
import './assets/styles/TDesign-theme.css';

tippy.setDefaultProps({
  theme: 'light',
});

const app = createApp(App);

app.use(router);
app.use(i18n);
app.use(bkui);
app.directive('clickoutside', clickoutside);
app.directive('bk-tooltips', bkTooltips);
app.mount('#app');
