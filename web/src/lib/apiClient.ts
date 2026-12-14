import type {
  AdminApiKey, AuditLogEntry, AuxiliaryFreeNode, CoreLogEntry, DnsUpstream, HostMapping,
  HostStatus, HostUnlock, LiveConnection, ManagedCertificate, OutboundItem, PanelSettings,
  PanelSnapshot, ProviderOrder, ProxyNode, ResidentialOffer, RoutingRule,
  RuleSetItem, Subscription, TelemetryPoint, VpnGatePoolConfig, WarpConfig,
} from '@/types/panel';

export interface ReleaseInfo {
  current: string;
  latest?: string;
  state: 'current' | 'available' | 'ahead' | 'missing' | 'unknown' | 'checking' | 'error';
  problem?: 'network' | 'unpublished' | 'limited' | 'invalid' | 'source';
  checkedAt?: string;
}
export interface CoreVersions {
  versions: string[];
  arch: string;
  problem?: ReleaseInfo['problem'];
}
export interface ReleaseDownload {
  component: 'panel' | 'core';
  version: string;
  platform?: string;
  url: string;
  sha256?: string;
}
export interface DownloadList {
  mirror?: string;
  platform: string;
  files: ReleaseDownload[];
  problem?: ReleaseInfo['problem'];
}
export interface UpdateReport {
  edition?: 'full' | 'lite';
  docker?: 'managed' | 'external';
  coreTarget?: string;
  panel: ReleaseInfo;
  core: ReleaseInfo;
  managed: boolean;
  bundledCore: boolean;
  checking: boolean;
  checkedAt?: string;
  repository?: string;
}
export interface AuthStatusResponse {
  language?: string;
  authRequired: boolean;
  authenticated: boolean;
  username?: string;
  twoFactorEnabled: boolean;
  webPath: string;
  version: string;
}

export interface TelemetryFrame {
  subscriptionUsage?: Pick<Subscription,'id'|'enabled'|'pauseReason'|'usedUpGB'|'usedDownGB'|'cyclePolicy'|'expiresAt'>[];
  nodeUsage?: Pick<ProxyNode,'id'|'enabled'|'usedUpGB'|'usedDownGB'|'cyclePolicy'>[];
  hits?: Record<string,number>;
  host?: HostStatus;
  point?: TelemetryPoint;
  connections?: LiveConnection[];
}

export class ApiError extends Error {
  constructor(public status: number, message: string, public saved = false) {
    super(message);
  }
}

async function req<T>(path: string, method = 'GET', body?: unknown, signal?: AbortSignal): Promise<T> {
  const res = await fetch(path, {
    method, signal,
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    ...(body !== undefined ? { body: JSON.stringify(body) } : {}),
  });
  const applyStatus = res.headers.get('X-OpenMili-Core-Status');
  if (applyStatus) window.dispatchEvent(new CustomEvent('openmili:core-status', { detail: applyStatus }));
  if (!res.ok) {
    let msg = res.statusText;
    let saved = false;
    try {
      const body = (await res.json()) as { error?: string; saved?: boolean };
      if (body.error) msg = body.error;
      saved = Boolean(body.saved);
    } catch {}
    throw new ApiError(res.status, msg, saved);
  }
  if (res.status === 204) return undefined as T;
  return (res.headers.get('content-type') || '').includes('application/json')
    ? ((await res.json()) as T)
    : ((await res.text()) as unknown as T);
}

const enc = encodeURIComponent;

export type RuleBatch =
  | { action: 'create'; rules: Omit<RoutingRule, 'id' | 'priority' | 'hitCount' | 'afterDefaults'>[] }
  | { action: 'enable' | 'disable'; ids: string[] }
  | { action: 'outbound'; ids: string[]; outboundTag: string; outboundTags?: string[] }
  | { action: 'delete'; ids: string[]; confirm: true };
export interface RuleBatchResult {rules: RoutingRule[]; changed: number; skipped: number}

export interface SubscriptionBatch {
  nodeAction?: 'attach' | 'detach'; nodeIds?: string[];
  ids: string[]; enabled?: boolean; group?: string; extendDays?: number; quotaPerCycleGB?: number; resetUsage?: boolean;
}
export interface UsageBucket { minute: number; up: number; down: number }
export const apiClient = {
  history: (hours: number) => req<UsageBucket[]>('/api/v1/history?hours=' + hours),
  batchSubscriptions: (patch: SubscriptionBatch) => req<Subscription[]>('/api/v1/subscriptions/batch', 'POST', patch),
  getAuthStatus: () => req<AuthStatusResponse>('/api/v1/auth/status'),
  login: (username: string, password: string, totpCode?: string) => req<{ authenticated: boolean; username: string }>('/api/v1/auth/login', 'POST', { username, password, totpCode }),
  logout: () => req<{ authenticated: boolean }>('/api/v1/auth/logout', 'POST'),
  bootstrap: () => req<PanelSnapshot>('/api/v1/bootstrap'),
  updates: (force: boolean, signal?: AbortSignal) => force
    ? req<UpdateReport>('/api/v1/system/updates/check', 'POST', undefined, signal)
    : req<UpdateReport>('/api/v1/system/updates', 'GET', undefined, signal),
  updateDownloads: (signal: AbortSignal) => req<DownloadList>('/api/v1/system/updates/downloads', 'GET', undefined, signal),
  coreVersions: (signal: AbortSignal) => req<CoreVersions>('/api/v1/system/updates/core/versions', 'GET', undefined, signal),
  saveCoreTarget: (target: string) => req<{ target: string }>('/api/v1/system/updates/core/target', 'PUT', { target }),
  probeUnlocks: () => req<{ hostUnlocks: HostUnlock[] }>('/api/v1/host/probe-unlocks', 'POST'),
  reloadCore: () => req<{ ok: boolean; logs: CoreLogEntry[]; host?: HostStatus }>('/api/v1/core/reload', 'POST'),
  getConfigPreview: () => req<{ json: string }>('/api/v1/core/config-preview'),
  closeConnection: (id: string) => req<{ ok: boolean }>(`/api/v1/connections/${enc(id)}`, 'DELETE'),
  closeAllConnections: () => req<{ ok: boolean }>('/api/v1/connections', 'DELETE'),
  listLogs: (signal?: AbortSignal) => req<CoreLogEntry[] | null>('/api/v1/logs', 'GET', undefined, signal),
  clearLogs: () => req<{ ok: boolean }>('/api/v1/logs', 'DELETE'),
  randomPort: () => req<{ port: number }>('/api/v1/nodes/random-port'),
  createNode: (node: Partial<ProxyNode>) => req<ProxyNode>('/api/v1/nodes', 'POST', node),
  updateNode: (id: string, patch: Partial<ProxyNode>) => req<ProxyNode>(`/api/v1/nodes/${enc(id)}`, 'PUT', patch),
  changeNodes: (ids: string[], changes: { enabled?: boolean; outboundTag?: string }) =>
    req<ProxyNode[]>('/api/v1/nodes/batch', 'POST', { ids, ...changes }),
  cloneNode: (id: string) => req<ProxyNode>(`/api/v1/nodes/${enc(id)}/clone`, 'POST'),
  resetNodeTraffic: (id: string) => req<ProxyNode>(`/api/v1/nodes/${enc(id)}/reset-traffic`, 'POST'),
  resetNodeCredentials: (id: string, opts: { resetPort?: boolean; resetSni?: boolean }) => req<ProxyNode>(`/api/v1/nodes/${enc(id)}/reset-credentials`, 'POST', opts),
  deleteNode: (id: string) => req<{ ok: boolean }>(`/api/v1/nodes/${enc(id)}`, 'DELETE'),
  createSubscriptionBatch: (subscription: Partial<Subscription>, count: number) =>
    req<Subscription[]>('/api/v1/subscriptions/create-batch', 'POST', {subscription, count}),
  createSubscription: (sub: Partial<Subscription>) => req<Subscription>('/api/v1/subscriptions', 'POST', sub),
  updateSubscription: (id: string, patch: Partial<Subscription>) => req<Subscription>(`/api/v1/subscriptions/${enc(id)}`, 'PUT', patch),
  toggleSubscription: (id: string) => req<Subscription>(`/api/v1/subscriptions/${enc(id)}/toggle`, 'POST'),
  resetSubscriptionToken: (id: string) => req<Subscription>(`/api/v1/subscriptions/${enc(id)}/reset-token`, 'POST'),
  deleteSubscription: (id: string) => req<{ ok: boolean }>(`/api/v1/subscriptions/${enc(id)}`, 'DELETE'),
  updateWarp: (patch: WarpConfig) => req<WarpConfig>('/api/v1/outbounds/free/warp', 'PUT', patch),
  scanWarp: () => req<WarpConfig>('/api/v1/outbounds/free/warp/scan', 'POST'),
  updateVpnGate: (patch: VpnGatePoolConfig) => req<VpnGatePoolConfig>('/api/v1/outbounds/free/vpngate', 'PUT', patch),
  fetchVpnGate: () => req<VpnGatePoolConfig>('/api/v1/outbounds/free/vpngate/fetch', 'POST'),
  toggleVpnGateNode: (id: string) => req<VpnGatePoolConfig>(`/api/v1/outbounds/free/vpngate/${enc(id)}/toggle`, 'POST'),
  toggleAuxFree: (id: AuxiliaryFreeNode['id']) => req<AuxiliaryFreeNode[]>(`/api/v1/outbounds/free/${enc(id)}/toggle`, 'POST'),
  setAuxFreeCountry: (id: AuxiliaryFreeNode['id'], countryLabel: string, countryCode: string) => req<AuxiliaryFreeNode[]>(`/api/v1/outbounds/free/${enc(id)}/country`, 'PUT', { countryLabel, countryCode }),
  addOutbound: (ob: Partial<OutboundItem>) => req<OutboundItem>('/api/v1/outbounds/custom', 'POST', ob),
  updateOutbound: (id: string, patch: Partial<OutboundItem>) => req<OutboundItem>(`/api/v1/outbounds/${enc(id)}`, 'PUT', patch),
  deleteOutbound: (id: string) => req<{ ok: boolean }>(`/api/v1/outbounds/${enc(id)}`, 'DELETE'),
  outboundPreview: (url: string) => req<{content:string}>('/api/v1/outbounds/preview','POST',{url}),
  importOutbounds: (items: Partial<OutboundItem>[]) => req<OutboundItem[]>('/api/v1/outbounds/import','POST',items),
  probeOutbounds: () => req<OutboundItem[]>('/api/v1/outbounds/probe', 'POST'),
  listOffers: () => req<ResidentialOffer[]>('/api/v1/marketplace/offers'),
  purchaseOffer: (skuId: string, bindNodeId: string) => req<ProviderOrder>('/api/v1/marketplace/orders', 'POST', { skuId, bindNodeId }),
  rotateResidentialProxy: (id: string) => req<{ ok: boolean }>(`/api/v1/marketplace/proxies/${enc(id)}/rotate`, 'POST'),
  renewResidentialProxy: (id: string) => req<ProviderOrder>(`/api/v1/marketplace/proxies/${enc(id)}/renew`, 'POST'),
  createRule: (rule: Partial<RoutingRule>) => req<RoutingRule>('/api/v1/routing/rules', 'POST', rule),
  updateRule: (id: string, rule: Partial<RoutingRule>) => req<RoutingRule>(`/api/v1/routing/rules/${enc(id)}`, 'PUT', rule),
  toggleRule: (id: string) => req<RoutingRule>(`/api/v1/routing/rules/${enc(id)}/toggle`, 'POST'),
  moveRule: (id: string, move: {direction:'up'|'down'} | {targetId:string}) => req<RoutingRule[]>(`/api/v1/routing/rules/${enc(id)}/move`, 'POST', move),
  batchRules: (batch: RuleBatch) => req<RuleBatchResult>('/api/v1/routing/rules/batch', 'POST', batch),
  resetRules: () => req<RoutingRule[]>('/api/v1/routing/rules/reset','POST',{confirm:true}),
  deleteRule: (id: string) => req<{ ok: boolean }>(`/api/v1/routing/rules/${enc(id)}`, 'DELETE'),
  simulateRouting: (payload: { subscriptionId: string; nodeId: string; inboundPort?: number; target: string }) => req<{ unverified?: boolean; finalOutbound: string; outboundTags?: string[]; steps: { source: RoutingRule['tier']; ruleId?: string; hit: boolean; outbound?: string; ruleName?: string; note: string }[] }>('/api/v1/routing/simulate', 'POST', payload),
  updateSettings: (patch: Partial<PanelSettings> & { newPassword?: string; totpCode?: string }) => req<PanelSettings>('/api/v1/settings', 'PUT', patch),
  issueCertificate: (payload: { domain: string; method: ManagedCertificate['method']; dnsProvider?: ManagedCertificate['dnsProvider']; dnsApiToken?: string; ca: ManagedCertificate['ca']; keyType: ManagedCertificate['keyType']; manualCert?: string; manualKey?: string }) => req<ManagedCertificate>('/api/v1/certs', 'POST', payload),
  renewCertificate: (id: string) => req<ManagedCertificate>(`/api/v1/certs/${enc(id)}/renew`, 'POST'),
  toggleCertAutoRenew: (id: string) => req<ManagedCertificate>(`/api/v1/certs/${enc(id)}/auto-renew`, 'POST'),
  deleteCertificate: (id: string) => req<{ ok: boolean }>(`/api/v1/certs/${enc(id)}`, 'DELETE'),
  addDnsUpstream: (d: Omit<DnsUpstream, 'id'>) => req<DnsUpstream>('/api/v1/dns', 'POST', d),
  toggleDnsUpstream: (id: string) => req<DnsUpstream>(`/api/v1/dns/${enc(id)}/toggle`, 'POST'),
  deleteDnsUpstream: (id: string) => req<{ ok: boolean }>(`/api/v1/dns/${enc(id)}`, 'DELETE'),
  addHostMapping: (domain: string, ip: string) => req<HostMapping>('/api/v1/hosts', 'POST', { domain, ip }),
  deleteHostMapping: (id: string) => req<{ ok: boolean }>(`/api/v1/hosts/${enc(id)}`, 'DELETE'),
  addRuleSet: (payload: Pick<RuleSetItem, 'tag' | 'format' | 'url'>) => req<RuleSetItem>('/api/v1/rulesets', 'POST', payload),
  updateAllRuleSets: () => req<RuleSetItem[]>('/api/v1/rulesets/update-all', 'POST'),
  deleteRuleSet: (id: string) => req<{ ok: boolean }>(`/api/v1/rulesets/${enc(id)}`, 'DELETE'),
  setKeyDisabled: (id:string,disabled:boolean)=>req<AdminApiKey>('/api/v1/apikeys/'+enc(id)+'/state','PUT',{disabled}),
  createApiKey: (name: string, scope: AdminApiKey['scope'], expiresAt: string) => req<{ key: AdminApiKey; secret: string }>('/api/v1/apikeys', 'POST', { name, scope, expiresAt }),
  deleteApiKey: (id: string) => req<{ ok: boolean }>(`/api/v1/apikeys/${enc(id)}`, 'DELETE'),
  listAuditLogs: () => req<AuditLogEntry[]>('/api/v1/audit'),
  clearAuditLogs: () => req<{ ok: boolean }>('/api/v1/audit', 'DELETE'),
  uninstallStatus: () => req<{ available: boolean }>('/api/v1/system/uninstall'),
  uninstallPanel: (purgeData: boolean, erase: string) => req<{ scheduled: boolean }>('/api/v1/system/uninstall', 'POST', { confirm: true, purgeData, erase: purgeData ? erase : '' }),
  exportBackup: () => req<unknown>('/api/v1/backup/export'),
  importBackup: (raw: unknown) => req<{ ok: boolean }>('/api/v1/backup/import', 'POST', { raw }),
  sendTestAlert: (override?: { telegramEnabled?: boolean; telegramBotToken?: string; telegramChatId?: string; webhookUrl?: string }) =>
    req<{ ok: boolean }>('/api/v1/notify/test', 'POST', override),
};

export function connectTelemetryWS(onFrame: (frame: TelemetryFrame) => void, onDisconnect: () => void): () => void {
  let closed = false;
  let ws: WebSocket | null = null;
  let retryTimer: number | null = null;
  let timeout: number | undefined;
  const watch = (socket: WebSocket) => {
    window.clearTimeout(timeout);
    timeout = window.setTimeout(() => {
      if (!closed && ws === socket) { onDisconnect(); socket.close(); }
    }, 12_000);
  };
  const open = () => {
    if (closed) return;
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    try {
      const socket = new WebSocket(proto + '//' + window.location.host + '/api/v1/telemetry');
      ws = socket;
      watch(socket);
      socket.onmessage = (ev) => {
        if (closed || ws !== socket) return;
        try {
          const frame = JSON.parse(String(ev.data)) as TelemetryFrame;
          if (!frame.host && !frame.point && !frame.connections) return;
          watch(socket);
          onFrame(frame);
        } catch { /* Invalid samples must not reset the stale-data timeout. */ }
      };
      socket.onclose = () => {
        if (closed || ws !== socket) return;
        window.clearTimeout(timeout);
        onDisconnect();
        retryTimer = window.setTimeout(open, 3000);
      };
      socket.onerror = () => socket.close();
    } catch {
      onDisconnect();
      if (!closed) retryTimer = window.setTimeout(open, 3000);
    }
  };
  open();
  return () => {
    closed = true;
    window.clearTimeout(timeout);
    if (retryTimer !== null) window.clearTimeout(retryTimer);
    ws?.close();
  };
}
