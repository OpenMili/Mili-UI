import type { LocaleCode } from '@/i18n/types';

export type TrafficBillingMode = 'unidirectional' | 'bidirectional';
export type CurrencyCode = 'CNY' | 'USD' | 'EUR' | 'GBP' | 'JPY' | 'HKD' | 'TWD' | 'SGD' | 'RUB' | 'KRW';
export type BillingCycleUnit = 'monthly' | 'quarterly' | 'yearly';
export type IpStackMode = 'dual' | 'v4' | 'v6';
export type ShareAddressMode = 'ipv4' | 'ipv6' | 'dual' | 'domain';
export type ProxyProtocol = 'vless-reality' | 'hysteria2' | 'trojan' | 'vmess' | 'shadowsocks-2022' | 'socks5' | 'http';
export type RoutingTier = 'subscription' | 'node' | 'port' | 'global';
export type OutboundKind = 'direct' | 'block' | 'vless' | 'trojan' | 'hysteria2' | 'wireguard' | 'socks5' | 'http' | 'free-warp' | 'free-vpngate' | 'free-psiphon' | 'free-tor' | 'free-riseup' | 'provider-residential' | 'urltest';

export interface CycleResetPolicy {
  enabled: boolean; intervalDays: number; resetTrafficOnCycle: boolean; maxCycles: number; currentCycle: number; nextResetAt: string | null;
}

export interface NodeCredentials {
  uuid?: string; password?: string; username?: string; authEnabled?: boolean; sni?: string; certId?: string;
  publicKey?: string; privateKey?: string; shortId?: string; fingerprint?: 'chrome' | 'safari' | 'firefox' | 'randomized'; transport?: string;
}

export interface ProxyNode {
  id: string; tag: string; remark: string; protocol: ProxyProtocol; ipStack: IpStackMode; listen: string; port: number;
  enabled: boolean; activeClients: number; usedUpGB: number; usedDownGB: number; quotaPerCycleGB: number;
  speedLimitMbps: number; maxConcurrentIps: number; cyclePolicy: CycleResetPolicy; outboundTag: string;
  ruleIds: string[]; credentials: NodeCredentials; shareUri: string;
}

export interface Subscription {
  group?: string; expiresAt?: string; pauseReason?: 'quota' | 'expired';
  id: string; name: string; token: string; enabled: boolean; nodeIds: string[]; usedUpGB: number; usedDownGB: number;
  quotaPerCycleGB: number; cyclePolicy: CycleResetPolicy; ruleIds: string[]; overrideOutboundTag: string | null;
  includeIpv6Nodes: boolean; createdAt: string;
}

export interface RoutingRule {
  id: string; name: string; enabled: boolean; priority: number; afterDefaults?: number; tier: RoutingTier; targetIds: string[];
  matchType: 'geosite' | 'geoip' | 'domain_suffix' | 'ip_cidr' | 'port' | 'final'; matchValues: string[]; outboundTag: string; outboundTags?: string[]; hitCount: number;
}

export interface OutboundCredentials {
  username?: string; password?: string; uuid?: string; sni?: string; privateKey?: string; publicKey?: string; localAddresses?: string[];
}

export interface OutboundItem {
  members?: string[];
  id: string; tag: string; name: string; kind: OutboundKind; server: string; region: string; countryCode: string;
  latencyMs: number | null; status: 'online' | 'degraded' | 'offline' | 'unknown'; detourTag?: string;
  source: 'system' | 'free' | 'marketplace' | 'custom'; monthlyTrafficGB: number; credentials?: OutboundCredentials;
}

export interface WarpConfig {
  enabled: boolean; mode: 'wireguard' | 'masque'; tier: 'free' | 'warp-plus' | 'zero-trust'; endpointStack: 'ipv4' | 'ipv6';
  endpoint: string; assignedIPv4: string; assignedIPv6: string; exitRegion: string; latencyMs: number | null; licenseKey: string;
}

export interface VpnGateNode {
  id: string; hostname: string; ip: string; country: string; countryCode: string; protocol: 'TCP' | 'UDP'; port: number;
  pingMs: number; speedMbps: number; uptimeHours: number; bridgePort: number | null; active: boolean;
}

export interface VpnGatePoolConfig {
  enabled: boolean; fetched: boolean; isolationMode: 'userspace-netstack' | 'linux-netns'; autoFailover: boolean;
  lastSyncedAt: string | null; nodes: VpnGateNode[];
}

export interface AuxiliaryFreeNode {
  id: 'psiphon' | 'tor' | 'riseup'; name: string; protocolLabel: string; enabled: boolean; exitCountry: string;
  countryCode: string; availableCountries: { label: string; code: string }[]; localSocksAddr: string; latencyMs: number | null;
}

export interface ResidentialOffer {
  skuId: string; providerId: string; providerName: string; country: string; countryCode: string; city: string;
  ipType: 'static_residential' | 'rotating_residential' | 'isp'; billingModel: 'monthly' | 'traffic_gb';
  priceUsd: number; unitLabel: string; protocols: ('socks5' | 'http' | 'wireguard')[]; purityScore: number; asnLabel: string; commissionRate: number;
}

export interface ProviderOrder {
  id: string; offer: ResidentialOffer; checkoutUrl: string; bindNodeId?: string; parentOrderId?: string;
  status: 'pending' | 'active' | 'refunded'; createdAt: string;
}

export interface ProvisionedResidentialProxy {
  id: string; orderId: string; providerName: string; country: string; countryCode: string; city: string;
  ipType: 'static_residential' | 'rotating_residential' | 'isp'; exitIp: string; protocol: 'socks5' | 'http' | 'wireguard';
  outboundTag: string; purityScore: number; usedGB: number; quotaGB: number; expiresAt: string; status: 'active' | 'expiring_soon' | 'legacy' | 'unavailable' | 'refunded';
}

export interface PartnerWebhookEvent {
  id: string; event: 'order.paid' | 'order.renewed' | 'usage.settled' | 'order.refunded'; providerName: string; orderId: string;
  skuId: string; grossAmountUsd: number; commissionRate: number; commissionUsd: number; signatureValid: boolean; occurredAt: string;
}

export interface LiveConnection {
  subscriptionId?: string;
  nodeId?: string;
  id: string; sourceIp: string; sourceGeo: string; entryLabel: string; targetHost: string; network: 'TCP' | 'UDP';
  outboundTag: string; ruleMatched: string; rateMbps: number; transferredMB: number; durationSec: number;
}

export interface CoreLogEntry {
  id: string; time: string; level: 'INFO' | 'WARN' | 'ERROR'; module: 'sing-box' | 'ovpnbridge' | 'scheduler' | 'partner-api'; message: string;
}

export interface TelemetryPoint { time: string; rxMbps: number; txMbps: number; connections: number; }
export interface HostUnlock { label: string; ok: boolean; }

export interface HostStatus {
  periodStart?: string; quotaPaused?: boolean; meterSince?: string;
  hostname: string; publicIPv4: string; publicIPv6: string; ipv6Available: boolean; ipv6Subnet: string;
  os: string; kernel: string; coreName: string; coreVersion: string; uptimeText: string; cpuPercent: number;
  memUsedMB: number; memTotalMB: number; diskUsedGB: number; diskTotalGB: number; usedUpMonthGB: number;
  usedDownMonthGB: number; activeConnections: number; hostUnlocks: HostUnlock[]; coreRunning?: boolean; coreApplyStatus?: 'pending' | 'applied' | 'dry-run';
  coreBinaryFound?: boolean; inContainer?: boolean; ipv4IsPrivate?: boolean; lastReloadedAt?: string;
}

export interface ManagedCertificate {
  renewalError?: string; lastAttempt?: string; untrusted?: boolean;
  id: string; domain: string; method: 'acme-http' | 'acme-dns' | 'manual' | 'self-signed';
  dnsProvider?: 'cloudflare' | 'alidns' | 'dnspod' | 'route53'; ca: "Let's Encrypt" | 'ZeroSSL' | 'Custom' | 'Self-Signed';
  keyType: 'EC-256' | 'RSA-2048'; certPath: string; keyPath: string; expiresAt: string; daysRemaining: number;
  autoRenew: boolean; status: 'valid' | 'expiring' | 'error'; usedBy: string[];
}

export interface DnsUpstream {
  id: string; tag: string; address: string; detour: string; strategy: 'prefer_ipv4' | 'prefer_ipv6' | 'ipv4_only' | 'ipv6_only'; enabled: boolean;
}

export interface HostMapping { id: string; domain: string; ip: string; }
export interface RuleSetItem { verifiedAt?: string; id: string; tag: string; format: 'binary' | 'source'; url: string; ruleCount: number; updatedAt: string; enabled: boolean; }
export interface AdminApiKey { disabled?: boolean; expiresAt?: string; id: string; name: string; prefix: string; scope: 'read' | 'read-write'; lastUsedAt: string; createdAt: string; }
export interface AuditLogEntry { id: string; time: string; actor: string; ip: string; action: string; target: string; result: 'ok' | 'denied'; }
export interface ToastItem { id: string; tone: 'info' | 'success' | 'warning' | 'danger'; title: string; detail?: string; }

export interface SubscriptionTemplate {
  name: string; group: string; days: number; quota: number; nodeIds: string[];
  cycleDays: number; maxCycles: number; resetTraffic: boolean;
}

export interface PanelSettings {
  subscriptionTemplates?: SubscriptionTemplate[];
  billingMode: TrafficBillingMode; monthlyQuotaGB: number; billingResetDay: number; vpsPrice: number; vpsCurrency: CurrencyCode;
  vpsBillingCycle: BillingCycleUnit; vpsExpiresAt: string; alertThresholdPct: number; autoSuspendOnQuota: boolean;
  timezone: string; language: LocaleCode; panelCertId: string | null; subCertId: string | null; forceHttps: boolean;
  ipv6Enabled: boolean; defaultListenMode: IpStackMode; defaultShareAddress: ShareAddressMode; customShareHost?: string;
  customShareHostV6?: string; showMarketplace?: boolean; ipv6SubnetCidr: string;
  dnsStrategy: 'prefer_ipv4' | 'prefer_ipv6' | 'ipv4_only' | 'ipv6_only'; bbrMode: 'bbr' | 'bbr2' | 'cubic';
  sniffEnabled: boolean; autoFirewallSync: boolean; firewallBackend: 'ufw' | 'nftables' | 'firewalld';
  adminUsername: string; webPath: string; listenPort: number; twoFactorEnabled: boolean; twoFactorSecret: string;
  fail2banThreshold: number; fail2banBanMinutes: number; loginIpWhitelist: string; coreVersionPinned?: string; coreUpdateTarget?: string;
  logLevel: 'warn' | 'info' | 'debug' | 'error'; geoAutoUpdateCron: string; telegramEnabled: boolean;
  telegramBotToken: string; telegramChatId: string;
  tgEvents: { quotaAlert: boolean; certExpiry: boolean; nodeCycleReset: boolean; loginAlert: boolean; partnerWebhook: boolean; };
  webhookUrl: string; autoBackupEnabled: boolean; autoBackupCron: 'daily' | 'weekly'; autoBackupToTg: boolean;
  privateMeshEnabled: boolean; privateMeshToken: string;
}

export interface PanelSnapshot {
  httpsPort?: string;
  host: HostStatus; telemetry: TelemetryPoint[]; connections: LiveConnection[]; logs: CoreLogEntry[]; nodes: ProxyNode[];
  subscriptions: Subscription[]; warp: WarpConfig; vpngate: VpnGatePoolConfig; auxFreeNodes: AuxiliaryFreeNode[];
  outbounds: OutboundItem[]; rules: RoutingRule[]; offers: ResidentialOffer[]; provisionedProxies: ProvisionedResidentialProxy[];
  webhookEvents: PartnerWebhookEvent[]; providerOrders: ProviderOrder[]; settings: PanelSettings; certificates: ManagedCertificate[];
  dnsUpstreams: DnsUpstream[]; hostMappings: HostMapping[]; ruleSets: RuleSetItem[]; apiKeys: AdminApiKey[]; auditLogs: AuditLogEntry[];
}
