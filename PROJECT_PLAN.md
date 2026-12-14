# Mili-sing-box-ui 项目蓝图（v3.0）

> 详细的产品规格、数据模型、`sing-box` 三级分流编译规则及 8 个阶段性开发目标已沉淀至权威开发文档：[docs/DEVELOPMENT_DOC.md](./docs/DEVELOPMENT_DOC.md)。

## 项目定位

米粒 sing-box 面板（Mili-UI）是面向 Linux 服务器的轻量级 **Go + `sing-box`** 节点与出站控制面板：
- **极简交互**：去废话、单行高密度列表、6 大一级菜单（`系统概览` · `节点管理` · `订阅管理` · `出站管理` · `路由规则` · `系统设置`）+ 顶部子功能 TAB。
- **纯代理节点入站**：支持 `VLESS REALITY`（默认）、`Hysteria2`、`Trojan`、`VMess`、`Shadowsocks 2022`、`SOCKS5`、`HTTP`；1 秒极速创建（高级配置、周期自动重置、出站/规则绑定均默认折叠）、内置/随机/自定义伪装域名、一键重置凭据防滥用。
- **订阅聚合与三级分流优先级**：订阅一键聚合多个节点生成单一二维码，且满足 **订阅级智能分流（P1）> 节点独立规则（P2）> 全局兜底（P3）**。
- **统一出站管理**：
  - **免费出站（按需单独开启）**：Cloudflare WARP、VPNGate（用户态/NetNS 隔离 OpenVPN）、Psiphon、Tor、RiseupVPN、Proton/Tailscale 导入；默认全关闭，点开哪几个就运行哪几个，单台 VPS 可并行挂出多国免费出口。
  - **付费出站（住宅 IP 供应商 API 集市）**：用户直付厂商收银台，面板自动拉取住宅 IP 挂载为出站，平台通过服务端 Partner API + HMAC Webhook 透明对账抽佣（协议见 [docs/PROVIDER_API_SPEC.md](./docs/PROVIDER_API_SPEC.md)）。
  - **自定义出站**：手动节点与外部订阅导入，支持链式前置中转。

## 研发顺序总览

遵循 **「先前端（4 个目标）→ 后后端（4 个目标）」** 逐阶段验收交付，完整里程碑清单见 [docs/DEVELOPMENT_DOC.md#5-分阶段开发目标先前端-4-目标--后后端-4-目标](./docs/DEVELOPMENT_DOC.md)。
