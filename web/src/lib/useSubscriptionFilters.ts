import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { usePanel, useTelemetry } from '@/context/PanelContext';
import { panelDay } from './calendar';
import { attentionFor, attentionKeys, subscriptionStats } from './subscriptionPolicy';

function readView(key: string) {
  try {
    const view = JSON.parse(localStorage.getItem(key) || 'null');
    if (view && typeof view.group === 'string')
      return { group: view.group, status: attentionFor(view.status) };
  } catch {
    /* Storage can be unavailable in a private context. */
  }
  return null;
}
export function useSubscriptionFilters(tab: string) {
  const { settings, subscriptions, nodes, billedTraffic, t, pushToast } = usePanel();
  const { connections, stale } = useTelemetry();
  const [params, setParams] = useSearchParams();
  const lineId = params.get('node') || '';
  const focusId = params.get('subscription') || '';
  const scoped = !!(lineId || focusId || params.has('attention') || params.has('action'));
  const [createdIds, setCreatedIds] = useState<Set<string> | null>(null);
  const scopeLabel = createdIds
    ? t('plus.created', { count: createdIds.size })
    : lineId
      ? nodes.find((n) => n.id === lineId)?.remark || t('ui.unknown')
      : focusId
        ? subscriptions.find((s) => s.id === focusId)?.name || t('ui.unknown')
        : '';
  const key = JSON.stringify(['om-sub-view', settings.webPath, settings.adminUsername]);
  const [pinned, setPinned] = useState(() => readView(key));
  const [search, setSearch] = useState('');
  const groups = useMemo(
    () => Array.from(new Set(subscriptions.map((item) => item.group || '').filter(Boolean))).sort(),
    [subscriptions],
  );
  const [group, setGroup] = useState(() => (scoped ? '' : pinned?.group || ''));
  const filterGroup = group === '-' || groups.includes(group.slice(1)) ? group : '';
  const [defaultStatus, setDefaultStatus] = useState(() => (scoped ? '' : pinned?.status || ''));
  const attention = params.has('attention')
    ? attentionFor(params.get('attention'))
    : attentionFor(defaultStatus);
  const setAttention = (value: string) => {
    setDefaultStatus('');
    const next = new URLSearchParams(params);
    if (value) next.set('attention', value);
    else next.delete('attention');
    setParams(next, { replace: true });
  };
  const isPinned = Boolean(pinned && pinned.group === filterGroup && pinned.status === attention);
  function pin() {
    const view = { group: filterGroup, status: attention };
    try {
      if (isPinned || (!attention && !filterGroup)) {
        localStorage.removeItem(key);
        setPinned(null);
        pushToast({ tone: 'success', title: t('plus.unpin') });
      } else {
        localStorage.setItem(key, JSON.stringify(view));
        setPinned(view);
        pushToast({ tone: 'success', title: t('plus.pinDone') });
      }
    } catch {
      pushToast({ tone: 'danger', title: t('plus.storageError') });
    }
  }
  const today = panelDay(settings.timezone);
  const stats = useMemo(
    () => subscriptionStats(subscriptions, nodes, stale ? [] : connections, today, billedTraffic),
    [subscriptions, nodes, connections, stale, today, billedTraffic],
  );
  const query = search.trim().toLowerCase();
  const tabSubs =
    tab === 'all' ? subscriptions : subscriptions.filter((s) => s.enabled === (tab === 'enabled'));
  const matchingNodes = new Set(
    query
      ? nodes
          .filter((n) => n.remark.toLowerCase().includes(query) || String(n.port).includes(query))
          .map((n) => n.id)
      : [],
  );
  const matches = tabSubs.filter(
    (s) =>
      (!createdIds || createdIds.has(s.id)) &&
      (!lineId || s.nodeIds.includes(lineId)) &&
      (!focusId || s.id === focusId) &&
      (!filterGroup || (filterGroup === '-' ? !s.group : s.group === filterGroup.slice(1))) &&
      (!query ||
        s.name.toLowerCase().includes(query) ||
        s.group?.toLowerCase().includes(query) ||
        s.nodeIds.some((id) => matchingNodes.has(id))),
  );
  const statuses = [
    { value: '', label: t('plus.allStatus') + ' · ' + matches.length },
    ...attentionKeys.map((value) => ({
      value,
      label:
        t(('plus.' + value) as `plus.${typeof value}`) +
        ' · ' +
        matches.filter((s) => stats.get(s.id)?.flags[value]).length,
    })),
  ];
  const visibleSubs = attention ? matches.filter((s) => stats.get(s.id)?.flags[attention]) : matches;
  if (attention === 'expiring') visibleSubs.sort((a, b) => stats.get(a.id)!.days - stats.get(b.id)!.days);
  function reset() {
    setCreatedIds(null);
    setDefaultStatus('');
    setGroup('');
    setSearch('');
    setParams({}, { replace: true });
  }
  return {
    search,
    scopeLabel,
    showCreated: (ids: string[]) => {
      reset();
      setCreatedIds(new Set(ids));
    },
    lineId,
    setSearch,
    query,
    groups,
    filterGroup,
    setFilterGroup: setGroup,
    attention,
    setAttention,
    statuses,
    pin,
    isPinned,
    hasPin: !!pinned,
    visibleSubs,
    tabSubs,
    stats,
    today,
    reset,
  };
}
