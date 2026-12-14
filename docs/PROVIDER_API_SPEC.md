# OpenMili Provider OpenAPI 接入规范

面板通过供应商创建待付款订单。用户在供应商收银台完成付款后，面板根据签名事件拉取已分配的代理，并提交订单状态和出站配置。Partner Hub 可以转发供应商接口并保存结算事件。

## 部署

| 服务 | 配置 |
|---|---|
| 面板 | `OPENMILI_PARTNER_HUB` 指向 Partner Hub 或供应商 API。`OPENMILI_PARTNER_ID` 与 `OPENMILI_PARTNER_SECRET` 用于该连接。 |
| Partner Hub | `OPENMILI_PARTNER_ID` 与 `OPENMILI_PARTNER_SECRET` 与面板一致。`OPENMILI_PROVIDER_URL`、`OPENMILI_PROVIDER_ID` 和 `OPENMILI_PROVIDER_SECRET` 对应供应商。`OPENMILI_PANEL_WEBHOOK_URL` 指向面板的 `/api/v1/marketplace/webhooks`。 |
| 结算存储 | 通过 Hub 的 `--data-dir` 或 `OPENMILI_HUB_DATA_DIR` 设置持久目录，保留 `partner-ledger.db`。 |

供应商与面板可以直接对接。直接对接时将供应商的回调发送至面板的 `/api/v1/marketplace/webhooks`。使用 Hub 时，供应商向 Hub 的 `/v1/openmili/webhooks/provider` 发送回调。HTTP 仅用于本机回环联调，外部地址使用 HTTPS。

## 认证

请求携带 `X-OpenMili-Partner-Id`、Unix 秒级时间戳 `X-OpenMili-Timestamp` 和十六进制 HMAC 签名 `X-OpenMili-Signature`。签名覆盖实际请求路径、查询字符串和原始请求体。无查询参数的旧回调可继续按原路径签名。

```text
HMAC-SHA256(secret, timestamp + "." + method + "." + request_target + "." + body)
```

## API

| 方法和路径 | 请求与响应 |
|---|---|
| `GET /v1/openmili/catalog` | 返回 `offers` 数组，使用面板的 `ResidentialOffer` 字段，例如 `skuId`、`providerId`、`protocols` 和 `priceUsd`。 |
| `POST /v1/openmili/orders` | 接收 `sku_id` 和 `quantity`，续费额外携带原订单的 `renew_order_id`。返回新的 `order_id` 与 `checkout_url`。 |
| `GET /v1/openmili/proxies?order_id={id}` | 支付后返回 `proxies` 数组。每个分配项提供稳定的 `id`、`host`、`port` 和 `protocol`。HTTP 和 SOCKS5 支持 `username`、`password`。WireGuard 提供 `private_key`、`peer_public_key` 和 CIDR 数组 `local_addresses`。可带 `exit_ip`、`expires_at`、`used_gb` 和 `quota_gb`。续费后的分配仍通过原订单 ID 查询。 |
| `GET /v1/openmili/usage?order_id={id}` | 供应商的用量查询，由 Hub 转发。 |
| `POST /v1/openmili/rotate` | 接收 `order_id`、`allocation_id` 并返回成功状态。面板随后重新拉取分配项。 |
| `GET /v1/openmili/settlements` | 由 Hub 提供，按面板和 Hub 的共享密钥签名。返回累计金额与持久化事件。 |

## 支付和结算回调

支持 `order.paid`、`order.renewed`、`order.refunded` 和 `usage.settled`。为每个事件提供稳定的 `event_id`。重试时保留相同的事件信息，并刷新请求时间戳和签名。收到非 2xx 响应应重试。Hub 即使已经保存事件也会在重试时继续向面板投递，面板和 Hub 分别去重。

```json
{
  "event_id": "evt_001",
  "event": "order.paid",
  "partner_id": "openmili_official",
  "order_id": "ord_9f83a102",
  "sku_id": "us_static_isp_30d",
  "gross_amount_usd": 4.90,
  "commission_rate": 0.20,
  "commission_usd": 0.98,
  "occurred_at": "2026-12-02T04:15:00Z"
}
```
