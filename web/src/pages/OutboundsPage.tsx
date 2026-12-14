import { ImportOutbounds, parseProxyUri } from '@/components/ui/ImportOutbounds';
import { Select } from '@/components/ui/Select';
import { ListFilter } from '@/components/ui/ListFilter';
import { PageTabs } from '@/components/layout/PageTabs';
import { usePageTab } from '@/lib/usePageTab';
import { useEditorSave } from '@/lib/useEditorSave';
import { usePageAction } from '@/lib/usePageAction';
import React, { useEffect, useMemo, useState } from 'react';
import {
  ArrowCircleUp, ArrowsClockwise, Check, Copy, Lightning, MagicWand,
  PencilSimple, Plug, PlugsConnected, Plus, ShoppingCartSimple, Trash,
  WarningCircle, WebhooksLogo,
} from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import { SHORT_NAME } from '@/lib/brand';
import { Badge, Button, Card, CollapsiblePanel, ConfirmDialog, Field, NativeModal, Switch } from '@/components/ui/primitives';
import { cn, copyText, formatGB, formatLatency, randomHex } from '@/lib/utils';
import type { OutboundCredentials, OutboundItem, OutboundKind, ResidentialOffer } from '@/types/panel';

type OutboundTab = 'all' | 'free' | 'custom' | 'paid';
type PaidSubTab = 'market' | 'owned' | 'monitor';

const settlementAmount = (amount: number, event: string) => event === 'order.refunded' ? -Math.abs(amount) : amount;

const SPEC_LINES = ['GET /v1/openmili/catalog', 'POST /v1/openmili/orders', 'GET /v1/openmili/proxies', 'GET /v1/openmili/usage', 'WEBHOOK POST order.paid / order.renewed / usage.settled'];

export function OutboundsPage() {
  const {
    nodes, changeNodes, outbounds, subscriptions, rules, dnsUpstreams, settings, formatUsd, scaleTrafficGB,
    warp, updateWarp, scanWarpEndpoint, vpngate, updateVpnGate, toggleVpnGateNode,
    auxFreeNodes, toggleAuxFreeNode, offers, provisionedProxies, webhookEvents,
    purchaseResidentialOffer, rotateResidentialProxyIp, renewResidentialProxy,
    providerOrders, refreshMarketplaceOffers, refreshBootstrap,
    saveOutbound, deleteOutbound, probeAllOutbounds, pushToast, t,
  } = usePanel();

  const [tab, setTab] = usePageTab<OutboundTab>(['all', 'free', 'custom', 'paid']);
  const [paidTab, setPaidTab] = usePageTab<PaidSubTab>(['market', 'owned', 'monitor'], 'view');
  const [ordering, setOrdering] = useState(false);
  const [purchaseError, setPurchaseError] = useState(false);
  const [proxyAction, setProxyAction] = useState<{ id: string; name: string; renew: boolean } | null>(null);
  const [proxyBusy, setProxyBusy] = useState(false);
  const applyProxyAction = async () => {
    if (proxyBusy || !proxyAction) return;
    setProxyBusy(true);
    try {
      if (proxyAction.renew) await renewResidentialProxy(proxyAction.id);
      else await rotateResidentialProxyIp(proxyAction.id);
    } finally { setProxyBusy(false); }
  };
  const [scanningWarp, setScanningWarp] = useState(false);
  const [togglingVgId, setTogglingVgId] = useState<string | null>(null);
  const [vgCountry, setVgCountry] = useState('ALL');
  const [probing, setProbing] = useState(false);
  const [bindTag, setBindTag] = useState<string | null>(null);
  const editor = useEditorSave();
  const [bindIds, setBindIds] = useState<string[]>([]);
  const [selectedOffer, setSelectedOffer] = useState<ResidentialOffer | null>(null);
  const [orderBindNodeId, setOrderBindNodeId] = useState('none');
  const [specOpen, setSpecOpen] = useState(false);
  const [copiedSpec, setCopiedSpec] = useState(false);
  const [ipFilter, setIpFilter] = useState<'all' | ResidentialOffer['ipType']>('all');

  const [protonOpen, setProtonOpen] = useState(false);
  const [protonConf, setProtonConf] = useState('');
  const [customOpen, setCustomOpen] = useState(false);
  const [members,setMembers]=useState<string[]>([]);
  const [importOpen,setImportOpen]=useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<OutboundItem | null>(null);
  const impacted = deleteTarget ? [
    ...nodes.filter(n=>n.outboundTag===deleteTarget.tag).map(n=>n.remark),
    ...subscriptions.filter(s=>s.overrideOutboundTag===deleteTarget.tag).map(s=>s.name),
    ...rules.filter(r=>r.outboundTag===deleteTarget.tag||r.outboundTags?.includes(deleteTarget.tag)).map(r=>r.name),
    ...outbounds.filter(o=>o.detourTag===deleteTarget.tag||o.members?.includes(deleteTarget.tag)).map(o=>o.name),
    ...dnsUpstreams.filter(d=>d.detour===deleteTarget.tag).map(d=>d.tag),
  ] : [];

  const [uriInput, setUriInput] = useState('');
  const [cName, setCName] = useState('');
  const [cTag, setCTag] = useState('');
  const [cKind, setCKind] = useState<OutboundKind>('socks5');
  const [cServer, setCServer] = useState('');
  const [cRegion, setCRegion] = useState('US');
  const [cDetour, setCDetour] = useState('direct');
  const [cUser, setCUser] = useState('');
  const [cPass, setCPass] = useState('');
  const [cUuid, setCUuid] = useState('');
  const [cSni, setCSni] = useState('');
  const [cPriv, setCPriv] = useState('');
  const [cPub, setCPub] = useState('');

  const showMarket = Boolean(settings.showMarketplace);
  const activeTab: OutboundTab = tab === 'paid' && !showMarket ? 'all' : tab;
  useEffect(() => {
    if (activeTab !== 'paid') return;
    if (paidTab === 'market') void refreshMarketplaceOffers();
    else void refreshBootstrap();
  }, [activeTab, paidTab, refreshMarketplaceOffers, refreshBootstrap]);
  const activeAll = useMemo(() => outbounds.filter((o) => o.kind !== 'block'), [outbounds]);
  const activeFree = useMemo(() => outbounds.filter((o) => o.source === 'free'), [outbounds]);
  const customList = useMemo(() => outbounds.filter((o) => o.source === 'custom'), [outbounds]);
  const [search, setSearch] = useState('');
  const list = activeTab === 'custom' ? customList : activeAll;
  const query = search.trim().toLowerCase();
  const [exitView,setExitView]=useState('all');
  const found=query?list.filter(o=>[o.name,o.tag,o.server,o.region,o.kind,...(o.members??[])].some(field=>field?.toLowerCase().includes(query))):list;
  const abnormal=found.filter(o=>o.status==='offline'||o.status==='degraded');
  const unchecked=found.filter(o=>o.latencyMs==null&&o.status!=='offline');
  const matching=exitView==='fastest'?[...found].sort((a,b)=>(a.latencyMs??Infinity)-(b.latencyMs??Infinity)):exitView==='abnormal'?abnormal:exitView==='unchecked'?unchecked:found;
  const vgCodes = useMemo(() => ['ALL', ...Array.from(new Set(vpngate.nodes.map((n) => n.countryCode)))], [vpngate.nodes]);
  const filteredOffers = useMemo(() => offers.filter((o) => ipFilter === 'all' || o.ipType === ipFilter), [offers, ipFilter]);
  const totalGross = useMemo(() => webhookEvents.reduce((s, e) => s + settlementAmount(e.grossAmountUsd, e.event), 0), [webhookEvents]);
  const totalComm = useMemo(() => webhookEvents.reduce((s, e) => s + settlementAmount(e.commissionUsd, e.event), 0), [webhookEvents]);

  const openBind = (tag: string) => {
    editor.setError(''); setBindTag(tag);
    setBindIds(nodes.length === 1 ? [nodes[0].id] : []);
  };

  const confirmBind = (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!bindTag || !bindIds.length) return;
    void editor.submit(() => changeNodes(bindIds, { outboundTag: bindTag }), () => setBindTag(null), () =>
      pushToast({ tone: 'success', title: t('nodes.batchSelected', { count: bindIds.length }), detail: bindTag }));
  };

  const openCreateCustom = () => {
    setMembers([]); setEditingId(null); setUriInput(''); setCName(''); setCTag(''); setCKind('socks5'); setCServer('');
    setCRegion(''); setCDetour('direct'); setCUser(''); setCPass(''); setCUuid(''); setCSni(''); setCPriv(''); setCPub('');
    editor.setError(''); setCustomOpen(true);
  };

  const openEditCustom = (o: OutboundItem) => {
    setMembers(o.members || []); setEditingId(o.id); setUriInput(''); setCName(o.name); setCTag(o.tag); setCKind(o.kind); setCServer(o.server);
    setCRegion(o.region); setCDetour(o.detourTag || 'direct'); setCUser(o.credentials?.username || ''); setCPass(o.credentials?.password || '');
    setCUuid(o.credentials?.uuid || ''); setCSni(o.credentials?.sni || ''); setCPriv(o.credentials?.privateKey || ''); setCPub(o.credentials?.publicKey || '');
    editor.setError(''); setCustomOpen(true);
  };

  usePageAction(openCreateCustom, undefined, (id) => {
    const ob = customList.find((item) => item.id === id);
    if (ob) openEditCustom(ob);
  });

  const parseUri = (value: string) => {
    const p = parseProxyUri(value);
    if (!p) { setUriInput(value); editor.setError(t('outbounds.pasteUriErr')); return; }
    editor.setError(''); setCKind(p.kind); setCServer(p.server); setCName(p.name ?? '');
    setCUser(p.username ?? ''); setCPass(p.password ?? ''); setCUuid(p.uuid ?? '');
    setCSni(p.sni ?? ''); setCPriv(''); setCPub(''); setUriInput('');
  };

  const saveCustom = (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) { e.currentTarget.reportValidity(); return; }
    if (cKind === 'urltest') {
      if (members.length < 2 || members.length > 64 || !cName.trim()) { editor.setError(t('plus.groupHelp'));return; }
      const data = {tag:cTag.trim()||'auto-'+randomHex(4), name:cName.trim(),kind:cKind, server:'', members,region:'Auto',countryCode:'EXT',latencyMs:null,status:'unknown' as const,source:'custom' as const};
      void editor.submit(()=>saveOutbound(editingId,data),()=>setCustomOpen(false),saved=>{if(!editingId&&nodes.length)openBind(saved.tag)});return;
    }
    const address = cServer.trim().match(/^(\[[^\]\s]+\]|[^\s:/?#@]+):(\d{1,5})$/);
    if (!address || Number(address[2]) < 1 || Number(address[2]) > 65535) {
      editor.setError(t('ux.addressError')); return;
    }
    if (!cName.trim()) { editor.setError(t('outbounds.nameErr')); return; }
    const missingCredential = (cKind === 'vless' && !cUuid.trim()) ||
      (['trojan', 'hysteria2'].includes(cKind) && !cPass.trim()) ||
      (cKind === 'wireguard' && ![cPriv, cPub].every((key) => /^[a-zA-Z0-9+/]{43}=$/.test(key.trim())));
    if (missingCredential) { editor.setError(t('ux.credentialsError')); return; }
    const creds: OutboundCredentials = {
      ...(cKind === 'wireguard' ? { localAddresses: customList.find((o) => o.id === editingId)?.credentials?.localAddresses } : {}),
      ...(cUser.trim() ? { username: cUser.trim() } : {}), ...(cPass.trim() ? { password: cPass.trim() } : {}),
      ...(cUuid.trim() ? { uuid: cUuid.trim() } : {}), ...(cSni.trim() ? { sni: cSni.trim() } : {}),
      ...(cPriv.trim() ? { privateKey: cPriv.trim() } : {}), ...(cPub.trim() ? { publicKey: cPub.trim() } : {}),
    };
    const payload: Omit<OutboundItem, 'id' | 'monthlyTrafficGB'> = {
      tag: cTag.trim() || `${cKind}-${randomHex(4)}`, name: cName.trim(), kind: cKind,
      server: cServer.trim(), region: cRegion.trim() || 'EXT', countryCode: 'EXT',
      latencyMs: null, status: 'unknown', members: [],
      detourTag: cDetour !== 'direct' ? cDetour : undefined, source: 'custom',
      credentials: creds,
    };
    void editor.submit(() => saveOutbound(editingId, payload), () => setCustomOpen(false), (saved) => {
      setSearch('');
      pushToast({ tone: 'success', title: saved.name });
      if (!editingId && nodes.length) openBind(saved.tag);
    });
  };

  const renderTable = (list: OutboundItem[]) => (
    <Card className="overflow-hidden">
      <div tabIndex={0} role="region" aria-label={t('nav.outbounds')} className="om-table-wrapper">
        <table className="om-table om-table-stackable">
          <thead>
            <tr className="caption-4">
              <th>{t('outbounds.colNameTag')}</th><th>{t('outbounds.colProto')}</th><th>{t('outbounds.colTargetAddr')}</th><th>{t('outbounds.colLatency')}</th><th className="text-right">{t('common.actions')}</th>
            </tr>
          </thead>
          <tbody>
            {list.map((ob) => (
              <tr key={ob.id} className="hover:bg-hover/40">
                <th>
                  <div className="flex items-center gap-2 min-w-0">
                    {ob.kind === 'direct' ? <ArrowCircleUp size={20} className="text-accent shrink-0" aria-hidden="true"/> :
                      ob.countryCode && <Badge tone={ob.source === 'free' ? 'accent' : ob.source === 'marketplace' ? 'warning' : 'neutral'}>{ob.countryCode === 'EXT' ? ob.region : ob.countryCode}</Badge>}
                    {ob.source === 'custom' ? <button type="button" className="om-click-name" title={t('common.edit')} onClick={() => openEditCustom(ob)}>{ob.name}</button> :
                      <span className="text-sm font-semibold text-ink truncate">{ob.kind === 'direct' ? t('detail.direct') : ob.name}</span>}
                    <span className="font-mono caption-5 text-ink-muted hidden sm:inline">{ob.tag}</span>
                  </div>
                </th>
                <td data-label={t('outbounds.colProto')}><Badge tone="neutral">{ob.kind==='urltest'?t('plus.autoGroup'):ob.kind.toUpperCase()}</Badge></td>
                <td data-label={t('outbounds.colTargetAddr')}><span className="font-mono caption-4 text-ink-secondary">{ob.kind === 'urltest' ? ob.members?.join(' · ') : ob.kind === 'direct' ? t('detail.direct') : ob.server || '—'}</span></td>
                <td data-label={t('outbounds.colLatency')}>
                  <Badge tone={ob.kind === 'block' || (ob.latencyMs == null && ob.status !== 'offline') ? 'neutral' : ob.status === 'online' ? 'success' : ob.status === 'degraded' ? 'warning' : 'danger'} dot>
                    {ob.kind === 'block' ? t('outbounds.kindBlock') : ob.latencyMs == null && ob.status !== 'offline' ? t('ux.unchecked') : ob.latencyMs !== null && ob.latencyMs < 1 ? '<1 ms' : formatLatency(ob.latencyMs, t('common.timeout'))}
                  </Badge>
                </td>
                <td data-label={t('common.actions')} className="text-right">
                  <div className="inline-flex items-center justify-end gap-1">
                    {ob.kind !== 'block' && nodes.length > 0 && (
                      <Button variant="secondary" size="sm" onClick={() => openBind(ob.tag)}><PlugsConnected size={13} aria-hidden="true" />{t('outbounds.bindNodeBtn')}</Button>
                    )}
                    {ob.source === 'custom' && (
                      <>
                        <Button variant="ghost" size="icon" onClick={() => openEditCustom(ob)} aria-label={`${t('common.edit')} ${ob.name}`} title={t('common.edit')}><PencilSimple size={15} aria-hidden="true" /></Button>
                        <Button variant="ghost" size="icon" onClick={() => setDeleteTarget(ob)} aria-label={`${t('common.delete')} ${ob.name}`} title={t('common.delete')} className="text-ink-muted hover:text-danger"><Trash size={15} aria-hidden="true" /></Button>
                      </>
                    )}
                    {ob.source === 'system' && !nodes.length && <span className="caption-5 text-ink-muted">{t('outbounds.systemTag')}</span>}
                  </div>
                </td>
              </tr>
            ))}
            {!list.length && (
              <tr><td colSpan={5}>
                <div className="om-empty">
                  <span className="om-glyph is-violet"><Plug size={26} weight="duotone" /></span>
                  <strong>{t(query||exitView!=='all' ? 'detail.noMatches' : 'review.emptyExit')}</strong>
                  {(query||exitView!=='all') && <Button size="sm" onClick={()=>{setSearch('');setExitView('all')}}>{t('ux.clearFilters')}</Button>}
                </div>
              </td></tr>
            )}
          </tbody>
        </table>
      </div>
    </Card>
  );

  const billingLabel = settings.billingMode === 'bidirectional' ? t('overview.billingBi') : t('overview.billingUni');

  return (
    <PageTabs<OutboundTab>
      ariaLabel={t('nav.outbounds')}
      tabClassName="om-outbound-tabs"
      value={activeTab}
      onChange={setTab}
      items={[
        { id: 'all', label: t('outbounds.tabAll'), count: activeAll.length },
        { id: 'free', label: t('outbounds.tabFree'), count: activeFree.length },
        { id: 'custom', label: t('outbounds.tabCustom'), count: customList.length },
        ...(showMarket ? [{ id: 'paid' as const, label: t('outbounds.tabPaid'), count: provisionedProxies.length }] : []),
      ]}
      actions={<>
        {(activeTab === 'all' || activeTab === 'custom') && (
          <>
            <Button variant="secondary" size="sm" disabled={probing || !activeAll.length} onClick={async () => { setProbing(true); try { await probeAllOutbounds(); } finally { setProbing(false); } }}>
              <ArrowsClockwise size={14} aria-hidden="true" className={cn(probing && 'animate-spin')} />{t('outbounds.probeBtn')}
            </Button>
            <Button variant="primary" size="sm" onClick={openCreateCustom}><Plus size={14} weight="bold" aria-hidden="true" />{t('outbounds.addCustomBtn')}</Button>
          </>
        )}
        {activeTab === 'paid' && <Button variant="secondary" size="sm" onClick={() => setSpecOpen(true)}><WebhooksLogo size={14} aria-hidden="true" />{t('outbounds.apiSpecBtn')}</Button>}
      </>}
    >
      {(activeTab === 'all' || activeTab === 'custom') && <>
        {(list.length>0||search||exitView!=='all')&&<div className="om-sub-filters">
          <ListFilter label={t('detail.searchExit')} value={search} change={setSearch} count={matching.length} total={list.length}/>
          <div className="om-sub-selects"><Select id="exit-view" aria-label={t('outbounds.colLatency')} value={exitView} onValueChange={setExitView} options={[
            {value:'all',label:t('plus.allExits')}, {value:'fastest',label:t('plus.fastest')},
            {value:'abnormal',label:t('plus.abnormal')+' · '+abnormal.length}, {value:'unchecked',label:t('ux.unchecked')+' · '+unchecked.length},
          ]}/></div>
        </div>}
        {renderTable(matching)}
      </>}

      {activeTab === 'free' && (
        <div className="space-y-4">
          {activeFree.length > 0 && (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-muted/35 px-3.5 py-2">
              <div className="flex flex-wrap items-center gap-2">
                <span className="caption-5 text-ink-muted">{t('outbounds.activeExitsBar')}:</span>
                {activeFree.map((f) => <Badge key={f.id} tone="success" dot><span className="font-mono">{f.tag}</span><span className="text-ink-muted">({f.countryCode})</span></Badge>)}
              </div>
              <span className="font-mono caption-5 text-ink-muted">{t('outbounds.freeActiveSummary', { count: activeFree.length, countries: new Set(activeFree.map((i) => i.countryCode)).size })}</span>
            </div>
          )}

          <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
            <Card className="divide-y divide-border overflow-hidden lg:col-span-2">
              <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                <div className="flex flex-wrap items-center gap-3">
                  <Switch checked={warp.enabled} onChange={(v) => updateWarp({ enabled: v })} label="Cloudflare WARP" />
                  <span className="body-5 text-ink">Cloudflare WARP</span>
                  <Badge tone={warp.enabled ? 'success' : 'neutral'} dot>{warp.enabled ? (warp.latencyMs == null ? t('ux.unchecked') : formatLatency(warp.latencyMs, t('common.timeout'))) : t('common.disabled')}</Badge>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone="neutral">{warp.mode === 'masque' ? 'MASQUE' : 'WireGuard'}</Badge>
                  <div role="group" aria-label="WARP stack" className="om-seg-group">
                    {([['ipv4', 'IPv4', false], ['ipv6', 'IPv6', !settings.ipv6Enabled]] as const).map(([id, label, dis]) => (
                      <button key={id} type="button" aria-pressed={warp.endpointStack === id} disabled={dis} onClick={() => { if (warp.endpointStack !== id) void updateWarp({ endpointStack: id }); }} className="om-seg-btn">{label}</button>
                    ))}
                  </div>
                  <Button variant="secondary" size="sm" disabled={!warp.enabled || scanningWarp} onClick={async () => { setScanningWarp(true); await scanWarpEndpoint(); setScanningWarp(false); }}>
                    <Lightning size={14} aria-hidden="true" />{scanningWarp ? t('outbounds.warpScanning') : t('plus.delay')}
                  </Button>
                  {warp.enabled && nodes.length > 0 && <Button variant="primary" size="sm" onClick={() => openBind('free-warp')}><PlugsConnected size={13} aria-hidden="true" />{t('outbounds.bindNodeBtn')}</Button>}
                </div>
              </div>
              {warp.enabled && (
                <div className="grid grid-cols-1 divide-y sm:divide-y-0 sm:divide-x divide-border sm:grid-cols-4 bg-muted/30">
                  {[
                    [t('outbounds.outboundTag'), 'free-warp'],
                    ['Endpoint', warp.endpoint],
                    [t('outbounds.ipv4Exit'), warp.assignedIPv4],
                    [t('outbounds.ipv6Exit'), warp.assignedIPv6],
                  ].map(([k, v]) => (
                    <div key={k} className="px-4 py-2.5"><div className="caption-5 text-ink-muted">{k}</div><div className="font-mono caption-4 text-ink mt-0.5 truncate">{v}</div></div>
                  ))}
                </div>
              )}
            </Card>

            <p className="text-xs text-ink-secondary lg:col-span-2">{t('plus.external')}</p>
            {auxFreeNodes.map((node) => (
              <Card key={node.id} className="divide-y divide-border overflow-hidden">
                <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
                  <div className="flex flex-wrap items-center gap-2.5 min-w-0">
                    <Switch checked={node.enabled} onChange={() => toggleAuxFreeNode(node.id)} label={node.name} />
                    <span className="body-5 text-ink truncate">{node.name}</span>
                    <Badge tone="neutral">{node.protocolLabel}</Badge>
                    <Badge tone={node.enabled ? 'success' : 'neutral'} dot>{node.enabled ? formatLatency(node.latencyMs, t('common.timeout')) : t('outbounds.auxNotEnabled')}</Badge>
                  </div>
                  <div className="flex items-center gap-1.5 empty:hidden">
                    {node.enabled && nodes.length > 0 && <Button variant="secondary" size="sm" onClick={() => openBind(`free-${node.id}`)}><PlugsConnected size={13} aria-hidden="true" />{t('outbounds.bindNodeBtn')}</Button>}
                  </div>
                </div>
                {node.enabled && (
                  <div className="flex flex-wrap items-center justify-between gap-2 bg-muted/40 px-4 py-2 font-mono caption-5">
                    <span className="text-ink-secondary">Tag: <strong className="text-ink">free-{node.id}</strong></span>
                    <span className="text-ink-secondary">{t('outbounds.auxLocalPort')}<strong className="text-success">{node.localSocksAddr}</strong></span>
                  </div>
                )}
              </Card>
            ))}

            <Card className="divide-y divide-border overflow-hidden">
              <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5">
                <div className="flex items-center gap-2 min-w-0"><span className="body-5 text-ink truncate">Proton VPN Free</span><Badge tone="neutral">WG .conf</Badge></div>
                <Button variant="secondary" size="sm" onClick={() => { editor.setError(''); setProtonOpen(true); }}><Plug size={13} aria-hidden="true" />{t('outbounds.importConfig')}</Button>
              </div>
            </Card>
          </div>

          {(vpngate.enabled || vpngate.nodes.length > 0) && <Card className="overflow-hidden">
            <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-4 py-3">
              <div className="flex flex-wrap items-center gap-3">
                {vpngate.enabled && <Switch disabled={!vpngate.enabled} checked={vpngate.enabled} onChange={(v) => updateVpnGate({ enabled: v })} label="VPNGate" />}
                <span className="body-5 text-ink">VPNGate (OpenVPN)</span>
                <span className="text-xs text-ink-muted">{t('plus.vpnMissing')}</span>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                {vpngate.fetched && (
                  <div className="flex flex-wrap items-center gap-1">
                    {vgCodes.map((c) => (
                      <button key={c} type="button" onClick={() => setVgCountry(c)} className={cn('rounded border px-2 py-0.5 font-mono caption-5', vgCountry === c ? 'border-accent bg-accent-soft text-accent' : 'border-border bg-surface text-ink-secondary')}>{c}</button>
                    ))}
                  </div>
                )}
              </div>
            </div>
            {vpngate.nodes.length > 0 && (
              <div tabIndex={0} role="region" aria-label="VPNGate" className="om-table-wrapper">
                <table className="om-table om-table-stackable">
                  <thead>
                    <tr className="caption-4">
                      <th>{t('outbounds.vgColCountry')}</th><th>{t('outbounds.vgColProto')}</th><th>{t('outbounds.vgColPerf')}</th><th>{t('outbounds.vgColBridge')}</th><th className="text-right">{t('outbounds.vgColToggle')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {vpngate.nodes.filter((n) => vgCountry === 'ALL' || n.countryCode === vgCountry).map((n) => (
                      <tr key={n.id} className="hover:bg-hover/40">
                        <th>
                          <div className="flex items-center gap-2">
                            <Badge tone="neutral">{n.countryCode}</Badge>
                            <span className="body-5 text-ink">{n.country}</span>
                            <span className="font-mono caption-5 text-ink-muted hidden sm:inline">{n.hostname}</span>
                          </div>
                        </th>
                        <td data-label={t('outbounds.vgColProto')}><span className="font-mono caption-5 text-ink-secondary">{n.protocol} · {n.ip}:{n.port}</span></td>
                        <td data-label={t('outbounds.vgColPerf')}><span className="font-mono tabular-nums caption-4 text-ink">{n.pingMs} ms · {n.speedMbps} Mbps</span></td>
                        <td data-label={t('outbounds.vgColBridge')}>
                          {n.active && n.bridgePort ? <span className="font-mono caption-5 text-success">127.0.0.1:{n.bridgePort}</span> : <span className="caption-5 text-ink-muted">—</span>}
                        </td>
                        <td data-label={t('outbounds.vgColToggle')} className="text-right">
                          <div className="inline-flex items-center gap-2">
                            {n.active && nodes.length > 0 && (
                              <Button variant="ghost" size="sm" onClick={() => openBind(`vpngate-${n.countryCode.toLowerCase()}-${n.id.slice(-1)}`)}>
                                <PlugsConnected size={13} aria-hidden="true" />{t('outbounds.bindNodeBtn')}
                              </Button>
                            )}
                            <Switch checked={n.active} disabled={togglingVgId === n.id} onChange={async () => { setTogglingVgId(n.id); try { await toggleVpnGateNode(n.id); } finally { setTogglingVgId(null); } }} label={`VPNGate ${n.country}`} />
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>}
        </div>
      )}


      {activeTab === 'paid' && showMarket && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div role="tablist" aria-label={t('outbounds.tabPaid')} className="om-seg-group">
              {([['market', t('outbounds.paidMarket'), offers.length], ['owned', t('outbounds.paidOwned'), provisionedProxies.length], ['monitor', t('outbounds.paidMonitor'), webhookEvents.length]] as const).map(([id, label, count]) => (
                <button key={id} type="button" role="tab" aria-selected={paidTab === id} onClick={() => setPaidTab(id)} className="om-seg-btn">
                  <span>{label}</span><span className="font-mono text-[11px] text-ink-muted">{count}</span>
                </button>
              ))}
            </div>
            {paidTab === 'market' && (
              <div role="group" aria-label="Filter IP" className="om-seg-group">
                {([['all', t('common.all')], ['isp', t('outbounds.ipIsp')], ['static_residential', t('outbounds.ipStatic')], ['rotating_residential', t('outbounds.ipRotating')]] as const).map(([id, label]) => (
                  <button key={id} type="button" aria-pressed={ipFilter === id} onClick={() => setIpFilter(id)} className="om-seg-btn">{label}</button>
                ))}
              </div>
            )}
          </div>

          {paidTab === 'market' && (
            <Card className="overflow-hidden">
              <div tabIndex={0} role="region" aria-label={t('outbounds.paidMarket')} className="om-table-wrapper">
                <table className="om-table om-table-stackable">
                  <thead>
                    <tr className="caption-4">
                      <th>{t('outbounds.colRegionProvider')}</th><th>{t('outbounds.colTypeAsn')}</th><th>{t('outbounds.colProto')}</th><th>{t('outbounds.colPurity')}</th><th>{t('outbounds.colPrice')}</th><th className="text-right">{t('common.actions')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filteredOffers.length === 0 && <tr><td colSpan={6}>{t('outbounds.noProviderOffers')}</td></tr>}
                    {filteredOffers.map((o) => (
                      <tr key={o.skuId} className="hover:bg-hover/40">
                        <th>
                          <div className="flex items-center gap-2">
                            <Badge tone="neutral">{o.countryCode}</Badge>
                            <span className="body-5 text-ink whitespace-nowrap">{o.country} · {o.city}</span>
                            <span className="caption-5 text-ink-muted">{o.providerName}</span>
                          </div>
                        </th>
                        <td data-label={t('outbounds.colTypeAsn')}>
                          <div className="flex items-center gap-1.5">
                            <Badge tone="accent">{o.ipType === 'isp' ? t('outbounds.ipIsp') : o.ipType === 'static_residential' ? t('outbounds.ipStatic') : t('outbounds.ipRotating')}</Badge>
                            <span className="font-mono caption-5 text-ink-muted">{o.asnLabel}</span>
                          </div>
                        </td>
                        <td data-label={t('outbounds.colProto')}><span className="font-mono caption-5 text-ink-secondary uppercase">{o.protocols.join(' / ')}</span></td>
                        <td data-label={t('outbounds.colPurity')}><Badge tone="success">{o.purityScore}</Badge></td>
                        <td data-label={t('outbounds.colPrice')}>
                          <span className="font-mono tabular-nums body-5 text-ink">{formatUsd(o.priceUsd)}</span>
                          <span className="caption-5 text-ink-muted ml-1">{o.unitLabel.replace(/^\$[0-9.]+\s*/, '')}</span>
                        </td>
                        <td data-label={t('common.actions')} className="text-right">
                          <Button variant="primary" size="sm" onClick={() => { setPurchaseError(false); setSelectedOffer(o); setOrderBindNodeId('none'); }}><ShoppingCartSimple size={14} aria-hidden="true" />{t('outbounds.buyBtn')}</Button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Card>
          )}

          {paidTab === 'owned' && (
            <Card className="overflow-hidden">
              <div className="flex justify-end px-4 py-2">
                <Button variant="ghost" size="sm" onClick={() => void refreshBootstrap()}>{t('common.refresh')}</Button>
              </div>
              {providerOrders.filter((order) => order.status === 'pending').map((order) => (
                <div key={order.id} className="flex flex-wrap items-center gap-3 border-t border-border px-4 py-3">
                  <span className="font-mono caption-4">{order.id}</span>
                  <span className="caption-4">{order.offer.providerName} · {order.offer.city}</span>
                  <Badge tone="warning">{t('outbounds.awaitPayment')}</Badge>
                  <a className="ml-auto text-brand underline" href={order.checkoutUrl} target="_blank" rel="noopener noreferrer">{t('outbounds.openCheckout')}</a>
                </div>
              ))}
              <div tabIndex={0} role="region" aria-label={t('outbounds.paidOwned')} className="om-table-wrapper">
                <table className="om-table om-table-stackable">
                  <thead>
                    <tr className="caption-4">
                      <th>{t('outbounds.colRegionExitIp')}</th><th>{t('outbounds.outboundTag')}</th><th>{t('outbounds.colUsedTraffic')} ({billingLabel})</th><th>{t('outbounds.colExpires')}</th><th className="text-right">{t('common.actions')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {provisionedProxies.map((p) => (
                      <tr key={p.id} className="hover:bg-hover/40">
                        <th>
                          <div className="flex items-center gap-2">
                            <Badge tone="neutral">{p.countryCode}</Badge>
                            <span className="body-5 text-ink">{p.country} · {p.city}</span>
                            <span className="font-mono caption-5 text-ink-secondary">{p.exitIp}</span>
                            {p.status !== 'active' && <Badge tone="neutral">{t('common.disabled')}</Badge>}
                          </div>
                        </th>
                        <td data-label={t('outbounds.outboundTag')}><span className="font-mono caption-4 text-ink">{p.outboundTag}</span></td>
                        <td data-label={t('outbounds.colUsedTraffic')}><span className="font-mono tabular-nums caption-4 text-ink">{formatGB(scaleTrafficGB(p.usedGB))}{p.quotaGB > 0 ? ` / ${formatGB(p.quotaGB)}` : ''}</span></td>
                        <td data-label={t('outbounds.colExpires')}><span className="font-mono tabular-nums caption-4 text-ink-secondary">{p.expiresAt}</span></td>
                        <td data-label={t('common.actions')} className="text-right">
                          <div className="inline-flex items-center gap-1.5">
                            <Button variant="secondary" size="sm" disabled={proxyBusy || p.status !== 'active'} onClick={() => setProxyAction({ id: p.id, name: p.outboundTag || p.exitIp, renew: false })}>{t('outbounds.rotateIpBtn')}</Button>
                            <Button variant="primary" size="sm" disabled={proxyBusy || p.status !== 'active'} onClick={() => setProxyAction({ id: p.id, name: p.outboundTag || p.exitIp, renew: true })}>{t('outbounds.renewBtn')}</Button>
                          </div>
                        </td>
                      </tr>
                    ))}
                    {!provisionedProxies.length && <tr><td colSpan={5} className="py-10 text-center caption-2 text-ink-muted">{t('outbounds.paidEmpty')}</td></tr>}
                  </tbody>
                </table>
              </div>
            </Card>
          )}

          {paidTab === 'monitor' && (
            <div className="space-y-3">
              <Card className="grid grid-cols-3 divide-x divide-border overflow-hidden">
                <div className="p-3.5"><div className="caption-5 text-ink-muted">{t('outbounds.gmvLabel')}</div><div className="mt-0.5 font-mono tabular-nums body-4 text-ink">{formatUsd(totalGross)}</div></div>
                <div className="p-3.5"><div className="caption-5 text-ink-muted">{t('outbounds.commissionLabel')}</div><div className="mt-0.5 font-mono tabular-nums body-4 text-success">+{formatUsd(totalComm)}</div></div>
                <div className="p-3.5"><div className="caption-5 text-ink-muted">{t('outbounds.hmacLabel')}</div><div className="mt-0.5 font-mono tabular-nums body-4 text-ink">100.0%</div></div>
              </Card>
              <Card className="overflow-hidden">
                <div tabIndex={0} role="region" aria-label={t('outbounds.paidMonitor')} className="om-table-wrapper">
                  <table className="om-table om-table-stackable">
                    <thead>
                      <tr className="caption-4"><th>{t('outbounds.colEvent')}</th><th>{t('outbounds.colOrder')}</th><th>{t('outbounds.colGross')}</th><th>{t('outbounds.colCommission')}</th><th>{t('outbounds.colTime')}</th></tr>
                    </thead>
                    <tbody>
                      {webhookEvents.map((ev) => (
                        <tr key={ev.id} className="hover:bg-hover/40">
                          <th><Badge tone={ev.event === 'order.paid' ? 'success' : 'accent'}>{ev.event}</Badge></th>
                          <td data-label={t('outbounds.colOrder')}><span className="body-5 text-ink">{ev.providerName}</span><span className="font-mono caption-5 text-ink-muted ml-2">{ev.orderId}</span></td>
                          <td data-label={t('outbounds.colGross')}><span className="font-mono tabular-nums caption-4 text-ink">{formatUsd(settlementAmount(ev.grossAmountUsd, ev.event))}</span></td>
                          <td data-label={t('outbounds.colCommission')}><span className="font-mono tabular-nums caption-4 text-success">{formatUsd(settlementAmount(ev.commissionUsd, ev.event))} ({Math.round(ev.commissionRate * 100)}%)</span></td>
                          <td data-label={t('outbounds.colTime')}><span className="font-mono caption-5 text-ink-muted">{ev.occurredAt}</span></td>
                        </tr>
                      ))}
                      {!webhookEvents.length && <tr><td colSpan={5} className="py-10 text-center caption-2 text-ink-muted">{t('outbounds.webhookEmpty')}</td></tr>}
                    </tbody>
                  </table>
                </div>
              </Card>
            </div>
          )}
        </div>
      )}

      <NativeModal open={Boolean(bindTag)} dismissible={!editor.saving} onClose={() => setBindTag(null)} title={bindTag ? t('outbounds.bindNodeTitle', { tag: bindTag }) : ''} size="sm" footer={<> {editor.error && <p role="alert" className="mr-auto min-w-0 break-words text-sm text-danger">{editor.error}</p>}<Button disabled={editor.saving} variant="secondary" onClick={() => setBindTag(null)}>{t('common.cancel')}</Button><Button disabled={editor.saving || !bindIds.length} variant="primary" type="submit" form="bind-ob-node-form">{t('common.save')}</Button></>}>
        <form id="bind-ob-node-form" onSubmit={confirmBind} className="space-y-3">
          <div className="flex items-center justify-between text-sm">
            {t('subs.pickNodes', { selected: bindIds.length, total: nodes.length })}
            <button type="button" className="text-accent" onClick={() => setBindIds(bindIds.length === nodes.length ? [] : nodes.map((n) => n.id))}>{bindIds.length === nodes.length ? t('subs.clearAll') : t('subs.selectAll')}</button>
          </div>
          <div className="max-h-72 divide-y divide-border overflow-y-auto">
            {nodes.map((n) => <label key={n.id} className="flex cursor-pointer items-center gap-2 py-3 text-sm">
              <input type="checkbox" checked={bindIds.includes(n.id)} onChange={() => setBindIds((ids) => ids.includes(n.id) ? ids.filter((id) => id !== n.id) : [...ids, n.id])} />
              <span className="truncate">{n.remark} :{n.port}</span><span className="ml-auto truncate text-ink-secondary">{n.outboundTag}</span>
            </label>)}
          </div>
        </form>
      </NativeModal>

      <ConfirmDialog open={!!proxyAction} onClose={() => setProxyAction(null)} onConfirm={() => void applyProxyAction()}
        title={t(proxyAction?.renew ? 'outbounds.renewBtn' : 'outbounds.rotateIpBtn')}
        description={t(proxyAction?.renew ? 'review.proxyRenew' : 'review.proxyRotate', { name: proxyAction?.name || '' })}
        cancelLabel={t('common.cancel')} confirmLabel={t(proxyAction?.renew ? 'outbounds.renewBtn' : 'outbounds.rotateIpBtn')} />
      <NativeModal open={Boolean(selectedOffer)} dismissible={!ordering} onClose={() => setSelectedOffer(null)} title={selectedOffer ? t('outbounds.orderTitle', { country: selectedOffer.country, city: selectedOffer.city }) : ''} size="sm" footer={
        <>
          {purchaseError && <p className="text-sm text-danger mr-auto" role="alert">{t('review.noOrder')}</p>}
          <Button variant="secondary" disabled={ordering} onClick={() => setSelectedOffer(null)}>{t('common.cancel')}</Button>
          <Button variant="primary" disabled={ordering} onClick={async () => {
            if (!selectedOffer || ordering) return;
            setPurchaseError(false);
            setOrdering(true);
            try {
              if (await purchaseResidentialOffer(selectedOffer, orderBindNodeId)) {
                setSelectedOffer(null);
                setPaidTab('owned');
              } else setPurchaseError(true);
            } finally { setOrdering(false); }
          }}>{t('outbounds.orderConfirm')}</Button>
        </>
      }>
        {selectedOffer && (
          <div className="space-y-3">
            <div className="divide-y divide-border rounded-xl border border-border bg-muted/40 caption-2">
              <div className="flex justify-between px-3 py-2"><span className="text-ink-secondary">{t('outbounds.vendor')}</span><span className="text-ink">{selectedOffer.providerName}</span></div>
              <div className="flex justify-between px-3 py-2"><span className="text-ink-secondary">{t('outbounds.payDirect')}</span><span className="font-mono text-ink">{formatUsd(selectedOffer.priceUsd)} {selectedOffer.unitLabel.replace(/^\$[0-9.]+\s*/, '')}</span></div>
            </div>
            <Field id="bind-node-sel" label={t('outbounds.bindNodeOpt')}>
              <Select
                id="bind-node-sel"
                value={orderBindNodeId}
                onValueChange={setOrderBindNodeId}
                options={[
                  { value: 'none', label: t('outbounds.registerOnly') },
                  ...nodes.map((n) => ({ value: n.id, label: n.remark + ' (:' + n.port + ')' })),
                ]}
              />
            </Field>
          </div>
        )}
      </NativeModal>

      <NativeModal open={customOpen} dismissible={!editor.saving} onClose={() => setCustomOpen(false)} title={editingId ? t('outbounds.editCustomTitle') : t('outbounds.addCustomTitle')} size="md" footer={<> {editor.error && <p role="alert" className="mr-auto min-w-0 break-words text-sm text-danger">{editor.error}</p>}<Button disabled={editor.saving} variant="secondary" onClick={() => setCustomOpen(false)}>{t('common.cancel')}</Button><Button disabled={editor.saving} variant="primary" type="submit" form="add-custom-ob-form">{t('common.save')}</Button></>}>
        {customOpen && <form id="add-custom-ob-form" onChange={() => editor.setError('')} onSubmit={saveCustom} className="space-y-3">
          {!editingId && (
            <div className="rounded-xl border border-border bg-muted/40 p-2.5 space-y-1.5">
              <div className="flex flex-wrap items-center justify-between gap-2"><label htmlFor="co-uri" className="block caption-5 text-ink-secondary">{t('outbounds.pasteUriLabel')}</label><button type="button" className="text-xs text-accent font-medium" onClick={()=>{setCustomOpen(false);setImportOpen(true)}}>{t('outbounds.importSubBtn')} ↗</button></div>
              <div className="flex gap-1.5">
                <input id="co-uri" type="text" placeholder="socks5://user:pass@1.2.3.4:1080#US-Exit" value={uriInput} onChange={(e) => setUriInput(e.target.value)} onPaste={(e) => { e.preventDefault(); parseUri(e.clipboardData.getData('text')); }} className="om-input font-mono text-xs" />
                <Button variant="secondary" size="sm" disabled={!uriInput.trim()} onClick={() => parseUri(uriInput)}><MagicWand size={14} aria-hidden="true" />{t('outbounds.pasteUriBtn')}</Button>
              </div>
            </div>
          )}
          <div className="grid grid-cols-2 gap-3">
            <Field id="co-name" label={t('outbounds.nameLabel')}>
              <input id="co-name" type="text" required autoFocus value={cName} onChange={(e) => setCName(e.target.value)} data-error="co-name-err" className="om-input" />
              <div id="co-name-err" className="om-field-error"><WarningCircle size={13} aria-hidden="true" />{t('outbounds.nameErr')}</div>
            </Field>
            <Field id="co-kind" label={t('outbounds.colProto')}>
              <Select
                id="co-kind"
                value={cKind}
                onValueChange={(value) => {
                  editor.setError('');
                  setCKind(value as OutboundKind);
                  setCUser('');
                  setCPass('');
                  setCUuid('');
                  setCSni('');
                  setCPriv('');
                  setCPub('');
                }}
                options={[
                  { value: 'socks5', label: 'SOCKS5' },
                  { value: 'http', label: 'HTTP' },
                  { value: 'vless', label: 'VLESS' },
                  { value: 'trojan', label: 'Trojan' },
                  { value: 'hysteria2', label: 'Hysteria2' },
                  { value: 'wireguard', label: 'WireGuard' },
                  { value: 'urltest', label: t('plus.autoGroup') },
                ]}
              />
            </Field>
            {cKind==='urltest' ? <div className="col-span-2 space-y-2">
              <p className="caption-4 text-ink-secondary">{t('plus.groupHelp')}</p>
              {outbounds.filter(o=>!['urltest','block','direct'].includes(o.kind)&&o.id!==editingId).map(o=><label key={o.id} className="flex items-center gap-2 bg-muted rounded-lg p-3 cursor-pointer text-sm break-all"><input type="checkbox" checked={members.includes(o.tag)} onChange={e=>setMembers(e.target.checked?[...members,o.tag]:members.filter(tag=>tag!==o.tag))}/>{o.name} <span className="text-xs text-ink-muted">{o.tag}</span></label>)}
            </div> : <Field id="co-srv" className="col-span-2" label={t('outbounds.addrPortLabel')}><input id="co-srv" type="text" required placeholder={t('outbounds.addrPortPlaceholder')} value={cServer} onChange={(e) => setCServer(e.target.value)} className="om-input font-mono text-xs" /></Field>}
          </div>
          <CollapsiblePanel title={t('ux.advanced')} summaryMeta={cTag || t('outbounds.autoGen')}>
            <div className="grid gap-3 sm:grid-cols-2">
            <Field id="co-tag" label="Tag"><input id="co-tag" readOnly={Boolean(editingId)} type="text" placeholder={t('outbounds.autoGen')} value={cTag} onChange={(e) => setCTag(e.target.value)} className="om-input font-mono" /></Field>
            <Field id="co-reg" label={t('outbounds.regionLabel')}><input id="co-reg" type="text" value={cRegion} onChange={(e) => setCRegion(e.target.value)} className="om-input" /></Field>
            {cKind!=='urltest' && <Field id="co-detour" label={t('outbounds.detourLabel')}>
              <Select
                id="co-detour"
                value={cDetour}
                onValueChange={setCDetour}
                className="font-mono text-xs"
                options={[
                  { value: 'direct', label: t('outbounds.detourDirect') },
                  ...outbounds
                    .filter((o) => o.kind !== 'direct' && o.kind !== 'block' && o.kind!=='urltest' && o.id !== editingId)
                    .map((o) => ({ value: o.tag, label: o.tag })),
                ]}
              />
            </Field>}
            </div>
          </CollapsiblePanel>
          {cKind!=='urltest'&&<CollapsiblePanel key={cKind} title={['socks5','http'].includes(cKind) ? t('outbounds.credOptional') : t('ui.account')} summaryMeta={cUser || cUuid || cSni || t('common.none')} defaultOpen={Boolean(cUser || cPass || cUuid || cSni || cPriv || !['socks5','http'].includes(cKind))}>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              {['socks5','http'].includes(cKind) && <input type="text" placeholder={t('nodes.username')} aria-label={t('nodes.username')} value={cUser} onChange={(e) => setCUser(e.target.value)} className="om-input font-mono text-xs" />}
              {!['wireguard','vless'].includes(cKind) && <input type="password" placeholder={t('nodes.password')} aria-label={t('nodes.password')} value={cPass} onChange={(e) => setCPass(e.target.value)} className="om-input font-mono text-xs" />}
              {cKind === 'vless' && <input type="text" placeholder="UUID (VLESS)" aria-label="UUID" value={cUuid} onChange={(e) => setCUuid(e.target.value)} className="om-input font-mono text-xs" />}
              {!['wireguard','socks5'].includes(cKind) && <input type="text" placeholder="TLS SNI" aria-label="SNI" value={cSni} onChange={(e) => setCSni(e.target.value)} className="om-input font-mono text-xs" />}
              {cKind === 'wireguard' && (
                <>
                  <input type="password" placeholder="PrivateKey" aria-label="PrivateKey" value={cPriv} onChange={(e) => setCPriv(e.target.value)} className="om-input font-mono text-xs" />
                  <input type="text" placeholder="Peer PublicKey" aria-label="PublicKey" value={cPub} onChange={(e) => setCPub(e.target.value)} className="om-input font-mono text-xs" />
                </>
              )}
            </div>
          </CollapsiblePanel>}
        </form>}
      </NativeModal>
      {importOpen && <ImportOutbounds onClose={() => { setImportOpen(false); setCustomOpen(true); }} onImported={() => { setImportOpen(false); setSearch(''); setExitView('all'); }} />}

      <NativeModal open={protonOpen} dismissible={!editor.saving} onClose={() => setProtonOpen(false)} title={t('outbounds.protonTitle')} size="sm" footer={<> {editor.error && <p role="alert" className="mr-auto min-w-0 break-words text-sm text-danger">{editor.error}</p>}<Button disabled={editor.saving} variant="secondary" onClick={() => setProtonOpen(false)}>{t('common.cancel')}</Button><Button disabled={editor.saving} variant="primary" type="submit" form="p-imp-form">{t('common.import')}</Button></>}>
        <form id="p-imp-form" onSubmit={(e) => {
          e.preventDefault();
          if (!protonConf.trim()) return;
          const ep = protonConf.match(/Endpoint\s*=\s*([^\s]+)/i)?.[1];
          const pk = protonConf.match(/PrivateKey\s*=\s*([^\s]+)/i)?.[1], pub = protonConf.match(/PublicKey\s*=\s*([^\s]+)/i)?.[1];
          const localAddresses = protonConf.match(/^\s*Address\s*=\s*([^\r\n]+)/im)?.[1].split(',').map((address) => address.trim()).filter(Boolean);
          if (!ep || !pk || !pub || ![pk, pub].every((key) => /^[a-zA-Z0-9+/]{43}=$/.test(key))) { editor.setError(t('ux.invalidWG')); return; }
          void editor.submit(() => saveOutbound(null, { tag: 'proton-' + randomHex(4), name: 'Proton Free (WG)', kind: 'wireguard', server: ep, region: 'EXT', countryCode: 'EXT', latencyMs: null, status: 'online', source: 'custom', credentials: { privateKey: pk, publicKey: pub, localAddresses } }),
            () => { setProtonConf(''); setProtonOpen(false); setTab('all'); });
        }}>
          <textarea required rows={6} value={protonConf} onChange={(e) => setProtonConf(e.target.value)} placeholder={'[Interface]\nPrivateKey = ...'} className="om-input font-mono text-xs" />
        </form>
      </NativeModal>

      <NativeModal open={specOpen} onClose={() => setSpecOpen(false)} title={`${SHORT_NAME} Provider OpenAPI`} size="md" footer={
        <>
          <Button variant="secondary" onClick={async () => {
            const ok = await copyText(SPEC_LINES.join('\n'));
            if (ok) { setCopiedSpec(true); window.setTimeout(() => setCopiedSpec(false), 1500); }
            else pushToast({ tone: 'danger', title: t('common.copyFailed') });
          }}>
            {copiedSpec ? <Check size={14} aria-hidden="true" /> : <Copy size={14} aria-hidden="true" />}
            {copiedSpec ? t('common.copied') : t('common.copy')}
          </Button>
          <Button variant="primary" onClick={() => setSpecOpen(false)}>{t('common.close')}</Button>
        </>
      }>
        <div className="space-y-1.5 rounded-xl border border-border bg-muted p-3 font-mono text-xs">
          {SPEC_LINES.map((l) => <div key={l}>{l}</div>)}
        </div>
      </NativeModal>

      <ConfirmDialog open={Boolean(deleteTarget)} onClose={() => setDeleteTarget(null)} onConfirm={() => deleteTarget && deleteOutbound(deleteTarget.id)} title={t('outbounds.deleteTitle')} description={t('outbounds.deleteDesc', { name: deleteTarget?.name ?? '' }) + (impacted.length ? ' · ' + t('plus.impact') + ' (' + impacted.length + ') ' + impacted.slice(0,5).join('、') + (impacted.length>5?'…':'') : '')} cancelLabel={t('common.cancel')} confirmLabel={t('common.confirmDelete')} />
    </PageTabs>
  );
}
