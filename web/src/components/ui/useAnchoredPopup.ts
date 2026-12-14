import { useCallback, useLayoutEffect, useRef, useState } from 'react';

// Keep an overlay in the modal's focus scope, outside its scrolling form.
// A body portal alone sits behind a native modal and receives no pointer events.
export function useAnchoredPopup(align: 'start' | 'end' = 'start') {
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const [host, setHost] = useState<HTMLElement | null>(null);
  const show = useCallback(() => {
    const anchor = trigger.current;
    if (!anchor || anchor.disabled) return;
    setHost(anchor.closest<HTMLDialogElement>('dialog[open]') ?? document.body);
  }, []);
  const hide = useCallback((restoreFocus = false) => {
    setHost(null);
    if (restoreFocus) trigger.current?.focus({ preventScroll: true });
  }, []);

  useLayoutEffect(() => {
    const anchor = trigger.current;
    const menu = panel.current;
    if (!host || !anchor || !menu) return;
    const dialog = anchor.closest('dialog');
    const viewport = window.visualViewport;
    const outside = (event: Event) => {
      const path = event.composedPath();
      if (!path.includes(anchor) && !path.includes(menu)) hide();
    };
    const escape = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !event.isComposing) {
        event.preventDefault();
        event.stopPropagation();
        hide(true);
      }
    };
    const dismiss = () => hide();
    const layout = () => {
      const rect = anchor.getBoundingClientRect();
      const pad = 9,
        gap = 6;
      const x = (viewport?.offsetLeft ?? 0) + pad;
      const y = (viewport?.offsetTop ?? 0) + pad;
      const right = x + (viewport?.width ?? document.documentElement.clientWidth) - 2 * pad;
      const bottom = y + (viewport?.height ?? window.innerHeight) - 2 * pad;
      const clipping = anchor.closest('.om-modal-body')?.getBoundingClientRect();
      if (
        !rect.width ||
        !rect.height ||
        rect.bottom < Math.max(y, clipping?.top ?? y) ||
        rect.top > Math.min(bottom, clipping?.bottom ?? bottom)
      ) {
        hide();
        return;
      }
      const below = bottom - rect.bottom - gap;
      const above = rect.top - gap - y;
      const available = right - x;
      menu.style.minWidth = Math.min(available, Math.max(rect.width, 164)) + 'px';
      menu.style.maxWidth = Math.min(available, Math.max(rect.width, 368)) + 'px';
      // Measure the expanded list, not just its currently clipped height.
      const list = menu.querySelector<HTMLElement>('[role="listbox"]');
      const hiddenHeight = list ? list.scrollHeight - list.clientHeight : 0;
      const desired = Math.min(352, menu.scrollHeight + hiddenHeight + 2);
      const up = below < desired && above > below;
      menu.dataset.side = up ? 'top' : 'bottom';
      menu.style.maxHeight = Math.max(0, Math.min(352, bottom - y, Math.max(112, up ? above : below))) + 'px';
      const left = align === 'end' ? rect.right - menu.offsetWidth : rect.left;
      const top = up ? rect.top - gap - menu.offsetHeight : rect.bottom + gap;
      menu.style.left = Math.round(Math.max(x, Math.min(left, right - menu.offsetWidth))) + 'px';
      menu.style.top = Math.round(Math.max(y, Math.min(top, bottom - menu.offsetHeight))) + 'px';
      menu.style.visibility = 'visible';
    };
    const scroll = (event: Event) => {
      if (event.target instanceof Node && menu.contains(event.target)) return;
      layout();
    };
    layout();
    const resize = new ResizeObserver(layout);
    resize.observe(anchor);
    resize.observe(menu);
    if (dialog) resize.observe(dialog);
    document.addEventListener('pointerdown', outside, true);
    document.addEventListener('focusin', outside, true);
    document.addEventListener('keydown', escape, true);
    document.addEventListener('scroll', scroll, true);
    window.addEventListener('resize', layout);
    viewport?.addEventListener('resize', layout);
    viewport?.addEventListener('scroll', layout);
    dialog?.addEventListener('close', dismiss);
    return () => {
      resize.disconnect();
      document.removeEventListener('pointerdown', outside, true);
      document.removeEventListener('focusin', outside, true);
      document.removeEventListener('keydown', escape, true);
      document.removeEventListener('scroll', scroll, true);
      window.removeEventListener('resize', layout);
      viewport?.removeEventListener('resize', layout);
      viewport?.removeEventListener('scroll', layout);
      dialog?.removeEventListener('close', dismiss);
    };
  }, [host, align, hide]);
  return { trigger, panel, host, show, hide };
}
