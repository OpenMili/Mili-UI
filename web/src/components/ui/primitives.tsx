import React, { useEffect, useId, useRef } from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { CaretDown, CheckCircle, Info, Warning, WarningCircle, X } from '@phosphor-icons/react';
import { cn } from '@/lib/utils';
import { usePanel } from '@/context/PanelContext';
import type { ToastItem } from '@/types/panel';

const buttonVariants = cva(
  'om-btn inline-flex shrink-0 items-center justify-center gap-2 whitespace-nowrap rounded-[10px] font-medium transition-[color,background-color,box-shadow,border-color,opacity] duration-150 active:opacity-85 disabled:opacity-45 disabled:pointer-events-none select-none',
  {
    variants: {
      variant: {
        primary: 'bg-brand text-on-brand border border-transparent',
        secondary: 'bg-surface text-ink border border-border hover:bg-hover hover:border-border-strong',
        ghost: 'bg-transparent text-ink-secondary hover:text-ink hover:bg-hover border border-transparent',
        danger: 'bg-danger text-white hover:opacity-90 border border-transparent',
        dangerSubtle: 'bg-danger-soft text-danger border border-border hover:opacity-90',
        accent: 'bg-accent text-white hover:opacity-90 border border-transparent',
      },
      size: { md: 'py-2.5 px-4 text-sm leading-5', sm: 'py-2 px-3 text-[13px] leading-4', icon: 'h-9 w-9 p-0' },
    },
    defaultVariants: { variant: 'secondary', size: 'md' },
  },
);

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement>, VariantProps<typeof buttonVariants> {}

export function Button({ className, variant, size, type = 'button', ...props }: ButtonProps) {
  return <button type={type} data-tone={variant ?? 'secondary'} className={cn(buttonVariants({ variant, size }), className)} {...props} />;
}

const badgeVariants = cva(
  'inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium leading-4 whitespace-nowrap',
  {
    variants: {
      tone: {
        neutral: 'bg-muted text-ink-secondary border-border',
        success: 'bg-success-soft text-success border-border',
        warning: 'bg-warning-soft text-warning border-border',
        danger: 'bg-danger-soft text-danger border-border',
        accent: 'bg-accent-soft text-accent border-border',
      },
    },
    defaultVariants: { tone: 'neutral' },
  },
);

const DOT_TONES: Record<string, string> = { success: 'bg-success', warning: 'bg-warning', danger: 'bg-danger', accent: 'bg-accent' };

export function Badge({ children, tone, className, dot }: {
  children: React.ReactNode;
  tone?: VariantProps<typeof badgeVariants>['tone'];
  className?: string;
  dot?: boolean;
}) {
  return (
    <span className={cn(badgeVariants({ tone }), className)}>
      {dot && <span aria-hidden="true" className={cn('h-1.5 w-1.5 rounded-full shrink-0', DOT_TONES[tone || ''] || 'bg-ink-muted')} />}
      {children}
    </span>
  );
}

export function Card({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <section className={cn('om-card rounded-2xl border border-border bg-surface transition-colors duration-300 ease-[cubic-bezier(0.22,1,0.36,1)]', className)}>
      {children}
    </section>
  );
}

export function Field({ id, label, children, className }: { id?: string; label: string; children: React.ReactNode; className?: string }) {
  return (
    <div className={className}>
      <label htmlFor={id} className="block caption-4 text-ink-secondary mb-1.5">{label}</label>
      {children}
    </div>
  );
}

export function Switch({ checked, onChange, label, disabled }: {
  checked: boolean;
  onChange: (checked: boolean) => void;
  label: string;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        'relative inline-flex h-6 w-11 shrink-0 items-center rounded-full border transition-colors duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
        checked ? 'bg-brand border-transparent' : 'bg-border-strong border-transparent',
        disabled && 'opacity-45 pointer-events-none',
      )}
    >
      <span
        aria-hidden="true"
        className={cn('inline-block h-4 w-4 rounded-full bg-white shadow-xs transition-transform duration-300 ease-[cubic-bezier(0.22,1,0.36,1)]', checked ? 'translate-x-5.5' : 'translate-x-1')}
      />
    </button>
  );
}

export function NativeModal({ open, onClose, title, subtitle, size = 'md', dismissible = true, closeLabel, children, footer }: {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle?: string;
  size?: 'sm' | 'md' | 'lg';
  dismissible?: boolean;
  closeLabel?: string;
  children: React.ReactNode;
  footer?: React.ReactNode;
}) {
  const { t } = usePanel();
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    else if (!open && dialog.open) dialog.close();
  }, [open]);

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    // A queued native close event can arrive after the next confirmation opens.
    const onDialogClose = () => {
      if (!open || dialog.open) return;
      dialog.returnValue = '';
      onClose();
    };
    const onCancel = (e: Event) => {
      e.preventDefault();
      if (dismissible) onClose();
    };
    dialog.addEventListener('close', onDialogClose);
    dialog.addEventListener('cancel', onCancel);

    let cleanupOutside: (() => void) | undefined;
    if (dismissible && !('closedBy' in HTMLDialogElement.prototype)) {
      const outside = (e: PointerEvent) => {
        if (e.target !== dialog) return false;
        const r = dialog.getBoundingClientRect();
        return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
      };
      let pressed = false;
      const onDown = (e: PointerEvent) => { pressed = outside(e); };
      const onUp = (e: PointerEvent) => { if (pressed && outside(e)) dialog.close(); pressed = false; };
      dialog.addEventListener('pointerdown', onDown);
      dialog.addEventListener('pointerup', onUp);
      cleanupOutside = () => {
        dialog.removeEventListener('pointerdown', onDown);
        dialog.removeEventListener('pointerup', onUp);
      };
    }
    return () => {
      dialog.removeEventListener('close', onDialogClose);
      dialog.removeEventListener('cancel', onCancel);
      cleanupOutside?.();
    };
  }, [open, dismissible, onClose]);

  const closedByProps = { closedby: dismissible ? 'any' : 'closerequest' } as Record<string, string>;

  return (
    <dialog ref={ref} aria-labelledby={titleId} data-size={size} className="om-dialog" {...closedByProps}>
      <div className="flex items-start justify-between gap-4 border-b border-border px-4 py-4 sm:px-6">
        <div className="min-w-0">
          <h1 id={titleId} className="title-2 text-ink break-words">{title}</h1>
          {subtitle && <p className="caption-2 text-ink-secondary mt-1">{subtitle}</p>}
        </div>
        <button
          type="button"
          disabled={!dismissible}
          onClick={onClose}
          aria-label={closeLabel ?? t('common.close')}
          className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-ink-secondary hover:bg-hover hover:text-ink transition-colors duration-300"
        >
          <X size={18} weight="regular" aria-hidden="true" />
        </button>
      </div>
      <div className="om-modal-body min-h-0 overflow-y-auto px-4 py-4 sm:px-6">{children}</div>
      {footer && <div className="om-modal-footer flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-border bg-muted px-4 py-3 sm:px-6">{footer}</div>}
    </dialog>
  );
}

export function ConfirmDialog({ open, onClose, onConfirm, title, description, cancelLabel = '取消', confirmLabel = '确认删除' }: {
  open: boolean;
  onClose: () => void;
  onConfirm: () => void;
  title: string;
  description: string;
  cancelLabel?: string;
  confirmLabel?: string;
}) {
  return (
    <NativeModal
      open={open}
      onClose={onClose}
      title={title}
      size="sm"
      footer={
        <>
          <Button variant="secondary" autoFocus onClick={onClose}>{cancelLabel}</Button>
          <Button variant="danger" onClick={() => { onConfirm(); onClose(); }}>{confirmLabel}</Button>
        </>
      }
    >
      <p className="body-6 text-ink-secondary [overflow-wrap:anywhere]">{description}</p>
    </NativeModal>
  );
}

export interface SubTabItem<T extends string = string> {
  id: T;
  label: string;
  count?: number | string;
  dirty?: boolean;
  title?: string;
}

export function SubTabs<T extends string>({ items, value, onChange, ariaLabel, className, panelId }: {
  items: SubTabItem<T>[];
  value: T;
  onChange: (next: T) => void;
  ariaLabel: string;
  panelId: string;
  className?: string;
}) {
  const listRef = useRef<HTMLDivElement>(null);
  const handleKeyDown = (e: React.KeyboardEvent<HTMLButtonElement>, idx: number) => {
    const next = e.key === 'ArrowRight' ? (idx + 1) % items.length
      : e.key === 'ArrowLeft' ? (idx - 1 + items.length) % items.length
      : e.key === 'Home' ? 0
      : e.key === 'End' ? items.length - 1 : -1;
    if (next < 0) return;
    e.preventDefault();
    onChange(items[next].id);
    const target = listRef.current?.querySelectorAll<HTMLButtonElement>('[role="tab"]')?.[next];
    target?.focus({ preventScroll: true });
  };

  return (
    <div ref={listRef} role="tablist" aria-label={ariaLabel} className={cn('om-tablist', className)}>
      {items.map((item, idx) => (
        <button
          key={item.id}
          type="button"
          role="tab"
          id={panelId + '-' + item.id}
          aria-controls={panelId}
          title={item.title}
          aria-selected={item.id === value}
          tabIndex={item.id === value ? 0 : -1}
          onClick={() => onChange(item.id)}
          onKeyDown={(e) => handleKeyDown(e, idx)}
          className="om-tab"
        >
          <span className="om-tab-label">{item.label}{item.dirty && <span className="om-tab-dirty" aria-hidden="true" />}</span>
          {item.count !== undefined && <span className="om-tab-count tabular-nums">{item.count}</span>}
        </button>
      ))}
    </div>
  );
}

export function CollapsiblePanel({ title, summaryMeta, defaultOpen = false, children }: {
  title: string;
  summaryMeta?: string;
  defaultOpen?: boolean;
  children: React.ReactNode;
}) {
  return (
    <details className="om-details" onInvalidCapture={(event) => { event.currentTarget.open = true; }} {...(defaultOpen ? { open: true } : {})}>
      <summary>
        <span className="flex items-center gap-2 body-5 text-ink min-w-0">
          <CaretDown size={14} weight="bold" aria-hidden="true" className="om-details-chevron text-ink-secondary shrink-0" />
          <span className="truncate">{title}</span>
        </span>
        {summaryMeta && <span className="caption-5 font-mono text-ink-muted truncate max-w-[50%]">{summaryMeta}</span>}
      </summary>
      <div className="border-t border-border p-3.5 space-y-3">{children}</div>
    </details>
  );
}

export function ToastStack({ toasts, onDismiss, dismissLabel = 'Dismiss' }: {
  toasts: ToastItem[];
  onDismiss: (id: string) => void;
  dismissLabel?: string;
}) {
  return (
    <div aria-live="polite" aria-atomic="false" className="pointer-events-none fixed inset-x-3 bottom-3 sm:inset-x-auto sm:right-4 sm:bottom-4 z-50 flex w-auto sm:w-full sm:max-w-sm flex-col gap-2">
      {toasts.map((toast) => (
        <div key={toast.id} className="om-toast-enter pointer-events-auto flex items-start gap-3 rounded-xl border border-border bg-surface p-3 shadow-lg">
          <div className="mt-0.5 shrink-0" aria-hidden="true">
            {toast.tone === 'success' && <CheckCircle size={18} weight="fill" className="text-success" />}
            {toast.tone === 'warning' && <Warning size={18} weight="fill" className="text-warning" />}
            {toast.tone === 'danger' && <WarningCircle size={18} weight="fill" className="text-danger" />}
            {toast.tone === 'info' && <Info size={18} weight="fill" className="text-accent" />}
          </div>
          <div className="min-w-0 flex-1">
            <p className="body-5 text-ink">{toast.title}</p>
            {toast.detail && <p className="caption-5 text-ink-secondary mt-0.5">{toast.detail}</p>}
          </div>
          <button
            type="button"
            onClick={() => onDismiss(toast.id)}
            aria-label={dismissLabel}
            className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-ink-muted hover:bg-hover hover:text-ink"
          >
            <X size={14} aria-hidden="true" />
          </button>
        </div>
      ))}
    </div>
  );
}
