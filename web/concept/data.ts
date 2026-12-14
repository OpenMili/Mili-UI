import {
  Broadcast,
  GearSix,
  SquaresFour,
  FlowArrow,
  ArrowLineDown,
  ArrowLineUp,
} from '@phosphor-icons/react';

export const pages = [
  { id: 'home', label: '系统总览', icon: SquaresFour, tabs: ['运行总览', '实时连接', '内核日志'] },
  { id: 'subscriptions', label: '订阅管理', icon: Broadcast, tabs: ['全部订阅', '已启用', '已停用'] },
  {
    id: 'nodes',
    label: '入站节点',
    icon: ArrowLineDown,
    tabs: ['全部节点', 'VLESS', 'HY2', 'Trojan', 'VMess', 'SS2022', 'SOCKS5', 'HTTP'],
  },
  { id: 'outbounds', label: '出站节点', icon: ArrowLineUp, tabs: ['全部出站', '直连', '自定义'] },
  {
    id: 'routing',
    label: '路由规则',
    icon: FlowArrow,
    tabs: ['全部规则', '订阅规则', '入站规则', '全局规则', '命中测试'],
  },
  {
    id: 'settings',
    label: '系统设置',
    icon: GearSix,
    tabs: ['账号安全', '外观偏好', '网络设置', '备份恢复'],
  },
];
export const places = {
  tokyo: { name: '东京', code: 'NRT', country: 'JP', lon: 139.7, lat: 35.7, dx: 18, dy: -21 },
  seattle: { name: '西雅图', code: 'SEA', country: 'US', lon: -122.3, lat: 47.6, dx: 14, dy: -24 },
  la: { name: '洛杉矶', code: 'LAX', country: 'US', lon: -118.24, lat: 34.05, dx: 16, dy: 22 },
  singapore: { name: '新加坡', code: 'SIN', country: 'SG', lon: 103.85, lat: 1.3, dx: -17, dy: 26 },
  sydney: { name: '悉尼', code: 'SYD', country: 'AU', lon: 151.2, lat: -33.86, dx: 18, dy: 8 },
  frankfurt: { name: '法兰克福', code: 'FRA', country: 'DE', lon: 8.7, lat: 50.1, dx: -8, dy: 25 },
  mumbai: { name: '孟买', code: 'BOM', country: 'IN', lon: 72.87, lat: 19.08, dx: -15, dy: 24 },
  hongkong: { name: '香港', code: 'HKG', country: 'HK', lon: 114.16, lat: 22.3, dx: -20, dy: -23 },
};
export type City = keyof typeof places;
export type Line = {
  id: string;
  name: string;
  city: City;
  proto: string;
  port: number;
  ms: number;
  down: number;
  up: number;
  count: number;
  enabled: boolean;
  exit: string;
};
export type Subscription = { id: string; name: string; enabled: boolean; members: string[] };
export type RouteRule = {
  id: string;
  name: string;
  target: string;
  scope: string;
  exit: string;
  enabled: boolean;
};
export const seed: Line[] = [
  {
    id: 'j1',
    name: '东京 01',
    city: 'tokyo',
    proto: 'VLESS',
    port: 443,
    ms: 35,
    down: 32.64,
    up: 4.16,
    count: 46,
    enabled: true,
    exit: 'direct',
  },
  {
    id: 's1',
    name: '新加坡 01',
    city: 'singapore',
    proto: 'HY2',
    port: 8443,
    ms: 42,
    down: 21.48,
    up: 3.75,
    count: 31,
    enabled: true,
    exit: 'direct',
  },
  {
    id: 'u1',
    name: '洛杉矶 01',
    city: 'la',
    proto: 'Trojan',
    port: 2083,
    ms: 138,
    down: 14.26,
    up: 2.28,
    count: 25,
    enabled: true,
    exit: 'us-west',
  },
  {
    id: 'd1',
    name: '法兰克福 01',
    city: 'frankfurt',
    proto: 'VLESS',
    port: 2053,
    ms: 167,
    down: 9.28,
    up: 1.06,
    count: 15,
    enabled: true,
    exit: 'direct',
  },
  {
    id: 'a1',
    name: '悉尼 01',
    city: 'sydney',
    proto: 'SS2022',
    port: 7443,
    ms: 118,
    down: 8.76,
    up: 1.39,
    count: 11,
    enabled: true,
    exit: 'direct',
  },
];
export const subSeed: Subscription[] = [
  { id: 'sub1', name: '日常设备', members: ['j1', 's1', 'u1'], enabled: true },
  { id: 'sub2', name: '工作设备', members: ['j1', 'd1'], enabled: true },
  { id: 'sub3', name: '备用订阅', members: ['u1', 'a1'], enabled: false },
];
export const exits = [
  { id: 'direct', name: '本机直连', type: '直连', tag: 'direct', server: '本机网络', ms: 1 },
  {
    id: 'us-west',
    name: '美国西部',
    type: '自定义',
    tag: 'us-west',
    server: 'us-west.example.invalid',
    ms: 139,
  },
  {
    id: 'asia-east',
    name: '亚太出口',
    type: '自定义',
    tag: 'asia-east',
    server: 'asia.example.invalid',
    ms: 31,
  },
];
export const rules: RouteRule[] = [
  {
    id: 'rule1',
    name: '工作设备',
    target: 'office.example',
    scope: '订阅规则',
    exit: 'us-west',
    enabled: true,
  },
  {
    id: 'rule2',
    name: '亚太加速',
    target: 'media.example',
    scope: '入站规则',
    exit: 'asia-east',
    enabled: true,
  },
  { id: 'rule3', name: '默认规则', target: '*', scope: '全局规则', exit: 'direct', enabled: true },
];
export const records = [
  ['18:42:00', '网络', '5 个入站节点状态已同步'],
  ['18:41:58', '订阅', '日常设备已更新'],
  ['18:39:12', '配置', '路由规则已应用'],
  ['18:38:06', '服务', 'sing-box 启动完成'],
];
export const sampleLink = (id: string) =>
  'https://openmili.example.invalid/preview/' + encodeURIComponent(id);
