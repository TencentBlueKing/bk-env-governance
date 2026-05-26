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
import { type CSSProperties, type Ref, computed, onBeforeUnmount, ref, watch } from 'vue';

export interface DraggableOptions {
  /** Minimum distance from parent edges in px (default: 8) */
  edgeMargin?: number;
  /** Initial CSS position before first drag (default: `{ right: '16px', bottom: '16px' }`) */
  initialStyle?: CSSProperties;
}

export function useDraggable(elRef: Ref<HTMLElement | null>, options: DraggableOptions = {}) {
  const { initialStyle = { right: '16px', bottom: '16px' }, edgeMargin = 8 } = options;

  const isDragging = ref(false);
  const position = ref<null | { x: number; y: number }>(null);
  let dragOffset = { x: 0, y: 0 };

  const style = computed<CSSProperties>(() => {
    if (!position.value) return initialStyle;
    return {
      left: `${position.value.x}px`,
      top: `${position.value.y}px`,
    };
  });

  const clamp = (val: number, min: number, max: number) => Math.max(min, Math.min(max, val));

  const getParentRect = (el: HTMLElement) =>
    el.offsetParent?.getBoundingClientRect() ?? {
      left: 0,
      top: 0,
      width: window.innerWidth,
      height: window.innerHeight,
    };

  /** 将当前位置 clamp 到父容器范围内 */
  const clampToParent = (el: HTMLElement) => {
    if (!position.value) return;
    const parentRect = getParentRect(el);
    const maxX = parentRect.width - el.offsetWidth - edgeMargin;
    const maxY = parentRect.height - el.offsetHeight - edgeMargin;
    position.value = {
      x: clamp(position.value.x, edgeMargin, maxX),
      y: clamp(position.value.y, edgeMargin, maxY),
    };
  };

  // 监听父容器尺寸变化，自动将工具条拉回容器内
  let resizeObserver: null | ResizeObserver = null;

  const setupResizeObserver = (el: HTMLElement) => {
    const parent = el.offsetParent as HTMLElement | null;
    if (!parent) return;
    resizeObserver = new ResizeObserver(() => clampToParent(el));
    resizeObserver.observe(parent);
  };

  const onPointerMove = (e: PointerEvent) => {
    const el = elRef.value;
    if (!el) return;

    const parentRect = getParentRect(el);
    const maxX = parentRect.width - el.offsetWidth - edgeMargin;
    const maxY = parentRect.height - el.offsetHeight - edgeMargin;

    position.value = {
      x: clamp(e.clientX - parentRect.left - dragOffset.x, edgeMargin, maxX),
      y: clamp(e.clientY - parentRect.top - dragOffset.y, edgeMargin, maxY),
    };
  };

  const onPointerUp = () => {
    isDragging.value = false;
    document.removeEventListener('pointermove', onPointerMove);
    document.removeEventListener('pointerup', onPointerUp);
  };

  const onPointerDown = (e: PointerEvent) => {
    const el = elRef.value;
    if (!el) return;
    e.preventDefault();

    const rect = el.getBoundingClientRect();
    const parentRect = getParentRect(el);

    if (!position.value) {
      position.value = {
        x: rect.left - parentRect.left,
        y: rect.top - parentRect.top,
      };
    }

    dragOffset = { x: e.clientX - rect.left, y: e.clientY - rect.top };
    isDragging.value = true;

    document.addEventListener('pointermove', onPointerMove);
    document.addEventListener('pointerup', onPointerUp);
  };

  // 元素挂载后自动启动 ResizeObserver
  watch(
    elRef,
    el => {
      if (el) setupResizeObserver(el);
    },
    { immediate: true },
  );

  onBeforeUnmount(() => {
    document.removeEventListener('pointermove', onPointerMove);
    document.removeEventListener('pointerup', onPointerUp);
    resizeObserver?.disconnect();
    resizeObserver = null;
  });

  return {
    /** Bind to the drag handle's `@pointerdown` */
    onPointerDown,
    /** Whether the element is currently being dragged */
    isDragging,
    /** Bind to the element's `:style` */
    style,
    /** Current pixel position (null = initial CSS position) */
    position,
  };
}
