import { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowsClockwise,
  Copy,
  MagnifyingGlass,
  Pause,
  Play,
  TerminalWindow,
  Trash,
  X,
} from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import { Button, Card, ConfirmDialog } from '@/components/ui/primitives';
import { copyText } from '@/lib/utils';
import type { CoreLogEntry } from '@/types/panel';

const levels = ['ALL', 'INFO', 'WARN', 'ERROR'] as const;
const levelNames = {
  ALL: 'common.all',
  INFO: 'plus.logInfo',
  WARN: 'plus.logWarn',
  ERROR: 'plus.logError',
} as const;

export function CoreLogs() {
  const { t, logs, refreshLogs, clearLogs, pushToast, backendConnected } = usePanel();
  const [level, setLevel] = useState<(typeof levels)[number]>('ALL');
  const [search, setSearch] = useState('');
  const [paused, setPaused] = useState(false);
  const [failed, setFailed] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [clearing, setClearing] = useState(false);
  const [retry, setRetry] = useState(0);
  const listRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!backendConnected || paused || clearing || confirm) return;
    let timer = 0;
    const controller = new AbortController();
    async function poll() {
      if (!document.hidden) {
        const ok = await refreshLogs(controller.signal);
        if (controller.signal.aborted) return;
        setFailed(!ok);
      }
      timer = window.setTimeout(poll, 3000);
    }
    void poll();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [backendConnected, paused, clearing, confirm, retry, refreshLogs]);
  const term = search.trim().toLowerCase();
  const filtered = useMemo(
    () =>
      logs.filter(
        (entry) =>
          (level === 'ALL' || entry.level === level) &&
          (!term ||
            [entry.module, entry.message, entry.time, entry.level].some((s) =>
              s.toLowerCase().includes(term),
            )),
      ),
    [logs, level, term],
  );
  useEffect(() => {
    if (listRef.current) listRef.current.scrollTop = 0;
  }, [level, term]);
  const copy = async () => {
    const text = filtered
      .map(({ time, level, module, message }: CoreLogEntry) =>
        [time, level, '[' + module + ']', message].join(' '),
      )
      .join('\n');
    const ok = await copyText(text);
    pushToast({ tone: ok ? 'success' : 'danger', title: ok ? t('common.copied') : t('common.copyFailed') });
  };
  const clear = async () => {
    setClearing(true);
    try {
      if (await clearLogs()) {
        setSearch('');
        setLevel('ALL');
      }
    } finally {
      setClearing(false);
    }
  };
  const reset = () => {
    setLevel('ALL');
    setSearch('');
  };
  return (
    <Card className="om-logs">
      <div className="om-log-toolbar">
        <div role="group" aria-label={t('plus.filterLogs')} className="om-seg-group om-log-levels">
          {levels.map((l) => (
            <button
              key={l}
              type="button"
              className="om-seg-btn"
              data-level={l}
              title={l}
              aria-pressed={level === l}
              onClick={() => setLevel(l)}
            >
              {l !== 'ALL' && <i aria-hidden="true" />}
              {t(levelNames[l])}
            </button>
          ))}
        </div>
        <div className="om-log-search">
          <MagnifyingGlass size={16} aria-hidden="true" />
          <input
            type="search"
            aria-label={t('overview.logSearchPh')}
            className="om-input"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t('overview.logSearchPh')}
          />
          {search && (
            <button type="button" aria-label={t('control.clear')} onClick={() => setSearch('')}>
              <X size={15} />
            </button>
          )}
        </div>
        <div className="om-log-actions">
          <Button
            variant="ghost"
            size="icon"
            id="log-pause"
            title={t(paused ? 'chart.resume' : 'chart.pause')}
            aria-label={t(paused ? 'chart.resume' : 'chart.pause')}
            aria-pressed={paused}
            onClick={() => setPaused((v) => !v)}
          >
            {paused ? <Play size={16} /> : <Pause size={16} />}
          </Button>
          <Button
            size="sm"
            id="log-copy"
            aria-label={t('common.copy')}
            title={t('common.copy')}
            disabled={!filtered.length}
            onClick={() => void copy()}
          >
            <Copy size={15} />
            {t('common.copy')}
          </Button>
          <Button
            size="sm"
            id="log-clear"
            aria-label={t('overview.clearLogs')}
            title={t('overview.clearLogs')}
            variant="ghost"
            disabled={clearing || !logs.length}
            onClick={() => setConfirm(true)}
          >
            <Trash size={15} />
            {t('overview.clearLogs')}
          </Button>
        </div>
      </div>
      {failed && (
        <div role="status" className="om-log-failed">
          <span>{t('plus.logFailed')}</span>
          <Button
            size="sm"
            onClick={() => {
              setPaused(false);
              setRetry((i) => i + 1);
            }}
          >
            <ArrowsClockwise size={15} />
            {t('ux.retry')}
          </Button>
        </div>
      )}
      <div
        ref={listRef}
        className="om-log-entries"
        tabIndex={0}
        role="region"
        aria-label={t('overview.tabLogs')}
      >
        {filtered.length ? (
          filtered.map((item) => (
            <div key={item.id} className="om-log-row" data-level={item.level}>
              <time>{item.time}</time>
              <span className="om-log-tag">{item.level}</span>
              <span className="om-log-source">{item.module}</span>
              <code>{item.message}</code>
            </div>
          ))
        ) : (
          <div className="om-empty">
            <span className="om-glyph is-violet">
              <TerminalWindow weight="duotone" size={25} />
            </span>
            <strong>{t(logs.length ? 'detail.noMatches' : 'overview.noLogs')}</strong>
            {logs.length ? (
              <Button size="sm" onClick={reset}>
                {t('ux.clearFilters')}
              </Button>
            ) : (
              !failed && !paused && <p className="text-sm text-ink-muted">{t('plus.logEmpty')}</p>
            )}
          </div>
        )}
      </div>
      <div className="om-log-footer">
        <span className="inline-flex items-center gap-2">
          <i data-idle={paused || failed || undefined} />
          {t(paused ? 'plus.logPaused' : failed ? 'ui.unknown' : 'plus.logAuto')}
        </span>
        <span className="tabular-nums">
          {filtered.length} / {logs.length}
        </span>
      </div>
      <ConfirmDialog
        open={confirm}
        title={t('plus.clearAllLogs')}
        description={t('plus.clearHint', { count: logs.length })}
        onClose={() => setConfirm(false)}
        onConfirm={() => void clear()}
        cancelLabel={t('common.cancel')}
        confirmLabel={t('overview.clearLogs')}
      />
    </Card>
  );
}
