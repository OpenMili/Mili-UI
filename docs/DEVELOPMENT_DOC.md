# Mili-sing-box-ui 开发文档与阶段目标规划（v3.5）

> 本文档为米粒 sing-box 面板（Mili-UI）的权威研发规格说明，明确产品交互规范、多语言国际化与排版系统、核心数据模型、`sing-box` 顺序分流编译机制、按需多国免费出站隔离架构、商业住宅 IP API 计费闭环以及 **「先前端（4 个目标）→ 后后端（4 个目标）」** 的分阶段交付计划。

---

## 1. 产品定位与 UI 交互准则

### 1.1 核心定位
- 运行于 Linux 服务器的单二进制 **Go + `sing-box`** 节点与出站控制面板。
- **入站专注代理协议**（VLESS REALITY / Hysteria2 / Trojan / VMess / Shadowsocks 2022 / SOCKS5 / HTTP）；**WireGuard / OpenVPN 仅作为出站能力**（供 WARP、VPNGate、Riseup、Proton、商业静宅与自定义出站使用），不做 VPN 服务端入站。
- 以免费开源面板 + 按需多国免费出站为入口，通过标准化商业住宅 IP 厂商 API 集市实现平台抽佣变现。

### 1.2 UI/UX 铁律（面向真实运维与卖节点场景）
1. **彻底去废话**：不写教学式段落、副标题解释或冗余说明横幅；用户天然了解协议与出站概念，界面只呈现**核心数据、状态点、快捷控件**。
2. **一行一项高密度列表**：各核心页面默认采用紧凑单行列表（Row），一屏直观浏览多条数据；参数编辑、密钥配置、二维码与导出通过原生 `<dialog>` 弹窗呈现。
3. **极速默认 + 折叠进阶**：新建节点默认即可 1 秒完成创建，所有协议细项、伪装域名、周期重置、出站与规则绑定**默认折叠**，按需展开完全交给用户自主配置或一键随机。
4. **6 大一级导航 + 顶部子 TAB**：全局结构扁平统一，所有二级能力收口在页面顶部子功能 TAB 内。

---

## 2. 信息架构（6 大模块与子 TAB 规范）

```text
Mili-UI 控制台
├── 1. 系统概览 (/)
│      └── 顶部子 TAB：运行总览 | 实时连接 | 内核日志（顶栏常驻单向 1× / 双向 2× 一键切换 + 每 GB 成本与到期倒计时）
│
├── 2. 节点管理 (/nodes)
│      └── 顶部子 TAB：全部 | VLESS | Hysteria2 | Trojan/VMess/SS | SOCKS5/HTTP
│
├── 3. 订阅管理 (/subscriptions)
│      └── 顶部子 TAB：订阅列表 | 客户端格式模板
│
├── 4. 出站管理 (/outbounds)
│      ├── 一级 TAB 1：免费出站（默认全关闭，按需单独点开）
│      │      └── 二级子 TAB：Cloudflare WARP | VPNGate | Psiphon | Tor | RiseupVPN | 免费导入
│      ├── 一级 TAB 2：付费出站（商业住宅 IP 集市）
│      │      └── 二级子 TAB：住宅 IP 市场 | 已购出站 | API 分润监控
│      └── 一级 TAB 3：自定义出站（手动节点 / 外部订阅 / 链式前置）
│
├── 5. 路由规则 (/routing)
│      └── 统一顺序列表，支持新增、内置模板、命中测试和恢复默认
│
└── 6. 系统设置 (/settings)
       └── 顶部子 TAB：常规与计费 | 证书管理 | 网络与 IPv6 | 安全与内核 | 备份与日志
```

---

## 3. 核心业务模块详细规格

### 3.1 节点管理（纯代理入站 · 极速新建 · 周期重置 · 防滥用）

#### A. 支持的代理入站协议
| 协议 | 默认特性与传输层 | 适用场景 |
| :--- | :--- | :--- |
| **`VLESS REALITY`** *(新建默认首选)* | TCP + `xtls-rprx-vision` + REALITY + uTLS 指纹 | 当前综合抗封锁能力最强，免买域名与 TLS 证书 |
| **`Hysteria2`** | UDP / QUIC + 可选 Salamander 混淆 | 跨国高丢包弱网环境高速传输 |
| **`Trojan`** | TLS 1.3 (TCP / WS / gRPC) | 通用高兼容性 TLS 代理 |
| **`VMess`** | TCP / WebSocket / HTTPUpgrade | 兼容老客户端与 CDN 中转 |
| **`Shadowsocks 2022`** | `2022-blake3-aes-128-gcm` / `aes-256-gcm` | 极低开销中转与多设备 |
| **`SOCKS5`** | TCP + UDP，支持开关账号密码鉴权与来源 IP 白名单 | 指纹浏览器、脚本、落地对接 |
| **`HTTP`** | HTTP / HTTPS 代理，支持开关账号密码鉴权 | 通用软件、爬虫、局域网工具 |

#### B. 新建 / 编辑节点弹窗交互规范（Progressive Disclosure）
- **默认展开区域（极简 3 字段，直接点「创建」即可秒建可用节点）**：
  1. `协议`：默认选中 **`VLESS REALITY`**；
  2. `备注`：选填（留空自动生成如 `VLESS-38421`）；
  3. `端口`：打开弹窗时自动生成未冲突随机高位端口（`10000–60000`），输入框右侧提供 **「随机」按钮**。
- **折叠区 1：`▸ 协议与伪装配置`（默认折叠）**：
  - **伪装域名（SNI / Reality Dest）**：
    - 内置优质大厂 TLS 1.3 域名库（`www.microsoft.com`、`www.apple.com`、`itunes.apple.com`、`dl.google.com`、`aws.amazon.com`、`www.cloudflare.com`、`www.yahoo.com`、`www.nvidia.com`、`www.oracle.com`、`cdn.jsdelivr.net`、`www.amazon.com`、`www.sony.com`）；
    - 支持 **下拉选内置 / 一键随机 / 手动自定义输入**。
  - **TLS 证书绑定**：`Hysteria2 / Trojan / VMess` 支持在折叠区直接下拉选择「证书管理」中已签发/导入/自签的 TLS 证书，选定后自动同步 SNI，并在 `sing-box` 编译输出精确的 `certificate_path` / `key_path`。
  - **凭据与参数**：UUID、Password、REALITY Public/Private Key、ShortID、uTLS 指纹（`chrome` / `safari` / `firefox` / `randomized`）、SOCKS5/HTTP 用户名与密码——全部预填合法随机值，且均支持**一键随机**或**手动修改**。
- **折叠区 2：`▸ 流量、限速与周期重置`（默认折叠）**：
  - `单周期流量上限 (GB)`：`0` 表示不限，例如 `20`；
  - `单节点限速 (Mbps)`：`0` 表示不限，防止单个大流量用户打满整台 VPS 带宽；
  - `最大同时在线 IP 数`：`0` 表示不限，防止一人购买多人共享；
  - `重置周期 (天)`：快捷预设（`不重置` / `每天 (1天)` / `每周 (7天)` / `每月 (30天)`）或自定义任意天数；
  - `流量跟随周期重置`：开关（开启后每到周期节点，已用流量自动清零重新计算）；
  - `最大重置次数`：`0` 表示永久循环；填正整数如 `4` 表示持续 4 个周期，第 4 周期结束后自动停用节点；
  - **节点运维快捷动作**：行内支持 **一键克隆节点**（复制同策略并自动生成新随机端口与独立凭据）、**一键清零已用流量**、**一键导出全部活跃节点链接**。

#### E. 全站单向 1× / 双向 2× 计费与 VPS 成本核算（v3.2）
- **代理中转计费修正（默认单向 1×，双向直接 ×2）**：
  - 代理 VPS 每转发 1 GB 客户端流量会产生 1 GB 入站拉取 + 1 GB 出站回传，故**单向计费为 `1×`（默认）**，**双向计费严格为 `2×`**；
  - 顶栏与设置页一键切换后，宿主机月度已用流量、每个节点及每条订阅的已用流量实时 `×2` 重算。
- **VPS 价格、每 GB 成本、重置日与到期倒计时**：
  - 支持配置 VPS 价格、币种（`¥ / $ / €`）、续费周期（月/季/年付）、月度流量配额、每月重置日（1–28 日）与到期日期；
  - 实时自动计算**有效代理可用流量**（双向折半）与**每 GB 实际代理成本**（双向自动翻倍），并在系统概览中实时展示剩余到期天数与重置倒计时。
- **实时连接监控、内核日志、解锁体检与 JSON 备份迁移**：概览内置实时连接单条/全部踢断、级别过滤日志流、本机流媒体/AI 解锁重测；系统设置支持全量配置 JSON 一键导出与导入恢复。
- **折叠区 3：`▸ 绑定出站与独立分流`（默认折叠）**：
  - `绑定默认出站`：默认 **`无（本机直连）`**；展开后下拉列表**动态读取「出站管理」中当前已启用/已创建的出站**（含已点开的免费出站、已购住宅 IP 与自定义出站）；
  - `独立分流规则`：勾选引用「路由规则」中已有的规则，或为本节点直接添加独立规则。

#### C. 防滥用「一键随机重置凭据（踢掉旧连接）」
- 当某节点二维码被转卖或分享导致多人滥用时，管理员可在节点行右侧或编辑弹窗中一键触发 **「重置凭据」**：
  - **默认重置**：立即随机更换 `UUID / 密码 / ShortID`（或 SOCKS5/HTTP 账密），原二维码与分享链接瞬间作废，触发 `sing-box` 热重载踢掉所有已连入的滥用客户端；
  - **可选增强**：勾选「同时随机换端口」「同时随机换伪装域名」，彻底甩开端口探测；
  - **边界隔离**：重置单节点独立凭据仅断开单节点直连用户，默认不影响通过「订阅管理」使用该节点的独立订阅凭据（亦提供可选勾选框同步刷新）。

#### D. 周期自动重置状态机（Backend 规格）
```mermaid
stateDiagram-v2
    [*] --> Active: 创建节点 (currentCycle = 1)
    Active --> QuotaPaused: 单周期已用流量 >= quotaPerCycleGB
    QuotaPaused --> Active: 到达 nextResetAt 且 resetTrafficOnCycle=true (流量清零, currentCycle+1)
    Active --> Active: 到达 nextResetAt 且 currentCycle < maxResetCycles (流量按配置清零, currentCycle+1)
    Active --> Expired: 到达 nextResetAt 且 currentCycle >= maxResetCycles (maxResetCycles > 0)
    QuotaPaused --> Expired: 到达 nextResetAt 且 currentCycle >= maxResetCycles
    Expired --> Active: 管理员手动续期/追加次数
```

---

### 3.2 订阅管理与有序路由规则

#### A. 节点管理 ↔ 订阅管理的关系
- **节点管理（Node）**：代表一个个真实监听端口的独立代理入站，本身可直接扫码/复制给用户单独使用，且可配置独立分流与默认出站。
- **订阅管理（Subscription）**：代表面向终端用户或设备组的**聚合分发单元**。例如管理员创建了 15 个不同地区出站的节点，在「订阅管理」建一条订阅并勾选这 15 个节点 -> 生成 **1 个聚合订阅链接 + 1 个二维码**，客户端（Clash/Mihomo、sing-box、v2rayN、Shadowrocket、Hiddify）扫码一次即同步全部 15 个节点。
- 订阅自身支持独立的：
  - 开关状态、订阅名称、**订阅 Token（支持一键重置，防止订阅链接泄露）**；
  - 独立的**周期流量上限与自动重置规则**（跨所选节点按该订阅总用量汇总计费）；
  - 按订阅匹配的路由规则，可在路由页中自由排序。

#### B. 顺序匹配与 sing-box 编译

路由页、编译器与命中测试共用规则顺序。新增规则追加到列表末尾，已停用的规则跳过。匹配顺序与作用范围相互独立。

- **凭据派生隔离机制**：当某节点被订阅 A 与订阅 B 同时勾选时，`sing-box` 编译该入站的 `users` 数组会自动包含：
  - `node:<node_id>`（单节点独立二维码使用的凭据）
  - `sub:<sub_A_id>`（订阅 A 聚合导出中该节点对应的专属凭据）
  - `sub:<sub_B_id>`（订阅 B 聚合导出中该节点对应的专属凭据）
- **匹配逻辑**
  1. 服务端按 priority、id 排序。订阅按 auth_user 匹配，节点按 inbound 匹配，入站端口在编译时解析为对应监听节点，目标端口使用 port。第一条命中后停止。
  2. 新安装按列表顺序匹配完成后，依次尝试订阅默认出口、节点默认出口和 direct。旧版数据库及旧版备份首次使用时将原实际执行顺序转换为统一列表，并保留已有默认绑定的相对位置。
  3. 拖动通过一次 move 请求和数据库事务完成。恢复默认需要管理员会话及明确确认，只重置路由与相应反向关联。
- **协议兼容性备注**：VLESS、Trojan、VMess、Hysteria2、Shadowsocks 2022（多用户模式）、SOCKS5/HTTP（多用户鉴权）均在 `sing-box` 中原生支持按 `auth_user` 区分身份；无鉴权 SOCKS5/HTTP 若加入订阅，自动强制开启订阅专属鉴权凭据。

---

### 3.3 出站管理（按需开启 · 多国并存 · 免费/付费统一）

#### A. 免费出站（默认全关闭 · 按需点开 · 隔离运行）
- **零强制预加载原则**：所有免费出站子模块默认处于**关闭且未拉取**状态，不消耗 CPU/内存与外部请求。
- **按需点开、多国并行**：用户切到对应二级子 TAB 手动开启：
  1. **Cloudflare WARP**：点开后自动纯 Go 注册，可选 WireGuard / MASQUE 模式与 Endpoint 优选 -> 生成出站 `free-warp`。
  2. **VPNGate (OpenVPN)**：点开后按需点击「拉取列表」，按国家筛选，用户勾选要启动的单个或多个国家节点（如只开日本 + 韩国）-> 每个节点在独立 **纯 Go 用户态协议栈（gVisor netstack）或 Linux NetNS** 中运行，映射为本地 `127.0.0.1:191xx` SOCKS5 桥接给 `sing-box`，**绝不改写宿主机默认路由、永不导致 SSH 失联**。
  3. **Psiphon (赛风)**：点开后选定目标出口国家（日/新/美/德/英），暴露本地 SOCKS5 -> 生成出站 `free-psiphon`。
  4. **Tor (洋葱路由)**：点开后启用 `sing-box` 原生 `tor` 出站 -> 生成出站 `free-tor`。
  5. **RiseupVPN (LEAP)**：点开后拉取匿名证书，复用 OpenVPN 用户态隔离桥接（欧美无日志节点）-> 生成出站 `free-riseup`。
  6. **免费导入**：提供 Proton VPN Free（粘贴 `.conf`）与 Tailscale Exit Node（填 AuthKey）单行快捷导入。
- **效果**：一台单机 VPS 点开 WARP + VPNGate(日本) + Riseup(荷兰)，即可同时拥有 3 个不同国家的免费出口，并分别绑定给「节点管理」中的不同代理入站。

#### B. 付费出站（住宅 IP 供应商 API 集市）
- 收口于「出站管理 -> 付费出站」下，包含 3 个精简二级 TAB：
  1. `住宅 IP 市场`：一行一个套餐（国家/城市、类型[双 ISP/静宅/动宅]、ASN、纯净度、价格、API 购置按钮）；
  2. `已购出站`：一行一个实例（出口 IP、注册 Tag、流量/到期、API 换 IP、一键续费）；
  3. `API 分润监控`：对接 `openmili-partner-hub`，查看渠道 GMV、应收佣金与厂商 HMAC-SHA256 Webhook 实时对账事件流（详见 [PROVIDER_API_SPEC.md](./PROVIDER_API_SPEC.md)）。

#### C. 自定义出站
- 一行一个节点，支持手动添加 SOCKS5 / HTTP / VLESS / Trojan / Hysteria2 / WireGuard 落地与外部订阅导入，支持配置链式代理前置 `detour`。

---

### 3.4 系统设置与全栈 IPv6 运维中心（5 大顶部子 TAB · v3.4）
- **1. 常规与计费**：外观主题、语言/时区、单向 `1×` / 双向 `2×` 计费切换、VPS 成本（价格/币种/周期/月流量/重置日/到期日）自动算每 GB 成本、超量自动停机。
- **2. 证书管理（TLS / ACME）**：
  - 支持 **ACME 自动签发**（Let's Encrypt / ZeroSSL；支持 **HTTP-01** 与 **DNS-01 泛域名**，内置 Cloudflare / 阿里云 / 腾讯云 DNSPod / Route53 凭证字段）、**手动 PEM 上传/粘贴**、**一键自签证书**；
  - 统一配置**面板管理 HTTPS 证书**、**订阅独立域名证书**与**强制 HTTPS**，并直接被「节点管理」中的 Hysteria2 / Trojan / VMess 复用；
  - 支持行内**立即续签**、**自动续签开关（到期前 30 天）**、**证书路径查看**与删除保护（被节点/面板绑定时需先解绑）。
- **3. 网络与 IPv6**：
  - 全局 **IPv6 双栈开关**、宿主机公网 IPv6 与 `/64` 子网维护、**默认节点监听协议栈**（双栈 `::` / 仅 IPv4 / 仅 IPv6）、**默认节点分享地址**（IPv4 / [IPv6] / 域名）与 `dns.strategy`（`prefer_ipv4` / `prefer_ipv6` / `ipv4_only` / `ipv6_only`）；
  - BBR 拥塞控制、域名嗅探 Sniff、防火墙 IPv4+IPv6 自动放行（UFW / nftables / firewalld）；
  - 上游 DoH/DoT/IPv6 DNS 管理与自定义 Hosts（A / AAAA）映射，实时编入 `sing-box` 配置。
- **4. 安全与内核**：管理员账密、伪装路径、端口、IPv4/IPv6 CIDR 白名单、Fail2ban、**可扫码 TOTP 2FA 二维码**、Admin API Key 签发与吊销；同页整合 `sing-box` 内核日志级别、`.srs` 远程二进制规则库同步与完整 `sing-box config.json` 实时编译预览（含 IPv6 `::` 监听与 `ipv6_only` 策略）。
- **5. 备份与日志**：统一收口 JSON 全量导出与导入恢复、定时自动备份（Cron + 推送 TG）、Telegram Bot / Webhook 事件告警、多机互联令牌，以及管理员审计日志与 CSV 导出。

---

## 4. 核心数据模型与 API 契约概要

### 4.1 关键实体字段（TypeScript / Go 一一对应）

```ts
// 节点（代理入站）周期重置配置
interface CycleResetPolicy {
  enabled: boolean;
  intervalDays: number;        // 例如 7（每7天）
  resetTrafficOnCycle: boolean;// 流量是否跟随周期清零
  maxCycles: number;           // 0 = 永久循环；如 4 = 持续 4 个周期后停用
  currentCycle: number;        // 当前周期序号（从 1 开始）
  nextResetAt: string | null;  // 下次重置时间
}

// 节点（纯代理入站）
interface ProxyNode {
  id: string;
  tag: string;
  remark: string;
  protocol: 'vless-reality' | 'hysteria2' | 'trojan' | 'vmess' | 'shadowsocks-2022' | 'socks5' | 'http';
  port: number;
  enabled: boolean;
  usedTrafficGB: number;
  quotaPerCycleGB: number;     // 0 = 不限
  cyclePolicy: CycleResetPolicy;
  outboundTag: string;         // 默认 'direct'（无额外出站）
  ruleIds: string[];           // 绑定的节点独立规则 ID
  credentials: {
    uuid?: string;
    password?: string;
    username?: string;
    sni?: string;
    publicKey?: string;
    privateKey?: string;
    shortId?: string;
    fingerprint?: string;
  };
}

// 订阅（多节点聚合 + 高优先级分流）
interface Subscription {
  id: string;
  name: string;
  token: string;               // 订阅链接随机密钥，支持防泄露重置
  enabled: boolean;
  nodeIds: string[];           // 勾选聚合的节点 ID 列表
  usedTrafficGB: number;
  quotaPerCycleGB: number;
  cyclePolicy: CycleResetPolicy;
  ruleIds: string[];           // 优先级 1：订阅级智能分流规则
  overrideOutboundTag: string | null; // null = 未命中回退子节点规则
}
```

### 4.2 REST API 路径规划（Phase B Go 后端实现契约）
- `GET/POST /api/v1/nodes` · `PUT/DELETE /api/v1/nodes/:id` · `POST /api/v1/nodes/:id/reset-credentials`
- `GET/POST /api/v1/subscriptions` · `PUT/DELETE /api/v1/subscriptions/:id` · `POST /api/v1/subscriptions/:id/reset-token`
- `GET /sub/:token`（自适应 User-Agent 输出 Clash / sing-box / Base64 聚合订阅）
- `GET/PUT /api/v1/outbounds/free/:provider`（`warp | vpngate | psiphon | tor | riseup` 按需启停与同步）
- `GET/POST /api/v1/outbounds/custom` · `POST /api/v1/outbounds/probe`
- `GET /api/v1/marketplace/offers` · `POST /api/v1/marketplace/orders` · `GET /api/v1/marketplace/webhooks`
- `GET/POST/PUT/DELETE /api/v1/routing/rules` · `POST /api/v1/routing/simulate`
- `GET/POST/DELETE /api/v1/certs` · `POST /api/v1/certs/:id/renew` · `GET/POST/DELETE /api/v1/dns` · `GET/POST/DELETE /api/v1/rulesets`
- `GET/POST/DELETE /api/v1/apikeys` · `GET/DELETE /api/v1/audit` · `GET/POST /api/v1/backup/export`
- `GET /api/v1/core/config-preview` · `POST /api/v1/core/reload` · `WS /api/v1/telemetry`

---

## 5. 分阶段开发目标（先前端 4 目标 → 后后端 4 目标）

开发遵循 **「阶段验收、小步快跑」** 原则，每完成一个目标都可直接运行验证，再进入下一目标。

### 第一阶段：前端重构与交互定稿（Phase F）

#### 目标 F1：极简无废话主框架 + 6 大菜单与顶部子 TAB 体系 + 系统概览重塑
- **核心任务**：
  - 将左侧导航收敛为 `系统概览` · `节点管理` · `订阅管理` · `出站管理` · `路由规则` · `系统设置` 6 项；
  - 抽象统一的「顶部子 TAB 组件」与「紧凑单行列表组件」；
  - 全面清除大段描述文案与解释横幅；
  - 重构「系统概览」为紧凑行式仪表盘（单行核心指标条 + 实时速率曲线 + 活跃节点/已启用出站行速览）。
- **验收标准**：页面信息密度明显提升、零多余教学文字、深浅色与移动端布局完整。

#### 目标 F2：节点管理重构（纯代理入站 + 极速新建 + 3 折叠面板 + 周期重置 + 防滥用重置）
- **核心任务**：
  - 彻底移除 WireGuard/OpenVPN 原生 VPN 入站，补齐 `SOCKS5` 与 `HTTP` 入站；
  - 重构节点列表为单行表格（协议/备注、端口、周期与流量如 `12.4/20 GB · 2/4期 · 7天`、绑定出站、开关、二维码/编辑/快捷重置/删除）；
  - 实现新版 **新建/编辑节点弹窗**：默认仅露出协议（默认 VLESS REALITY）、备注、随机端口（含随机按钮），1 秒直建；
  - 实现 **3 个默认折叠的高级面板**：① 协议与内置/随机/自定义伪装域名与密钥；② 周期流量与自动重置（周期天数、流量跟随重置开关、重置次数、自动到期推算）；③ 绑定已建出站（默认无/直连）与独立规则；
  - 实现 **防滥用一键随机重置凭据**（支持只换凭据或连同端口/SNI 一起换，旧二维码立即更新）。
- **验收标准**：1 次点击「新建」+ 1 次「创建」即可生成完整 VLESS REALITY 节点；展开折叠区可完全自定义周期重置与内置/自定义 SNI；重置凭据后二维码即时变更。

#### 目标 F3：订阅管理与统一顺序路由规则
- **核心任务**：
  - 构建全新 **「订阅管理」** 页面：单行列表展示订阅名、包含节点数、周期流量、绑定分流规则数、开关、聚合二维码/订阅链接弹窗、编辑与一键重置订阅 Token；
  - 新建/编辑订阅弹窗支持一键多选「节点管理」中的节点、配置周期流量、订阅分流规则和可选的订阅默认出口；
  - 路由规则页采用一张顺序表，提供内置模板、新增和编辑规则、排序、启用、删除及恢复默认操作。
  - 命中测试可选择订阅、节点或入站端口，显示首条匹配的规则与出站。
- **验收标准**：可在订阅中勾选多个节点并导出聚合二维码；命中测试能准确展示同一节点在订阅访问与单节点访问时的分流差异。

#### 目标 F4：出站管理统一收口（免费按需点开 + 付费住宅 IP + 自定义）+ 系统设置 + 全站浏览器验收
- **核心任务**：
  - 将免费出站、付费住宅 IP 集市、自定义出站合并到 **「出站管理」** 的顶部子 TAB 中；
  - **免费出站** 二级子 TAB（WARP / VPNGate / Psiphon / Tor / RiseupVPN / 免费导入）全部默认关闭、不预拉取；用户按需点开任意多个，支持单 VPS 并行挂载多个国家出站并实时联动到「节点管理」的绑定出站下拉列表中；
  - **付费出站** 与 **自定义出站** 全部重构为无废话紧凑单行列表；
  - **系统设置** 收口为 5 个清晰顶部子 TAB（常规与计费 / 证书管理 / 网络与 IPv6 / 安全与内核 / 备份与日志），并打通全站 IPv6 双栈监听、RFC 3986 `[IPv6]:port` 分享二维码与 WARP IPv6 Endpoint；
  - **多语言国际化与跨语种字体**：支持 `简体中文 (zh-CN)` / `繁體中文 (zh-TW)` / `English (en-US)` / `日本語 (ja-JP)` / `Русский (ru-RU)` 5 语种即时切换与持久化（`openmili-locale` + 顶栏一键切换）；采用 **`Manrope`**（拉丁/西里尔 UI）+ **`Noto Sans SC / TC / JP`**（`:lang()` 按语种加载中日韩正黑字形）+ **`JetBrains Mono`**（端口/IPv4/IPv6/CIDR/UUID/JSON 等宽指标）；
  - 升级实时 `sing-box config.json` 预览编译器（真实体现 `auth_user` 与 `inbound` 的顺序路由与已点开的免费/付费出站）；
  - 全量 TypeScript 编译检查 + 桌面深浅色与多语言浏览器视觉回归，**正式冻结前端与 API 契约**。
- **验收标准**：全站无 0 报错、无溢出、无冗余文案；从“开启免费出站 -> 创建节点绑定 -> 聚合进订阅 -> 命中测试 -> 预览 sing-box JSON”全链路闭环可演示。

---

### 第二阶段：Go 后端实现与生产上线（Phase B）

#### 目标 B1：Go 控制平面骨架、SQLite 存储与前端单二进制内嵌
- **核心任务**：搭建 Gin HTTP 服务、SQLite（`modernc.org/sqlite`）表结构与迁移、JWT + TOTP 2FA + WebPath 伪装中间件、通过 `embed.FS` 将 `web/dist` 打包进单个 Go 可执行文件；前端切换为真实 API 客户端替换 Mock。
- **验收标准**：`openmili-panel` 单二进制启动后即可访问完整前端，节点/订阅/规则/设置持久化写入 SQLite。

#### 目标 B2：`sing-box` 编译守护、双维度流量计量与周期自动重置引擎
- **核心任务**：实现 `sing-box` 进程管理、配置编译（精确输出 `auth_user` 订阅级规则 + `inbound` 节点独立规则）与无感热重载；通过 Clash/gRPC API 按节点与按订阅双维度采集流量；实现后台周期调度器（自动执行 N 天流量清零、递增周期计数、满次停用）；实现 `/sub/:token` 自适应多客户端订阅输出。
- **验收标准**：真实客户端扫码连通 VLESS REALITY / Hysteria2 / SOCKS5；实测验证订阅分流优先级高于单节点规则；周期到达自动清零/停用。

#### 目标 B3：按需隔离式免费出站引擎（WARP + VPNGate + Psiphon/Tor/Riseup）
- **核心任务**：
  - 纯 Go 实现 Cloudflare WARP/MASQUE 注册、密钥托管与 Endpoint 优选；
  - 实现 **纯 Go 用户态（gVisor netstack）+ Linux NetNS 双轨 OpenVPN 隔离桥接器**，支持按需拉取 VPNGate CSV 并并发挂载多国隧道到本地 SOCKS5（验证宿主机主路由与 SSH 零影响）；
  - 集成 Psiphon、Tor、RiseupVPN 按需启停驱动与延迟探针。
- **验收标准**：单台 Linux VPS 上同时点开 WARP + VPNGate(日本) + Riseup(荷兰)，3 个不同代理节点分别出不同国家 IP 且宿主机网络完全不受影响。

#### 目标 B4：住宅 IP 供应商 API 集市、`openmili-partner-hub` 与一键发布
- **核心任务**：实现面板端 `Provider Adapter` 插件机制与首批住宅 IP 供应商联调；开发独立轻服务 `cmd/openmili-partner-hub`（`partner_id` 签名预下单、厂商 HMAC Webhook 接收与分润对账监控）；补齐 ACME 自动证书、Telegram Bot 与 GitHub Actions Linux `amd64/arm64` 单二进制及 `install.sh` 一键安装脚本。
- **验收标准**：走通厂商 API 下单 -> Webhook 回调入账 -> 面板自动拉取静宅并注册为 `sing-box` 出站完整闭环。
