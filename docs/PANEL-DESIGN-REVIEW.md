# OpenMili 面板对比和改进记录

2026 年 12 月 13 日 · 8 个面板版本或分支 · 12 份 GitHub 源码快照

**开通、维护、排查**是这次比较的重点。给 8 个人开相同的试用订阅，管理员现在只需打开一次“新建订阅”，选“7 天 · 5 GB”，填数量 8 和名称，确认线路并提交。每个人都有独立的订阅链接、用量和有效期。面板会单独显示这 8 人，旧用户即使名称前缀相同也不会混进来。

[查看订阅列表](./previews/panel-review/list-1360.png) · [批量创建](./previews/panel-review/create-1360.png) · [手机列表](./previews/panel-review/list-390.png) · [手机创建](./previews/panel-review/create-390.png)

截图使用浏览器测试样例。操作记录、实时连接和流量数字均为演示数据。

## 八个面板各自值得借鉴的地方

| 参考项目 | 源码中看到的做法 | 原先的使用障碍 | OpenMili 本次采用的方式和取舍 |
|---|---|---|---|
| x-ui 原版 · vaxilu | 入站列表就能看用量、有效期和二维码 | 复制、分享、重置、删除并列，窄屏容易点错 | 复制和二维码留在首层。低频操作收进“更多”，重置和删除继续二次确认 |
| x-ui 分支 · alireza0 | 汇总在线和耗尽的用户，提供筛选和克隆 | 只看开关很难分辨是否正在使用，类似配置反复填写 | 首页点提醒进入对应名单，订阅可以复制为新订阅。只把当前能归属的连接计入在线 |
| 3x-ui · MHSanaei | 按入站和用户状态筛选，支持批量绑定和解绑 | 管理员需要逐人改线路，切换页面后得重新找人 | 点击入站的订阅数查看关联用户。勾选后批量增减线路，预览跳过项，保护最后一条启用线路 |
| s-ui · alireza0 | 批量新增、到期日和用量展示、出口延迟测试 | 录入一批用户要重复提交。测速后逐项翻找问题出口 | 同一表单用数量切换单条和批量。出口按低延迟排序，可筛选异常、未测速。筛选只读已有测速结果 |
| Marzban | 用户模板保存额度、相对期限、命名与入站范围 | 固定日期复制到下个月会缩短实际使用期限 | 模板记录剩余天数，使用时按面板当天重新计算。编号取当次输入的名称。路由沿用表单，模板不保存路由 |
| PasarGuard | 用明确的用户 ID 限定更新范围，批量前确认影响 | 筛选或实时信息变化可能影响待操作名单 | 打开确认框时保留选中名单，按明确 ID 提交。后端在同一数据库事务检查有效线路和最终绑定 |
| Remnawave | 保存列、排序、过滤快照，订阅页区分客户端平台 | 每次进面板都得重新筛分组和状态 | 书签只保存一套分组和状态，不保存搜索文本、订阅链接或勾选名单。暂不添加列配置页面 |
| Hiddify | 用户页把用量、设备和导入引导放在一起 | 用户拿到订阅地址后还要问用哪种格式 | 自助页自动选中设备，允许手动切换。提供复制、格式下载和剪贴板不可用时的手动复制，不加载外部脚本 |

## 日常使用入口

| 想完成的事 | 操作 | 边界 |
|---|---|---|
| 找出需要处理的订阅 | 系统总览 → 点击到期、流量或线路提醒 | 首页仅提示已启用的订阅。一个人可以同时出现在多种提醒中 |
| 查正在使用的连接 | 订阅管理 → 有实时连接 → 点击连接数 | 数字代表当前连接数，不等于人数或设备数。无法归属的连接只在全局列表显示。限定范围时禁止断开全部连接 |
| 记住常用名单 | 选好状态和分组后点书签，再点取消 | 保存在当前浏览器，按面板路径和管理账号区分。顶部“全部 / 已启用 / 已停用”仍可单独切换 |
| 批量开通 | 新建订阅 → 选模板 → 填数量和名称 → 检查首尾编号 | 默认数量 1，批量 2–50。新建时自动编号，遇到重名整批拒绝。各订阅单独计算用量 |
| 复用常用方案 | 新建或编辑订阅 → 存为常用模板 | 内置 7 天 5 GB、30 天 100 GB、90 天 300 GB。自定义模板上限 32 个，随服务器备份迁移。保存时只存分组、相对有效天数、配额、周期与线路 ID |
| 给新用户沿用现有配置 | 订阅行 → 更多 → 复制为新订阅 | 保留原明确到期日和分流选择，重开周期、生成独立链接。已过期的日期要重新确认 |
| 批量换线 | 勾选用户 → 批量管理 → 先添加新线路，再移除旧线路 | 窗口提示受影响和跳过的人数。批量移除会令任一受影响用户失去全部启用线路时，整批取消。删除节点是单独的管理动作，会列出影响范围 |
| 从入站或订阅查规则 | 点入站的规则数量或订阅的 P1 标记 | 数量只统计启用项，详情包括这条对象绑定的停用规则。搜索和限定目标时暂停排序，清除筛选后恢复 |
| 检查出口 | 出站节点 → 默认顺序下拉框 | 低延迟优先把无测速数据的项目排在后面。异常包括离线和降级，未测速单列 |
| 用户自己导入 | 二维码分享窗口 → 订阅自助页 | 中文和英文。iOS、Android、Windows、macOS、Linux 可手动切换。支持自动识别格式及 Clash/Mihomo、sing-box、V2Ray 专用链接 |

## 统计和保护规则

- “7 天内到期”含今天及之后 6 个自然日。用面板设定时区，明确到期日和有限周期结束日取较早一项。只有启用且未耗尽的订阅会进入提醒名单。
- “剩余流量 ≤ 10%”排除不限量和已经用尽的账号。判定使用未取整的计费用量。已到期、流量用尽、手动停用可分别查找。“无可用线路”表示没有绑定已启用的入站，未做外部可达性判断。
- 修复了新建接口复用旧 ID 会覆盖原记录的问题。批量新建由服务器生成独立标识和令牌，订阅与关联规则一起提交。单条新建仍兼容显式 ID，但拒绝已占用的 ID 或令牌。
- 一批变更只触发一次内核应用。校验或数据库写入失败时回滚该批。配置提交后内核应用失败时，面板注明已保存、待应用，请根据内核日志排查，避免重复创建。
- 内核停止、重启或连接采样失败后清空旧连接。列表的“有实时连接”只统计当前样本中有明确订阅标识的记录。
- 管理端新增文案覆盖原有五种语言。列表维持原有主导航和配色。切换状态时固定勾选框的垂直位置，移动端沿用卡片式列表。

## 范围和待评估项

这次重点核对指定版本的前端、模型和批量接口，未运行第三方面板或开展吞吐量、内存和安全性排名。源码目录独立保存。实现采用 OpenMili 自有组件与后端，未移入参考项目的代码、图片、图标或安装脚本。三个 Hiddify 仓库许可不同，不能把 Manager 的许可套用于整个项目。

| 方向 | 目前覆盖 | 进一步实施前需解决的问题 |
|---|---|---|
| 多个保存视图、列排序和跨端同步 | 一个浏览器默认筛选 | 需要明确团队账号间共享范围，评估是否值得增加设置项 |
| 多节点在线归属与设备历史 | 当前内核的实时连接 | 需要稳定的设备标识和留存规则。多个连接可能来自同一设备 |
| 客户端一键唤起、TV 和更多平台 | 五类设备的分步引导与专用链接 | 需要逐客户端实机验证唤起协议，避免把订阅令牌传给无关应用 |
| 大规模用户管理 | 批量创建和更新、精确选中与本页筛选 | 当前列表仍整页加载。大规模部署前需验证分页、按条件选择、并发修改冲突提示和高负载下的交互延时 |

## 复核入口

- 订阅的创建与批量变更见 [创建接口](../internal/api/subscription_provision.go)、[批量更新](../internal/api/subscription_batch.go) 和 [事务实现](../internal/store/subscription_provision.go)。
- 有效期和筛选见 [订阅策略](../web/src/lib/subscriptionPolicy.ts)、[筛选逻辑](../web/src/lib/useSubscriptionFilters.ts)。自助页见 [独立模板](../internal/sub/page.html)。
- 回归覆盖见 [接口测试](../internal/api/subscription_provision_test.go)、[隔离管理流程](../web/tests/management.cjs)、[多屏交叉测试](../web/tests/panel-workflows.cjs) 和 [布局测试](../web/tests/layout.cjs)。浏览器测试使用样例数据或临时数据库。

## 源码版本与阅读位置

链接固定在下载的 Git 提交。分支快照可能和正式发行版不同。3x-ui 的版本文件为 3.12.0。s-ui 前端与主仓库引用的提交一致。Hiddify 按 Manager、Panel、用户前端三层子模块指针取对应版本。许可列按仓库记录和本地许可文件整理。

| 仓库 | 提交 | 许可记录 | 核查文件 |
|---|---|---|---|
| alireza0/s-ui-frontend | [`285911073d79`](https://github.com/alireza0/s-ui-frontend/tree/285911073d798d60e22b7c399b61002844db7b3e) | GPL-3.0 | [Clients.vue](https://github.com/alireza0/s-ui-frontend/blob/285911073d798d60e22b7c399b61002844db7b3e/src/views/Clients.vue) · [ClientAddBulk.vue](https://github.com/alireza0/s-ui-frontend/blob/285911073d798d60e22b7c399b61002844db7b3e/src/layouts/modals/ClientAddBulk.vue) · [Outbounds.vue](https://github.com/alireza0/s-ui-frontend/blob/285911073d798d60e22b7c399b61002844db7b3e/src/views/Outbounds.vue) |
| alireza0/s-ui | [`6c0724a2115c`](https://github.com/alireza0/s-ui/tree/6c0724a2115c018aba905899acd70ad0f6bf03ad) | GPL-3.0 | [client.go](https://github.com/alireza0/s-ui/blob/6c0724a2115c018aba905899acd70ad0f6bf03ad/service/client.go) |
| alireza0/x-ui | [`3776779a8cdb`](https://github.com/alireza0/x-ui/tree/3776779a8cdbb2bd7acaeac2b9f93ed0b65b7be3) | GPL-3.0 | [inbounds.html](https://github.com/alireza0/x-ui/blob/3776779a8cdbb2bd7acaeac2b9f93ed0b65b7be3/web/html/xui/inbounds.html) |
| Gozargah/Marzban | [`7f396db3e703`](https://github.com/Gozargah/Marzban/tree/7f396db3e703d71a28060bc9ce4a532ec64cb1f4) | AGPL-3.0 | [user_template.py](https://github.com/Gozargah/Marzban/blob/7f396db3e703d71a28060bc9ce4a532ec64cb1f4/app/models/user_template.py) · [user_template.py](https://github.com/Gozargah/Marzban/blob/7f396db3e703d71a28060bc9ce4a532ec64cb1f4/app/routers/user_template.py) |
| hiddify/Hiddify-Manager | [`bd9bf70aac3c`](https://github.com/hiddify/Hiddify-Manager/tree/bd9bf70aac3c84ab9c3eb91dfd301331167045f0) | GPL-3.0 | [.gitmodules](https://github.com/hiddify/Hiddify-Manager/blob/bd9bf70aac3c84ab9c3eb91dfd301331167045f0/.gitmodules) |
| hiddify/hiddifypanel | [`704e64035b84`](https://github.com/hiddify/hiddifypanel/tree/704e64035b84253613ad44c8314afc3fd69cf395) | CC BY-NC-SA 4.0（LICENSE.md） | [usage.html](https://github.com/hiddify/hiddifypanel/blob/704e64035b84253613ad44c8314afc3fd69cf395/hiddifypanel/panel/user/templates/home/usage.html) · [android.html](https://github.com/hiddify/hiddifypanel/blob/704e64035b84253613ad44c8314afc3fd69cf395/hiddifypanel/panel/user/templates/home/android.html) · [ios.html](https://github.com/hiddify/hiddifypanel/blob/704e64035b84253613ad44c8314afc3fd69cf395/hiddifypanel/panel/user/templates/home/ios.html) · [windows.html](https://github.com/hiddify/hiddifypanel/blob/704e64035b84253613ad44c8314afc3fd69cf395/hiddifypanel/panel/user/templates/home/windows.html) · [user_front_assets.py](https://github.com/hiddify/hiddifypanel/blob/704e64035b84253613ad44c8314afc3fd69cf395/hiddifypanel/panel/user/user_front_assets.py) |
| hiddify/hiddify-user-front | [`362906766010`](https://github.com/hiddify/hiddify-user-front/tree/362906766010c63ee7e726e1a464c25ed7cd68de) | 未发现授权文件 | [AppModal.tsx](https://github.com/hiddify/hiddify-user-front/blob/362906766010c63ee7e726e1a464c25ed7cd68de/src/pages/home/components/AppModal.tsx) |
| MHSanaei/3x-ui | [`52c847e1ecf2`](https://github.com/MHSanaei/3x-ui/tree/52c847e1ecf2915de53504f06cdcb4c216aaaff1) | GPL-3.0 | [FilterDrawer.tsx](https://github.com/MHSanaei/3x-ui/blob/52c847e1ecf2915de53504f06cdcb4c216aaaff1/frontend/src/pages/clients/FilterDrawer.tsx) · [BulkDetachInboundsModal.tsx](https://github.com/MHSanaei/3x-ui/blob/52c847e1ecf2915de53504f06cdcb4c216aaaff1/frontend/src/pages/clients/BulkDetachInboundsModal.tsx) · [client.go](https://github.com/MHSanaei/3x-ui/blob/52c847e1ecf2915de53504f06cdcb4c216aaaff1/internal/web/controller/client.go) · [useInbounds.ts](https://github.com/MHSanaei/3x-ui/blob/52c847e1ecf2915de53504f06cdcb4c216aaaff1/frontend/src/pages/inbounds/useInbounds.ts) |
| PasarGuard/panel | [`2b75db15cb00`](https://github.com/PasarGuard/panel/tree/2b75db15cb0019a00252c59f9d1c34e6082a121f) | AGPL-3.0 | [user_template.py](https://github.com/PasarGuard/panel/blob/2b75db15cb0019a00252c59f9d1c34e6082a121f/app/models/user_template.py) · [bulk.py](https://github.com/PasarGuard/panel/blob/2b75db15cb0019a00252c59f9d1c34e6082a121f/app/db/crud/bulk.py) · [bulk-action-alert-dialog.tsx](https://github.com/PasarGuard/panel/blob/2b75db15cb0019a00252c59f9d1c34e6082a121f/dashboard/src/features/users/components/bulk-action-alert-dialog.tsx) · [_dashboard.bulk.create.tsx](https://github.com/PasarGuard/panel/blob/2b75db15cb0019a00252c59f9d1c34e6082a121f/dashboard/src/pages/_dashboard.bulk.create.tsx) |
| remnawave/backend | [`6853666801d6`](https://github.com/remnawave/backend/tree/6853666801d6d1925b6aec55824106100485777a) | AGPL-3.0 | [platform-types.constant.ts](https://github.com/remnawave/backend/blob/6853666801d6d1925b6aec55824106100485777a/libs/subscription-page/constants/platform-types.constant.ts) |
| remnawave/frontend | [`20fabab0d788`](https://github.com/remnawave/frontend/tree/20fabab0d788af97273d646614c6b9980f6f29d1) | AGPL-3.0 | [snapshot.ts](https://github.com/remnawave/frontend/blob/20fabab0d788af97273d646614c6b9980f6f29d1/src/features/dashboard/users/users-table-templates/lib/snapshot.ts) |
| vaxilu/x-ui | [`9c1be8c57a53`](https://github.com/vaxilu/x-ui/tree/9c1be8c57a53953b47ee7c09a93554e73816f907) | GPL-3.0 | [inbounds.html](https://github.com/vaxilu/x-ui/blob/9c1be8c57a53953b47ee7c09a93554e73816f907/web/html/xui/inbounds.html) |
