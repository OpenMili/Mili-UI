import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { initialAuxFreeNodes, initialHostStatus, initialOutbounds, initialSettings, initialVpnGateConfig, initialWarpConfig } from '@/data/mockData';
import { applyDocumentLocale, ensureLocaleLoaded, getStoredLocale, isValidLocale, LOCALE_STORAGE_KEY, storeLocale, translate, type LocaleCode, type TranslationKey } from '@/i18n';
import { applyColorScheme, getStoredPreference, getSystemTheme, toggleTwoStateTheme, type ResolvedTheme, type ThemePreference } from '@/lib/theme';
import { ApiError, apiClient, connectTelemetryWS } from '@/lib/apiClient';
import { CURRENCY_OPTIONS, formatCostPerGB, formatCurrencyAmount, formatUsdInGlobalCurrency, getCurrencyMeta, getCurrencySymbol } from '@/lib/currency';
import { formatHostPort, randomBase64Key, randomUUID } from '@/lib/utils';
import type {
  AdminApiKey, AuditLogEntry, AuxiliaryFreeNode, CoreLogEntry, CurrencyCode, CycleResetPolicy,
  DnsUpstream, HostMapping, HostStatus, IpStackMode, LiveConnection, ManagedCertificate,
  NodeCredentials, OutboundItem, PanelSettings, PanelSnapshot, PartnerWebhookEvent,
  ProviderOrder, ProvisionedResidentialProxy, ProxyNode, ProxyProtocol, ResidentialOffer, RoutingRule,
  RuleSetItem, ShareAddressMode, Subscription, TelemetryPoint, ToastItem, TrafficBillingMode,
  VpnGatePoolConfig, WarpConfig,
} from '@/types/panel';

export { CURRENCY_OPTIONS, formatCostPerGB, formatCurrencyAmount, formatUsdInGlobalCurrency, getCurrencyMeta, getCurrencySymbol };

export const calcBilledTrafficGB = (upGB: number, downGB: number, mode: TrafficBillingMode) =>
  (mode === 'bidirectional' ? 2 : 1) * Math.max(upGB, downGB);

export function calcVpsEconomics(s: PanelSettings) {
  const monthlyCost = s.vpsPrice / (s.vpsBillingCycle === 'yearly' ? 12 : s.vpsBillingCycle === 'quarterly' ? 3 : 1);
  const effectiveProxyQuotaGB = s.billingMode === 'bidirectional' ? s.monthlyQuotaGB / 2 : s.monthlyQuotaGB;
  const costPerGB = effectiveProxyQuotaGB > 0 ? monthlyCost / effectiveProxyQuotaGB : 0;
  const now = new Date();
  const expiry = new Date(s.vpsExpiresAt + 'T23:59:59').getTime();
  const daysUntilExpiry = Number.isFinite(expiry) ? Math.max(0, Math.ceil((expiry - now.getTime()) / 86400000)) : null;
  const resetDate = new Date(now.getFullYear(), now.getMonth(), s.billingResetDay);
  if (resetDate <= now) resetDate.setMonth(resetDate.getMonth() + 1);
  const daysUntilReset = Math.max(1, Math.ceil((resetDate.getTime() - now.getTime()) / 86400000));
  return { monthlyCost, effectiveProxyQuotaGB, costPerGB, daysUntilExpiry, daysUntilReset, currencySymbol: getCurrencySymbol(s.vpsCurrency), currencyCode: s.vpsCurrency };
}

export const resolveEffectiveIPv6 = (host: HostStatus, customV6?: string) =>
  customV6?.trim().replace(/^\[|\]$/g, '') || host.publicIPv6?.trim().replace(/^\[|\]$/g, '') || '';

export const isIPv6Ready = (host: HostStatus, s: PanelSettings) => Boolean(s.ipv6Enabled && resolveEffectiveIPv6(host, s.customShareHostV6));

export function resolveShareHost(host: HostStatus, mode: ShareAddressMode, customV4?: string, customV6?: string): string {
  const v4 = customV4?.trim(), v6 = resolveEffectiveIPv6(host, customV6);
  if (mode === 'ipv6') return v6 || v4 || host.publicIPv4;
  if (v4) return v4;
  return mode === 'domain' ? host.hostname || host.publicIPv4 : host.publicIPv4;
}

export function buildNodeShareUri(hostAddr: string, protocol: ProxyProtocol, port: number, remark: string, creds: NodeCredentials): string {
  const hp = formatHostPort(hostAddr, port), label = encodeURIComponent(remark || `${protocol}-${port}`);
  switch (protocol) {
    case 'vless-reality':
      return `vless://${creds.uuid || randomUUID()}@${hp}?encryption=none&flow=xtls-rprx-vision&security=reality&sni=${creds.sni || 'www.microsoft.com'}&fp=${creds.fingerprint || 'chrome'}&pbk=${encodeURIComponent(creds.publicKey || '')}&sid=${creds.shortId || 'a7f39c12'}&type=tcp#${label}`;
    case 'hysteria2':
      return `hysteria2://${encodeURIComponent(creds.password || 'om_pass')}@${hp}/?sni=${creds.sni || 'www.apple.com'}&alpn=h3#${label}`;
    case 'trojan':
      return `trojan://${encodeURIComponent(creds.password || 'om_pass')}@${hp}?security=tls&sni=${creds.sni || 'www.cloudflare.com'}#${label}`;
    case 'vmess':
      return `vmess://${btoa(unescape(encodeURIComponent(JSON.stringify({ v: '2', ps: remark || `vmess-${port}`, add: hostAddr.replace(/^\[|\]$/g, ''), port: String(port), id: creds.uuid || randomUUID(), aid: '0', net: 'ws', type: 'none', host: creds.sni || 'cdn.openmili.net', path: '/om-ws', tls: 'tls' }))))}`;
    case 'shadowsocks-2022':
      return `ss://2022-blake3-aes-128-gcm:${encodeURIComponent(creds.password || randomBase64Key().slice(0, 24))}@${hp}#${label}`;
    case 'socks5':
    case 'http':
      return creds.authEnabled && creds.username ? `${protocol}://${encodeURIComponent(creds.username)}:${encodeURIComponent(creds.password || '')}@${hp}` : `${protocol}://${hp}`;
  }
}

export interface SaveNodePayload {
  remark: string; protocol: ProxyProtocol; ipStack: IpStackMode; port: number; quotaPerCycleGB: number;
  speedLimitMbps: number; maxConcurrentIps: number; cyclePolicy: CycleResetPolicy; outboundTag: string; ruleIds: string[]; credentials: NodeCredentials;
}
export interface SaveSubscriptionPayload {
  group: string; expiresAt: string;
  name: string; nodeIds: string[]; quotaPerCycleGB: number; cyclePolicy: CycleResetPolicy; ruleIds: string[]; overrideOutboundTag: string | null; includeIpv6Nodes: boolean;
}

function prepareCycle(cycle: CycleResetPolicy, create: boolean): CycleResetPolicy {
  return {
    ...cycle, currentCycle: create ? 1 : cycle.currentCycle,
    nextResetAt: cycle.enabled && !create ? cycle.nextResetAt : null,
  };
}

function upsert<T extends { id: string }>(items: T[], item: T) {
  return items.some((x) => x.id === item.id) ? items.map((x) => x.id === item.id ? item : x) : [item, ...items];
}

function bindRules(rules: RoutingRule[], tier: 'node' | 'subscription', id: string, selected: string[]) {
  return rules.map((rule) => {
    if (rule.tier !== tier || rule.targetIds.includes(id) === selected.includes(rule.id)) return rule;
    const targetIds = selected.includes(rule.id) ? [...rule.targetIds, id] : rule.targetIds.filter((target) => target !== id);
    return { ...rule, targetIds };
  });
}

// The local no-auth preview has no login cookie. Remember its closed state
// for this tab only. A real session always comes from the server.
const previewKey = 'openmili-preview-closed';
function previewClosed() {
  try { return sessionStorage.getItem(previewKey) === '1'; } catch { return false; }
}
function usePanelState() {
  const [themePreference, setThemePrefState] = useState<ThemePreference>(() => getStoredPreference());
  const [systemTheme, setSystemTheme] = useState<ResolvedTheme>(() => getSystemTheme());
  const [locale, setLocaleState] = useState<LocaleCode>(() => getStoredLocale(initialSettings.language));
  const [localeRev, setLocaleRev] = useState(0);
  const [backendConnected, setBackendConnected] = useState(false);
  const [authChecking, setAuthChecking] = useState(true);
  const [authRequired, setAuthRequired] = useState(false);
  const [authenticated, setAuthenticated] = useState(false);
  const [twoFactorRequired, setTwoFactorRequired] = useState(false);
  const [host, setHost] = useState<HostStatus>(initialHostStatus);
  const [initTelemetry, setInitTelemetry] = useState<TelemetryPoint[]>([]);
  const [initConnections, setInitConnections] = useState<LiveConnection[]>([]);
  const [reloadingCore, setReloadingCore] = useState(false);
  const [hasPendingReload, setHasPendingReload] = useState(false);
  const [lastReloadedAt, setLastReloadedAt] = useState('');
  const [logs, setLogs] = useState<CoreLogEntry[]>([]);
  const logRevision = useRef(0);
  const replaceLogs = useCallback((entries: CoreLogEntry[] | null) => {
    logRevision.current++;
    const next = entries ?? [];
    setLogs(prev => prev.length === next.length && prev.every((entry, i) => {
      const other = next[i];
      return entry.id === other.id && entry.time === other.time && entry.level === other.level &&
        entry.module === other.module && entry.message === other.message;
    }) ? prev : next);
  }, []);
  const refreshLogs = useCallback(async (signal?: AbortSignal) => {
    const revision = logRevision.current;
    try {
      const entries = await apiClient.listLogs(signal);
      // Do not resurrect old entries after a clear, reload or a newer snapshot.
      if (!signal?.aborted && revision === logRevision.current) replaceLogs(entries);
      return true;
    } catch (error) {
      if (!signal?.aborted && error instanceof ApiError && error.status === 401) setAuthenticated(false);
      return false;
    }
  }, [replaceLogs]);
  const [nodes, setNodes] = useState<ProxyNode[]>([]);
  const [subscriptions, setSubscriptions] = useState<Subscription[]>([]);
  const [warp, setWarp] = useState<WarpConfig>(initialWarpConfig);
  const [vpngate, setVpnGate] = useState<VpnGatePoolConfig>(initialVpnGateConfig);
  const [auxFreeNodes, setAuxFreeNodes] = useState<AuxiliaryFreeNode[]>(initialAuxFreeNodes);
  const [baseOutbounds, setBaseOutbounds] = useState<OutboundItem[]>(initialOutbounds);
  const [rules, setRules] = useState<RoutingRule[]>([]);
  const [offers, setOffers] = useState<ResidentialOffer[]>([]);
  const [providerOrders, setProviderOrders] = useState<ProviderOrder[]>([]);
  const [provisionedProxies, setProvisionedProxies] = useState<ProvisionedResidentialProxy[]>([]);
  const [webhookEvents, setWebhookEvents] = useState<PartnerWebhookEvent[]>([]);
  const [settings, setSettings] = useState<PanelSettings>(() => ({ ...initialSettings, language: getStoredLocale(initialSettings.language) }));
  const [httpsPort, setHttpsPort] = useState('');
  const [certificates, setCertificates] = useState<ManagedCertificate[]>([]);
  const [dnsUpstreams, setDnsUpstreams] = useState<DnsUpstream[]>([]);
  const [hostMappings, setHostMappings] = useState<HostMapping[]>([]);
  const [ruleSets, setRuleSets] = useState<RuleSetItem[]>([]);
  const [apiKeys, setApiKeys] = useState<AdminApiKey[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditLogEntry[]>([]);
  const [toasts, setToasts] = useState<ToastItem[]>([]);

  const hydrate = useCallback((s: PanelSnapshot) => {
    setHost(s.host);
    setHttpsPort(s.httpsPort ?? '');
    if (s.host?.lastReloadedAt) setLastReloadedAt(s.host.lastReloadedAt);
    setHasPendingReload(s.host?.coreApplyStatus === 'pending' || s.host?.coreApplyStatus === 'dry-run');
    if (s.telemetry?.length) setInitTelemetry(s.telemetry);
    setInitConnections(s.connections ?? []); replaceLogs(s.logs ?? []); setNodes(s.nodes ?? []); setSubscriptions(s.subscriptions ?? []);
    setWarp(s.warp); setVpnGate(s.vpngate); setAuxFreeNodes(s.auxFreeNodes ?? []); setBaseOutbounds(s.outbounds ?? []);
    setRules(s.rules ?? []); setOffers(s.offers ?? []); setProvisionedProxies(s.provisionedProxies ?? []);
    setProviderOrders(s.providerOrders ?? []);
    setWebhookEvents(s.webhookEvents ?? []); setSettings((p) => ({ ...s.settings, language: getStoredLocale(s.settings.language || p.language) }));
    setCertificates(s.certificates ?? []); setDnsUpstreams(s.dnsUpstreams ?? []); setHostMappings(s.hostMappings ?? []);
    setRuleSets(s.ruleSets ?? []); setApiKeys(s.apiKeys ?? []); setAuditLogs(s.auditLogs ?? []);
  }, [replaceLogs]);

  useEffect(() => {
    let active = true;
    (async () => {
      try {
        const st = await apiClient.getAuthStatus();
        if (!active) return;
        if (isValidLocale(st.language)) {
          const language = getStoredLocale(st.language);
          setLocaleState(language);
          setSettings((prev) => ({ ...prev, language }));
        }
        const closed = !st.authRequired && previewClosed();
        setBackendConnected(true); setAuthRequired(st.authRequired); setAuthenticated(!closed && (st.authenticated || !st.authRequired)); setTwoFactorRequired(st.twoFactorEnabled);
        if (st.authRequired && !st.authenticated) setSettings((prev) => ({ ...prev, webPath: st.webPath }));
        if (!closed && (!st.authRequired || st.authenticated)) { const snap = await apiClient.bootstrap(); if (active) hydrate(snap); }
      } catch {
        if (active) { setBackendConnected(false); setAuthRequired(true); setAuthenticated(false); }
      } finally { if (active) setAuthChecking(false); }
    })();
    return () => { active = false; };
  }, [hydrate]);

  useEffect(() => {
    let active = true;
    void ensureLocaleLoaded(locale).then((loaded) => {
      if (!active) return;
      applyDocumentLocale(locale);
      if (loaded) setLocaleRev((r) => r + 1);
    });
    return () => { active = false; };
  }, [locale]);

  useEffect(() => {
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const onSys = (e: MediaQueryListEvent) => setSystemTheme(e.matches ? 'dark' : 'light');
    const onStore = (e: StorageEvent) => {
      if (e.key === 'color-scheme') { const n = getStoredPreference(); setThemePrefState(n); applyColorScheme(n); }
      if (e.key === LOCALE_STORAGE_KEY && isValidLocale(e.newValue)) { setLocaleState(e.newValue); setSettings((p) => ({ ...p, language: e.newValue as LocaleCode })); }
    };
    mq.addEventListener('change', onSys); window.addEventListener('storage', onStore);
    return () => { mq.removeEventListener('change', onSys); window.removeEventListener('storage', onStore); };
  }, []);

  const syncUsage = useCallback((f: import('@/lib/apiClient').TelemetryFrame) => {
    const merge = <T extends {id:string}>(items:T[], patches: (Partial<T>&{id:string})[]) => {
      const byId=new Map(patches.map(p=>[p.id,p]));let changed=false;
      const next=items.map(item=>{const patch=byId.get(item.id);if(!patch)return item;
        if ((Object.keys(patch) as (keyof T)[]).every(k=>JSON.stringify(item[k]??'')===JSON.stringify(patch[k]??'')))return item;
        changed=true;return {...item,...patch};});
      return changed?next:items;
    };
    if(f.nodeUsage)setNodes(items=>merge(items,f.nodeUsage!));
    if(f.subscriptionUsage)setSubscriptions(items=>merge(items,f.subscriptionUsage!));
    if(f.hits)setRules(items=>merge(items,Object.entries(f.hits!).map(([id,hitCount])=>({id,hitCount}))));
  },[]);
  const syncHostMeta = useCallback((next: HostStatus) => {
    if (next.coreApplyStatus) setHasPendingReload(next.coreApplyStatus !== 'applied');
    if (next.lastReloadedAt) setLastReloadedAt((prev) => (prev === next.lastReloadedAt ? prev : next.lastReloadedAt!));
    setHost((prev) => (
      prev.coreVersion === next.coreVersion && prev.coreBinaryFound === next.coreBinaryFound && prev.quotaPaused === next.quotaPaused && prev.coreRunning === next.coreRunning && prev.coreApplyStatus === next.coreApplyStatus && prev.publicIPv4 === next.publicIPv4 && prev.publicIPv6 === next.publicIPv6
      && prev.ipv4IsPrivate === next.ipv4IsPrivate && prev.inContainer === next.inContainer
        ? prev
        : next
    ));
  }, []);

  const dismissToast = useCallback((id: string) => setToasts((p) => p.filter((x) => x.id !== id)), []);
  const pushToast = useCallback((toast: Omit<ToastItem, 'id'>) => {
    const id = `t-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`;
    setToasts((p) => [...p.slice(-3), { ...toast, id }]);
    window.setTimeout(() => setToasts((p) => p.filter((x) => x.id !== id)), 3200);
  }, []);

  const t = useCallback((k: TranslationKey, vars?: Record<string, string | number>) => { void localeRev; return translate(locale, k, vars); }, [locale, localeRev]);
  const refreshBootstrap = useCallback(async () => {
    if (!backendConnected) return;
    try { hydrate(await apiClient.bootstrap()); }
    catch (error) {
      if (error instanceof ApiError && error.status === 401) setAuthenticated(false);
      else pushToast({ tone: 'warning', title: t('ux.offline') });
    }
  }, [backendConnected, hydrate, pushToast, t]);
  const onErr = useCallback((err: unknown, label: string) => {
    const saved = err instanceof ApiError && err.saved;
    if (saved) setHasPendingReload(true);
    pushToast({ tone: saved ? 'warning' : 'danger', title: saved ? t('ux.pending') : label, detail: !saved && err instanceof Error ? err.message : undefined });
    void refreshBootstrap();
  }, [pushToast, refreshBootstrap, t]);

  const confirmChange = async <T,>(request: Promise<T>, apply: (item: T) => void, label: string) => {
    try { apply(await request); return true; }
    catch (error) { onErr(error, label); return false; }
  };

  const refreshMarketplaceOffers = useCallback(async () => {
    if (!backendConnected) return;
    try { setOffers(await apiClient.listOffers()); }
    catch (error) { onErr(error, t('outbounds.paidMarket')); }
  }, [backendConnected, onErr, t]);

  const resolvedTheme: ResolvedTheme = themePreference === 'system' ? systemTheme : themePreference;
  const billingMultiplier: 1 | 2 = settings.billingMode === 'bidirectional' ? 2 : 1;
  const billedTraffic = useCallback((u: number, d: number) => calcBilledTrafficGB(u, d, settings.billingMode), [settings.billingMode]);
  const scaleTrafficGB = useCallback((gb: number) => Number((gb * billingMultiplier).toFixed(1)), [billingMultiplier]);
  const vpsEconomics = useMemo(() => calcVpsEconomics(settings), [settings]);
  const effectiveIPv6 = useMemo(() => resolveEffectiveIPv6(host, settings.customShareHostV6), [host, settings.customShareHostV6]);
  const ipv6Ready = Boolean(settings.ipv6Enabled && effectiveIPv6);
  const formatMoney = useCallback((n: number, d?: number) => formatCurrencyAmount(n, settings.vpsCurrency, d), [settings.vpsCurrency]);
  const formatUsd = useCallback((n: number, d?: number) => formatUsdInGlobalCurrency(n, settings.vpsCurrency, d), [settings.vpsCurrency]);

  const outbounds = useMemo<OutboundItem[]>(() => {
    const free: OutboundItem[] = [];
    if (warp.enabled) free.push({ id: 'free-warp', tag: 'free-warp', name: `Cloudflare WARP (${warp.mode.toUpperCase()})`, kind: 'free-warp', server: warp.endpoint, region: warp.exitRegion, countryCode: 'CF', latencyMs: warp.latencyMs, status: 'online', source: 'free', monthlyTrafficGB: 0 });
    if (vpngate.enabled) vpngate.nodes.filter((n) => n.active && n.bridgePort).forEach((n) => free.push({ id: `free-${n.id}`, tag: `vpngate-${n.countryCode.toLowerCase()}-${n.id.slice(-1)}`, name: `VPNGate ${n.country} (${n.protocol})`, kind: 'free-vpngate', server: `127.0.0.1:${n.bridgePort}`, region: n.country, countryCode: n.countryCode, latencyMs: n.pingMs, status: 'online', source: 'free', monthlyTrafficGB: 0 }));
    auxFreeNodes.filter((a) => a.enabled).forEach((a) => free.push({ id: `free-${a.id}`, tag: `free-${a.id}`, name: `${a.name} (${a.exitCountry})`, kind: `free-${a.id}`, server: a.localSocksAddr, region: a.exitCountry, countryCode: a.countryCode, latencyMs: a.latencyMs, status: 'online', source: 'free', monthlyTrafficGB: 0 }));
    return [...baseOutbounds, ...free];
  }, [baseOutbounds, warp, vpngate, auxFreeNodes]);

  const selectableOutbounds = useMemo(() => outbounds.filter((o) => o.kind !== 'block'), [outbounds]);
  const pickRandomFreePort = useCallback(() => {
    const used = new Set([settings.listenPort, Number(httpsPort), ...nodes.map((n) => n.port)]);
    for (let i = 0; i < 64; i++) { const p = Math.floor(10000 + Math.random() * 50000); if (!used.has(p)) return p; }
    let fallback = 10000;
    while (used.has(fallback)) fallback++;
    return fallback;
  }, [nodes, settings.listenPort, httpsPort]);
  useEffect(() => {
    const onStatus = (event: Event) => {
      const status = (event as CustomEvent<HostStatus['coreApplyStatus']>).detail;
      if (!status) return;
      setHasPendingReload(status !== 'applied');
      setHost((prev) => ({ ...prev, coreApplyStatus: status, coreRunning: status === 'pending' ? prev.coreRunning : status === 'applied' }));
    };
    window.addEventListener('openmili:core-status', onStatus);
    return () => window.removeEventListener('openmili:core-status', onStatus);
  }, []);
  const setThemePreference = useCallback((pref: ThemePreference) => { applyColorScheme(pref); setThemePrefState(pref); }, []);
  const toggleThemeQuick = useCallback(() => setThemePrefState((p) => toggleTwoStateTheme(p)), []);
  const setLocale = useCallback((next: LocaleCode) => {
    storeLocale(next); applyDocumentLocale(next); setLocaleState(next); setSettings((p) => ({ ...p, language: next }));
    if (backendConnected && authenticated) void apiClient.updateSettings({ language: next }).catch(() => undefined);
  }, [backendConnected, authenticated]);
  const reloadCore = useCallback(async () => {
    if (reloadingCore || !backendConnected) return;
    setReloadingCore(true);
    try {
      const result = await apiClient.reloadCore();
      replaceLogs(result.logs ?? []);
      if (result.host) syncHostMeta(result.host);
      const applied = result.host?.coreApplyStatus === 'applied' && result.host.coreRunning;
      pushToast({ tone: applied ? 'success' : 'warning', title: applied ? t('toast.coreReloaded') : t('ux.pending') });
    } catch (error) { onErr(error, t('nav.reloadCore')); }
    finally { setReloadingCore(false); }
  }, [backendConnected, reloadingCore, syncHostMeta, replaceLogs, onErr, pushToast, t]);
  const setBillingMode = useCallback(async (mode: TrafficBillingMode) => {
    if (!backendConnected) return;
    try { setSettings(await apiClient.updateSettings({ billingMode: mode })); }
    catch (e) { onErr(e, t('settings.billingLabel')); return; }
    pushToast({ tone: 'info', title: mode === 'unidirectional' ? t('toast.billingSwitchedUni') : t('toast.billingSwitchedBi') });
  }, [backendConnected, onErr, pushToast, t]);
  const setGlobalCurrency = useCallback(async (code: CurrencyCode) => {
    const oldMeta = getCurrencyMeta(settings.vpsCurrency);
    const newMeta = getCurrencyMeta(code);
    const convertedPrice = Number(((settings.vpsPrice / oldMeta.rateFromUsd) * newMeta.rateFromUsd).toFixed(newMeta.zeroDecimal ? 0 : 2));
    if (!backendConnected) return;
    try { setSettings(await apiClient.updateSettings({ vpsCurrency: code, vpsPrice: convertedPrice })); }
    catch (e) { onErr(e, t('settings.currencyLabel')); return; }
    pushToast({ tone: 'info', title: t('toast.currencySwitched', { currency: `${newMeta.code} (${newMeta.symbol})` }) });
  }, [backendConnected, onErr, pushToast, settings.vpsCurrency, settings.vpsPrice, t]);
  const toggleVpnGateNode = useCallback(async (nodeId: string) => {
    if (!backendConnected) return;
    try { setVpnGate(await apiClient.toggleVpnGateNode(nodeId)); } catch (e) { onErr(e, 'VPNGate'); }
  }, [backendConnected, onErr]);
  const fetchLiveSingBoxJson = useCallback(async () => {
    if (!backendConnected) return null;
    try { return (await apiClient.getConfigPreview()).json; } catch { return null; }
  }, [backendConnected]);
  const refreshAuditLogs = useCallback(async () => {
    if (backendConnected) try { setAuditLogs((await apiClient.listAuditLogs()) ?? []); } catch {}
  }, [backendConnected]);

  return {
    themePreference, systemTheme, resolvedTheme, setThemePreference, toggleThemeQuick, locale, setLocale,
    t, backendConnected, authChecking, authRequired, authenticated, twoFactorRequired,
    loginWithPassword: async (u: string, p: string, totp?: string) => { await apiClient.login(u, p, totp); hydrate(await apiClient.bootstrap()); setAuthenticated(true); },
    logoutSession: async () => {
      try {
        if (authRequired) await apiClient.logout();
        else { try { sessionStorage.setItem(previewKey, '1'); } catch { /* storage unavailable */ } }
        setToasts([]);
        setAuthenticated(false);
      } catch (error) { onErr(error, t('login.logout')); }
    },
    resumePreview: async () => {
      if (authRequired) return;
      const snap = await apiClient.bootstrap();
      try { sessionStorage.removeItem(previewKey); } catch { /* storage unavailable */ }
      hydrate(snap);
      setAuthenticated(true);
    },
    host, initTelemetry, initConnections, syncHostMeta, syncUsage, reloadingCore, hasPendingReload, lastReloadedAt, reloadCore,
    probeHostUnlocks: async () => {
      if (!backendConnected) return;
      try { const r = await apiClient.probeUnlocks(); setHost((p) => ({ ...p, hostUnlocks: r.hostUnlocks })); pushToast({ tone: 'success', title: t('toast.unlocksRefreshed') }); }
      catch (e) { onErr(e, t('overview.recheck')); }
    },
    onErr,
    logs, refreshLogs,
    clearLogs: () => confirmChange(apiClient.clearLogs(), () => replaceLogs([]), t('overview.clearLogs')),
    billedTraffic, scaleTrafficGB, billingMultiplier, vpsEconomics, formatMoney, formatUsd, effectiveIPv6, ipv6Ready,
    setBillingMode, setGlobalCurrency,
    nodes,
    nodeShareUri: (n: ProxyNode, mode?: ShareAddressMode) => {
      const preferred = n.ipStack === 'v6' && ipv6Ready ? 'ipv6' : settings.defaultShareAddress;
      const m = mode ?? (preferred === 'ipv6' && (n.ipStack === 'v4' || !ipv6Ready) ? 'ipv4' : preferred);
      const shareHost = resolveShareHost(host, m, settings.customShareHost, settings.customShareHostV6);
      if (n.protocol === 'shadowsocks-2022' && n.shareUri) {
        try {
          const link = new URL(n.shareUri);
          if (link.protocol === 'ss:' && link.password) {
            const bareHost = shareHost.replace(/^\[|\]$/g, '');
            link.hostname = bareHost.includes(':') ? `[${bareHost}]` : bareHost;
            return link.href;
          }
        } catch { /* Use the standalone credential for older snapshots. */ }
      }
      return buildNodeShareUri(shareHost, n.protocol, n.port, n.remark, n.credentials);
    },
    saveNode: async (id: string | null, payload: SaveNodePayload) => {
      const previous = nodes.find((n) => n.id === id);
      const cyclePolicy = prepareCycle(payload.cyclePolicy, !id);
      const tag = previous && previous.protocol === payload.protocol && previous.port === payload.port
        ? previous.tag : undefined;
      const values = { ...payload, tag, cyclePolicy, remark: payload.remark.trim() || previous?.remark || '' };
      const saved = id ? await apiClient.updateNode(id, { ...previous, ...values }) : await apiClient.createNode(values);
      setNodes((current) => upsert(current, saved));
      setRules((current) => bindRules(current, 'node', saved.id, saved.ruleIds ?? []));
      return saved;
    },
    changeNodes: async (ids: string[], changes: { enabled?: boolean; outboundTag?: string }) => {
      const updated = await apiClient.changeNodes(ids, changes);
      const byId = new Map(updated.map((node) => [node.id, node]));
      setNodes((current) => current.map((node) => byId.get(node.id) ?? node));
      return updated;
    },
    cloneNode: async (id: string) => {
      try {
        const saved = await apiClient.cloneNode(id);
        setNodes((current) => upsert(current, saved));
        pushToast({ tone: 'success', title: saved.remark, detail: String(saved.port) });
      } catch (error) { onErr(error, t('ux.clone')); }
    },
    resetNodeTraffic: async (id: string) => {
      try {
        const saved = await apiClient.resetNodeTraffic(id);
        setNodes((current) => upsert(current, saved));
        pushToast({ tone: 'success', title: t('nodes.clearTraffic') });
      } catch (error) { onErr(error, t('nodes.clearTraffic')); }
    },
    deleteNode: async (id: string) => {
      try {
        await apiClient.deleteNode(id);
        setNodes((current) => current.filter((n) => n.id !== id));
        setSubscriptions((current) => current.map((s) => ({ ...s, nodeIds: s.nodeIds.filter((x) => x !== id) })));
        setRules((current) => bindRules(current, 'node', id, []));
      } catch (error) { onErr(error, t('common.delete')); }
    },
    resetNodeCredentials: async (id: string, opts?: { resetPort?: boolean; resetSni?: boolean }): Promise<ProxyNode | null> => {
      const target = nodes.find((n) => n.id === id); if (!target) return null;
      if (!backendConnected) return null;
      try {
        const s = await apiClient.resetNodeCredentials(id, opts || {});
        setNodes((p) => p.map((n) => (n.id === id ? s : n)));
        pushToast({ tone: 'success', title: t('nodes.resetKick'), detail: `${s.remark} :${s.port}` });
        return s;
      } catch (e) { onErr(e, t('nodes.resetKick')); return null; }
    },
    pickRandomFreePort, subscriptions,
    subscriptionUrl: (sub: Subscription, format = 'auto', ip = 'auto') => {
      const url = new URL('/sub/' + encodeURIComponent(sub.token), window.location.origin);
      const cert = certificates.find((c) => c.id === (settings.subCertId || settings.panelCertId));
      if (cert && cert.status !== 'error' && !cert.domain.startsWith('*.') && (url.protocol === 'https:' || httpsPort)) {
        if (url.protocol === 'http:') {
          url.protocol = 'https:';
          url.port = httpsPort;
        }
        url.hostname = cert.domain;
      }
      if (format !== 'auto') url.searchParams.set('target', format);
      if (ip !== 'auto') url.searchParams.set('ip', ip);
      return url.href;
    },
    saveSubscription: async (id: string | null, payload: SaveSubscriptionPayload) => {
      const previous = subscriptions.find((s) => s.id === id);
      const values = { ...payload, cyclePolicy: prepareCycle(payload.cyclePolicy, !id) };
      const saved = id ? await apiClient.updateSubscription(id, { ...previous, ...values }) : await apiClient.createSubscription(values);
      setSubscriptions((current) => upsert(current, saved));
      setRules((current) => bindRules(current, 'subscription', saved.id, saved.ruleIds ?? []));
      // Detaching the final subscriber can pause a listener without independent credentials.
      if (nodes.some((n) => n.protocol === 'shadowsocks-2022' || (['http','socks5'].includes(n.protocol)&&!n.credentials.authEnabled))) await refreshBootstrap();
      return saved;
    },
    createSubscriptionBatch: async (payload: SaveSubscriptionPayload, count: number) => {
      const created = await apiClient.createSubscriptionBatch({ ...payload, cyclePolicy: prepareCycle(payload.cyclePolicy, true) }, count);
      const ids = new Set(created.map((item) => item.id));
      setSubscriptions((current) => [...created, ...current.filter((item) => !ids.has(item.id))]);
      if (payload.ruleIds.length || nodes.some((n) => n.protocol === 'shadowsocks-2022')) await refreshBootstrap();
      return created;
    },
    batchSubscriptions: async (patch: import('@/lib/apiClient').SubscriptionBatch) => {
      const changed = await apiClient.batchSubscriptions(patch);
      const byId = new Map(changed.map((item) => [item.id, item]));
      setSubscriptions((prev) => prev.map((item) => byId.get(item.id) ?? item));
      if (patch.nodeAction || nodes.some((n) => n.protocol === 'shadowsocks-2022')) await refreshBootstrap();
    },
    toggleSubscription: async (id: string) => {
      try {
        const saved = await apiClient.toggleSubscription(id);
        setSubscriptions((current) => upsert(current, saved));
        await refreshBootstrap();
      } catch (error) { onErr(error, t('common.enable')); }
    },
    deleteSubscription: async (id: string) => {
      try {
        await apiClient.deleteSubscription(id);
        setSubscriptions((current) => current.filter((s) => s.id !== id));
        await refreshBootstrap();
      } catch (error) { onErr(error, t('common.delete')); }
    },
    resetSubscriptionToken: async (id: string) => {
      try {
        const saved = await apiClient.resetSubscriptionToken(id);
        setSubscriptions((current) => upsert(current, saved));
        return saved;
      } catch (error) { onErr(error, t('common.reset')); return null; }
    },
    warp,
    updateWarp: async (patch: Partial<WarpConfig>) => {
      const stack = patch.endpointStack ?? warp.endpointStack;
      const endpoint = patch.endpoint ?? (patch.endpointStack && patch.endpointStack !== warp.endpointStack ? (stack === 'ipv6' ? '[2606:4700:d0::a29f:c001]:2408' : '162.159.193.10:2408') : warp.endpoint);
      const next: WarpConfig = { ...warp, ...patch, endpoint, latencyMs: (patch.enabled ?? warp.enabled) ? patch.latencyMs ?? warp.latencyMs : null };
      if (!await confirmChange(apiClient.updateWarp(next), setWarp, 'WARP')) return;
      if (typeof patch.enabled === 'boolean') pushToast({ tone: patch.enabled ? 'success' : 'info', title: `WARP ${patch.enabled ? 'ON' : 'OFF'}` });
    },
    scanWarpEndpoint: async () => { if (!backendConnected) return; try { const u = await apiClient.scanWarp(); setWarp(u); pushToast({ tone: 'success', title: u.latencyMs == null ? u.endpoint : `${u.endpoint} (${u.latencyMs} ms)` }); } catch (e) { onErr(e, 'WARP'); } },
    vpngate,
    updateVpnGate: (patch: Partial<VpnGatePoolConfig>) => {
      const next: VpnGatePoolConfig = { ...vpngate, ...patch, nodes: patch.enabled === false ? vpngate.nodes.map((n) => ({ ...n, active: false, bridgePort: null })) : patch.nodes ?? vpngate.nodes };
      void confirmChange(apiClient.updateVpnGate(next), setVpnGate, 'VPNGate');
    },
    fetchVpnGateNodes: async () => { if (!backendConnected) return; try { const u = await apiClient.fetchVpnGate(); setVpnGate(u); pushToast({ tone: 'success', title: `VPNGate (${u.nodes.length})` }); } catch (e) { onErr(e, 'VPNGate'); } },
    toggleVpnGateNode,
    auxFreeNodes,
    toggleAuxFreeNode: (id: AuxiliaryFreeNode['id']) => confirmChange(apiClient.toggleAuxFree(id), setAuxFreeNodes, id),
    setAuxFreeCountry: (id: AuxiliaryFreeNode['id'], countryLabel: string, countryCode: string) =>
      confirmChange(apiClient.setAuxFreeCountry(id, countryLabel, countryCode), setAuxFreeNodes, id),
    outbounds, selectableOutbounds,
    saveOutbound: async (id: string | null, payload: Omit<OutboundItem, 'id' | 'monthlyTrafficGB'>) => {
      const previous = baseOutbounds.find((o) => o.id === id);
      const saved = id ? await apiClient.updateOutbound(id, { ...previous, ...payload }) : await apiClient.addOutbound(payload);
      setBaseOutbounds((current) => upsert(current, saved));
      return saved;
    },
    deleteOutbound: async (id: string) => {
      try {
        if (backendConnected) await apiClient.deleteOutbound(id);
        setBaseOutbounds((items) => items.filter((item) => item.id !== id));
        pushToast({ tone: 'warning', title: t('common.delete') });
      } catch (error) { onErr(error, t('common.delete')); }
    },
    probeAllOutbounds: async () => { if (!backendConnected) return; try { setBaseOutbounds(await apiClient.probeOutbounds()); pushToast({ tone: 'success', title: t('outbounds.probeBtn') }); } catch (e) { onErr(e, t('outbounds.probeBtn')); } },
    rules,
    saveRule: async (id: string | null, payload: Omit<RoutingRule, 'id' | 'priority' | 'hitCount'>) => {
      const previous = rules.find((r) => r.id === id);
      const saved = id ? await apiClient.updateRule(id, { ...previous, ...payload }) : await apiClient.createRule(payload);
      setRules((current) => upsert(current, saved).sort((a,b)=>a.priority-b.priority));
      return saved;
    },
    toggleRule: async (id: string) => {
      try {
        const saved = await apiClient.toggleRule(id);
        setRules((current) => upsert(current, saved));
      } catch (error) { onErr(error, t('common.enable')); }
    },
    moveRule: async (id: string, move: Parameters<typeof apiClient.moveRule>[1]) => {
      try { setRules(await apiClient.moveRule(id, move)); } catch (e) { onErr(e, t('nav.routing')); }
    },
    batchRules: async (batch: Parameters<typeof apiClient.batchRules>[0]) => {
      const result = await apiClient.batchRules(batch);
      setRules(result.rules);
      if (batch.action === 'delete') {
        const ids = new Set(batch.ids);
        const unbind = <T extends { ruleIds: string[] }>(item: T) => ({...item, ruleIds: (item.ruleIds ?? []).filter(id => !ids.has(id))});
        setNodes(current => current.map(unbind));
        setSubscriptions(current => current.map(unbind));
      }
      return result;
    },
    resetRules: async () => {
      const defaults=await apiClient.resetRules();
      setRules(defaults);
      setNodes(current => current.map(n=>({...n,ruleIds:[]})));
      setSubscriptions(current=>current.map(s=>({...s,ruleIds:[]})));
    },
    deleteRule: async (id: string) => {
      try {
        await apiClient.deleteRule(id);
        setRules((items) => items.filter((r) => r.id !== id));
        pushToast({ tone: 'warning', title: t('common.delete') });
      } catch (e) { onErr(e, t('common.delete')); }
    },
    offers, provisionedProxies, webhookEvents,
    providerOrders,
    refreshMarketplaceOffers,
    purchaseResidentialOffer: async (offer: ResidentialOffer, bindNodeId: string) => {
      if (!backendConnected) return false;
      try {
        const order = await apiClient.purchaseOffer(offer.skuId, bindNodeId === 'none' ? '' : bindNodeId);
        setProviderOrders((current) => [order, ...current.filter((item) => item.id !== order.id)]);
        return true;
      } catch (error) { onErr(error, offer.providerName); return false; }
    },
    rotateResidentialProxyIp: async (id: string) => {
      if (!backendConnected) return;
      try {
        await apiClient.rotateResidentialProxy(id);
        await refreshBootstrap();
        pushToast({ tone: 'success', title: t('outbounds.rotateIpBtn') });
      } catch (error) { onErr(error, t('outbounds.rotateIpBtn')); }
    },
    renewResidentialProxy: async (id: string) => {
      if (!backendConnected) return;
      try {
        const order = await apiClient.renewResidentialProxy(id);
        setProviderOrders((current) => [order, ...current.filter((item) => item.id !== order.id)]);
      } catch (error) { onErr(error, t('outbounds.renewBtn')); }
    },
    settings,
    updateSettings: async (patch: Partial<PanelSettings> & { newPassword?: string; totpCode?: string }) => {
      try {
        const saved = await apiClient.updateSettings(patch);
        setSettings(saved);
        if (patch.language) {
          storeLocale(saved.language); applyDocumentLocale(saved.language); setLocaleState(saved.language);
        }
        const credentialsChanged = Boolean(patch.newPassword) ||
          ('adminUsername' in patch && saved.adminUsername !== settings.adminUsername) ||
          ('twoFactorEnabled' in patch && saved.twoFactorEnabled !== settings.twoFactorEnabled) ||
          (Boolean(patch.twoFactorSecret) && patch.twoFactorSecret !== settings.twoFactorSecret);
        if (credentialsChanged && authRequired) {
          setTwoFactorRequired(saved.twoFactorEnabled);
          setAuthenticated(false);
        } else if ('customShareHost' in patch || 'customShareHostV6' in patch || 'ipv6Enabled' in patch || 'defaultShareAddress' in patch) {
          await refreshBootstrap();
        }
        pushToast({ tone: 'success', title: t('toast.settingsSaved') });
        return true;
      } catch (e) { onErr(e, t('common.save')); return false; }
    },
    sendTestAlert: async (override?: { telegramEnabled?: boolean; telegramBotToken?: string; telegramChatId?: string; webhookUrl?: string }) => {
      if (!backendConnected) return true;
      try { await apiClient.sendTestAlert(override); pushToast({ tone: 'success', title: t('settings.sendTestBtn') }); return true; }
      catch (e) { onErr(e, t('settings.sendTestBtn')); return false; }
    },
    fetchLiveSingBoxJson,
    refreshBootstrap,
    importBackupJson: async (raw: string) => {
      if (!backendConnected) return false;
      try {
        const parsed = JSON.parse(raw);
        if (!parsed || Array.isArray(parsed) || typeof parsed !== 'object') { pushToast({ tone: 'danger', title: t('toast.backupImportErr') }); return false; }
        await apiClient.importBackup(parsed);
        pushToast({ tone: 'success', title: t('toast.backupImported') });
        void apiClient.getAuthStatus().then((status) => {
          setTwoFactorRequired(status.twoFactorEnabled);
          setAuthenticated(status.authenticated);
          if (status.authenticated || !status.authRequired) void refreshBootstrap();
        }).catch(() => undefined);
        return true;
      } catch (e) { onErr(e, t('toast.backupImportErr')); return false; }
    },
    certificates,
    issueCertificate: async (payload: { domain: string; method: ManagedCertificate['method']; dnsProvider?: ManagedCertificate['dnsProvider']; dnsApiToken?: string; ca: ManagedCertificate['ca']; keyType: ManagedCertificate['keyType']; manualCert?: string; manualKey?: string }) => {
      if (!backendConnected) throw new Error(t('ux.offline'));
      const saved = await apiClient.issueCertificate(payload);
      setCertificates((items) => upsert(items, saved));
      pushToast({ tone: 'success', title: saved.domain, detail: saved.certPath });
    },
    renewCertificate: async (id: string) => { if (!backendConnected) return; try { const r = await apiClient.renewCertificate(id); setCertificates((p) => p.map((c) => (c.id === id ? r : c))); pushToast({ tone: 'success', title: r.domain }); } catch (e) { onErr(e, t('settings.certRenew')); } },
    toggleCertAutoRenew: (id: string) => confirmChange(apiClient.toggleCertAutoRenew(id),
      (cert) => setCertificates((items) => upsert(items, cert)), t('settings.certRenew')),
    deleteCertificate: (id: string) => { if (backendConnected) void apiClient.deleteCertificate(id).then(() => { setCertificates((p) => p.filter((c) => c.id !== id)); pushToast({ tone: 'warning', title: t('common.delete') }); }).catch((e) => pushToast({ tone: 'danger', title: e instanceof Error ? e.message : 'Cert in use' })); },
    dnsUpstreams,
    addDnsUpstream: async (payload: Omit<DnsUpstream, 'id'>) => {
      const saved = await apiClient.addDnsUpstream(payload);
      setDnsUpstreams((items) => upsert(items, saved));
    },
    toggleDnsUpstream: (id: string) => confirmChange(apiClient.toggleDnsUpstream(id),
      (item) => setDnsUpstreams((items) => upsert(items, item)), 'DNS'),
    deleteDnsUpstream: (id: string) => confirmChange(apiClient.deleteDnsUpstream(id),
      () => setDnsUpstreams((items) => items.filter((d) => d.id !== id)), t('common.delete')),
    hostMappings,
    addHostMapping: (domain: string, ip: string) => confirmChange(apiClient.addHostMapping(domain.trim(), ip.trim()),
      (item) => setHostMappings((items) => upsert(items, item)), domain),
    deleteHostMapping: (id: string) => confirmChange(apiClient.deleteHostMapping(id),
      () => setHostMappings((items) => items.filter((h) => h.id !== id)), t('common.delete')),
    ruleSets,
    addRuleSet: async (payload: Pick<RuleSetItem, 'tag' | 'format' | 'url'>) => {
      const saved = await apiClient.addRuleSet(payload);
      setRuleSets((items) => upsert(items, saved));
    },
    updateAllRuleSets: async () => { if (!backendConnected) return; try { setRuleSets(await apiClient.updateAllRuleSets()); pushToast({ tone: 'success', title: t('plus.verifiedRules') }); } catch (e) { onErr(e, t('plus.verifiedRules')); } },
    deleteRuleSet: (id: string) => confirmChange(apiClient.deleteRuleSet(id),
      () => setRuleSets((items) => items.filter((r) => r.id !== id)), t('common.delete')),
    apiKeys,
    setKeyDisabled: (id:string,disabled:boolean)=>confirmChange(apiClient.setKeyDisabled(id,disabled),key=>setApiKeys(prev=>upsert(prev,key)),t('settings.apiKeysTitle')),
    createApiKey: async (name: string, scope: AdminApiKey['scope'],expiresAt:string) => { const res = await apiClient.createApiKey(name.trim(), scope,expiresAt); setApiKeys((p) => [res.key, ...p]); pushToast({ tone: 'success', title: res.key.name }); return res.secret; },
    revokeApiKey: (id: string) => confirmChange(apiClient.deleteApiKey(id),
      () => setApiKeys((items) => items.filter((k) => k.id !== id)), t('settings.revokeBtn')),
    auditLogs,
    refreshAuditLogs,
    clearAuditLogs: () => confirmChange(apiClient.clearAuditLogs(), () => setAuditLogs([]), t('settings.clearAuditBtn')),
    toasts, pushToast, dismissToast,
  };
}

type PanelContextValue = ReturnType<typeof usePanelState>;
const PanelContext = createContext<PanelContextValue | null>(null);

interface TelemetryContextValue {
  stale: boolean;
  liveHost: HostStatus;
  telemetry: TelemetryPoint[];
  connections: LiveConnection[];
  closeConnection: (id: string) => void;
  closeAllConnections: () => void;
}
const TelemetryContext = createContext<TelemetryContextValue | null>(null);

function TelemetryProvider({ children }: { children: React.ReactNode }) {
  const { backendConnected, authenticated, host, initTelemetry, initConnections, syncHostMeta, syncUsage, onErr, t } = usePanel();
  const [stale, setStale] = useState(false);
  const [liveHost, setLiveHost] = useState<HostStatus>(host);
  const [telemetry, setTelemetry] = useState<TelemetryPoint[]>(initTelemetry);
  const [connections, setConnections] = useState<LiveConnection[]>(initConnections);

  useEffect(() => { setLiveHost(host); }, [host]);
  useEffect(() => { if (initTelemetry.length) setTelemetry(initTelemetry); }, [initTelemetry]);
  useEffect(() => { setConnections(initConnections); }, [initConnections]);

  useEffect(() => {
    if (!backendConnected || !authenticated) return;
    setStale(false);
    return connectTelemetryWS((f) => {
      setStale(false);
      if (f.host) { setLiveHost(f.host); syncHostMeta(f.host); }
      if (f.connections) setConnections(f.connections);
      if (f.nodeUsage || f.subscriptionUsage || f.hits) syncUsage(f);
      if (f.point) {
        const point = f.point;
        setTelemetry((previous) => previous.at(-1)?.time === point.time
          ? [...previous.slice(0, -1), point]
          : [...previous.slice(-35), point]);
      }
    }, () => setStale(true));
  }, [backendConnected, authenticated, syncHostMeta, syncUsage]);

  const closeConnection = useCallback((id: string) => {
    if (backendConnected) void apiClient.closeConnection(id)
      .then(() => setConnections((p) => p.filter((c) => c.id !== id)))
      .catch((e) => onErr(e, t('common.close')));
  }, [backendConnected, onErr, t]);

  const closeAllConnections = useCallback(() => {
    if (backendConnected) void apiClient.closeAllConnections()
      .then(() => setConnections([]))
      .catch((e) => onErr(e, t('overview.disconnectAll')));
  }, [backendConnected, onErr, t]);

  const val = useMemo<TelemetryContextValue>(() => ({
    liveHost, telemetry, connections, stale, closeConnection, closeAllConnections,
  }), [liveHost, telemetry, connections, stale, closeConnection, closeAllConnections]);

  return <TelemetryContext.Provider value={val}>{children}</TelemetryContext.Provider>;
}

export function PanelProvider({ children }: { children: React.ReactNode }) {
  const state = usePanelState();
  return (
    <PanelContext.Provider value={state}>
      <TelemetryProvider>{children}</TelemetryProvider>
    </PanelContext.Provider>
  );
}

export function usePanel(): PanelContextValue {
  const ctx = useContext(PanelContext);
  if (!ctx) throw new Error('usePanel must be used within PanelProvider');
  return ctx;
}

export function useTelemetry(): TelemetryContextValue {
  const ctx = useContext(TelemetryContext);
  if (!ctx) throw new Error('useTelemetry must be used within PanelProvider');
  return ctx;
}
