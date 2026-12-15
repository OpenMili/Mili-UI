import { Select } from '@/components/ui/Select';
import { PageTabs } from '@/components/layout/PageTabs';
import { usePageTab } from '@/lib/usePageTab';
import { useMemo, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import {
  ArrowRight, MagnifyingGlass,
  Plug, Plus, Sparkle, WarningCircle, X,
} from '@phosphor-icons/react';
import { formatCostPerGB, usePanel, useTelemetry } from '@/context/PanelContext';
import { OverviewStats, ServerStats } from '@/components/charts/OverviewStats';
import { panelDay } from '@/lib/calendar';
import { subscriptionStats } from '@/lib/subscriptionPolicy';
import { QuickAccess } from '@/components/charts/QuickAccess';
import { indexConnections } from '@/lib/connectionDetails';
import { TrafficChart } from '@/components/charts/TrafficChart';
import { Badge, Button, Card, ConfirmDialog } from '@/components/ui/primitives';
import { cn, formatGB, isIPv6 } from '@/lib/utils';
import { CoreLogs } from '@/components/charts/CoreLogs';

type OverviewTab = 'summary' | 'connections' | 'logs';
const fmtDur = (s: number) => (s >= 60 ? `${Math.floor(s / 60)}m ${s % 60}s` : `${s}s`);

export function OverviewPage() {
  const {
    nodes, subscriptions, outbounds, settings, billedTraffic, vpsEconomics,
    ipv6Ready, logs, probeHostUnlocks, t,
  } = usePanel();
  const { liveHost: host, telemetry, connections, stale, closeConnection, closeAllConnections } = useTelemetry();

  const [tab, setTab] = usePageTab<OverviewTab>(['summary', 'connections', 'logs']);
  const navigate = useNavigate();
  const [disconnectOpen, setDisconnectOpen] = useState(false);
  const [checkingUnlock, setCheckingUnlock] = useState(false);
  const [params, setParams] = useSearchParams();
  const selectedId = params.get('node') || '';
  const subscriptionId=params.get('subscription')||'';
  const selectedSub=subscriptions.find(s=>s.id===subscriptionId);
  const today=panelDay(settings.timezone);
  const reminders=useMemo(()=>{
    const stats=subscriptionStats(subscriptions,nodes,[],today,billedTraffic);
    return (['expiring','low','noLine'] as const).map(key=>({key,count:subscriptions.filter(s=>s.enabled&&stats.get(s.id)?.flags[key]).length})).filter(x=>x.count);
  },[subscriptions,nodes,today,billedTraffic]);
  const byNode = useMemo(() => indexConnections(nodes, connections), [nodes, connections]);
  const setScope = (id: string) => {
    const next = new URLSearchParams(params);
    if (id) next.set('node', id); else next.delete('node');
    setParams(next, { replace: true });
  };
  const [connSearch, setConnSearch] = useState('');

  const latest = telemetry[telemetry.length - 1];
  const firstRun = nodes.length === 0 && subscriptions.length === 0;
  const enabledNodes = nodes.filter((n) => n.enabled);
  const enabledSubs = subscriptions.filter((s) => s.enabled);
  const freeCount = outbounds.filter((o) => o.source === 'free').length;
  const paidCount = outbounds.filter((o) => o.source === 'marketplace').length;
  const hostBilledGB = billedTraffic(host.usedUpMonthGB, host.usedDownMonthGB);
  const hostPct = settings.monthlyQuotaGB > 0 ? Math.min(100, Math.round((hostBilledGB / settings.monthlyQuotaGB) * 100)) : 0;
  const filteredConns = useMemo(() => {
    const q = connSearch.trim().toLowerCase();
    const pool = selectedId ? byNode.get(selectedId) ?? [] : connections;
    const scope=subscriptionId?pool.filter(c=>c.subscriptionId===subscriptionId):pool;
    return q ? scope.filter((c) => c.sourceIp.includes(q) || c.targetHost.toLowerCase().includes(q) || c.outboundTag.toLowerCase().includes(q) || c.entryLabel.toLowerCase().includes(q)) : scope;
  }, [connections, connSearch, byNode, selectedId,subscriptionId]);

  return (
    <PageTabs<OverviewTab>
      ariaLabel={t('overview.tabsAria')}
      value={tab}
      onChange={(next) => {
        if (next === tab) return;
        if (selectedId||subscriptionId) {
          const nextParams = new URLSearchParams(params);
          nextParams.delete('node');nextParams.delete('subscription');
          if (next === 'summary') nextParams.delete('tab'); else nextParams.set('tab', next);
          setParams(nextParams);
        } else setTab(next);
      }}
      items={[
        { id: 'summary', label: t('overview.tabSummary') },
        { id: 'connections', label: t('overview.tabConnections'), count: connections.length },
        { id: 'logs', label: t('overview.tabLogs'), count: logs.length },
      ]}
      actions={tab === 'summary' && !firstRun && (
        <>
          {enabledNodes.length > 0 && <Button variant="secondary" size="sm" onClick={() => navigate('/subscriptions?action=new')}>
            <Plus size={15} aria-hidden="true" />{t('subs.create')}
          </Button>}
          <Button variant="primary" size="sm" onClick={() => navigate('/nodes?action=new')}>
            <Plus size={15} weight="bold" aria-hidden="true" />{t('nodes.create')}
          </Button>
        </>
      )}
    >
      {tab === 'summary' && nodes.length > 0 && host.ipv4IsPrivate && !settings.customShareHost?.trim() && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-muted/50 px-4 py-2 text-ink-secondary">
          <div className="flex items-center gap-2 caption-5">
            <WarningCircle size={15} className="shrink-0 text-warning" aria-hidden="true" />
            <span>{t('host.privateIpHint', { ip: host.publicIPv4 })}</span>
          </div>
          <Link to="/settings?tab=network" className="inline-flex items-center gap-1 caption-4 text-accent hover:underline shrink-0">
            {t('host.configureOverride')}<ArrowRight size={12} aria-hidden="true" />
          </Link>
        </div>
      )}

      {tab === 'summary' && (
        <div className="om-overview">
          {firstRun && (
            <section className="om-first-node">
              <span className="om-glyph is-violet"><Plug weight="duotone" size={24} aria-hidden="true" /></span>
              <div className="min-w-0">
                <h2 className="font-semibold text-ink">{t('review.emptyNodes')}</h2>
                <p className="mt-1 text-sm text-ink-secondary">{t('overview.firstNodeHint')}</p>
              </div>
              <Button variant="primary" onClick={() => navigate('/nodes?action=new')}>
                <Plus size={16} weight="bold" aria-hidden="true" />{t('overview.createFirstNode')}
              </Button>
            </section>
          )}
          <OverviewStats />
          <div className="om-monitor">
            <TrafficChart data={telemetry} />
            <ServerStats />
          </div>
          {reminders.length>0&&<div className="flex flex-wrap items-center gap-2 text-sm">
            <span className="text-ink-secondary mr-1">{t('nav.subscriptions')}</span>
            {reminders.map(({key,count})=><Link key={key} className="inline-flex gap-2 items-center rounded-lg border border-border bg-surface hover:border-accent px-3 py-1.5" to={'/subscriptions?tab=enabled&attention='+key}><span>{t(`plus.${key}`)}</span><strong className="text-warning tabular-nums">{count}</strong></Link>)}
          </div>}
          {!firstRun && <QuickAccess byNode={byNode} />}
          <details className="om-server-more">
            <summary>{t('ux.details')}</summary>
          <div className="mt-3">
            <div className="grid grid-cols-1 divide-y sm:grid-cols-2 sm:divide-x xl:grid-cols-4 xl:divide-y-0 divide-border">
              <div className="px-4 py-3.5">
                <div className="caption-5 text-ink-muted">{t('overview.kpiThroughput')}</div>
                <div className="mt-1 font-mono tabular-nums title-4 text-ink">
                  {latest ? `${latest.rxMbps.toFixed(1)} / ${latest.txMbps.toFixed(1)}` : '0 / 0'}
                  <span className="caption-5 text-ink-muted font-normal ml-1">Mbps</span>
                </div>
                <div className="mt-1 font-mono tabular-nums caption-5 text-ink-secondary">
                  {t('overview.kpiActiveConns', { count: host.activeConnections })} · {t('overview.kpiUptime', { uptime: host.uptimeText })}
                </div>
              </div>

              <div className="px-4 py-3.5">
                <div className="flex items-center justify-between gap-2 caption-5 text-ink-muted">
                  <span>{t('overview.kpiMonthTraffic')}</span>
                  <div className="flex items-center gap-1.5">
                    <Link to="/settings?tab=billing" className="inline-flex items-center rounded border border-border bg-muted px-1.5 py-0.5 font-mono text-[10px] text-ink-secondary hover:border-accent hover:text-accent transition-colors">
                      {settings.billingMode === 'bidirectional' ? t('overview.billingBi') : t('overview.billingUni')}
                    </Link>
                    <span className={cn('font-mono tabular-nums', hostPct >= settings.alertThresholdPct ? 'text-warning' : 'text-ink-muted')}>{hostPct}%</span>
                  </div>
                </div>
                <div className="mt-1 font-mono tabular-nums title-4 text-ink">
                  {formatGB(hostBilledGB)}<span className="caption-5 text-ink-muted font-normal">/{settings.monthlyQuotaGB > 0 ? formatGB(settings.monthlyQuotaGB) : t('common.unlimited')}</span>
                </div>
                <div className="mt-1.5 h-1 w-full overflow-hidden rounded-full bg-muted">
                  <div className={cn('h-full origin-left', hostPct >= settings.alertThresholdPct ? 'bg-warning' : 'bg-accent')} style={{ width: `${hostPct}%` }} />
                </div>
                <div className="mt-1 font-mono tabular-nums caption-5 text-ink-secondary flex flex-wrap items-center gap-x-1.5 gap-y-0.5">
                  <span>{formatCostPerGB(vpsEconomics.costPerGB, settings.vpsCurrency)}/GB</span>
                  {vpsEconomics.daysUntilExpiry !== null && <><span>·</span><span>{t('overview.kpiExpiry', { days: vpsEconomics.daysUntilExpiry })}</span></>}
                  <span>·</span><span>{t('overview.kpiReset', { days: vpsEconomics.daysUntilReset })}</span>
                </div>
              </div>

              <div className="px-4 py-3.5">
                <div className="caption-5 text-ink-muted">{t('overview.kpiNodesSubs')}</div>
                <div className="mt-1 font-mono tabular-nums title-4 text-ink">
                  {enabledNodes.length}<span className="text-ink-muted font-normal">/{nodes.length} {t('overview.kpiNodesCount')}</span>
                  <span className="text-ink-muted mx-1.5">·</span>{enabledSubs.length} {t('overview.kpiSubsCount')}
                </div>
                <div className="mt-1 font-mono tabular-nums caption-5 text-ink-secondary truncate">
                  {t('overview.kpiOutboundsMeta', { free: freeCount, paid: paidCount, total: Math.max(0, outbounds.length - 1) })}
                </div>
              </div>

              <div className="px-4 py-3.5">
                <div className="flex items-center justify-between caption-5 text-ink-muted">
                  <span>{t('overview.kpiStackUnlocks')}</span>
                  <button type="button" disabled={checkingUnlock} onClick={async () => { setCheckingUnlock(true); await probeHostUnlocks(); setCheckingUnlock(false); }} className="inline-flex items-center gap-1 caption-5 text-ink-secondary hover:text-accent">
                    <Sparkle size={11} aria-hidden="true" />
                    {checkingUnlock ? t('overview.checking') : t('overview.recheck')}
                  </button>
                </div>
                <div className="mt-1 font-mono title-4 text-ink">{ipv6Ready ? t('overview.stackDual') : t('overview.stackV4')}</div>
                <div className="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-0.5 font-mono caption-5 text-ink-secondary">
                  {host.hostUnlocks.map((u) => (
                    <span key={u.label} className="inline-flex items-center gap-1 whitespace-nowrap">
                      <span className={cn('h-1.5 w-1.5 rounded-full', u.ok ? 'bg-success' : 'bg-ink-muted/50')} aria-hidden="true" />
                      <span className={u.ok ? 'text-ink' : 'text-ink-muted'} title={u.label}>
                        {u.label.replace('Disney+', 'D+').replace('Netflix', 'NF').replace('ChatGPT', 'GPT').replace('TikTok SG', 'TK').replace('TikTok', 'TK')}
                      </span>
                    </span>
                  ))}
                </div>
              </div>
            </div>
          </div>
          </details>
        </div>
      )}

      {tab === 'connections' && (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            {subscriptionId&&<Button size="sm" onClick={()=>{const next=new URLSearchParams(params);next.delete('subscription');setParams(next,{replace:true})}}>
              <span className="truncate max-w-48">{selectedSub?.name||t('ui.unknown')}</span> ×
            </Button>}
            <Select
              className="w-full sm:max-w-56"
              value={selectedId}
              onValueChange={setScope}
              aria-label={t('detail.scope')}
              options={[
                { value: '', label: t('common.all') + ' · ' + t('nav.nodes') },
                ...(selectedId && !nodes.some((n) => n.id === selectedId)
                  ? [{ value: selectedId, label: t('ui.unknown') }]
                  : []),
                ...nodes.map((n) => ({ value: n.id, label: n.remark + ' · ' + n.port })),
              ]}
            />
            <div className="relative min-w-44 flex-1 sm:max-w-80">
              <MagnifyingGlass size={15} aria-hidden="true" className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-ink-muted" />
              <input type="search" value={connSearch} onChange={(e) => setConnSearch(e.target.value)} placeholder={t('overview.connFilterPlaceholder')} aria-label={t('overview.tabConnections')} className="om-input pl-9 py-1.5 text-xs" />
            </div>
            <Button variant="dangerSubtle" className="ml-auto" size="sm" disabled={stale || !connections.length || Boolean(connSearch.trim() || selectedId || subscriptionId)} onClick={() => setDisconnectOpen(true)}>
              <Plug size={14} aria-hidden="true" />{t('overview.disconnectAll')}
            </Button>
          </div>
          <Card className="overflow-hidden">
            <div tabIndex={0} role="region" aria-label={t('overview.tabConnections')} className="om-table-wrapper">
              <table className="om-table om-table-stackable">
                <thead>
                  <tr className="caption-4">
                    <th>{t('overview.connColSource')}</th><th>{t('overview.connColEntry')}</th><th>{t('overview.connColTarget')}</th><th>{t('overview.connColRoute')}</th><th>{t('overview.connColRate')}</th><th className="text-right">{t('common.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredConns.map((c) => (
                    <tr key={c.id} className="hover:bg-hover/40">
                      <th>
                        <div className="flex items-center gap-1.5 font-mono tabular-nums caption-4 text-ink">
                          <span className="rounded border border-border bg-muted px-1 py-0.2 text-[10px] text-ink-secondary">{isIPv6(c.sourceIp) ? 'v6' : 'v4'}</span>
                          <span className="truncate max-w-44">{c.sourceIp}</span>
                        </div>
                        <div className="caption-5 text-ink-muted">{c.sourceGeo}</div>
                      </th>
                      <td data-label={t('overview.connColEntry')}><span className="caption-4 text-ink-secondary">{c.entryLabel}</span></td>
                      <td data-label={t('overview.connColTarget')}>
                        <div className="flex items-center gap-1.5">
                          <Badge tone="neutral">{c.network}</Badge>
                          <span className="font-mono caption-5 text-ink truncate max-w-52">{c.targetHost}</span>
                        </div>
                      </td>
                      <td data-label={t('overview.connColRoute')}>
                        <div className="flex items-center gap-1.5">
                          <Badge tone="success">{c.outboundTag}</Badge>
                          <span className="hidden xl:inline caption-5 text-ink-muted truncate max-w-36">{c.ruleMatched}</span>
                        </div>
                      </td>
                      <td data-label={t('overview.connColRate')}><span className="font-mono tabular-nums caption-5 text-ink">{c.rateMbps} Mbps · {fmtDur(c.durationSec)}</span></td>
                      <td data-label={t('common.actions')} className="text-right">
                        <Button variant="ghost" size="icon" disabled={stale} onClick={() => closeConnection(c.id)} aria-label={`${t('common.close')} ${c.sourceIp}`} className="text-ink-muted hover:text-danger">
                          <X size={15} aria-hidden="true" />
                        </Button>
                      </td>
                    </tr>
                  ))}
                  {!filteredConns.length && <tr><td colSpan={6} className="py-10 text-center caption-2 text-ink-muted">{t(connSearch.trim() || selectedId || subscriptionId ? 'detail.noMatches' : 'overview.connEmpty')}</td></tr>}
                </tbody>
              </table>
            </div>
          </Card>
        </div>
      )}

      <ConfirmDialog open={disconnectOpen} onClose={() => setDisconnectOpen(false)}
        title={t('overview.disconnectAll')} description={t('review.disconnect')}
        cancelLabel={t('common.cancel')} confirmLabel={t('overview.disconnectAll')}
        onConfirm={() => { if (!stale && connections.length) closeAllConnections(); }} />

      {tab === 'logs' && <CoreLogs />}

    </PageTabs>
  );
}
