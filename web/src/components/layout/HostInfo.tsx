import { useState } from 'react';
import { ArrowsClockwise, ArrowCircleUp, CaretRight, HardDrives, SignOut } from '@phosphor-icons/react';
import { usePanel, useTelemetry } from '@/context/PanelContext';
import { resourceRows } from '@/components/charts/OverviewStats';

function useCoreState() {
  const { host, hasPendingReload, t } = usePanel();
  const { stale } = useTelemetry();
  if (stale) return { tone: 'unknown', label: t('plus.disconnected') };
  if (!host.coreRunning || host.coreApplyStatus === 'dry-run')
    return { tone: 'stopped', label: t('plus.stopped') };
  if (hasPendingReload || host.coreApplyStatus === 'pending')
    return { tone: 'warning', label: t('plus.conflict') };
  if (host.quotaPaused) return { tone: 'warning', label: t('plus.quotaPause') };
  return { tone: 'healthy', label: t('plus.running') };
}

export function SidebarCard({
  onOpen,
  onAccount,
  available,
}: {
  onOpen: () => void;
  onAccount: () => void;
  available: boolean;
}) {
  const { host, settings, authRequired, logoutSession, t } = usePanel();
  const { liveHost, stale } = useTelemetry();
  const [leaving, setLeaving] = useState(false);
  const state = useCoreState();
  const hostname = host.hostname || t('detail.host');
  const username = settings.adminUsername || 'admin';
  const logoutLabel = t(authRequired ? 'login.logout' : 'login.leavePreview');
  const title = [hostname, state.label, t(available ? 'update.available' : 'update.title')].join(' · ');
  return (
    <footer className="om-side-footer">
      <button
        type="button"
        className="om-host-button"
        onClick={onOpen}
        aria-haspopup="dialog"
        title={title}
        aria-label={t('update.title') + ' · ' + hostname + ' · ' + state.label}
        data-state={state.tone}
      >
        <span className="om-host-summary">
          <span className="om-host-mark">
            <HardDrives size={20} weight="duotone" aria-hidden="true" />
          </span>
          <span className="min-w-0 flex-1">
            <strong className="block truncate">{hostname}</strong>
            <small role="status" className="om-core-label">
              <i aria-hidden="true" />
              {state.label}
            </small>
          </span>
          {available ? (
            <span aria-label={t('update.available')} role="img" className="om-release-mark">
              <ArrowCircleUp size={19} weight="fill" />
            </span>
          ) : (
            <CaretRight size={15} className="text-ink-muted" aria-hidden="true" />
          )}
        </span>
        <span className="om-mini-load">
          {resourceRows(liveHost, t).map(({ name, pct, detail }, i) => {
            const value =
              stale || pct === null || !Number.isFinite(pct) ? null : Math.min(100, Math.max(0, pct));
            return (
              <span key={name} className="om-mini-row" title={(!stale && detail) || name}>
                <span>{i === 0 ? 'CPU' : name}</span>
                <span className="om-mini-track" aria-hidden="true">
                  <i style={{ width: (value ?? 0) + '%' }} />
                </span>
                <span>{value === null ? '—' : Math.round(value) + '%'}</span>
              </span>
            );
          })}
        </span>
      </button>
      <div className="om-side-account">
        <button
          type="button"
          onClick={onAccount}
          className="om-account-open"
          title={username + ' · ' + t('settings.navSecurity')}
        >
          <span className="om-avatar" aria-hidden="true">
            {Array.from(username)[0].toUpperCase()}
          </span>
          <span className="min-w-0">
            <strong className="block truncate">{username}</strong>
            <small>{t('ui.admin')}</small>
          </span>
        </button>
        <button
          type="button"
          className="om-account-logout"
          aria-label={logoutLabel}
          title={logoutLabel}
          disabled={leaving}
          onClick={async () => {
            if (leaving) return;
            setLeaving(true);
            try {
              await logoutSession();
            } finally {
              setLeaving(false);
            }
          }}
        >
          {leaving ? (
            <ArrowsClockwise size={17} className="animate-spin" />
          ) : (
            <SignOut size={18} aria-hidden="true" />
          )}
          <span>{t('login.shortExit')}</span>
        </button>
      </div>
    </footer>
  );
}
