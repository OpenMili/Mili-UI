import { ActionMenu } from '@/components/ui/ActionMenu';
import { Select } from '@/components/ui/Select';
import { DatePicker } from '@/components/ui/DatePicker';
import { SubscriptionBatchBar } from '@/components/ui/SubscriptionBatchBar';
import { TemplateManager, TemplatePicker } from '@/components/ui/SubscriptionTemplates';
import { parseCalendarDay } from '@/lib/calendar';
import { addDays, daysBetween } from '@/lib/subscriptionPolicy';
import { useSubscriptionFilters } from '@/lib/useSubscriptionFilters';
import { ListFilter } from '@/components/ui/ListFilter';
import { PageTabs } from '@/components/layout/PageTabs';
import { usePageTab } from '@/lib/usePageTab';
import { useEditorSave } from '@/lib/useEditorSave';
import { CardSelection } from '@/components/ui/CardSelection';
import { usePageAction } from '@/lib/usePageAction';
import React, { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { ShareDialog } from '@/components/ui/ShareDialog';
import { ArrowsClockwise, BookmarkSimple, Check, Copy, PencilSimple, Plus, QrCode, Trash, WarningCircle } from '@phosphor-icons/react';
import { usePanel, type SaveSubscriptionPayload } from '@/context/PanelContext';
import { Badge, Button, Card, CollapsiblePanel, ConfirmDialog, Field, NativeModal, Switch } from '@/components/ui/primitives';
import { cn, copyText, formatGB } from '@/lib/utils';
import type { Subscription, SubscriptionTemplate } from '@/types/panel';
import { SubscriptionCycle } from '@/components/ui/SubscriptionCycle';
import { cycleDraft, evaluateCycle } from '@/lib/cyclePolicy';

export function SubscriptionsPage() {
  const {
    nodes, subscriptions, rules, settings,
    selectableOutbounds, createSubscriptionBatch, saveSubscription, subscriptionUrl: buildSubUrl,
    toggleSubscription, deleteSubscription, resetSubscriptionToken, pushToast, t,
  } = usePanel();

  const editor = useEditorSave();
  const [tab, setTab] = usePageTab(['all', 'enabled', 'disabled']);
  const enabledCount = subscriptions.filter((sub) => sub.enabled).length;
  const {today,scopeLabel,showCreated,lineId,search,setSearch,query,groups,filterGroup,setFilterGroup,attention,setAttention,statuses,pin,isPinned,hasPin,visibleSubs,tabSubs,stats,reset}=useSubscriptionFilters(tab);
  const [group,setGroup]=useState('');
  const [expiresAt,setExpiresAt]=useState('');
  const [checked,setChecked]=useState<string[]>([]);
  const [quantity,setQuantity]=useState('1');
  const [templateWarning,setTemplateWarning]=useState(false);
  const selected=visibleSubs.filter(item=>checked.includes(item.id));
  React.useEffect(()=>{setChecked([])},[tab,filterGroup,search,attention,scopeLabel]);
  const [editorOpen, setEditorOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [qrSubId, setQrSubId] = useState<string | null>(null);
  const [manualCopy, setManualCopy] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [resetTarget, setResetTarget] = useState<Subscription | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Subscription | null>(null);

  const [name, setName] = useState('');
  const [nodeIds, setNodeIds] = useState<string[]>([]);
  const [includeV6, setIncludeV6] = useState(true);
  const [quotaGB, setQuotaGB] = useState('0');
  const [cycleDraftValue, setCycleDraft] = useState(() => cycleDraft());
  const previousCycle = editingId ? subscriptions.find(s => s.id === editingId)?.cyclePolicy : undefined;
  const cycleResult = evaluateCycle(cycleDraftValue, quotaGB, previousCycle, today);
  const cycle = cycleResult.policy;
  const [ruleIds, setRuleIds] = useState<string[]>([]);
  const [overrideOb, setOverrideOb] = useState('none');

  const subRules = useMemo(() => rules.filter((r) => r.tier === 'subscription'), [rules]);
  const qrSub = useMemo(() => subscriptions.find((s) => s.id === qrSubId) ?? null, [subscriptions, qrSubId]);
  const billingLabel = settings.billingMode === 'unidirectional' ? t('overview.billingUni') : t('overview.billingBi');

  const canCreate = nodes.some((node) => node.enabled);
  const hasActive = nodes.some((node) => node.enabled && nodeIds.includes(node.id));
  const openCreate = (selected: string[] = []) => {
    if (!canCreate) return;
    if(!selected.length&&nodes.some(n=>n.id===lineId))selected=[lineId];
    const base = t('ux.defaultSub');
    let next = base;
    for (let i = 2; subscriptions.some((s) => s.name === next); i++) next = base + ' ' + i;
    setQuantity('1'); setTemplateWarning(false);
    setEditingId(null); setName(next); setGroup(filterGroup.slice(1)); setExpiresAt('');
    setNodeIds(nodes.filter((n) => selected.length ? selected.includes(n.id) : n.enabled).map((n) => n.id));
    setIncludeV6(settings.ipv6Enabled); setQuotaGB('0'); setCycleDraft(cycleDraft()); setRuleIds([]); setOverrideOb('none');
    editor.setError(''); setEditorOpen(true);
  };

  const openEdit = (s: Subscription) => {
    setQuantity('1'); setTemplateWarning(false);
    setEditingId(s.id); setName(s.name); setGroup(s.group||''); setExpiresAt(s.expiresAt||''); setNodeIds([...s.nodeIds]); setIncludeV6(s.includeIpv6Nodes);
    setQuotaGB(String(s.quotaPerCycleGB)); setCycleDraft(cycleDraft(s.cyclePolicy));
    setRuleIds(rules.filter((r) => r.tier === 'subscription' && r.targetIds.includes(s.id)).map((r) => r.id));
    setOverrideOb(s.overrideOutboundTag || 'none');
    editor.setError(''); setEditorOpen(true);
  };

  const duplicatePolicy=(s:Subscription)=>{
    openEdit(s);
    setEditingId(null);
    const base=Array.from(s.name).slice(0,118).join('');
    let number=2;
    while(subscriptions.some(sub=>sub.name===base+'-'+number))number++;
    setName(base+'-'+number);
    if(s.expiresAt&&s.expiresAt<today)editor.setError(t('plus.copyEnd'));
  };
  const count=Number(quantity);
  const badCount = !editingId && (!Number.isInteger(count) || count < 1 || count > 50);
  const isBatch=!editingId&&count>1;
  const previewNames=Array.from({length:isBatch&&Number.isInteger(count)&&count<=50?count:0},(_,i)=>name.trim()+'-'+String(i+1).padStart(2,'0'));
  const duplicate=previewNames.length>0&&subscriptions.some(s=>previewNames.includes(s.name.trim()));
  const validExpiry = !expiresAt || !!parseCalendarDay(expiresAt);
  const expiredCopy = !editingId && validExpiry && Boolean(expiresAt && expiresAt < today);
  const templateDays = !expiresAt ? 0 : expiresAt < today ? -1 : daysBetween(today, expiresAt) + 1;
  const invalidBatch = badCount || (isBatch && (duplicate || Array.from(name.trim()).length > 125));
  const applyTemplate=(v:SubscriptionTemplate)=>{
    setExpiresAt(v.days?addDays(today,v.days-1):'');
    setQuotaGB(String(v.quota));
    setCycleDraft({ enabled:!!v.cycleDays, interval:String(v.cycleDays||30), total:String(v.maxCycles), reset:v.resetTraffic });
    setTemplateWarning(false);
    if(v.nodeIds.length){
      const available=nodes.filter(n=>n.enabled&&v.nodeIds.includes(n.id)).map(n=>n.id);
      setNodeIds(available);setGroup(v.group);
      setTemplateWarning(available.length!==v.nodeIds.length);
    }
    editor.setError('');
  };
  const handleSave = (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) { e.currentTarget.reportValidity(); return; }
    const payload: SaveSubscriptionPayload = {
      name: name.trim(), group: group.trim(), expiresAt, nodeIds, quotaPerCycleGB: Math.max(0, Number(quotaGB) || 0),
      cyclePolicy: cycle, ruleIds, overrideOutboundTag: overrideOb === 'none' ? null : overrideOb, includeIpv6Nodes: includeV6,
    };
    if (!cycleResult.valid || !name.trim() || (!editingId && !hasActive) || invalidBatch || !validExpiry || expiredCopy) return;
    if(isBatch){
      void editor.submit(()=>createSubscriptionBatch(payload,count),()=>setEditorOpen(false),(created)=>{
        showCreated(created.map(item=>item.id));setChecked([]);
        pushToast({tone:'success',title:t('plus.created',{count:created.length}),detail:created[0].name+' … '+created.at(-1)!.name});
      });
      return;
    }
    void editor.submit(() => saveSubscription(editingId, payload), () => setEditorOpen(false), (saved) => {
      if (!editingId) {
        reset();setChecked([]);
        if(saved.enabled) openQr(saved.id);
      } else pushToast({ tone: 'success', title: t('common.save'), detail: saved.name });
    });
  };

  const openQr = (id: string, manual = false) => { setManualCopy(manual); setQrSubId(id); };
  usePageAction(openCreate, (id) => {
    if (subscriptions.some((s) => s.id === id && s.enabled)) openQr(id);
  }, (id) => {
    const sub = subscriptions.find((s) => s.id === id);
    if (sub) openEdit(sub);
  });

  const copySub = async (url: string, rowKey: string) => {
    const ok = await copyText(url);
    if (ok) { setCopiedKey(rowKey); window.setTimeout(() => setCopiedKey(null), 1400); }
    else openQr(rowKey, true);
    pushToast({ tone: ok ? 'success' : 'danger', title: ok ? t('toast.subLinkCopied') : t('common.copyFailed') });
  };

  return (
    <PageTabs
      ariaLabel={t('nav.subscriptions')}
      value={tab}
      onChange={setTab}
      items={[
        { id: 'all', label: t('subs.all'), count: subscriptions.length },
        { id: 'enabled', label: t('subs.enabled'), count: enabledCount },
        { id: 'disabled', label: t('subs.disabled'), count: subscriptions.length - enabledCount },
      ]}
      actions={canCreate ? <Button variant="primary" size="sm" onClick={() => openCreate()}><Plus size={15} weight="bold" aria-hidden="true" />{t('subs.create')}</Button> : subscriptions.length > 0 && <Link className="om-quick-create" to={nodes.length ? '/nodes' : '/nodes?action=new'}>{t(nodes.length ? 'nav.nodes' : 'overview.createFirstNode')}</Link>}
    >
      {(subscriptions.length>0||scopeLabel||query||attention||filterGroup) && <div className="om-sub-filters">
        <ListFilter label={t('detail.filterHint')} value={search} change={setSearch} count={visibleSubs.length} total={tabSubs.length} />
        <div className="om-sub-selects">
        <Select id="sub-status" aria-label={t('plus.allStatus')} options={statuses} value={attention} onValueChange={setAttention}/>
        {groups.length>0 && <Select id="sub-filter-group" aria-label={t('plus.group')} value={filterGroup} onValueChange={setFilterGroup} options={[{value:'',label:t('plus.allGroups')},{value:'-',label:t('plus.ungrouped')},...groups.map(g=>({value:'g'+g,label:g}))]}/>}
        <Button size="icon" id="sub-pin" variant="ghost" title={t(isPinned||(!attention&&!filterGroup&&hasPin)?'plus.unpin':'plus.pin')} aria-label={t(isPinned||(!attention&&!filterGroup&&hasPin)?'plus.unpin':'plus.pin')} aria-pressed={isPinned} disabled={!attention&&!filterGroup&&!hasPin} onClick={pin}><BookmarkSimple size={18} weight={isPinned?'fill':'regular'} className={isPinned?'text-accent':''}/></Button>
        </div>
      </div>}
      {scopeLabel&&<div><Button size="sm" title={t('ux.clearFilters')} onClick={reset}><span className="max-w-52 truncate">{scopeLabel}</span> ×</Button></div>}
      <Card className="overflow-hidden">
        <div tabIndex={0} role="region" aria-label={t('subs.tabList')} className="om-table-wrapper">
          <CardSelection items={visibleSubs} selected={selected} change={setChecked} />
          <table className="om-table om-table-stackable om-sub-table">
            {subscriptions.length > 0 && <thead>
              <tr className="caption-4">
                <th><label className="inline-flex items-center gap-2"><input type="checkbox" aria-label={t('subs.selectAll')} disabled={!visibleSubs.length} checked={selected.length>0&&selected.length===visibleSubs.length} ref={el=>{if(el)el.indeterminate=selected.length>0&&selected.length<visibleSubs.length}} onChange={e=>setChecked(e.target.checked?visibleSubs.map(i=>i.id):[])}/>{t('subs.colName')}</label></th><th>{t('subs.colNodes')}</th><th>{t('nodes.colTrafficCycle', { mode: billingLabel })}</th><th>{t('subs.colRules')}</th><th>{t('common.enable')}</th><th className="text-right">{t('common.actions')}</th>
              </tr>
            </thead>}
            <tbody>
              {visibleSubs.map((sub) => {
                const rCount = rules.filter((r) => r.tier === 'subscription' && r.enabled && r.targetIds.includes(sub.id)).length;
                const {end,flags,count:liveCount,days,used:billed}=stats.get(sub.id)!;
                const pct = sub.quotaPerCycleGB > 0 ? Math.min(100, Math.round((billed / sub.quotaPerCycleGB) * 100)) : 0;
                const cycleText = sub.cyclePolicy.enabled ? `${sub.cyclePolicy.intervalDays}${t('common.days')} · #${sub.cyclePolicy.currentCycle}${sub.cyclePolicy.maxCycles > 0 ? `/${sub.cyclePolicy.maxCycles}` : ''}` : t('subs.noReset');
                return (
                  <tr key={sub.id} className="hover:bg-hover/40 transition-colors duration-200">
                    <th>
                      <div className="space-y-1">
                        <div className="flex items-center gap-2">
                          <input type="checkbox" aria-label={sub.name} checked={checked.includes(sub.id)} onChange={e=>setChecked(e.target.checked?[...checked,sub.id]:checked.filter(id=>id!==sub.id))}/>
                          <span className={cn('h-2 w-2 rounded-full shrink-0', sub.enabled ? 'bg-success' : 'bg-ink-muted/40')} aria-hidden="true" />
                          <button type="button" className="om-click-name" title={t('common.edit')} onClick={() => openEdit(sub)}>{sub.name}</button>
                        </div>
                        <div className="flex flex-wrap items-center gap-x-2 gap-y-1 pl-6 text-xs text-ink-muted">
                          {sub.group&&<span className="truncate max-w-32" title={sub.group}>{sub.group}</span>}
                          {sub.pauseReason&&<Badge tone="warning">{t(sub.pauseReason==='expired'?'plus.expired':'plus.quota')}</Badge>}
                          {end&&<span className={flags.expiring?'text-warning':''} title={end}>{flags.expiring&&days===0?t('plus.today'):end}</span>}
                          {liveCount>0&&<Link className="text-success hover:underline" to={'/?tab=connections&subscription='+encodeURIComponent(sub.id)}>{t('plus.connCount',{count:liveCount})}</Link>}
                        </div>
                      </div>
                    </th>
                    <td data-label={t('subs.colNodes')}>
                      <div className="flex items-center gap-1.5 whitespace-nowrap">
                        <Badge tone={flags.noLine?'warning':'neutral'}>{flags.noLine?t('plus.noLine'):t('subs.nodesCount', { count: sub.nodeIds.length })}</Badge>
                        {sub.includeIpv6Nodes && <span className="font-mono caption-5 text-accent">+IPv6</span>}
                      </div>
                    </td>
                    <td data-label={t('nodes.colTrafficCycle', { mode: billingLabel })} title={`↑ ${formatGB(sub.usedUpGB)} · ↓ ${formatGB(sub.usedDownGB)}`}>
                      <div className="space-y-1">
                        <div className="flex items-center gap-2 whitespace-nowrap font-mono tabular-nums">
                          <span className={cn('caption-4', pct >= 85 ? 'text-warning' : 'text-ink')}>{formatGB(billed)}{sub.quotaPerCycleGB > 0 ? ` / ${sub.quotaPerCycleGB}G` : ''}</span>
                          <span className="caption-5 text-ink-muted">{cycleText}</span>
                        </div>
                        {sub.quotaPerCycleGB > 0 && (
                          <div className="text-xs text-ink-muted">{t('plus.remaining',{amount:formatGB(Math.max(0,sub.quotaPerCycleGB-billed))})}
                          <div className="mt-1 h-1 w-28 overflow-hidden rounded-full bg-muted">
                            <div className={cn('h-full transition-all', pct >= 85 ? 'bg-warning' : 'bg-accent')} style={{ width: `${pct}%` }} />
                          </div></div>
                        )}
                      </div>
                    </td>
                    <td data-label={t('subs.colRules')}>
                      <div className="flex items-center gap-1.5 whitespace-nowrap">
                        {rCount > 0 ? <Link title={t('nav.routing')} to={'/routing?scope=subscription&target='+encodeURIComponent(sub.id)}><Badge tone="accent">{t('nodes.rulesCount', { count: rCount })}</Badge></Link> : <span className="caption-5 text-ink-muted">{t('subs.fallbackChild')}</span>}
                        {sub.overrideOutboundTag && <Badge tone="warning">{t('subs.overridePrefix', { tag: sub.overrideOutboundTag })}</Badge>}
                      </div>
                    </td>
                    <td data-label={t('common.enable')}><Switch checked={sub.enabled} onChange={() => toggleSubscription(sub.id)} label={sub.name} /></td>
                    <td data-label={t('common.actions')} className="text-right">
                      <div className="inline-flex items-center justify-end gap-1">
                        <Button variant="ghost" size="sm" disabled={!sub.enabled} title={t('subs.copyUrl')} aria-label={t('subs.copyUrl') + ' ' + sub.name} onClick={() => void copySub(buildSubUrl(sub), sub.id)}>
                          {copiedKey === sub.id ? <Check size={15} aria-hidden="true" /> : <Copy size={15} aria-hidden="true" />}<span className="hidden 2xl:inline">{t('subs.copyUrl')}</span>
                        </Button>
                        <Button variant="secondary" size="sm" disabled={!sub.enabled} onClick={() => openQr(sub.id)}>
                          <QrCode size={14} aria-hidden="true" />{t('subs.qrBtn')}
                        </Button>
                        <Button variant="ghost" size="icon" onClick={() => openEdit(sub)} aria-label={`${t('common.edit')} ${sub.name}`} title={t('common.edit')}><PencilSimple size={15} aria-hidden="true" /></Button>
                        <ActionMenu label={t('nodes.moreBtn')+' '+sub.name} actions={[
                          {label:t('plus.copyPolicy'),icon:<Copy size={16}/>,run:()=>duplicatePolicy(sub)},
                          {label:t('common.reset')+' Token',icon:<ArrowsClockwise size={16}/>,tone:'warning',run:()=>setResetTarget(sub)},
                          {label:t('common.delete'),icon:<Trash size={16}/>,tone:'danger',run:()=>setDeleteTarget(sub)},
                        ]}/>
                      </div>
                    </td>
                  </tr>
                );
              })}
              {!visibleSubs.length && (
                <tr><td colSpan={6}>
                  <div className="om-empty">
                    <span className="om-glyph is-apricot"><QrCode size={26} weight="duotone" /></span>
                    <strong>{t(scopeLabel||query||attention||filterGroup ? 'detail.noMatches' : tab === 'all' ? 'subs.empty' : 'subs.emptyFiltered')}</strong>
                    {scopeLabel || query || attention || filterGroup ? (
                      <Button size="sm" onClick={reset}>{t('ux.clearFilters')}</Button>
                    ) : tab !== 'all' ? (
                      <Button variant="secondary" size="sm" onClick={() => setTab('all')}>{t('subs.all')}</Button>
                    ) : !canCreate && (
                      <Link className="om-quick-create" to={nodes.length ? '/nodes' : '/nodes?action=new'}>
                        {!nodes.length && <Plus size={15} aria-hidden="true" />}
                        {t(nodes.length ? 'nav.nodes' : 'overview.createFirstNode')}
                      </Link>
                    )}
                  </div>
                </td></tr>
              )}
            </tbody>
          </table>
        </div>
      </Card>

      <SubscriptionBatchBar items={selected} clear={()=>setChecked([])}/>
      <NativeModal
        open={editorOpen} dismissible={!editor.saving}
        onClose={() => setEditorOpen(false)}
        title={editingId ? t('subs.modalEditTitle') : t('subs.modalCreateTitle')}
        size="md"
        footer={
          <>
            {editor.error && <p role="alert" className="mr-auto min-w-0 break-words text-sm text-danger">{editor.error}</p>}
            <Button variant="secondary" disabled={editor.saving} onClick={() => setEditorOpen(false)}>{t('common.cancel')}</Button>
            <Button variant="primary" type="submit" form="sub-editor-form" disabled={editor.saving || !cycleResult.valid || !name.trim() || invalidBatch || !validExpiry || expiredCopy || (!editingId && !hasActive)}>{editingId ? t('common.save') : t('subs.btnCreate')}{isBatch&&!badCount?' · '+count:''}</Button>
          </>
        }
      >
        {editorOpen && <form id="sub-editor-form" onChange={() => editor.setError('')} onSubmit={handleSave} className="space-y-4">
          {!editingId&&<div className="grid grid-cols-[minmax(0,1fr)_minmax(5rem,30%)] gap-3">
            <TemplatePicker apply={applyTemplate}/>
            <Field id="sub-quantity" label={t('plus.createCount')}><input className="om-input" type="number" id="sub-quantity" value={quantity} min="1" max="50" required title={t('plus.range')} onChange={e=>setQuantity(e.target.value)}/></Field>
          </div>}
          {badCount && <p role="alert" className="text-xs text-danger">{t('plus.range')}</p>}
          {templateWarning&&<p role="status" className="text-warning text-sm">{t('plus.templateStale')}</p>}
          <Field id="sub-name" label={t('subs.nameLabel')}>
            <input id="sub-name" type="text" maxLength={isBatch?125:128} required autoFocus onFocus={(e) => { if (!editingId) e.target.select(); }} value={name} onChange={(e) => setName(e.target.value)} placeholder={t('subs.namePlaceholder')} data-error="sub-name-err" className="om-input" />
            {isBatch&&!badCount&&<p role="status" className={cn('text-xs break-words',invalidBatch||expiredCopy?'text-danger':'text-ink-secondary')}>{Array.from(name.trim()).length>125?t('plus.tooLong'):duplicate?t('plus.duplicate'):expiredCopy?t('plus.expiredDay'):!previewNames.length?t('plus.range'):previewNames[0]+' … '+previewNames.at(-1)}</p>}
            <div id="sub-name-err" className="om-field-error"><WarningCircle size={13} aria-hidden="true" />{t('subs.nameErr')}</div>
          </Field>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Field id="sub-group" label={t('plus.group')}><input id="sub-group" className="om-input" value={group} maxLength={48} placeholder={t('plus.ungrouped')} onChange={e=>setGroup(e.target.value)}/></Field>
            <Field id="sub-expiry" label={t('plus.expires')}><DatePicker id="sub-expiry" label={t('plus.expires')} value={expiresAt} onChange={value=>{setExpiresAt(value);editor.setError('')}}/>{expiredCopy&&!isBatch&&!editor.error&&<p className="text-xs text-danger">{t('plus.expiredDay')}</p>}</Field>
          </div>
          <div className="space-y-2">
            <div className="flex flex-wrap gap-1 items-center justify-between">
              <span className="caption-3 text-ink">{t('subs.pickNodes', { selected: nodeIds.length, total: nodes.length })}</span>
              <div className="flex gap-2">
                <button type="button" disabled={!nodes.length || nodeIds.length === nodes.length} onClick={() => setNodeIds(nodes.map((n) => n.id))} className="caption-4 text-accent hover:underline">{t('subs.selectAll')}</button>
                <button type="button" disabled={!nodeIds.length} onClick={() => setNodeIds([])} className="caption-4 text-ink-muted hover:text-ink">{t('subs.clearAll')}</button>
              </div>
            </div>
            <div className="max-h-44 overflow-y-auto divide-y divide-border rounded-xl border border-border empty:hidden">
              {nodes.map((n) => {
                const checked = nodeIds.includes(n.id);
                return (
                  <label key={n.id} className="flex items-center justify-between gap-2 px-3 py-2 cursor-pointer hover:bg-hover/40">
                    <span className="flex items-center gap-2 min-w-0">
                      <input type="checkbox" checked={checked} onChange={() => setNodeIds((p) => (checked ? p.filter((x) => x !== n.id) : [...p, n.id]))} className="h-3.5 w-3.5" />
                      <span className="body-5 text-ink truncate">{n.remark}</span>
                      <span className="font-mono caption-5 text-ink-muted">:{n.port}</span>
                    </span>
                    <span className="font-mono caption-5 text-ink-secondary">{n.enabled ? n.outboundTag : t('common.disabled')}</span>
                  </label>
                );
              })}
            </div>
            {settings.ipv6Enabled && <div className="flex items-center justify-between rounded-lg border border-border bg-muted/40 px-3 py-2">
              <span className="caption-4 text-ink">{t('subs.ipv6Replica')}</span>
              <Switch checked={includeV6} disabled={!settings.ipv6Enabled} onChange={setIncludeV6} label={t('subs.ipv6Replica')} />
            </div>}
            {!hasActive && (
              <div className="flex items-center gap-1.5 rounded-lg border border-warning/30 bg-warning/10 px-3 py-2 caption-5 text-warning">
                <WarningCircle size={14} className="shrink-0" aria-hidden="true" /><span>{t('ux.needNode')}</span>
                {!nodes.some((n) => n.enabled) && <Link to={nodes.length ? '/nodes' : '/nodes?action=new'} className="ml-auto shrink-0 underline">{nodes.length ? t('nav.nodes') : t('nodes.create')}</Link>}
              </div>
            )}
          </div>

          <SubscriptionCycle draft={cycleDraftValue} change={setCycleDraft} quota={quotaGB} setQuota={setQuotaGB}
            result={cycleResult} expiresAt={validExpiry?expiresAt:''} />

          <CollapsiblePanel title={t('subs.panelRouting')} summaryMeta={`${ruleIds.length}${overrideOb !== 'none' ? ` · ${overrideOb}` : ''}`}>
            <div className="space-y-1.5">
              {subRules.map((r) => {
                const checked = ruleIds.includes(r.id);
                return (
                  <label key={r.id} className="flex items-center justify-between rounded-lg border border-border bg-muted/40 px-2.5 py-1.5 cursor-pointer hover:bg-hover/50">
                    <span className="flex items-center gap-2 caption-4 text-ink">
                      <input type="checkbox" checked={checked} onChange={() => setRuleIds((p) => (checked ? p.filter((x) => x !== r.id) : [...p, r.id]))} className="h-3.5 w-3.5" />{r.name}
                    </span>
                    <span className="font-mono caption-5 text-ink-muted">→ {r.outboundTags?.length ? t('plus.autoGroup')+' · '+r.outboundTags.length : r.outboundTag}</span>
                  </label>
                );
              })}
              {!subRules.length && <div className="caption-5 text-ink-muted">{t('subs.noP1RulesHint')}</div>}
            </div>
            <Field id="sub-override-ob" label={t('subs.p1MissBehavior')}>
              <Select
                id="sub-override-ob"
                value={overrideOb}
                onValueChange={setOverrideOb}
                className="font-mono text-xs"
                options={[
                  { value: 'none', label: t('subs.p1FallbackChild') },
                  ...selectableOutbounds.map((o) => ({
                    value: o.tag,
                    label: t('subs.p1ForceOverride', { name: o.name, tag: o.tag }),
                  })),
                ]}
              />
            </Field>
          </CollapsiblePanel>
          <TemplateManager disabled={editor.saving||!hasActive||!validExpiry||!cycleResult.valid} draft={{group:group.trim(),nodeIds,days:templateDays,quota:Number(quotaGB),cycleDays:cycle.enabled?cycle.intervalDays:0,maxCycles:cycle.enabled?cycle.maxCycles:0,resetTraffic:cycle.resetTrafficOnCycle}}/>
        </form>}
      </NativeModal>

      {qrSub && <ShareDialog key={qrSub.id} item={qrSub} manual={manualCopy} onClose={() => setQrSubId(null)} />}

      <ConfirmDialog open={Boolean(resetTarget)} onClose={() => setResetTarget(null)} onConfirm={() => { if (resetTarget) void resetSubscriptionToken(resetTarget.id).then((saved) => { if (saved?.enabled) openQr(saved.id); }); }} title={t('subs.resetTokenTitle')} description={t('subs.resetTokenDesc', { name: resetTarget?.name ?? '' })} cancelLabel={t('common.cancel')} confirmLabel={t('common.reset')} />
      <ConfirmDialog open={Boolean(deleteTarget)} onClose={() => setDeleteTarget(null)} onConfirm={() => deleteTarget && deleteSubscription(deleteTarget.id)} title={t('subs.deleteTitle')} description={t('subs.deleteDesc', { name: deleteTarget?.name ?? '' })} cancelLabel={t('common.cancel')} confirmLabel={t('common.confirmDelete')} />
    </PageTabs>
  );
}
