import { useCallback, useEffect, useRef, useState } from 'react';
import {
  ArrowsClockwise,
  ArrowCircleUp,
  Copy,
  Check,
  CaretDown,
  DownloadSimple,
  Cube,
  SquaresFour,
} from '@phosphor-icons/react';
import { NativeModal } from '@/components/ui/primitives';
import { DownloadSources } from './DownloadSources';
import { usePanel } from '@/context/PanelContext';
import { SHORT_NAME } from '@/lib/brand';
import { apiClient, type UpdateReport, type ReleaseInfo } from '@/lib/apiClient';
import { cn, copyText } from '@/lib/utils';
import { CoreVersionPicker, CoreVersionSummary, updateCommand } from './CoreVersionPicker';

// Periodic release lookups are done by the server even when no browser is open.
// The sidebar only reads the cached report unless an administrator requests a refresh.
export function useUpdateStatus(open: boolean) {
  const { host } = usePanel();
  const [report, setReport] = useState<UpdateReport>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const request = useRef<AbortController | null>(null);
  const load = useCallback(async (force = false) => {
    if (request.current && !force) return;
    request.current?.abort();
    const ctrl = new AbortController();
    request.current = ctrl;
    if (force) setBusy(true);
    try {
      const next = await apiClient.updates(force, ctrl.signal);
      if (!ctrl.signal.aborted) {
        setReport(next);
        setFailed(false);
      }
    } catch {
      if (!ctrl.signal.aborted) setFailed(true);
    } finally {
      if (ctrl === request.current) {
        request.current = null;
        setBusy(false);
      }
    }
  }, []);
  useEffect(
    () => () => {
      request.current?.abort();
      request.current = null;
    },
    [],
  );
  useEffect(() => {
    void load();
  }, [open, load, host.coreVersion, host.coreBinaryFound]);
  const pending =
    !failed && (report?.checking || report?.panel.state === 'checking' || report?.core.state === 'checking');
  useEffect(() => {
    const read = () => {
      if (!document.hidden) void load();
    };
    const interval = window.setInterval(read, pending ? 2500 : open ? 60000 : 300000);
    document.addEventListener('visibilitychange', read);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener('visibilitychange', read);
    };
  }, [open, pending, load]);
  return {
    report,
    failed,
    busy: !!(busy || pending),
    refresh: () => load(true),
    setTarget: (coreTarget: string) => {
      // Discard a snapshot requested before the choice was saved.
      request.current?.abort();
      request.current = null;
      setBusy(false);
      setReport((prev) => prev && { ...prev, coreTarget });
    },
    available: !failed && (report?.panel.state === 'available' || report?.core.state === 'available'),
  };
}
export type UpdateStatusValue = ReturnType<typeof useUpdateStatus>;
function ReleaseRow({ name, data, core = false }: { name: string; data: ReleaseInfo; core?: boolean }) {
  const { t, host } = usePanel();
  const dev = !core && data.current.startsWith('dev');
  const current = data.current
    ? dev
      ? t('update.dev')
      : data.current.startsWith('v')
        ? data.current
        : 'v' + data.current
    : core && (data.state === 'missing' || host.coreBinaryFound === false)
      ? t('update.missing')
      : t('update.unknown');
  const label =
    data.state === 'error'
      ? t(`update.${data.problem ?? 'network'}`)
      : data.state === 'unknown' && dev
        ? ''
        : t(`update.${data.state}`);
  const showLatest = data.latest && data.state !== 'current';
  return (
    <div className="om-release-row" data-state={data.state}>
      <span className="om-release-product">
        <i aria-hidden="true">
          {core ? <Cube size={19} weight="duotone" /> : <SquaresFour size={18} weight="fill" />}
        </i>
        <span>
          <strong>{name}</strong> <small>{current}</small>
        </span>
      </span>
      <span className="om-release-state">
        {data.state === 'available' && <ArrowCircleUp size={15} aria-hidden="true" />}
        {data.state !== 'missing' && label}
        {showLatest &&
          (data.state === 'missing' || !label ? (
            <span>{t('update.stable', { version: data.latest! })}</span>
          ) : (
            <small>{t(data.problem ? 'update.lastKnown' : 'update.stable', { version: data.latest! })}</small>
          ))}
      </span>
    </div>
  );
}
function CopyUpdate({ command }: { command: string }) {
  const { t, pushToast } = usePanel();
  const [copied, setCopied] = useState(false);
  return (
    <button
      type="button"
      className="om-update-copy"
      onClick={async () => {
        const ok = await copyText(command);
        setCopied(ok);
        pushToast({ tone: ok ? 'success' : 'danger', title: t(ok ? 'common.copied' : 'common.copyFailed') });
      }}
    >
      <code>{command}</code>
      {copied ? <Check size={15} /> : <Copy size={15} />}
    </button>
  );
}

export function UpdateDialog({ value, onClose }: { value: UpdateStatusValue; onClose: () => void }) {
  const { report, busy, refresh, failed } = value;
  const { t, locale } = usePanel();
  const [section, setSection] = useState<'version' | 'files' | null>(null);
  const choosing = section === 'version';
  const command = updateCommand(report);
  const separatePanel = report?.panel.state === 'available' && command.startsWith('mili update core ');
  const checked = report?.checkedAt ? new Date(report.checkedAt) : undefined;
  return (
    <NativeModal open onClose={onClose} size="sm" title={t('update.title')} closeLabel={t('common.close')}>
      <div className="om-update-box">
        <div aria-live="polite">
          {report && (
            <>
              <ReleaseRow data={report.panel} name={report.edition === 'lite' ? `${SHORT_NAME} Lite` : SHORT_NAME} />
              <ReleaseRow core data={report.core} name="sing-box" />
            </>
          )}
          {failed ? (
            <p role="alert" className="text-warning">
              {t('update.network')}
            </p>
          ) : (
            !report && <p>{t('update.checking')}</p>
          )}
        </div>
        {report?.docker && !failed && <p className="om-release-note">{t('update.docker')}</p>}
        {report &&
          !report.docker &&
          !failed &&
          (choosing ? (
            <CoreVersionPicker
              report={report}
              onSave={(target) => {
                value.setTarget(target);
                setSection(null);
              }}
              onClose={() => setSection(null)}
            />
          ) : (
            <CoreVersionSummary
              target={report.coreTarget ?? 'latest'}
              onClick={() => setSection('version')}
            />
          ))}
        {report && !failed && !choosing && command && (
          <div className="om-update-commands">
            <span>{t('update.managed')}</span>
            <CopyUpdate key={command} command={command} />
            {separatePanel && <CopyUpdate command="mili update panel" />}
          </div>
        )}
        {report &&
          !failed &&
          !choosing &&
          value.available &&
          !report.docker &&
          (!report.managed || (report.core.state === 'available' && !report.bundledCore)) && (
            <p className="om-release-note">{t(report.managed ? 'update.external' : 'update.manual')}</p>
          )}
        {!choosing && (
          <>
            <div className="om-update-actions">
              <button
                type="button"
                id="download-sources"
                aria-expanded={section === 'files'}
                onClick={() => setSection(section === 'files' ? null : 'files')}
              >
                <DownloadSimple size={16} />
                {t('update.downloads')}
                <CaretDown size={12} weight="bold" />
              </button>
              <button type="button" disabled={busy} id="check-updates" onClick={() => void refresh()}>
                <ArrowsClockwise size={16} className={cn(busy && 'animate-spin')} />
                {t(busy ? 'update.checking' : 'update.check')}
              </button>
            </div>
            {section === 'files' && (
              <DownloadSources
                edition={report?.edition}
                key={[report?.coreTarget, report?.checkedAt, report?.core.current].join(':')}
              />
            )}
            {checked && Number.isFinite(checked.getTime()) && (
              <time className="om-update-time" dateTime={report?.checkedAt}>
                {t('update.last', {
                  time: checked.toLocaleString(locale, {
                    month: 'short',
                    day: 'numeric',
                    hour: '2-digit',
                    minute: '2-digit',
                    hour12: false,
                  }),
                })}
              </time>
            )}
          </>
        )}
      </div>
    </NativeModal>
  );
}
