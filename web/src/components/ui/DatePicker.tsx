import { useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from 'react';
import { createPortal } from 'react-dom';
import {
  CalendarBlank,
  CaretDoubleLeft,
  CaretDoubleRight,
  CaretLeft,
  CaretRight,
} from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import { day, iso, panelDay, parseCalendarDay } from '@/lib/calendar';
import { useAnchoredPopup } from './useAnchoredPopup';

function shiftMonth(date: Date, delta: number) {
  const month = date.getMonth() + delta;
  const last = day(date.getFullYear(), month + 1, 0).getDate();
  return day(date.getFullYear(), month, Math.min(date.getDate(), last));
}

export function DatePicker({
  id,
  value,
  onChange,
  label,
}: {
  id: string;
  value: string;
  onChange: (next: string) => void;
  label: string;
}) {
  const { t, locale, settings } = usePanel();
  const today = panelDay(settings.timezone);
  const initialDay = () => parseCalendarDay(value) ?? parseCalendarDay(today) ?? new Date();
  const { trigger, panel, host, show, hide } = useAnchoredPopup('end');
  const uid = useId();
  const input = useRef<HTMLInputElement>(null);
  const [cursor, setCursor] = useState(initialDay);
  const [touched, setTouched] = useState(false);
  const invalid = !!value && !parseCalendarDay(value);
  const firstDay = locale === 'en-US' || locale === 'ja-JP' || locale === 'zh-TW' ? 0 : 1;
  const year = cursor.getFullYear(),
    month = cursor.getMonth();
  const start = 1 - ((day(year, month, 1).getDay() + 7 - firstDay) % 7);
  const selected = iso(cursor);
  const withinRange = (next: Date) => next.getFullYear() > 0 && next.getFullYear() < 10000;
  useLayoutEffect(() => {
    input.current?.setCustomValidity(invalid ? t('control.invalidDate') : '');
  }, [invalid, t]);
  useLayoutEffect(() => {
    if (host)
      panel.current?.querySelector<HTMLButtonElement>('[data-cursor]')?.focus({ preventScroll: true });
  }, [host, cursor, panel]);
  const open = () => {
    setCursor(initialDay());
    show();
  };
  const choose = (result: string) => {
    setTouched(false);
    onChange(result);
    hide(true);
  };
  function move(event: KeyboardEvent<HTMLButtonElement>) {
    const offset = (cursor.getDay() + 7 - firstDay) % 7;
    const delta = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7, Home: -offset, End: 6 - offset }[
      event.key
    ];
    const jump = event.key === 'PageDown' ? 1 : event.key === 'PageUp' ? -1 : 0;
    if (!jump && delta === undefined) return;
    event.preventDefault();
    const next = jump
      ? shiftMonth(cursor, jump * (event.shiftKey ? 12 : 1))
      : day(year, month, cursor.getDate() + delta!);
    if (withinRange(next)) setCursor(next);
  }
  const step = (by: number, name: string, Icon: typeof CaretLeft) => (
    <button
      type="button"
      title={name}
      aria-label={name}
      disabled={!withinRange(shiftMonth(cursor, by))}
      onClick={() => setCursor(shiftMonth(cursor, by))}
    >
      <Icon size={15} />
    </button>
  );
  return (
    <>
      <div className="om-date">
        <input
          type="text"
          id={id}
          ref={input}
          autoComplete="off"
          value={value}
          placeholder="YYYY-MM-DD"
          maxLength={10}
          aria-invalid={invalid && touched}
          aria-describedby={invalid && touched ? uid + '-error' : undefined}
          onBlur={() => setTouched(true)}
          onInvalid={(e) => {
            e.preventDefault();
            setTouched(true);
            input.current?.focus();
          }}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') {
              e.preventDefault();
              open();
            }
          }}
          onChange={(e) => {
            onChange(e.target.value);
          }}
        />
        <button
          type="button"
          ref={trigger}
          title={t('control.pickDate')}
          aria-label={t('control.pickDate')}
          aria-haspopup="dialog"
          aria-expanded={!!host}
          aria-controls={host ? uid : undefined}
          onClick={() => (host ? hide(true) : open())}
        >
          <CalendarBlank size={18} />
        </button>
      </div>
      {invalid && touched && (
        <p id={uid + '-error'} role="alert" className="mt-1 text-xs text-danger">
          {t('control.invalidDate')}
        </p>
      )}
      {host &&
        createPortal(
          <div
            className="om-popup om-calendar"
            ref={panel}
            role="dialog"
            aria-label={label}
            id={uid}
            onKeyDown={(e) => {
              if (e.key !== 'Tab') return;
              const items = e.currentTarget.querySelectorAll('button:not(:disabled):not([tabindex="-1"])');
              if (e.target === items[e.shiftKey ? 0 : items.length - 1]) {
                e.preventDefault();
                hide(true);
              }
            }}
          >
            <div className="om-month">
              {step(-12, t('control.prevYear'), CaretDoubleLeft)}
              {step(-1, t('control.prevMonth'), CaretLeft)}
              <strong aria-live="polite">
                {cursor.toLocaleDateString(locale, { month: 'long', year: 'numeric' })}
              </strong>
              {step(1, t('control.nextMonth'), CaretRight)}
              {step(12, t('control.nextYear'), CaretDoubleRight)}
            </div>
            <div className="om-calendar-grid">
              {Array.from({ length: 7 }, (_, i) => (
                <span key={i}>
                  {day(2024, 8, 1 + i + firstDay).toLocaleDateString(locale, {
                    weekday: locale.startsWith('zh') ? 'narrow' : 'short',
                  })}
                </span>
              ))}
              {Array.from({ length: 42 }, (_, i) => {
                const date = day(year, month, start + i),
                  key = iso(date);
                return (
                  <button
                    type="button"
                    key={key}
                    onKeyDown={move}
                    disabled={!withinRange(date)}
                    aria-label={date.toLocaleDateString(locale, { dateStyle: 'full' })}
                    aria-pressed={value === key}
                    aria-current={today === key ? 'date' : undefined}
                    data-cursor={selected === key || undefined}
                    data-outside={date.getMonth() !== month || undefined}
                    tabIndex={selected === key ? 0 : -1}
                    onClick={() => choose(key)}
                  >
                    {date.getDate()}
                  </button>
                );
              })}
            </div>
            <div className="om-calendar-foot">
              <button type="button" onClick={() => choose('')}>
                {t('control.clear')}
              </button>
              <button type="button" onClick={() => choose(today)}>
                {t('control.today')}
              </button>
            </div>
          </div>,
          host,
        )}
    </>
  );
}
