import { CardSelection } from '@/components/ui/CardSelection';
import { ActionMenu } from '@/components/ui/ActionMenu';
import { Select } from '@/components/ui/Select';
import { NodeCycle } from '@/components/ui/NodeCycle';
import { cycleDraft, evaluateCycle } from '@/lib/cyclePolicy';
import { panelDay } from '@/lib/calendar';
import { PageTabs } from '@/components/layout/PageTabs';
import { usePageTab } from '@/lib/usePageTab';
import { useEditorSave } from '@/lib/useEditorSave';
import { usePageAction } from '@/lib/usePageAction';
import { ApiError } from '@/lib/apiClient';
import React, { useEffect, useMemo, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { ShareDialog } from '@/components/ui/ShareDialog';
import {
  ArrowsClockwise, Copy, CopySimple, DiceFive,
  MagnifyingGlass, PencilSimple, PlugsConnected, Plus, QrCode, ShieldWarning, Trash, WarningCircle,
} from '@phosphor-icons/react';
import { usePanel, type SaveNodePayload } from '@/context/PanelContext';
import { BUILTIN_SNI_DOMAINS } from '@/data/mockData';
import {
  Badge, Button, Card, CollapsiblePanel, ConfirmDialog, Field, NativeModal, Switch,
} from '@/components/ui/primitives';
import { cn, copyText, formatGB, randomBase64Key, randomHex, randomUUID } from '@/lib/utils';
import type { CycleResetPolicy, IpStackMode, NodeCredentials, ProxyNode, ProxyProtocol } from '@/types/panel';

type NodeTab = 'all' | ProxyProtocol;

const PROTOCOLS: { value: ProxyProtocol; label: string; short: string }[] = [
  { value: 'vless-reality', label: 'VLESS REALITY', short: 'VLESS' },
  { value: 'hysteria2', label: 'Hysteria2', short: 'HY2' },
  { value: 'trojan', label: 'Trojan', short: 'Trojan' },
  { value: 'vmess', label: 'VMess', short: 'VMess' },
  { value: 'shadowsocks-2022', label: 'Shadowsocks 2022', short: 'SS2022' },
  { value: 'socks5', label: 'SOCKS5', short: 'SOCKS5' },
  { value: 'http', label: 'HTTP', short: 'HTTP' },
];

const DEFAULT_CYCLE: CycleResetPolicy = { enabled: false, intervalDays: 7, resetTrafficOnCycle: true, maxCycles: 4, currentCycle: 1, nextResetAt: null };

function defaultCreds(protocol: ProxyProtocol): NodeCredentials {
  const sni = BUILTIN_SNI_DOMAINS[Math.floor(Math.random() * BUILTIN_SNI_DOMAINS.length)];
  if (protocol === 'vless-reality') return { uuid: randomUUID(), sni, publicKey: '', privateKey: '', shortId: randomHex(4), fingerprint: 'chrome', transport: 'TCP · Vision' };
  if (protocol === 'hysteria2' || protocol === 'trojan') return { password: `om_${randomHex(6)}`, sni, transport: protocol === 'hysteria2' ? 'UDP · QUIC' : 'TCP · TLS 1.3' };
  if (protocol === 'vmess') return { uuid: randomUUID(), sni, transport: 'WS · TLS' };
  if (protocol === 'shadowsocks-2022') return { password: randomBase64Key(16, false), transport: '2022-blake3-aes-128-gcm' };
  return { authEnabled: true, username: `om_${randomHex(3)}`, password: `P${randomHex(5)}`, transport: protocol === 'socks5' ? 'TCP + UDP' : 'HTTP / CONNECT' };
}

export function NodesPage() {
  const {
    nodes, subscriptions, selectableOutbounds, certificates, rules, settings, billedTraffic,
    saveNode, changeNodes, cloneNode, resetNodeTraffic, deleteNode, nodeShareUri: buildUri, onErr,
    resetNodeCredentials, pickRandomFreePort, pushToast, t,
  } = usePanel();

  const editor = useEditorSave();
  const [batchSaving, setBatchSaving] = useState(false);
  const [searchParams, setSearchParams] = useSearchParams();
  const [tab, setTab] = usePageTab<NodeTab>(['all', ...PROTOCOLS.map((p) => p.value)]);
  const search = searchParams.get('q') ?? '';
  const [obFilter, setObFilter] = useState('all');
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [batchOb, setBatchOb] = useState('direct');
  const [batchOpen, setBatchOpen] = useState(false);
  const [batchAction, setBatchAction] = useState<'enable' | 'disable' | 'outbound' | 'copy'>('enable');
  const [batchError, setBatchError] = useState('');

  const [editorOpen, setEditorOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [qrNodeId, setQrNodeId] = useState<string | null>(null);
  const [manualCopy, setManualCopy] = useState(false);
  const [trafficTarget, setTrafficTarget] = useState<ProxyNode | null>(null);
  const [resetTarget, setResetTarget] = useState<ProxyNode | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<ProxyNode | null>(null);
  const [alsoPort, setAlsoPort] = useState(false);
  const [alsoSni, setAlsoSni] = useState(false);

  const [protocol, setProtocol] = useState<ProxyProtocol>('vless-reality');
  const [ipStack, setIpStack] = useState<IpStackMode>('dual');
  const [remark, setRemark] = useState('');
  const [port, setPort] = useState('34821');
  const [creds, setCreds] = useState<NodeCredentials>(() => defaultCreds('vless-reality'));
  const [quotaGB, setQuotaGB] = useState('0');
  const [speedMbps, setSpeedMbps] = useState('0');
  const [maxIps, setMaxIps] = useState('0');
  const [cycleInput, setCycleInput] = useState(() => cycleDraft(DEFAULT_CYCLE));
  const previousCycle = editingId ? nodes.find(n => n.id === editingId)?.cyclePolicy : undefined;
  const cycleResult = evaluateCycle(cycleInput, quotaGB, previousCycle, panelDay(settings.timezone));
  const cycle = cycleResult.policy;
  const [outboundTag, setOutboundTag] = useState('direct');
  const [ruleIds, setRuleIds] = useState<string[]>([]);

  useEffect(() => {
    setSelectedIds([]);
    setBatchOpen(false);
  }, [tab, obFilter, search]);

  const setSearchSync = (val: string) => {
    const next = new URLSearchParams(searchParams);
    if (val.trim()) next.set('q', val); else next.delete('q');
    setSearchParams(next, { replace: true });
  };

  const byLine=useMemo(()=>{
    const result=new Map<string,string[]>();
    for(const s of subscriptions)for(const id of s.nodeIds){
      const existing=result.get(id);
      if(existing)existing.push(s.name);else result.set(id,[s.name]);
    }
    return result;
  },[subscriptions]);
  const affected=deleteTarget?byLine.get(deleteTarget.id)||[]:[];
  const nodeRules = useMemo(() => rules.filter((r) => r.tier === 'node'), [rules]);
  const qrNode = useMemo(() => nodes.find((n) => n.id === qrNodeId) ?? null, [nodes, qrNodeId]);
  const portNum = Number(port);
  const portConflict = useMemo(() => (Number.isFinite(portNum) && portNum > 0 ? nodes.find((n) => n.port === portNum && n.id !== editingId) ?? null : null), [nodes, portNum, editingId]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return nodes.filter((n) => {
      if (tab !== 'all' && n.protocol !== tab) return false;
      if (obFilter !== 'all' && n.outboundTag !== obFilter) return false;
      return !q || n.remark.toLowerCase().includes(q) || n.tag.toLowerCase().includes(q) || String(n.port).includes(q) || n.outboundTag.toLowerCase().includes(q);
    });
  }, [nodes, tab, obFilter, search]);

  const openCreate = () => {
    const initialProtocol = tab === 'all' ? 'vless-reality' : tab;
    setEditingId(null); setProtocol(initialProtocol); setIpStack(settings.ipv6Enabled ? settings.defaultListenMode : 'v4');
    setRemark(''); setPort(String(pickRandomFreePort())); setCreds(defaultCreds(initialProtocol));
    setQuotaGB('0'); setSpeedMbps('0'); setMaxIps('0'); setCycleInput(cycleDraft(DEFAULT_CYCLE)); setOutboundTag('direct'); setRuleIds([]);
    editor.setError(''); setEditorOpen(true);
  };

  const openEdit = (n: ProxyNode) => {
    setEditingId(n.id); setProtocol(n.protocol); setIpStack(n.ipStack); setRemark(n.remark); setPort(String(n.port));
    setCreds({ ...n.credentials }); setQuotaGB(String(n.quotaPerCycleGB)); setSpeedMbps(String(n.speedLimitMbps));
    setMaxIps(String(n.maxConcurrentIps)); setCycleInput(cycleDraft(n.cyclePolicy)); setOutboundTag(n.outboundTag);
    setRuleIds(rules.filter((r) => r.tier === 'node' && r.targetIds.includes(n.id)).map((r) => r.id));
    editor.setError(''); setEditorOpen(true);
  };

  const switchProto = (next: ProxyProtocol) => {
    setProtocol(next);
    const original = nodes.find((n) => n.id === editingId && n.protocol === next);
    setCreds(original ? { ...original.credentials } : defaultCreds(next));
  };

  const handleSave = (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (portConflict || !cycleResult.valid) return;
    if (!e.currentTarget.checkValidity()) { e.currentTarget.reportValidity(); return; }
    const payload: SaveNodePayload = {
      remark: remark.trim(), protocol, ipStack, port: Number(port),
      quotaPerCycleGB: Math.max(0, Number(quotaGB) || 0), speedLimitMbps: protocol === 'hysteria2' ? Math.max(0, Number(speedMbps) || 0) : 0,
      maxConcurrentIps: Math.max(0, Number(maxIps) || 0), cyclePolicy: cycle.enabled ? cycle : { ...(previousCycle ?? DEFAULT_CYCLE), enabled: false, nextResetAt: null }, outboundTag: outboundTag || 'direct',
      ruleIds, credentials: creds,
    };
    void editor.submit(() => saveNode(editingId, payload), () => setEditorOpen(false), (saved) => {
      if (tab !== 'all' && saved.protocol !== tab) setTab(saved.protocol);
      if (!editingId) openQr(saved);
      else pushToast({ tone: 'success', title: t('common.save'), detail: saved.remark });
    });
  };

  const openQr = (n: ProxyNode, manual = false) => { setManualCopy(manual); setQrNodeId(n.id); };
  const selectedNodes = useMemo(() => filtered.filter((n) => selectedIds.includes(n.id)), [filtered, selectedIds]);
  const hasSni = ['vless-reality', 'hysteria2', 'trojan', 'vmess'].includes(protocol);
  const billingLabel = settings.billingMode === 'unidirectional' ? t('overview.billingUni') : t('overview.billingBi');

  const cycleSummary = useMemo(() => {
    if (!cycleResult.valid) return t('plus.invalidPolicy');
    const q = Number(quotaGB) > 0 ? `${quotaGB}G` : t('common.unlimited');
    const parts = [cycle.enabled ? [q, cycle.intervalDays + ' ' + t('common.days')].join(' · ') : q];
    if (protocol === 'hysteria2' && Number(speedMbps) > 0) parts.push(`${speedMbps}M`);
    if (Number(maxIps) > 0) parts.push(`≤${maxIps}IP`);
    return parts.join(' · ');
  }, [cycle.enabled, cycle.intervalDays, cycleResult.valid, quotaGB, speedMbps, maxIps, protocol, t]);

  usePageAction(openCreate, (id) => {
    const node = nodes.find((n) => n.id === id);
    if (node) openQr(node);
  });

  const change = async (updates: { enabled?: boolean; outboundTag?: string }, single?: ProxyNode) => {
    if (batchSaving) return;
    setBatchSaving(true);
    try {
      const ids = single ? [single.id] : selectedNodes.map((n) => n.id);
      await changeNodes(ids, updates);
      if (!single) {
        setBatchOpen(false);
        setSelectedIds([]);
        pushToast({ tone: 'success', title: t('common.save'), detail: t('nodes.batchSelected', { count: ids.length }) });
      }
    } catch (error) {
      if (single || (error instanceof ApiError && (error.saved || error.status === 401))) {
        setBatchOpen(false);
        onErr(error, t('common.save'));
      }
      else setBatchError(error instanceof Error ? error.message : t('update.saveFailed'));
    }
    finally { setBatchSaving(false); }
  };

  const batchActions = [
    { value: 'enable', label: t('nodes.batchEnable'), disabled: selectedNodes.every(n => n.enabled) },
    { value: 'disable', label: t('nodes.batchDisable'), disabled: selectedNodes.every(n => !n.enabled) },
    { value: 'outbound', label: t('nodes.batchOutbound'), disabled: !selectableOutbounds.length },
    { value: 'copy', label: t('review.copyLinks') },
  ];
  const batchChoice = batchActions.find(item => item.value === batchAction)!;
  const applyBatch = async () => {
    if (batchSaving || !selectedNodes.length || batchChoice.disabled) return;
    if (batchAction === 'copy') {
      const ok = await copyText(selectedNodes.map(n => buildUri(n)).join('\n'));
      if (!ok) { setBatchError(t('common.copyFailed')); return; }
      setBatchOpen(false);
      pushToast({ tone:'success', title:t('common.copied'), detail:String(selectedNodes.length) });
    } else {
      await change(batchAction === 'outbound' ? { outboundTag: batchOb } : { enabled: batchAction === 'enable' });
    }
  };

  return (
    <PageTabs<NodeTab>
      ariaLabel={t('nodes.filterAria')}
      value={tab}
      onChange={setTab}
      items={[
        { id: 'all', label: t('nodes.tabAll'), count: nodes.length },
        ...PROTOCOLS.map((p) => ({ id: p.value, label: p.short, title: p.label })),
      ]}
      actions={<>
        {nodes.length > 0 && <Button variant="secondary" size="sm" disabled={!filtered.some((n) => n.enabled)} onClick={async () => {
          const ok = await copyText(filtered.filter((n) => n.enabled).map((n) => buildUri(n)).join('\n'));
          pushToast({ tone: ok ? 'success' : 'danger', title: ok ? t('common.copied') : t('common.copyFailed') });
        }} title={t('nodes.exportTitle')}><Copy size={14} aria-hidden="true" />{t('review.copyLinks')}</Button>}
        <Button variant="primary" size="sm" onClick={openCreate}><Plus size={15} weight="bold" aria-hidden="true" />{t('nodes.create')}</Button>
      </>}
    >
      {(nodes.length > 0 || search || obFilter !== 'all') && <div className="flex flex-wrap items-center gap-2">
        <div className="relative min-w-36 flex-1 sm:max-w-80">
          <MagnifyingGlass size={15} aria-hidden="true" className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-ink-muted" />
          <input type="search" value={search} onChange={(e) => setSearchSync(e.target.value)} placeholder={t('nodes.searchPlaceholder')} aria-label={t('nodes.searchPlaceholder')} className="om-input pl-9 py-2 text-[13px]" />
        </div>
        <Select
          aria-label={t('nodes.colOutboundRule')}
          value={obFilter}
          onValueChange={setObFilter}
          className="w-auto max-w-52 py-2 text-[13px]"
          options={[
            { value: 'all', label: t('nodes.filterOutboundAll') },
            ...selectableOutbounds.map((o) => ({ value: o.tag, label: o.tag })),
          ]}
        />
        {(search || obFilter !== 'all' || tab !== 'all') && <button className="text-xs text-accent hover:underline" type="button" onClick={() => { setSearchParams({}, { replace: true }); setObFilter('all'); }}>{t('ux.clearFilters')}</button>}
      </div>}

      <Card className="overflow-hidden">
        <div tabIndex={0} role="region" aria-label={t('nav.nodes')} className="om-table-wrapper">
          <CardSelection items={filtered} selected={selectedNodes} change={setSelectedIds} />
          <table className="om-table om-table-stackable">
            {nodes.length > 0 && <thead>
              <tr className="caption-4">
                <th>
                  <label className="inline-flex items-center gap-2 cursor-pointer">
                    <input type="checkbox" disabled={!filtered.length} aria-label={t('subs.selectAll')}
                      ref={(box) => { if (box) box.indeterminate = selectedNodes.length > 0 && selectedNodes.length < filtered.length; }}
                      checked={filtered.length > 0 && selectedNodes.length === filtered.length}
                      onChange={(e) => setSelectedIds(e.target.checked ? filtered.map((n) => n.id) : [])} />
                    <span>{t('nodes.colNodeProto')}</span>
                  </label>
                </th>
                <th>{t('nodes.colPort')}</th>
                <th>{t('nodes.colTrafficCycle', { mode: billingLabel })}</th>
                <th>{t('nodes.colOutboundRule')}</th>
                <th>{t('common.enable')}</th>
                <th className="text-right">{t('common.actions')}</th>
              </tr>
            </thead>}
            <tbody>
              {filtered.map((n) => {
                const proto = PROTOCOLS.find((p) => p.value === n.protocol);
                const rCount = rules.filter((r) => r.enabled && ((r.tier === 'node' && r.targetIds.includes(n.id)) || (r.tier === 'port' && r.targetIds.includes(String(n.port))))).length;
                const billed = billedTraffic(n.usedUpGB, n.usedDownGB);
                const pct = n.quotaPerCycleGB > 0 ? Math.min(100, Math.round((billed / n.quotaPerCycleGB) * 100)) : 0;
                const sel = selectedIds.includes(n.id);
                return (
                  <tr key={n.id} className="hover:bg-hover/40 transition-colors duration-200">
                    <th>
                      <div className="flex items-center gap-2 min-w-0">
                        <input type="checkbox" aria-label={n.remark} checked={sel} onChange={() => setSelectedIds((p) => (sel ? p.filter((x) => x !== n.id) : [...p, n.id]))} className="h-3.5 w-3.5 shrink-0" />
                        <span className={cn('h-2 w-2 rounded-full shrink-0', n.enabled ? 'bg-success' : 'bg-ink-muted/40')} aria-hidden="true" />
                        <button type="button" className="om-click-name" title={t('common.edit')} onClick={() => openEdit(n)}>{n.remark}</button>
                        <Badge tone="accent">{proto?.short || n.protocol}</Badge>
                        {n.maxConcurrentIps > 0 && <span className="hidden 2xl:inline font-mono caption-5 text-ink-muted">≤{n.maxConcurrentIps}IP</span>}
                      </div>
                      {byLine.has(n.id)&&<Link className="ml-6 text-xs text-accent hover:underline" to={'/subscriptions?node='+encodeURIComponent(n.id)}>{t('plus.linkedSubs',{count:byLine.get(n.id)!.length})} ↗</Link>}
                    </th>
                    <td data-label={t('nodes.colPort')}>
                      <div className="flex items-center gap-1.5 whitespace-nowrap">
                        <span className="font-mono tabular-nums body-5 text-ink">{n.port}</span>
                        <span className="font-mono caption-5 text-ink-muted">{n.ipStack === 'dual' ? t('nodes.stackDualShort') : n.ipStack}</span>
                      </div>
                    </td>
                    <td data-label={t('nodes.colTrafficCycle', { mode: billingLabel })} title={`↑ ${formatGB(n.usedUpGB)} · ↓ ${formatGB(n.usedDownGB)}`}>
                      <div className="space-y-1">
                        <div className="flex items-center gap-2 whitespace-nowrap">
                          <span className={cn('font-mono tabular-nums caption-4', pct >= 85 ? 'text-warning' : 'text-ink')}>
                            {formatGB(billed)}{n.quotaPerCycleGB > 0 ? ` / ${n.quotaPerCycleGB}G` : ''}
                          </span>
                          <span className="caption-5 text-ink-muted font-mono">
                            {n.cyclePolicy.enabled ? `${n.cyclePolicy.intervalDays}${t('common.days')}·#${n.cyclePolicy.currentCycle}` : n.quotaPerCycleGB > 0 ? `${n.quotaPerCycleGB}G` : t('nodes.cyclePermanent')}
                          </span>
                        </div>
                        {n.quotaPerCycleGB > 0 && (
                          <div className="h-1 w-28 overflow-hidden rounded-full bg-muted">
                            <div className={cn('h-full transition-all', pct >= 85 ? 'bg-warning' : 'bg-accent')} style={{ width: `${pct}%` }} />
                          </div>
                        )}
                      </div>
                    </td>
                    <td data-label={t('nodes.colOutboundRule')}>
                      <div className="flex items-center gap-1.5 whitespace-nowrap">
                        <span className="rounded border border-border bg-muted px-2 py-0.5 font-mono caption-5 text-ink">{n.outboundTag}</span>
                        {rCount > 0 && <Link title={t('nav.routing')} to={'/routing?scope=node&target='+encodeURIComponent(n.id)}><Badge tone="accent">{t('nodes.rulesCount', { count: rCount })}</Badge></Link>}
                      </div>
                    </td>
                    <td data-label={t('common.enable')}><Switch checked={n.enabled} disabled={batchSaving} onChange={() => void change({ enabled: !n.enabled }, n)} label={n.remark} /></td>
                    <td data-label={t('common.actions')} className="text-right">
                      <div className="inline-flex items-center justify-end gap-1">
                        <Button variant="ghost" size="sm" title={t('nodes.copyLink')} aria-label={`${t('nodes.copyLink')} ${n.remark}`} onClick={async () => {
                          const ok = await copyText(buildUri(n));
                          if (!ok) openQr(n, true);
                          pushToast({ tone: ok ? 'success' : 'danger', title: ok ? t('toast.nodeLinkCopied') : t('common.copyFailed') });
                        }}><Copy size={15} aria-hidden="true" /><span className="hidden 2xl:inline">{t('nodes.copyLink')}</span></Button>
                        <Button variant="secondary" size="sm" onClick={() => openQr(n)} aria-label={`${t('nodes.shareBtn')} ${n.remark}`}>
                          <QrCode size={14} aria-hidden="true" />{t('nodes.shareBtn')}
                        </Button>
                        <Button variant="ghost" size="sm" onClick={() => openEdit(n)} aria-label={`${t('common.edit')} ${n.remark}`}>
                          <PencilSimple size={14} aria-hidden="true" /><span className="hidden xl:inline">{t('common.edit')}</span>
                        </Button>
                        <ActionMenu label={t('nodes.moreBtn') + ' ' + n.remark} actions={[
                          { label: t('ux.clone'), icon: <CopySimple size={16}/>, run: () => void cloneNode(n.id) },
                          { label: t('nodes.clearTraffic'), icon: <ArrowsClockwise size={16}/>, run: () => setTrafficTarget(n) },
                          { label: t('nodes.resetKick'), icon: <ShieldWarning size={16}/>, tone: 'warning', run: () => { setResetTarget(n); setAlsoPort(false); setAlsoSni(false); } },
                          { label: t('common.delete'), icon: <Trash size={16}/>, tone: 'danger', run: () => setDeleteTarget(n) },
                        ]} />
                      </div>
                    </td>
                  </tr>
                );
              })}
              {!filtered.length && (
                <tr><td colSpan={6}>
                  <div className="om-empty">
                    <span className="om-glyph is-sky"><PlugsConnected size={26} weight="duotone" /></span>
                    <strong>{t(nodes.length ? 'nodes.empty' : 'review.emptyNodes')}</strong>
                  </div>
                </td></tr>
              )}
            </tbody>
          </table>
        </div>
      </Card>

      {selectedNodes.length > 0 && (
        <div className="om-batch-bar om-node-batch flex flex-wrap items-center gap-2 rounded-xl border border-accent/35 bg-surface px-3 py-2">
          <span role="status" className="caption-3 text-accent mr-auto">{t('nodes.batchSelected', { count: selectedNodes.length })}</span>
          <Button variant="ghost" size="sm" onClick={() => setSelectedIds([])}>{t('common.cancel')}</Button>
          {selectedNodes.some(n => n.enabled) && <Link className="text-sm font-medium text-accent hover:underline" to="/subscriptions?action=new" state={{ nodeIds: selectedNodes.map(n => n.id) }}>{t('subs.create')}</Link>}
          <Button variant="primary" size="sm" onClick={() => {
            setBatchError('');
            setBatchOb(selectableOutbounds.find(o => o.tag === 'direct')?.tag ?? selectableOutbounds[0]?.tag ?? '');
            setBatchAction('copy');
            setBatchOpen(true);
          }}>{t('plus.manage')}</Button>
        </div>
      )}
      <NativeModal open={batchOpen && selectedNodes.length > 0} onClose={() => setBatchOpen(false)} size="sm" title={t('plus.manage')} dismissible={!batchSaving} footer={<>
        <Button disabled={batchSaving} onClick={() => setBatchOpen(false)}>{t('common.cancel')}</Button>
        <Button variant={batchAction === 'disable' ? 'danger' : 'primary'} disabled={batchSaving || batchChoice.disabled || (batchAction === 'outbound' && !selectableOutbounds.some(o => o.tag === batchOb))} onClick={() => void applyBatch()}>{batchChoice.label} · {selectedNodes.length}</Button>
      </>}>
        {batchOpen && <div className="space-y-3" id="node-batch">
          <details className="om-batch-preview"><summary>{t('nodes.batchSelected', { count: selectedNodes.length })}</summary>
            <ul>{selectedNodes.map(n => <li key={n.id}>{n.remark} · :{n.port}</li>)}</ul>
          </details>
          <Field label={t('common.actions')} id="node-batch-action"><Select id="node-batch-action" value={batchAction} options={batchActions} disabled={batchSaving} onValueChange={value => { setBatchAction(value as typeof batchAction); setBatchError(''); }} /></Field>
          {batchAction === 'outbound' && <Field id="node-batch-exit" label={t('nav.outbounds')}><Select id="node-batch-exit" value={batchOb} onValueChange={setBatchOb} disabled={batchSaving} options={selectableOutbounds.map(o => ({ value:o.tag, label:o.kind === 'direct' ? t('detail.direct') : o.name || o.tag }))} /></Field>}
          {batchError && <p role="alert" className="text-sm text-danger">{batchError}</p>}
        </div>}
      </NativeModal>

      <ConfirmDialog open={!!trafficTarget} onClose={() => setTrafficTarget(null)}
        title={t('nodes.clearTraffic')} description={t('review.resetUsage', { name: trafficTarget?.remark ?? '' })}
        cancelLabel={t('common.cancel')} confirmLabel={t('nodes.clearTraffic')}
        onConfirm={() => { if (trafficTarget) void resetNodeTraffic(trafficTarget.id); }} />

      <NativeModal
        open={editorOpen} dismissible={!editor.saving}
        onClose={() => setEditorOpen(false)}
        title={editingId ? t('nodes.editTitle') : t('nodes.createTitle')}
        size="md"
        footer={
          <>
            {editor.error && <p role="alert" className="mr-auto min-w-0 break-words text-sm text-danger">{editor.error}</p>}
            <Button variant="secondary" disabled={editor.saving} onClick={() => setEditorOpen(false)}>{t('common.cancel')}</Button>
            <Button variant="primary" type="submit" form="node-editor-form" disabled={editor.saving || Boolean(portConflict) || !cycleResult.valid}>{editingId ? t('nodes.saveChanges') : t('nodes.createNow')}</Button>
          </>
        }
      >
        {editorOpen && <form id="node-editor-form" onChange={() => editor.setError('')} onSubmit={handleSave} className="space-y-4">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-12">
            <Field id="node-proto" label={t('nodes.protocol')} className="sm:col-span-5">
              <Select
                id="node-proto"
                value={protocol}
                onValueChange={(value) => switchProto(value as ProxyProtocol)}
                options={PROTOCOLS.map((p) => ({ value: p.value, label: p.label }))}
              />
            </Field>
            <Field id="node-port" label={t('nodes.listenPort')} className="sm:col-span-4">
              <div className="flex gap-1.5">
                <input id="node-port" type="number" min={1} max={65535} required value={port} onChange={(e) => setPort(e.target.value)} data-error="node-port-err" className="om-input font-mono tabular-nums" />
                <Button variant="secondary" size="icon" onClick={() => setPort(String(pickRandomFreePort()))} aria-label={t('nodes.randomPortAria')} title={t('nodes.randomPortAria')}><DiceFive size={16} aria-hidden="true" /></Button>
              </div>
              <div id="node-port-err" className="om-field-error"><WarningCircle size={13} aria-hidden="true" />{t('nodes.portErr')}</div>
              {portConflict && <div className="mt-1 flex items-center gap-1 caption-5 text-danger" role="alert"><WarningCircle size={13} aria-hidden="true" />{t('nodes.portConflict', { port: portConflict.port, remark: portConflict.remark })}</div>}
            </Field>
            <Field id="node-remark" label={t('nodes.remark')} className="sm:col-span-3">
              <input id="node-remark" type="text" autoFocus placeholder={t('nodes.remarkOptional')} value={remark} onChange={(e) => setRemark(e.target.value)} className="om-input" />
            </Field>
          </div>

          <CollapsiblePanel
            title={t('nodes.panelProto')}
            summaryMeta={ipStack === 'dual' ? t('nodes.stackDualShort') : ipStack.toUpperCase()}
          >
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border bg-muted/40 px-3 py-2">
              <span className="caption-4 text-ink-secondary">{t('nodes.listenStack')}</span>
              <div role="group" aria-label={t('nodes.listenStack')} className="om-seg-group om-stack-options">
                {([['dual', t('nodes.stackDualShort')], ['v4', t('nodes.stackOptionV4')], ['v6', t('nodes.stackOptionV6')]] as const).map(([id, label]) => (
                  <button key={id} type="button" aria-pressed={ipStack === id} disabled={id !== 'v4' && !settings.ipv6Enabled} onClick={() => setIpStack(id)} className="om-seg-btn">{label}</button>
                ))}
              </div>
            </div>

            {['hysteria2', 'trojan', 'vmess'].includes(protocol) && (
              <Field id="node-cert" label={t('nodes.bindCert')}>
                <Select
                  id="node-cert"
                  value={creds.certId || 'none'}
                  onValueChange={(value) => {
                    const cid = value === 'none' ? undefined : value;
                    const cert = certificates.find((c) => c.id === cid);
                    setCreds((c) => ({
                      ...c,
                      certId: cid,
                      sni: cert ? cert.domain.replace(/^\*\./, 'edge.') : c.sni,
                    }));
                  }}
                  className="font-mono text-xs"
                  options={[
                    { value: 'none', label: t('nodes.certAutoSelfSigned') },
                    ...certificates.map((c) => ({
                      value: c.id, disabled: c.status === 'error' || c.daysRemaining < 0,
                      label: c.domain + ' (' + c.ca + ' · ' + (c.daysRemaining < 0 ? t('review.expiredCert') : t('nodes.certDaysLeft', { days: c.daysRemaining })) + ')',
                    })),
                  ]}
                />
              </Field>
            )}

            {hasSni && (
              <div className="space-y-2">
                <Field id="node-sni" label={t('nodes.sniLabel')}>
                  <div className="flex gap-1.5">
                    <input id="node-sni" type="text" value={creds.sni || ''} onChange={(e) => setCreds((c) => ({ ...c, sni: e.target.value }))} placeholder={t('nodes.sniPlaceholder')} className="om-input font-mono text-xs" />
                    <Button variant="secondary" size="sm" onClick={() => setCreds((c) => ({ ...c, sni: BUILTIN_SNI_DOMAINS[Math.floor(Math.random() * BUILTIN_SNI_DOMAINS.length)] }))}>
                      <DiceFive size={14} aria-hidden="true" />{t('common.random')}
                    </Button>
                  </div>
                </Field>
                <div className="flex flex-wrap gap-1">
                  {BUILTIN_SNI_DOMAINS.slice(0, 6).map((d) => (
                    <button key={d} type="button" onClick={() => setCreds((c) => ({ ...c, sni: d }))} className={cn('rounded border px-2 py-0.5 font-mono text-[11px] transition-colors', creds.sni === d ? 'border-accent bg-accent-soft text-accent' : 'border-border bg-muted text-ink-secondary hover:text-ink')}>{d}</button>
                  ))}
                </div>
              </div>
            )}

            {(protocol === 'vless-reality' || protocol === 'vmess') && (
              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                <Field id="node-uuid" label="UUID">
                  <div className="flex gap-1.5">
                    <input id="node-uuid" type="text" value={creds.uuid || ''} onChange={(e) => setCreds((c) => ({ ...c, uuid: e.target.value }))} className="om-input font-mono text-xs" />
                    <Button variant="secondary" size="icon" onClick={() => setCreds((c) => ({ ...c, uuid: randomUUID() }))} aria-label={t('common.random')}><DiceFive size={15} aria-hidden="true" /></Button>
                  </div>
                </Field>
                {protocol === 'vless-reality' && (
                  <>
                    <Field id="node-sid" label="ShortID / uTLS">
                      <div className="flex gap-1.5">
                        <input id="node-sid" type="text" value={creds.shortId || ''} onChange={(e) => setCreds((c) => ({ ...c, shortId: e.target.value }))} className="om-input font-mono text-xs" />
                        <Select
                          aria-label="uTLS"
                          value={creds.fingerprint || 'chrome'}
                          onValueChange={(value) =>
                            setCreds((c) => ({ ...c, fingerprint: value as NodeCredentials['fingerprint'] }))
                          }
                          className="w-28 text-xs"
                          options={[
                            { value: 'chrome', label: 'chrome' },
                            { value: 'safari', label: 'safari' },
                            { value: 'firefox', label: 'firefox' },
                            { value: 'randomized', label: 'random' },
                          ]}
                        />
                      </div>
                    </Field>
                    <div className="sm:col-span-2">
                      <div className="flex items-center justify-between mb-1">
                        <span className="caption-4 text-ink-secondary">REALITY PublicKey</span>
                        <button type="button" onClick={() => setCreds((c) => ({ ...c, publicKey: '', privateKey: randomBase64Key(), shortId: randomHex(4) }))} className="inline-flex items-center gap-1 caption-5 text-accent hover:underline">
                          <ArrowsClockwise size={12} aria-hidden="true" />{t('nodes.regenKeys')}
                        </button>
                      </div>
                      <div className="flex gap-1.5">
                        <input type="text" readOnly aria-label="REALITY PublicKey" value={creds.publicKey || ''} placeholder="Auto (X25519)" className="om-input font-mono text-[11px] bg-muted/40 text-ink-secondary" />
                        <Button variant="secondary" size="icon" aria-label={t('common.copy')} title={t('common.copy')} onClick={async () => {
                          if (!creds.publicKey) return;
                          const ok = await copyText(creds.publicKey);
                          pushToast({ tone: ok ? 'success' : 'danger', title: ok ? 'PublicKey' : t('common.copyFailed') });
                        }}><Copy size={14} aria-hidden="true" /></Button>
                      </div>
                    </div>
                  </>
                )}
              </div>
            )}

            {['hysteria2', 'trojan', 'shadowsocks-2022'].includes(protocol) && (
              <Field id="node-pass" label={t('nodes.secretLabel')}>
                <div className="flex gap-1.5">
                  <input id="node-pass" type="text" value={creds.password || ''} onChange={(e) => setCreds((c) => ({ ...c, password: e.target.value }))} className="om-input font-mono text-xs" />
                  <Button variant="secondary" size="sm" onClick={() => setCreds((c) => ({ ...c, password: protocol === 'shadowsocks-2022' ? randomBase64Key(16, false) : `om_${randomHex(6)}` }))}>
                    <DiceFive size={14} aria-hidden="true" />{t('common.random')}
                  </Button>
                </div>
              </Field>
            )}

            {(protocol === 'socks5' || protocol === 'http') && (
              <div className="space-y-2.5">
                <div className="flex items-center justify-between">
                  <span className="caption-4 text-ink-secondary">{t('nodes.authSwitch')}</span>
                  <Switch checked={Boolean(creds.authEnabled)} onChange={(v) => setCreds((c) => ({ ...c, authEnabled: v }))} label={t('nodes.authSwitch')} />
                </div>
                {creds.authEnabled && (
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                    <input type="text" aria-label={t('nodes.username')} placeholder={t('nodes.username')} value={creds.username || ''} onChange={(e) => setCreds((c) => ({ ...c, username: e.target.value }))} className="om-input font-mono text-xs" />
                    <div className="flex gap-1.5">
                      <input type="text" aria-label={t('nodes.password')} placeholder={t('nodes.password')} value={creds.password || ''} onChange={(e) => setCreds((c) => ({ ...c, password: e.target.value }))} className="om-input font-mono text-xs" />
                      <Button variant="secondary" size="icon" onClick={() => setCreds((c) => ({ ...c, username: `om_${randomHex(3)}`, password: `P${randomHex(5)}` }))} aria-label={t('common.random')}><DiceFive size={15} aria-hidden="true" /></Button>
                    </div>
                  </div>
                )}
              </div>
            )}
          </CollapsiblePanel>

          <CollapsiblePanel title={t('nodes.panelQuota')} summaryMeta={cycleSummary}>
            <div className={cn('grid items-end gap-2.5 grid-cols-2', protocol === 'hysteria2' && 'sm:grid-cols-3')}>
              <Field id="node-quota" label={t('nodes.quotaCycleGB')} className={protocol === 'hysteria2' ? 'col-span-2 sm:col-span-1' : undefined}><input id="node-quota" type="number" inputMode="decimal" required step="any" min={0} value={quotaGB} onChange={(e) => setQuotaGB(e.target.value)} className="om-input font-mono tabular-nums text-xs" /></Field>
              {protocol === 'hysteria2' && <Field id="node-speed" label={t('nodes.speedMbps')}><input id="node-speed" type="number" min={0} value={speedMbps} onChange={(e) => setSpeedMbps(e.target.value)} className="om-input font-mono tabular-nums text-xs" /></Field>}
              <Field id="node-maxip" label={t('nodes.maxIps')}><input id="node-maxip" type="number" min={0} value={maxIps} onChange={(e) => setMaxIps(e.target.value)} className="om-input font-mono tabular-nums text-xs" /></Field>
            </div>
            {cycleResult.badQuota && <p role="alert" className="text-xs text-danger">{t('plus.quotaInvalid')}</p>}
            <NodeCycle draft={cycleInput} change={setCycleInput} result={cycleResult} />
          </CollapsiblePanel>

          <CollapsiblePanel title={t('nodes.panelOutbound')} summaryMeta={`${outboundTag} · ${t('nodes.rulesCount', { count: ruleIds.length })}`}>
            <Field id="node-outbound" label={t('nodes.defaultOutbound')}>
              <Select
                id="node-outbound"
                value={outboundTag}
                onValueChange={setOutboundTag}
                className="font-mono text-xs"
                options={selectableOutbounds.map((o) => ({
                  value: o.tag,
                  label: o.tag === 'direct' ? t('nodes.outboundDirect') : o.name + ' (' + o.tag + ')',
                }))}
              />
            </Field>
            <div className="space-y-1.5">
              <div className="caption-4 text-ink-secondary">{t('nodes.reuseNodeRules')}</div>
              {!nodeRules.length ? (
                <div className="caption-5 text-ink-muted">{t('nodes.noNodeRules')}</div>
              ) : (
                <div className="space-y-1">
                  {nodeRules.map((r) => {
                    const checked = ruleIds.includes(r.id);
                    return (
                      <label key={r.id} className="flex items-center justify-between rounded-lg border border-border bg-muted/40 px-2.5 py-1.5 cursor-pointer hover:bg-hover/50">
                        <span className="flex items-center gap-2 caption-4 text-ink">
                          <input type="checkbox" checked={checked} onChange={() => setRuleIds((p) => (checked ? p.filter((x) => x !== r.id) : [...p, r.id]))} className="h-3.5 w-3.5" />
                          {r.name}
                        </span>
                        <span className="font-mono caption-5 text-ink-muted">→ {r.outboundTags?.length ? t('plus.autoGroup')+' · '+r.outboundTags.length : r.outboundTag}</span>
                      </label>
                    );
                  })}
                </div>
              )}
            </div>
          </CollapsiblePanel>
        </form>}
      </NativeModal>

      {qrNode && <ShareDialog key={qrNode.id} item={qrNode} manual={manualCopy} onClose={() => setQrNodeId(null)} />}

      <NativeModal
        open={Boolean(resetTarget)}
        onClose={() => setResetTarget(null)}
        title={t('nodes.resetModalTitle', { name: resetTarget?.remark ?? '' })}
        size="sm"
        footer={
          <>
            <Button variant="secondary" autoFocus onClick={() => setResetTarget(null)}>{t('common.cancel')}</Button>
            <Button variant="danger" onClick={async () => {
              if (!resetTarget) return;
              const target = resetTarget, rp = alsoPort, rs = alsoSni;
              setResetTarget(null); setAlsoPort(false); setAlsoSni(false);
              const u = await resetNodeCredentials(target.id, { resetPort: rp, resetSni: rs });
              if (u) openQr(u);
            }}><ShieldWarning size={15} aria-hidden="true" />{t('nodes.resetConfirmBtn')}</Button>
          </>
        }
      >
        <div className="space-y-2">
          <label className="flex items-center gap-2 caption-2 text-ink"><input type="checkbox" checked disabled className="h-4 w-4" />{t('nodes.resetCredsOpt')}</label>
          <label className="flex items-center gap-2 caption-2 text-ink cursor-pointer"><input type="checkbox" checked={alsoPort} onChange={(e) => setAlsoPort(e.target.checked)} className="h-4 w-4" />{t('nodes.resetPortOpt')}</label>
          {resetTarget?.credentials.sni && (
            <label className="flex items-center gap-2 caption-2 text-ink cursor-pointer"><input type="checkbox" checked={alsoSni} onChange={(e) => setAlsoSni(e.target.checked)} className="h-4 w-4" />{t('nodes.resetSniOpt')}</label>
          )}
        </div>
      </NativeModal>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => deleteTarget && deleteNode(deleteTarget.id)}
        title={t('nodes.deleteTitle')}
        description={t('nodes.deleteDesc', { name: deleteTarget?.remark ?? '', port: deleteTarget?.port ?? '' })+(affected.length?' · '+t('plus.linkedSubs',{count:affected.length})+' · '+affected.slice(0,5).join('、')+(affected.length>5?' …':''):'')}
        cancelLabel={t('common.cancel')}
        confirmLabel={t('common.confirmDelete')}
      />
    </PageTabs>
  );
}
