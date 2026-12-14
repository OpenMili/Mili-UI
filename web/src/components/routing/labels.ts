import { usePanel } from '@/context/PanelContext';
import type { RoutingRule, RoutingTier } from '@/types/panel';

export const scopeKeys = {
  global: 'route.sourceAll',
  node: 'route.sourceNode',
  port: 'route.sourcePort',
  subscription: 'route.sourceSub',
} as const;
export const matchKeys = {
  domain_suffix: 'route.sites',
  ip_cidr: 'route.ips',
  port: 'plus.routePorts',
  final: 'route.destAll',
  geosite: 'route.siteSet',
  geoip: 'route.ipSet',
} as const;
export type Draft = Omit<RoutingRule, 'priority' | 'hitCount' | 'id' | 'afterDefaults'>;
export function ruleName(r: RoutingRule, defaultName: string) {
  return r.id === 'rule-global-ads' && ['Block Ads (P3)', 'Block Ads'].includes(r.name)
    ? defaultName
    : r.name;
}
export function useRouteLabels() {
  const { t, nodes, subscriptions, outbounds } = usePanel();
  const inbound = new Map(nodes.map((n) => [n.id, n.remark + ' · :' + n.port]));
  const accounts = new Map(subscriptions.map((s) => [s.id, s.name]));
  const exits = new Map(outbounds.map((o) => [o.tag, o]));
  const name = (r: RoutingRule) => ruleName(r, t('route.ads'));
  const target = (scope: RoutingTier, id: string) =>
    scope === 'port' ? ':' + id : scope === 'subscription' ? accounts.get(id) : inbound.get(id);
  const source = (r: Pick<RoutingRule, 'tier' | 'targetIds'>) =>
    r.tier === 'global'
      ? t('route.sourceAll')
      : (r.targetIds ?? []).map((id) => target(r.tier, id) || id).join(', ') || t('routing.unbound');
  const exit = (tag: string) =>
    tag === 'direct'
      ? t('detail.direct')
      : tag === 'block'
        ? t('plus.routeBlock')
        : exits.get(tag)?.name || tag;
  const server = (tag: string) => (!['direct', 'block'].includes(tag) ? exits.get(tag)?.server || '' : '');
  const options = [...new Set(['direct', 'block', ...exits.keys()])].map((value) => ({
    value,
    label: [exit(value), server(value)].filter(Boolean).join(' · '),
  }));
  const individual = options.filter(
    (o) => !['direct', 'block'].includes(o.value) && exits.get(o.value)?.kind !== 'urltest',
  );
  const multiLabel = (tags: string[]) => t('plus.autoGroup') + ' · ' + tags.length;
  const ruleExit = (r: Pick<RoutingRule, 'outboundTags' | 'outboundTag'>) =>
    r.outboundTags?.length ? multiLabel(r.outboundTags) : exit(r.outboundTag);
  const members = (tags: string[]) => tags.map(exit).join(' · ');
  return {
    ruleExit,
    individual,
    members,
    multiLabel,
    name,
    source,
    exit,
    server,
    options,
    scope: (k: RoutingTier) => t(scopeKeys[k]),
    match: (k: RoutingRule['matchType']) => t(matchKeys[k]),
  };
}
