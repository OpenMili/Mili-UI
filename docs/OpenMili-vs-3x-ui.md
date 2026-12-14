# OpenMili VPN 与 3x-ui 功能对照

> 本文记录改动前的对比结果与复现样本。当前实现及使用边界见[本次更新说明](./RELIABILITY-UPDATE.md)。

**结论**　单台服务器上创建线路、分发订阅、查看实时连接，OpenMili 的操作更集中。需要管理很多人、多台服务器或多个备用出口时，3x-ui 的用户管理、历史记录和运维能力更完整。建议保留 OpenMili 的六个主菜单，先补齐证书、订阅和流量保护，再增加分组与自动切换。

**范围**　2026 年 12 月 13 日，对比本地 OpenMili 源码默认版本 [v0.3.5-phase-b](../internal/config/config.go#L15) 与用户提供的 `3x-ui-main` 目录（`internal/config/version` 标示 3.12.0）。按业务任务整理 6 个模块、41 个对照项。菜单多寡只描述入口数量，不当作能力分数。未查询线上版本，未修改任一面板的运行代码、业务数据或证书。

**核验方法**　比对页面、后台接口、任务调度、配置生成和仓库内文档。仅 OpenMili 的部分行为做了离线验证，使用临时数据库、测试域名和 Go 测试覆盖文件。未部署 3x-ui，未接入真实节点、证书机构或供应商。以下不评价两者的实际吞吐、长期稳定性或安全等级。文中的“未见”均限于本次快照。

## 先把三个名字对齐

- **3x-ui 的节点** 是由主控管理的另一台服务器。OpenMili 的“入站节点”对应 3x-ui 的“入站”。同一台主机开十条入站，仍属于单机管理。
- **3x-ui 的客户端** 是一个独立用户，可以关联多条入站。OpenMili 现有的订阅能承载多条线路并派生独立凭据，可以作为简洁的人员管理入口。如果多人共用同一订阅，就无法靠该订阅区分每个人。
- **发给用户的订阅、从上游导入的订阅** 方向相反。前者把线路交给用户，后者给服务器引入一批可更新的出口。3x-ui 的“主机”是对外发布的连接地址配置，与 OpenMili 的 DNS 主机映射用途不同。

OpenMili 侧栏有 6 个入口，见 [AppShell](../web/src/components/layout/AppShell.tsx#L45)。3x-ui 的 `frontend/src/routes/panelRoutes.tsx` 注册了 12 个入口，包括系统状态、入站、客户端、分组、节点、主机、出站、路由、面板设置、Xray 配置、API 文档和赞助商。3x-ui 将不同管理对象拆开，便于批量维护，也要求新手先理解更多概念。

## 选型速查

| 任务 | OpenMili 的特点 | 3x-ui 的特点 |
| --- | --- | --- |
| 系统总览 | 从当前连接查到具体入站，能单独断开。 | 系统历史最长可选 7 天，可查看远程服务器。 |
| 订阅管理 | 选多条线路，生成一份订阅和二维码。 | 按人分组、批量续期，提供订阅者自助页。 |
| 入站节点 | 7 种常用预设，端口和凭据能自动生成。 | 协议、传输、回落更丰富，可跨服务器管理。 |
| 出站节点 | 可批量绑定出口，另有需接入供应商的订单功能。 | 远程订阅池、健康检查、负载均衡和备用出口。 |
| 路由规则 | 按订阅、入站、全局逐层解释优先级。 | 可组合多种条件，并向运行中的 Xray 查询匹配结果。 |
| 系统设置 | mili 首屏 5 项，支持成本估算和操作审计。 | 网页维护内核和面板、数据库迁移和多渠道通知。 |

## 优先关注的行为差异

**短期使用提醒**　需要公开受信任的 HTTPS 证书时，优先使用终端 `mili https` 的 HTTP 验证流程或导入已有证书。暂缓在网页中续签正在使用的受信任证书。订阅需要立即失效时，手动停用并检查内核应用结果。暂勿把月度百分比或“98% 自动停机”视为服务器供应商的流量保障。

以下“实测”只覆盖列出的离线样本。源码核对项给出需要进一步验证的地方。

### 1. 网页申请与续签证书 · 离线验证

网页控制器调用的证书管理器在 HTTP 和 DNS 两种 ACME 模式下都生成了自签证书。返回记录的自动续签标志为真，执行续签后也仍为自签。终端有独立的 Let’s Encrypt HTTP-01 实现。

**影响与建议**　浏览器可能不信任证书。暂时不要用网页续签替换正在使用的受信任证书。网页和终端共用经过验证的签发流程，失败时保留旧证书。

[internal/api/handlers_routing_settings.go:346](../internal/api/handlers_routing_settings.go#L346) · [internal/certs/manager.go:100](../internal/certs/manager.go#L100) · [internal/certs/manager.go:160](../internal/certs/manager.go#L160) · [cmd/openmili-panel/install_cli.go:153](../cmd/openmili-panel/install_cli.go#L153) · [internal/certs/acme_http.go:45](../internal/certs/acme_http.go#L45)

### 2. 订阅用尽或到期 · 离线验证

正常、12 GB 用量超过 10 GB 配额、最后一期已过这三种样本均返回 HTTP 200 和配置内容。手动停用返回 404。超额且末期已过、但启用标志仍为真的测试订阅仍写入内核配置。

**影响与建议**　管理者可能以为已停用。统一下载、配置编译、定时任务的有效性判断。续期只恢复因额度或到期而暂停的订阅，保留人工停用。

[internal/api/handlers_nodes.go:566](../internal/api/handlers_nodes.go#L566) · [internal/core/compiler.go:41](../internal/core/compiler.go#L41) · [internal/core/manager.go:666](../internal/core/manager.go#L666) · [internal/sub/renderer.go:92](../internal/sub/renderer.go#L92)

### 3. 月度用量和 98% 保护 · 源码核对

总览的月用量来自各入站累计值相加。重置日用于前端计算倒计时。调度器对主机月配额发告警，对入站按各自上限停用，未找到按主机 98% 执行的分支。

**影响与建议**　清空、删除或重置入站会改变合计，可能与供应商账单不符。独立记录主机账期，标明统计来源，并区分提醒、暂停线路和关闭主机。

[web/src/i18n/locales/zh-CN.ts:138](../web/src/i18n/locales/zh-CN.ts#L138) · [web/src/context/PanelContext.tsx:22](../web/src/context/PanelContext.tsx#L22) · [internal/core/sysinfo.go:86](../internal/core/sysinfo.go#L86) · [internal/core/manager.go:691](../internal/core/manager.go#L691) · [internal/core/scheduler.go:11](../internal/core/scheduler.go#L11)

### 4. 规则命中次数 · 离线验证

构造两条不同域名规则 A、B，都指向同一出口，向计数函数提交一条包含该出口的 A 事件，两条规则命中数都从 0 变为 1。

**影响与建议**　同一出口下的规则不能按标签片段独立归因。按稳定规则 ID 记录，无法识别时标注为出口级统计。

[internal/store/usage.go:27](../internal/store/usage.go#L27) · [internal/core/manager.go:614](../internal/core/manager.go#L614)

### 5. 订阅流量归属 · 源码核对

按连接快照差值累计，订阅标识从返回的规则文本中提取。未包含标识的记录无法通过这条路径记到订阅。

**影响与建议**　需用同入站两份订阅、无专属规则、短连接和重启等场景核对计量。没有经过真实流量对账前，避免承诺账单级精度。

[internal/core/manager.go:511](../internal/core/manager.go#L511) · [internal/core/manager.go:605](../internal/core/manager.go#L605) · [internal/store/usage.go:13](../internal/store/usage.go#L13)

### 6. 测速与免费出口 · 源码核对

一般测速走 TCP 建连。WARP 启用时写入固定延迟，扫描按发送所用时间计算，未等回包。VPNGate 的启动函数直接返回不可用。Psiphon、Tor、Riseup 会检查外部本地服务。

**影响与建议**　端口可达、协议可用、请求成功分开显示。未知延迟显示未测，缺依赖显示原因，未具备后端的开关应禁用。

[internal/probe/probe.go:12](../internal/probe/probe.go#L12) · [internal/api/handlers_outbounds.go:24](../internal/api/handlers_outbounds.go#L24) · [internal/freenodes/warp/warp.go:74](../internal/freenodes/warp/warp.go#L74) · [internal/freenodes/ovpnbridge/bridge.go:13](../internal/freenodes/ovpnbridge/bridge.go#L13) · [internal/api/handlers_outbounds.go:136](../internal/api/handlers_outbounds.go#L136)

### 7. 路由推演与实际规则 · 源码核对

GeoIP 用字符串匹配，GeoSite 用一小组关键词和文本匹配。实际编译使用远程规则集。测试接口还校验出口可用性，但没有向运行内核查询结果。

**影响与建议**　把现有结果标为预估。只有按相同版本的规则库验证或拿到运行内核的结果后，才展示已验证。

[internal/routing/simulator.go:178](../internal/routing/simulator.go#L178) · [internal/routing/simulator.go:245](../internal/routing/simulator.go#L245) · [internal/api/handlers_routing_settings.go:195](../internal/api/handlers_routing_settings.go#L195) · [internal/core/compiler.go:194](../internal/core/compiler.go#L194)

### 8. 协议限速 · 离线验证

同一带宽字段填 8，Hysteria2 的编译配置写出上下行参数，VMess 未写出相同参数。源码只在 Hysteria2 分支读取此字段。

**影响与建议**　不同协议的字段支持情况应直接反映在表单上。本次未测实际吞吐量，不能据此断定写出参数就等于严格限速。

[web/src/pages/NodesPage.tsx:520](../web/src/pages/NodesPage.tsx#L520) · [internal/core/compiler.go:122](../internal/core/compiler.go#L122)

### 9. 规则库更新状态 · 源码核对

批量更新接口给记录写入当天日期，然后调用内核应用流程。当前路径未确认各远端文件是否下载、校验和加载成功。

**影响与建议**　分开记录上次请求、上次成功、失败原因与已生效版本，避免把重载请求显示为全部更新成功。

[internal/api/handlers_routing_settings.go:533](../internal/api/handlers_routing_settings.go#L533) · [internal/core/compiler.go:194](../internal/core/compiler.go#L194)

## 六个模块逐项对照

### 1. 系统总览

**OpenMili 入口**　运行总览、实时连接、内核日志。

**3x-ui 对应位置**　系统状态、节点、Xray 指标。

| 子功能 | OpenMili | 3x-ui | 取舍与建议 |
| --- | --- | --- | --- |
| 首页与常用操作 | 直接新建节点或订阅，展开线路能复制、扫码、查看连接。 | 集中放置内核启停、版本、备份、日志、历史记录。 | 日常发配置选 OpenMili，主机维护选 3x-ui。 |
| 流量历史 | 后端每 2 秒采样，保留最近 36 个点，约一分钟。可暂停和切表格。 | 概览可切换 2 分钟到 12 小时，系统历史最长可选 7 天。 | 3x-ui 更适合定位昨晚的流量高峰。 |
| 连接排查 | 按入站、来源和目标筛选，查看出口、速率和时长，可以断开单条连接。 | 首页提供 TCP / UDP 趋势，客户端侧可查在线状态、最近在线和使用记录。 | OpenMili 找具体连接更直接，3x-ui 更方便查某个用户。 |
| 日志与审计 | 内核日志可筛选、复制、清空，内存列表上限 200 条。管理操作另有审计页和 CSV 导出。 | 面板、Xray、AmneziaWG 有独立日志入口，另有内核指标和历史图。 | 保留独立审计页，补历史检索和异常时间线。 |
| 多台服务器 | 当前主要管理本机。私有互联接口返回主机名、版本和节点数等摘要。 | 有服务器列表、心跳、指标历史、配置同步、远程重启和更新，部分操作需专用权限。 | 3x-ui 优势明确。多台机器才需要引入服务器管理。 |

**OpenMili 依据**　[web/src/pages/OverviewPage.tsx:101](../web/src/pages/OverviewPage.tsx#L101) · [internal/core/manager.go:401](../internal/core/manager.go#L401) · [internal/core/manager.go:511](../internal/core/manager.go#L511) · [internal/core/manager.go:657](../internal/core/manager.go#L657) · [internal/peer/mesh.go:25](../internal/peer/mesh.go#L25) · [internal/api/router.go:70](../internal/api/router.go#L70)

**3x-ui 依据**　`frontend/src/pages/index/OverviewActionBar.tsx:92` · `frontend/src/pages/index/OverviewRangeSelect.tsx:4` · `internal/web/controller/server.go:57` · `internal/web/service/metric_history.go:28` · `internal/web/controller/node.go:31` · `docs/content/docs/zh/operations/multi-node.mdx:9`

### 2. 订阅管理

**OpenMili 入口**　全部订阅、已启用、已停用。

**3x-ui 对应位置**　客户端、分组、主机、面板设置中的订阅相关页、订阅者页面。

| 子功能 | OpenMili | 3x-ui | 取舍与建议 |
| --- | --- | --- | --- |
| 一人多条线路 | 一份订阅勾选多条入站。每份订阅按线路派生凭据，可停用或重置链接。 | 一个客户端能关联多个入站，有独立用量、分组、备注和订阅标识。 | 少量分享用 OpenMili 很直接。长期维护一批人，3x-ui 更强。 |
| 流量与到期 | 有订阅配额、周期和次数表单。离线样本中，超额和末期已过仍能下载。 | 客户端有用量、到期限制、停用和续期处理，流量重置与续期可分开。 | OpenMili 应先补齐按订阅执行的限制。 |
| 续期与恢复 | 可设置每隔几天重置和次数。后台周期处理主要覆盖入站。 | 支持固定天数、每周和每月续期，处理短月、漏过多个周期和续期后恢复。 | 先分清下次流量重置日、服务到期日和手动停用。 |
| 设备与在线 | 入站可限制同时出现的来源 IP 数。共享入站时多人共用一个上限。 | 可查客户在线、最近 IP 和设备记录。IP 限制有环境要求，设备标识限制用于支持的订阅请求。 | IP 数和设备数含义不同，不能把 IP 数标成设备数。 |
| 分组与批量 | 订阅可查找、编辑、启停、重置链接。已有批量操作主要在入站页。 | 支持分组、批量创建、调整额度与期限、关联或移除入站、导入导出。 | 在订阅页加分组筛选和勾选后的批量菜单。 |
| 客户端格式 | 自动识别、Clash / Mihomo、sing-box JSON、Base64，支持 IPv4、IPv6 和双栈选项。 | 原始链接、可选 Base64、Xray JSON、Clash / Mihomo 与旧版 Clash 兼容输出，可定制格式。 | 两种 JSON 面向不同内核，迁移时要按客户端核对。 |
| 收件人打开链接 | 管理端可预览、扫码或复制。订阅接口直接返回配置内容。 | 浏览器可显示剩余用量、订阅链接、应用和配置列表，有自定义页面模板。 | 3x-ui 对接收链接的新手更方便，值得优先借鉴。 |
| 分享地址 | 支持全局地址覆盖、域名和双栈，面板也有 DNS 主机映射。 | 受管主机可为同一入站生成多个对外地址，按用户组、格式等控制展示。 | 先做每条入站的备用分享地址，DNS 映射单独保留。 |

**OpenMili 依据**　[web/src/pages/SubscriptionsPage.tsx:75](../web/src/pages/SubscriptionsPage.tsx#L75) · [web/src/pages/SubscriptionsPage.tsx:251](../web/src/pages/SubscriptionsPage.tsx#L251) · [web/src/context/PanelContext.tsx:409](../web/src/context/PanelContext.tsx#L409) · [internal/sub/renderer.go:23](../internal/sub/renderer.go#L23) · [internal/sub/renderer.go:181](../internal/sub/renderer.go#L181) · [internal/api/handlers_nodes.go:549](../internal/api/handlers_nodes.go#L549) · [internal/core/manager.go:590](../internal/core/manager.go#L590)

**3x-ui 依据**　`frontend/src/pages/clients/ClientsPage.tsx:1469` · `internal/web/controller/client.go:58` · `internal/web/controller/group.go:31` · `internal/web/service/inbound_disable.go:112` · `internal/web/service/calendar_renew.go:100` · `internal/web/service/client_hwid.go:37` · `frontend/src/pages/sub/SubPage.tsx` · `docs/content/docs/zh/config/subscription.mdx:35` · `docs/content/docs/zh/operations/multi-node.mdx:64`

### 3. 入站节点

**OpenMili 入口**　全部、VLESS、HY2、Trojan、VMess、SS2022、SOCKS5、HTTP。

**3x-ui 对应位置**　入站、客户端、节点、主机。

| 子功能 | OpenMili | 3x-ui | 取舍与建议 |
| --- | --- | --- | --- |
| 入站选择 | 提供 7 种预设，包括 VLESS REALITY、Hysteria2、Trojan、VMess、Shadowsocks 2022、SOCKS5 和 HTTP。 | 常见入站之外还有 WireGuard、AmneziaWG、TUIC、MTProto、Mixed、Tunnel、TUN、MASQUE 等。 | 3x-ui 选择更多。OpenMili 保留常用预设的短表单。 |
| 传输和高级项 | 按协议设定组合，例如 VMess 使用 WS + TLS。额外的凭据、配额和路由放在折叠区。 | 可独立选择传输、安全层、回落和高级参数，例如 gRPC、HTTPUpgrade、XHTTP。 | 固定组合减少新手决策，复杂部署更适合 3x-ui。 |
| 创建与复用 | 自动选端口、补凭据。可克隆、复制、扫码，批量启停或切换出口。 | 入站可导入、克隆、批量删除、重置流量和管理所关联的客户端。 | 保留 OpenMili 的快捷创建，加入可复用模板。 |
| 限额与限速 | 有线路配额、周期和并发 IP 限制。限速字段目前仅在 Hysteria2 入站写出。 | 可按入站或客户设流量、到期及重置规则，周期重置可保留客户用量。 | 两种额度的对象不同。限速只在支持的协议下显示。 |
| 失效与重发 | 节点凭据和订阅令牌分开重置。订阅凭据还与订阅令牌、线路标识等相关。 | 可单独编辑用户、解除入站关联、重置用量和查看关联设备。 | 操作前标明影响一条线路、一份订阅还是多人。 |
| 跨服务器迁移 | 本机有克隆，整机迁移可用备份恢复。未见跨主机迁移任务。 | 支持远端入站管理及迁移预览、状态查询等，适用范围受协议与节点能力限制。 | 多服务器场景 3x-ui 占优。先补本机修改影响预览。 |

**OpenMili 依据**　[web/src/pages/NodesPage.tsx:24](../web/src/pages/NodesPage.tsx#L24) · [web/src/pages/NodesPage.tsx:316](../web/src/pages/NodesPage.tsx#L316) · [internal/inbound/generator.go:90](../internal/inbound/generator.go#L90) · [internal/api/handlers_nodes.go:291](../internal/api/handlers_nodes.go#L291) · [internal/api/handlers_nodes.go:399](../internal/api/handlers_nodes.go#L399) · [internal/core/compiler.go:100](../internal/core/compiler.go#L100) · [internal/core/scheduler.go:11](../internal/core/scheduler.go#L11)

**3x-ui 依据**　`internal/database/model/model.go:76` · `frontend/src/pages/inbounds/form/InboundFormModal.tsx` · `internal/web/controller/inbound.go:122` · `internal/web/controller/inbound_move.go:22` · `docs/content/docs/zh/config/inbounds.mdx:51` · `docs/content/docs/zh/config/clients.mdx:33`

### 4. 出站节点

**OpenMili 入口**　全部出站、免费出站、自定义出站、可选的付费出站。付费页含住宅 IP 市场、已购出站和 API 分润监控。

**3x-ui 对应位置**　出站、Xray 配置中的均衡器与监视器。

| 子功能 | OpenMili | 3x-ui | 取舍与建议 |
| --- | --- | --- | --- |
| 导入和绑定 | 可粘贴单条链接、手填 6 类出站、导入 Proton WireGuard 配置、批量绑定入站。 | 多种出站、导入导出、链式代理、远程订阅池等。 | OpenMili 适合一次绑定几条线路，3x-ui 适合管理大批上游。 |
| 远程出站订阅 | 给客户端发订阅已有单独入口。未见定时从远程地址拉取一批出站的任务。 | 支持导入预览、定时刷新、稳定标签、排序、状态和更新时间。 | 出站页增加“从订阅导入”，刷新前显示增删差异。 |
| 内置服务 | WARP 有注册及配置代码。VPNGate 的隔离桥接没有实现，另外三种服务依赖本机已有进程。 | 提供 WARP、NordVPN 和 PIA 等入口，第三方服务也需满足各自接入条件。 | 按真实状态区分可用、缺依赖、不可用，减少新手试错。 |
| 出口检测 | 通用探测主要检查 TCP 端口。WARP 端点扫描没有等待响应，初始化也会直接赋延迟值。 | 支持单条或批量测试。HTTP 模式经指定出站发出请求，可区分首次请求和复用连接。 | 3x-ui 的请求测试更接近使用结果。OpenMili 应区分端口可达和完整请求成功。 |
| 自动选择与故障切换 | 支持固定出口和前置出站。编译器跳过缺少成员配置的 selector 和 urltest。 | 有随机、轮询、最低延迟、最低负载、健康监视和备用均衡器。 | 先支持指定备用出口，默认不允许未经选择的直接连接。 |
| 付费出站 | 有商品列表、下单、续费、换 IP 和回调处理。依赖 Partner Hub、供应商和密钥，未配置时列表为空。 | 有面向特定服务商的接入。未见同类的住宅 IP 订单和分润管理页。 | OpenMili 有差异化入口。未配置时保持隐藏，不能按现成可购买计。 |
| 删除和改名 | 删除出站后保留引用，生成配置时将失效引用指向阻断。可以防止意外直连。 | 出站改名可传播到关联项，删除前有影响列表和引用清理逻辑。 | 借鉴影响预览。列出依赖的订阅、入站、规则及前置出口，让用户指定替代项。 |

**OpenMili 依据**　[web/src/pages/OutboundsPage.tsx:242](../web/src/pages/OutboundsPage.tsx#L242) · [web/src/pages/OutboundsPage.tsx:664](../web/src/pages/OutboundsPage.tsx#L664) · [internal/api/handlers_outbounds.go:24](../internal/api/handlers_outbounds.go#L24) · [internal/api/handlers_outbounds.go:136](../internal/api/handlers_outbounds.go#L136) · [internal/api/handlers_outbounds.go:316](../internal/api/handlers_outbounds.go#L316) · [internal/freenodes/ovpnbridge/bridge.go:13](../internal/freenodes/ovpnbridge/bridge.go#L13) · [internal/freenodes/warp/warp.go:74](../internal/freenodes/warp/warp.go#L74) · [internal/core/compiler.go:369](../internal/core/compiler.go#L369) · [internal/probe/probe.go:12](../internal/probe/probe.go#L12) · [internal/api/marketplace.go:27](../internal/api/marketplace.go#L27) · [internal/store/provider_orders.go:78](../internal/store/provider_orders.go#L78)

**3x-ui 依据**　`frontend/src/pages/xray/outbounds/OutboundsTab.tsx:569` · `internal/web/job/outbound_subscription_job.go:9` · `internal/web/service/outbound/probe_http.go:25` · `internal/web/controller/xray_setting.go:44` · `frontend/src/pages/xray/reference-cleanup.ts:6` · `frontend/src/pages/xray/XrayPage.tsx:134` · `docs/content/docs/zh/operations/outbounds-routing.mdx:104`

### 5. 路由规则

**OpenMili 入口**　全部规则、订阅规则、入站规则、全局规则、命中测试。

**3x-ui 对应位置**　路由中的基础设置、规则和测试，以及 Xray 配置中的 DNS、均衡器和高级编辑。

| 子功能 | OpenMili | 3x-ui | 取舍与建议 |
| --- | --- | --- | --- |
| 谁的设置优先 | 先查订阅规则及指定出口，再查入站规则及非直连默认出口，最后查全局规则。层内可排序。 | 按规则顺序取首个匹配项。可结合用户、入站、协议、目的地等条件指定出口或均衡器。 | OpenMili 容易解释优先级，3x-ui 表达复杂组合更灵活。 |
| 规则条件 | 编辑器提供域名后缀、GeoSite、GeoIP、IP 网段和端口。单条规则选择一种类型、多个值。 | 可以在一条规则中组合多类条件，有地理分类浏览、条目查询和校验。 | 先加类别搜索、冲突提示，再按需求开放组合条件。 |
| 命中测试 | 能逐层解释选中和跳过的原因。GeoIP 使用文本包含判断，GeoSite 依赖关键词表。 | 构造一条测试请求，请运行中的 Xray 判断目标出口。结果依赖当前生效的配置。 | 保留分层解释，区分规则推演、内核判定和实际联网验证。 |
| 命中次数 | 按事件描述中出现的出口标签累计。两条规则共用出口时可能同时增计。 | 有出站流量、路由测试和均衡器状态。未据此认定有精确的逐规则计数。 | 有稳定规则标识再显示精确次数，否则降为出口统计。 |
| 规则库与 DNS | 可配置 DNS 上游、主机映射和远程规则集。手动更新接口先写日期再应用配置。 | 可配置 DNS、地理文件和高级配置，并在编辑规则时查找可用分类。 | 先显示最近一次下载及校验结果，分开记录请求时间和成功时间。 |

**OpenMili 依据**　[web/src/pages/RoutingPage.tsx:154](../web/src/pages/RoutingPage.tsx#L154) · [web/src/pages/RoutingPage.tsx:369](../web/src/pages/RoutingPage.tsx#L369) · [internal/core/compiler.go:184](../internal/core/compiler.go#L184) · [internal/core/compiler.go:226](../internal/core/compiler.go#L226) · [internal/core/compiler.go:477](../internal/core/compiler.go#L477) · [internal/api/handlers_routing_settings.go:195](../internal/api/handlers_routing_settings.go#L195) · [internal/api/handlers_routing_settings.go:533](../internal/api/handlers_routing_settings.go#L533) · [internal/routing/simulator.go:178](../internal/routing/simulator.go#L178) · [internal/routing/simulator.go:245](../internal/routing/simulator.go#L245) · [internal/store/usage.go:27](../internal/store/usage.go#L27)

**3x-ui 依据**　`frontend/src/pages/xray/routing/RoutingTab.tsx:419` · `frontend/src/pages/xray/routing/RuleFormModal.tsx` · `frontend/src/pages/xray/XrayPage.tsx:224` · `internal/web/controller/xray_setting.go:424` · `internal/xray/api.go:630` · `docs/content/docs/zh/operations/outbounds-routing.mdx:123`

### 6. 系统设置

**OpenMili 入口**　账号安全、网络设置、证书管理、备份通知、语言外观、流量计费、内核设置、审计日志。

**3x-ui 对应位置**　面板设置中的通用、安全、Telegram、邮件、Discord、微信、订阅、订阅格式、订阅均衡器。另有系统状态、Xray 配置和 API 文档。

| 子功能 | OpenMili | 3x-ui | 取舍与建议 |
| --- | --- | --- | --- |
| 安装与找回入口 | 常驻命令 mili，首屏放地址、账号密码、HTTPS、更新和卸载。80 端口占用有交互提示。 | 常驻命令 x-ui，菜单有更新渠道、旧版本、端口、证书、服务和数据库等 29 个编号操作。 | OpenMili 的首屏更贴合新手，保留高级维护的折叠入口。 |
| 更新与卸载 | 终端可更新。受管 Linux 安装支持网页输入管理员密码卸载，默认保留数据和备份。 | 面板内可查版本、切换更新渠道和更新，终端可选旧版本、卸载、管理服务。 | OpenMili 可增加网页检查更新、更新前备份和失败恢复。 |
| 账号与授权 | 密码、两步验证、登录白名单、失败次数限制、只读或读写密钥、管理操作审计。 | 支持两步验证、LDAP、带权限范围和有效期的 API 令牌，以及独立启停。 | OpenMili 保持简洁，优先为密钥加到期和暂停功能。 |
| 证书 | 终端走公开证书申请流程。网页可导入证书，但网页 ACME 申请和续签离线结果均为自签。 | x-ui 菜单有域名、IP 证书、Cloudflare DNS 验证和续期管理，网页可配置证书路径。 | 优先修复 OpenMili 网页签发和续签，失败时保留旧证书。 |
| 流量成本 | 可填主机价格、币种、付款周期、额度与到期日，估算每 GB 成本。汇率为内置值。 | 重视网卡、主机和客户用量。未见同等的主机租金折算与每 GB 成本页。 | OpenMili 有实用的成本视角，需注明估算口径和汇率来源。 |
| 月度保护 | 本月流量取入站累计值之和。界面写“达 98% 自动停机”，后台分别处理节点额度和主机告警。 | 有客户、入站额度和统计周期。未据此认定具备相同的整机 98% 保护。 | 先核准账期和统计来源，再决定整机告警或暂停哪些服务。 |
| 备份与数据库 | SQLite，支持 JSON 迁移、每日或每周备份以及可选 Telegram 推送。备份可能含私钥。 | 支持 SQLite 和 PostgreSQL，数据库导入导出、迁移和机器人备份，证书文件需另行核对。 | 单机备份 OpenMili 步骤少。3x-ui 更适合已有数据库运维体系的用户。 |
| 通知与自助 | Telegram 和通用 Webhook 可推送告警，支持通知测试。 | Telegram、Discord 机器人，邮件、微信通知等。用户可通过已关联的机器人查询用量。 | 先把消息送达情况和失败重试做好，再按需求增加渠道。 |
| 内核与运维 | 可预览配置、修改日志级别和重载。加载新配置前校验，启动失败尝试恢复旧运行文件。 | 内核版本、启停、指标、地理文件、DNS 和高级 JSON 编辑相对集中。 | 保留已保存和已生效的区别。建议增加变更预览，明确数据库与运行配置的差异。 |
| 集成与界面 | 五种语言、深浅主题、快捷搜索，具备 REST 接口和专门的操作审计页。 | 有面板内 API 文档、OpenAPI、可选 MCP、PWA 和更多语言，一级入口也更多。 | API 文档可收进设置。按常用任务安排界面，避免增加新手首屏选项。 |

**OpenMili 依据**　[deploy/openmili.sh:541](../deploy/openmili.sh#L541) · [deploy/openmili.sh:850](../deploy/openmili.sh#L850) · [internal/api/uninstall.go:21](../internal/api/uninstall.go#L21) · [web/src/pages/SettingsPage.tsx:190](../web/src/pages/SettingsPage.tsx#L190) · [web/src/context/PanelContext.tsx:22](../web/src/context/PanelContext.tsx#L22) · [web/src/lib/currency.ts:6](../web/src/lib/currency.ts#L6) · [internal/api/router.go:147](../internal/api/router.go#L147) · [internal/core/manager.go:223](../internal/core/manager.go#L223) · [internal/core/manager.go:666](../internal/core/manager.go#L666) · [internal/store/backup_migration.go:22](../internal/store/backup_migration.go#L22) · [internal/tgbot/notifier.go:26](../internal/tgbot/notifier.go#L26)

**3x-ui 依据**　`x-ui.sh:4458` · `frontend/src/pages/settings/SettingsPage.tsx:43` · `internal/web/controller/server.go:57` · `internal/web/controller/setting.go:72` · `internal/database/model/model.go:186` · `internal/web/controller/api.go:228` · `internal/web/controller/pwa.go` · `docs/content/docs/zh/config/ssl-certificates.mdx:24` · `docs/content/docs/zh/operations/backup-restore.mdx:9` · `docs/content/docs/zh/operations/telegram-bot.mdx:6`

## 保留六个主菜单的改进顺序

### 第一批　让现有功能的结果可信

| 改动 | 验收时要看到的结果 |
| --- | --- |
| 统一网页和终端证书流程 | 申请失败有明确错误且不替换旧证书。签发后验证域名、签发者、完整证书链及当前实际提供的证书。自动续签有下次时间、上次结果与失败通知。 |
| 补订阅配额和到期处理 | 同一入站挂两份订阅，A 超额只影响 A。重置后按策略恢复，手动停用的 B 保持停用。下载结果、已生成配置和运行状态一致。 |
| 区分主机、入站和订阅用量 | 重置或删除一条线路，主机账期流量不减少。同一份流量不把入站和订阅重复相加。到达阈值后执行明确选定的动作，有事件记录和恢复入口。 |
| 改正测速与规则统计 | 同一出口的两条规则仅命中一条时，另一条不增加。端口可达但请求失败时显示原因。无数据时显示未测。 |

### 第二批　让用户少做重复操作

1. **订阅管理**　默认列表直接显示订阅名、剩余流量、服务到期时间、最近在线和状态。分组和到期状态做筛选，选中后才展示批量续期、换入站和停用。每份订阅允许备注归属人。
2. **订阅分享**　浏览器打开同一链接时显示剩余量、到期日和适用客户端的导入入口。原有客户端继续获取原格式。分享页不展示管理端信息。
3. **系统总览**　在现有流量图增加 1 小时、24 小时、7 天选择。告警能直接打开相关的订阅、出站或日志，保留当前一键断开连接。
4. **出站节点**　新增远程订阅导入预览、刷新差异和指定备用出口。删除或改名前列出受影响对象，确保可取消或改绑。

### 第三批　有需求再扩展

多服务器先放入“系统总览 → 服务器”，单机时默认隐藏。API 文档、数据库迁移和高级参数收在系统设置。新增协议应按实际客户端需求排序，避免把每种协议都放进常驻导航。

## 四组离线验证的边界

| 验证项 | 输入与检查 | 本地观察 |
| --- | --- | --- |
| 证书 | 调用网页所用的 Issue 与 Renew，在临时目录用保留的无效域名，核对证书颁发者、主体以及自身公钥验签 | HTTP、DNS 两种方法首次生成和续签共四次均为自签。未向公开机构发起真实订单。 |
| 订阅下载 | 在内存中调用实际 HTTP 处理器，使用同一测试入站，分别构造正常、超额、末期已过、手动停用四份订阅 | 前三份返回 200 且有配置正文，停用样本 404。未用外部客户端实连。 |
| 配置编译 | 启用状态的测试订阅已超额度且末期已过，分别编译 VMess、Hysteria2 入站。另检查超额入站的周期判断 | 两份配置仍含该订阅身份。限速值只在 Hysteria2 分支写出。入站自身超额时周期函数会停用入站。 |
| 命中计数 | 临时 SQLite 中两条规则共用同一出口，向 ApplyTraffic 提交一次指向 A 的合成事件 | A、B 各加 1。实际连接是否传回可用的规则标识还需联调。 |

3x-ui 文件位置均相对用户提供的 3x-ui-main 根目录。OpenMili 链接相对本项目 docs 目录，行号以本次快照为准。
