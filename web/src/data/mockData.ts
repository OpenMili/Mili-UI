import type { AuxiliaryFreeNode, HostStatus, OutboundItem, PanelSettings, VpnGatePoolConfig, WarpConfig } from '@/types/panel';

export const BUILTIN_SNI_DOMAINS = [
  'www.microsoft.com', 'www.apple.com', 'swdist.apple.com', 'cdn.cloudflare.net',
  'www.amd.com', 'www.nvidia.com', 'aws.amazon.com', 'dl.google.com',
];

export const initialHostStatus: HostStatus = {
  hostname: 'openmili-node', publicIPv4: '127.0.0.1', publicIPv6: '', ipv6Available: false,
  ipv6Subnet: '', os: 'linux/amd64', kernel: 'bbr2', coreName: 'sing-box', coreVersion: '',
  uptimeText: '1m', cpuPercent: 0, memUsedMB: 0, memTotalMB: 1024, diskUsedGB: 0, diskTotalGB: 20,
  usedUpMonthGB: 0, usedDownMonthGB: 0, activeConnections: 0, hostUnlocks: [],
};

export const initialWarpConfig: WarpConfig = {
  enabled: false, mode: 'wireguard', tier: 'free', endpointStack: 'ipv4',
  endpoint: '162.159.193.10:2408', assignedIPv4: '172.16.0.2', assignedIPv6: '2606:4700:d0::a29f:c10a',
  exitRegion: 'Cloudflare WARP', latencyMs: null, licenseKey: '',
};

export const initialVpnGateConfig: VpnGatePoolConfig = {
  enabled: false, fetched: false, isolationMode: 'userspace-netstack',
  autoFailover: true, lastSyncedAt: null, nodes: [],
};

export const initialAuxFreeNodes: AuxiliaryFreeNode[] = [];

export const initialOutbounds: OutboundItem[] = [
  { id: 'ob-direct', tag: 'direct', name: 'Direct (Local)', kind: 'direct', server: 'local', region: 'Host', countryCode: 'SG', latencyMs: 0.8, status: 'online', source: 'system', monthlyTrafficGB: 0 },
  { id: 'ob-block', tag: 'block', name: 'Block', kind: 'block', server: '0.0.0.0', region: 'Sink', countryCode: 'XX', latencyMs: null, status: 'online', source: 'system', monthlyTrafficGB: 0 },
];

export const initialSettings: PanelSettings = {
  billingMode: 'unidirectional', monthlyQuotaGB: 4000, billingResetDay: 1, vpsPrice: 24,
  vpsCurrency: 'CNY', vpsBillingCycle: 'monthly', vpsExpiresAt: '2027-06-01', alertThresholdPct: 85,
  autoSuspendOnQuota: true, timezone: 'Asia/Shanghai', language: 'zh-CN', panelCertId: null,
  subCertId: null, forceHttps: false, ipv6Enabled: true, defaultListenMode: 'dual',
  defaultShareAddress: 'ipv4', customShareHost: '', customShareHostV6: '', showMarketplace: false,
  ipv6SubnetCidr: '2001:db8::/64', dnsStrategy: 'prefer_ipv4', bbrMode: 'bbr2', sniffEnabled: true,
  autoFirewallSync: true, firewallBackend: 'ufw', adminUsername: 'admin', webPath: '/openmili',
  listenPort: 8080, twoFactorEnabled: false, twoFactorSecret: '', fail2banThreshold: 5,
  fail2banBanMinutes: 30, loginIpWhitelist: '', logLevel: 'warn',
  geoAutoUpdateCron: '0 4 * * *', telegramEnabled: false, telegramBotToken: '', telegramChatId: '',
  tgEvents: { quotaAlert: true, certExpiry: true, nodeCycleReset: false, loginAlert: true, partnerWebhook: false },
  webhookUrl: '', autoBackupEnabled: false, autoBackupCron: 'daily', autoBackupToTg: false,
  privateMeshEnabled: false, privateMeshToken: '',
};
