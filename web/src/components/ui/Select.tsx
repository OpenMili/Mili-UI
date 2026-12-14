import { useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from 'react';
import { createPortal } from 'react-dom';
import { CaretDown, Check, MagnifyingGlass, Translate } from '@phosphor-icons/react';
import { LOCALE_OPTIONS } from '@/i18n';
import { usePanel } from '@/context/PanelContext';
import { cn } from '@/lib/utils';
import { useAnchoredPopup } from './useAnchoredPopup';

export type SelectOption = { value: string; label: string; disabled?: boolean };
type SelectProps = {
  id?: string;
  'aria-label'?: string;
  className?: string;
  value: string;
  options: readonly SelectOption[];
  onValueChange: (value: string) => void;
  disabled?: boolean;
  compactLanguage?: boolean;
  allowReselect?: boolean;
};

export function Select({
  id,
  'aria-label': label,
  className,
  value,
  options,
  onValueChange,
  disabled,
  compactLanguage,
  allowReselect = false,
}: SelectProps) {
  const { t } = usePanel();
  const uid = useId();
  const buttonId = id ?? uid + '-trigger';
  const listId = uid + '-list';
  const { trigger, panel, host, show, hide } = useAnchoredPopup(compactLanguage ? 'end' : 'start');
  const search = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const keys = useRef({ text: '', time: 0 });
  const [query, setQuery] = useState('');
  const [highlight, setHighlight] = useState<string | null>(null);
  const selected = options.find((o) => o.value === value);
  const searchEnabled = options.length >= 10;
  const filter = query.trim().toLowerCase();
  const visible = filter
    ? options.filter((o) => (o.label + ' ' + o.value).toLowerCase().includes(filter))
    : options;
  const enabled = visible.filter((o) => !o.disabled);
  const index = Math.max(
    0,
    enabled.findIndex((o) => o.value === highlight),
  );
  const active = enabled[index];
  const activeId = active ? listId + '-' + visible.indexOf(active) : undefined;
  const isDisabled = disabled || options.length === 0;
  const open = Boolean(host) && !isDisabled;
  const fallback = value || t('common.none');
  const display = compactLanguage ? LOCALE_OPTIONS.find((o) => o.code === value)?.short : selected?.label;

  useLayoutEffect(() => {
    if (host && isDisabled) hide();
    else if (host && searchEnabled && !window.matchMedia('(pointer: coarse)').matches) {
      search.current?.focus({ preventScroll: true });
    }
  }, [host, isDisabled, searchEnabled, hide]);

  useLayoutEffect(() => {
    const box = list.current;
    const option = activeId && document.getElementById(activeId);
    if (!open || !box || !option) return;
    const start = option.offsetTop,
      end = start + option.offsetHeight;
    if (start < box.scrollTop) box.scrollTop = start;
    if (end > box.scrollTop + box.clientHeight) box.scrollTop = end - box.clientHeight;
  }, [open, activeId, query]);

  function begin(which?: 'first' | 'last') {
    if (isDisabled) return;
    setQuery('');
    keys.current = { text: '', time: 0 };
    const next =
      which === 'last'
        ? [...options].reverse().find((o) => !o.disabled)
        : which === 'first' || !selected || selected.disabled
          ? options.find((o) => !o.disabled)
          : selected;
    setHighlight(next?.value ?? null);
    show();
  }
  function commit(option?: SelectOption) {
    if (!option || option.disabled || isDisabled) return;
    hide(true);
    if (allowReselect || option.value !== value) onValueChange(option.value);
  }
  function keydown(event: KeyboardEvent<HTMLButtonElement | HTMLInputElement>) {
    if (event.nativeEvent.isComposing || event.ctrlKey || event.metaKey) return;
    const typing = event.currentTarget === search.current;
    const key = event.key;
    if (key === 'Tab') {
      if (open) hide(typing);
      return;
    }
    if (key === 'Enter' || (!typing && key === ' ')) {
      event.preventDefault();
      if (event.repeat) return;
      if (open) commit(active);
      else begin();
      return;
    }
    if (
      key === 'ArrowDown' ||
      key === 'ArrowUp' ||
      (!typing && (key === 'Home' || key === 'End')) ||
      key === 'PageUp' ||
      key === 'PageDown'
    ) {
      event.preventDefault();
      if (!open) {
        begin(key === 'Home' ? 'first' : key === 'End' ? 'last' : undefined);
        return;
      }
      if (event.altKey && key === 'ArrowUp') {
        hide(true);
        return;
      }
      if (!enabled.length) return;
      const last = enabled.length - 1;
      const next =
        key === 'Home'
          ? 0
          : key === 'End'
            ? last
            : index + (key === 'ArrowUp' ? -1 : key === 'ArrowDown' ? 1 : key === 'PageUp' ? -7 : 7);
      setHighlight(enabled[Math.max(0, Math.min(last, next))].value);
      return;
    }
    if (typing || event.altKey || key.length !== 1) return;
    event.preventDefault();
    if (!open) begin();
    if (searchEnabled) {
      setQuery(key);
      setHighlight(null);
      return;
    }
    const now = performance.now();
    const char = key.toLowerCase();
    const prefix = now - keys.current.time < 650 ? keys.current.text + char : char;
    const candidates = options.filter((o) => !o.disabled);
    const start = candidates.findIndex((o) => o.value === (open ? highlight : value)) + 1;
    const ordered = [...candidates.slice(start), ...candidates.slice(0, start)];
    const match = (text: string) =>
      ordered.find((o) => o.label.toLowerCase().startsWith(text) || o.value.toLowerCase().startsWith(text));
    const text = match(prefix) ? prefix : char;
    keys.current = { time: now, text };
    const item = match(text);
    if (item) setHighlight(item.value);
  }

  return (
    <>
      <button
        type="button"
        role="combobox"
        aria-haspopup="listbox"
        aria-label={label}
        aria-describedby={compactLanguage ? uid + '-locale' : undefined}
        id={buttonId}
        aria-expanded={open}
        aria-controls={open ? listId : undefined}
        aria-activedescendant={open ? activeId : undefined}
        disabled={isDisabled}
        ref={trigger}
        value={value}
        className={cn('om-select', compactLanguage ? 'om-language' : 'om-input', className)}
        onKeyDown={keydown}
        onClick={() => (open ? hide(true) : begin())}
      >
        {compactLanguage && <Translate size={18} aria-hidden="true" />}
        <span className="om-select-value">{display ?? fallback}</span>
        <CaretDown aria-hidden="true" className="om-select-chevron" size={14} weight="bold" />
      </button>
      {compactLanguage && (
        <span id={uid + '-locale'} className="visually-hidden">
          {selected?.label}
        </span>
      )}
      {open &&
        host &&
        createPortal(
          <div
            className={cn('om-popup', compactLanguage && 'om-language-popup')}
            ref={panel}
            onMouseDown={(e) => {
              if (e.target !== search.current) e.preventDefault();
            }}
          >
            {searchEnabled && (
              <div className="om-popup-search">
                <MagnifyingGlass size={16} aria-hidden="true" />
                <input
                  ref={search}
                  autoComplete="off"
                  role="combobox"
                  aria-expanded="true"
                  aria-autocomplete="list"
                  aria-controls={listId}
                  aria-activedescendant={activeId}
                  aria-label={t('ux.search')}
                  placeholder={t('ux.search')}
                  value={query}
                  onKeyDown={keydown}
                  onChange={(e) => {
                    setQuery(e.target.value);
                    setHighlight(null);
                  }}
                />
              </div>
            )}
            <div
              role="listbox"
              ref={list}
              id={listId}
              aria-label={label}
              aria-labelledby={label ? undefined : buttonId}
              className="om-options"
            >
              {visible.map((option, i) => (
                <div
                  key={option.value}
                  id={listId + '-' + i}
                  role="option"
                  aria-selected={option.value === value}
                  aria-disabled={option.disabled || undefined}
                  data-active={active === option || undefined}
                  onPointerMove={(e) => {
                    if (e.pointerType === 'mouse' && !option.disabled && option !== active)
                      setHighlight(option.value);
                  }}
                  onClick={() => commit(option)}
                  className="om-option"
                >
                  <span>{option.label}</span>
                  {value === option.value && <Check size={16} weight="bold" aria-hidden="true" />}
                </div>
              ))}
            </div>
            {!visible.length && (
              <div role="status" className="om-popup-empty">
                {t('detail.noMatches')}
              </div>
            )}
          </div>,
          host,
        )}
    </>
  );
}

export function LanguageSelect({ compact = true }: { compact?: boolean }) {
  const { locale, setLocale, t } = usePanel();
  return (
    <Select
      compactLanguage={compact}
      id={compact ? undefined : 's-lang'}
      aria-label={t('header.language')}
      value={locale}
      options={LOCALE_OPTIONS.map((o) => ({ value: o.code, label: o.label }))}
      onValueChange={(code) => {
        const next = LOCALE_OPTIONS.find((o) => o.code === code);
        if (next) setLocale(next.code);
      }}
    />
  );
}
