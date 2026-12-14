import { useState, useEffect } from 'react';
import { ClockCounterClockwise } from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import { apiClient, type UsageBucket } from '@/lib/apiClient';
import { NativeModal, Button } from '@/components/ui/primitives';
import { formatGB } from '@/lib/utils';

export function UsageHistory() {
  const { t, locale, settings, host } = usePanel();
  const [open, setOpen] = useState(false);
  const [hours, setHours] = useState(24);
  const [data, setData] = useState<UsageBucket[] | null>(null);
  const [error, setError] = useState(false);
  const [refresh, setRefresh] = useState(0);
  useEffect(() => {
    if (!open) return;
    let current = true;
    setData(null);
    setError(false);
    void apiClient
      .history(hours)
      .then((rows) => {
        if (current) setData(rows);
      })
      .catch(() => {
        if (current) setError(true);
      });
    return () => {
      current = false;
    };
  }, [open, hours, refresh]);
  const fmt = (n: number) =>
    n > 0 && n < 1048576 ? (n / 1024).toFixed(1) + ' KB' : formatGB(n / 1073741824);
  const rows = data ?? [];
  const total = (k: 'up' | 'down') => fmt(rows.reduce((sum, r) => sum + r[k], 0));
  const peak = Math.max(1, ...rows.map((b) => b.up + b.down));
  const time = (minute: number) =>
    new Date(minute * 60000).toLocaleString(locale, {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      timeZone: settings.timezone || undefined,
    });
  return (
    <>
      <button
        className="om-history-button"
        type="button"
        onClick={() => setOpen(true)}
        title={t('plus.history')}
        aria-label={t('plus.history')}
      >
        <ClockCounterClockwise size={18} />
      </button>
      <NativeModal
        open={open}
        onClose={() => setOpen(false)}
        title={t('plus.history')}
        subtitle={[t('plus.historyNote'),host.periodStart&&t('plus.historyRange',{day:host.periodStart}),host.meterSince&&t('plus.meter',{day:new Date(host.meterSince).toLocaleDateString(locale,{timeZone:settings.timezone})})].filter(Boolean).join(' · ')}
        size="md"
      >
        <div className="space-y-4">
          <div className="flex flex-wrap gap-2 items-center justify-between">
            <div className="om-seg-group">
              {[1, 24, 168].map((h) => (
                <button
                  key={h}
                  type="button"
                  className="om-seg-btn"
                  aria-pressed={hours === h}
                  onClick={() => setHours(h)}
                >
                  {h === 168 ? '7d' : h + 'h'}
                </button>
              ))}
            </div>
            <Button size="sm" onClick={() => setRefresh((n) => n + 1)}>
              {t('common.refresh')}
            </Button>
          </div>
          {error ? (
            <p role="alert">{t('ux.offline')}</p>
          ) : !data ? (
            <div aria-busy="true">…</div>
          ) : !rows.length ? (
            <div className="om-empty">{t('plus.emptyHistory')}</div>
          ) : (
            <>
              <div className="flex gap-5 text-sm tabular-nums">
                <strong className="text-accent">↑ {total('up')}</strong>
                <strong className="text-success">↓ {total('down')}</strong>
              </div>
              <div className="text-xs divide-y divide-border">
                {rows
                  .slice()
                  .reverse()
                  .map((row) => (
                    <div key={row.minute} className="py-2.5 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
                        <time className="mr-auto">{time(row.minute)}</time>
                        <span>↑ {fmt(row.up)}</span>
                        <span>↓ {fmt(row.down)}</span>
                      </div>
                      <div className="h-1.5 rounded-full overflow-hidden flex bg-muted">
                        <div className="bg-accent" style={{ width: (100 * row.up) / peak + '%' }} />
                        <div className="bg-success" style={{ width: (100 * row.down) / peak + '%' }} />
                      </div>
                    </div>
                  ))}
              </div>
            </>
          )}
        </div>
      </NativeModal>
    </>
  );
}
