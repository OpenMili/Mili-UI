import { useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRight,
  ArrowUpRight,
  Broadcast,
  CaretDown,
  Check,
  Copy,
  PlugsConnected,
  Plus,
  QrCode,
} from '@phosphor-icons/react';
import { usePanel, useTelemetry } from '@/context/PanelContext';
import { Button } from '@/components/ui/primitives';
import { ShareDialog } from '@/components/ui/ShareDialog';
import { cn, copyText, formatGB, formatLatency } from '@/lib/utils';
import { protocolName } from '@/lib/connectionDetails';
import type { LiveConnection, ProxyNode, Subscription } from '@/types/panel';

type QuickItem = ProxyNode | Subscription;

function RouteDetail({ node, connections }: { node: ProxyNode; connections: LiveConnection[] }) {
  const { outbounds, t } = usePanel();
  const { stale } = useTelemetry();
  const tag = node.outboundTag || 'direct';
  const outbound = outbounds.find((o) => o.tag === tag);
  const direct = tag === 'direct';
  const active = new Map<string, number>();
  for (const conn of connections) active.set(conn.outboundTag, (active.get(conn.outboundTag) ?? 0) + 1);
  return (
    <div className="om-access-detail">
      <div className="om-route-line">
        <span>{t('detail.defaultExit')}</span>
        <ArrowRight size={14} aria-hidden="true" />
        <strong>{direct ? t('detail.direct') : outbound?.name || tag}</strong>
        {!direct &&
          (outbound ? (
            <small>
              {outbound.latencyMs == null
                ? t(outbound.status === 'offline' ? 'common.timeout' : 'ux.unchecked')
                : formatLatency(outbound.latencyMs)}
            </small>
          ) : (
            <small className="text-warning">{t('detail.unavailable')}</small>
          ))}
      </div>
      {!stale && active.size > 0 && (
        <div className="om-route-chips">
          <div>{t('detail.current')}</div>
          {[...active].map(([exit, count]) => (
            <span key={exit}>
              {exit === 'direct' ? t('detail.direct') : exit} · {count}
            </span>
          ))}
        </div>
      )}
      <div className="om-detail-bottom">
        <span>{stale ? t('ui.unknown') : t('overview.kpiActiveConns', { count: connections.length })}</span>
        <Link to={'/?tab=connections&node=' + encodeURIComponent(node.id)}>
          {t('detail.connections')}
          <ArrowUpRight size={14} />
        </Link>
      </div>
    </div>
  );
}

function Members({ item }: { item: Subscription }) {
  const { nodes, t } = usePanel();
  const ids = new Set(item.nodeIds);
  const members = nodes.filter((n) => ids.has(n.id));
  return (
    <div className="om-access-detail">
      <div className="om-route-chips">
        {members.map((n) => (
          <span className={cn(!n.enabled && 'is-inactive')} key={n.id} title={n.remark}>
            {n.remark} · {n.port}
            {!n.enabled && ' · ' + t('common.disabled')}
          </span>
        ))}
      </div>
      <div className="om-detail-bottom">
        <span>
          {t('detail.enabled', { active: members.filter((n) => n.enabled).length, total: members.length })}
        </span>
        <Link to={'/subscriptions?subscription='+encodeURIComponent(item.id)}>
          {t('overview.manage')}
          <ArrowUpRight size={14} />
        </Link>
      </div>
    </div>
  );
}

export function QuickAccess({ byNode }: { byNode: Map<string, LiveConnection[]> }) {
  const { nodes, subscriptions, nodeShareUri, subscriptionUrl, billedTraffic, t, pushToast } = usePanel();
  const { stale } = useTelemetry();
  const [expanded, setExpanded] = useState('');
  const [sharing, setSharing] = useState('');
  const [manual, setManual] = useState(false);
  const [copied, setCopied] = useState('');
  const timer = useRef(0);
  useEffect(() => () => clearTimeout(timer.current), []);
  const enabledNodes = useMemo(() => nodes.filter((n) => n.enabled), [nodes]);
  const enabledSubs = useMemo(() => subscriptions.filter((s) => s.enabled), [subscriptions]);
  const shared = sharing.startsWith('nodes:')
    ? enabledNodes.find((n) => 'nodes:' + n.id === sharing)
    : enabledSubs.find((s) => 'subscriptions:' + s.id === sharing);

  async function copy(key: string, item: QuickItem) {
    const isSub = 'token' in item;
    const ok = await copyText(isSub ? subscriptionUrl(item) : nodeShareUri(item));
    if (ok) {
      clearTimeout(timer.current);
      setCopied(key);
      timer.current = window.setTimeout(() => setCopied(''), 1600);
      pushToast({ tone: 'success', title: t(isSub ? 'toast.subLinkCopied' : 'toast.nodeLinkCopied') });
    } else {
      setManual(true);
      setSharing(key);
    }
  }

  return (
    <div className="om-quick-grid">
      {(['nodes', 'subscriptions'] as const).map((section) => {
        const sub = section === 'subscriptions';
        const list = sub ? enabledSubs : enabledNodes;
        const Icon = sub ? Broadcast : PlugsConnected;
        const path = '/' + section;
        const canCreate = !sub || enabledNodes.length > 0;
        return (
          <section key={section} className="om-quick">
            <div className="om-section-title">
              <h2>
                {t(sub ? 'nav.subscriptions' : 'nav.nodes')}
                <span className="om-list-count">{list.length}</span>
              </h2>
              <Link to={path}>
                {t('overview.manage')}
                <ArrowRight size={14} aria-hidden="true" />
              </Link>
            </div>
            <div className="divide-y divide-border">
              {list.slice(0, 5).map((item) => {
                const node = 'port' in item;
                const name = node ? item.remark : item.name;
                const key = section + ':' + item.id;
                const detailId = 'quick-' + encodeURIComponent(key);
                const open = expanded === key;
                const current = node ? (byNode.get(item.id) ?? []) : [];
                return (
                  <div key={key} className="om-quick-entry" data-open={open || undefined}>
                    <div className="om-quick-row">
                      <button
                        className="om-quick-trigger"
                        type="button"
                        aria-expanded={open}
                        aria-controls={open ? detailId : undefined}
                        onClick={() => setExpanded(open ? '' : key)}
                      >
                        <span className={cn('om-glyph', sub ? 'is-apricot' : 'is-sky')}>
                          <Icon weight="duotone" size={19} aria-hidden="true" />
                          {node && !stale && current.length > 0 && <i />}
                        </span>
                        <span className="min-w-0">
                          <span className="om-quick-name">
                            <strong title={name}>{name}</strong>
                            <CaretDown size={13} aria-hidden="true" />
                          </span>
                          <span className="om-quick-meta">
                            {node
                              ? protocolName(item.protocol) + ' · ' + item.port
                              : t('subs.nodesCount', { count: item.nodeIds.length })}{' '}
                            · {formatGB(billedTraffic(item.usedUpGB, item.usedDownGB))}
                          </span>
                        </span>
                      </button>
                      <div className="om-quick-actions">
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => void copy(key, item)}
                          aria-label={t('common.copy') + ' ' + name}
                          title={t(sub ? 'subs.copyUrl' : 'nodes.copyLink')}
                        >
                          {copied === key ? <Check size={17} className="text-success" /> : <Copy size={17} />}
                          <span>{t(copied === key ? 'common.copied' : 'common.copy')}</span>
                        </Button>
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => {
                            setManual(false);
                            setSharing(key);
                          }}
                          aria-label={t('nodes.shareBtn') + ' ' + name}
                          title={t('nodes.shareBtn')}
                        >
                          <QrCode size={18} />
                          <span>{t('nodes.shareBtn')}</span>
                        </Button>
                      </div>
                    </div>
                    {open && (
                      <div id={detailId}>
                        {node ? <RouteDetail node={item} connections={current} /> : <Members item={item} />}
                      </div>
                    )}
                  </div>
                );
              })}
              {!list.length && (
                <div className="om-quick-row">
                  <span className={cn('om-glyph', sub ? 'is-apricot' : 'is-sky')}>
                    <Icon size={20} weight="duotone" />
                  </span>
                  <span className="min-w-0 flex-1 text-sm text-ink-muted">
                    {t(sub ? 'ui.subNone' : 'overview.emptyNodes')}
                  </span>
                  <Link className="om-quick-create" to={canCreate ? path + '?action=new' : '/nodes'}>
                    {canCreate && <Plus size={15} />}
                    {t(canCreate ? (sub ? 'subs.create' : 'nodes.create') : 'nav.nodes')}
                  </Link>
                </div>
              )}
            </div>
          </section>
        );
      })}
      {shared && <ShareDialog key={sharing} item={shared} manual={manual} onClose={() => setSharing('')} />}
    </div>
  );
}
