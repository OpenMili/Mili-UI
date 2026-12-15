# Mili-sing-box-ui

**米粒 sing-box 面板（Mili-UI）** 集中管理节点、订阅、路由和流量。内置多种免费出站服务，可按节点、端口或订阅选择全球不同地区的出口 IP。可用地区和速度取决于上游服务。

[下载发行版](https://github.com/OpenMili/Mili-UI/releases/latest) · [管理菜单](#终端控制菜单) · [桌面预览](docs/previews/login.png) · [手机预览](docs/previews/login-mobile.png) · [更新说明](docs/AUTOMATIC-UPDATES.md)

## 一键安装

在服务器的 **Bash 终端**选一条运行。需要 `curl`，Linux 版需要 root 或 sudo 权限。首次安装可以一路按回车。安装完成后请保存终端里的网址、账号和密码。以后输入 `mili` 打开菜单。

### Linux 完整版

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/OpenMili/Mili-UI/main/install.sh)
```

### Linux 精简版（256M）

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/OpenMili/Mili-UI/main/install.sh) --lite
```

保留面板功能，减少日志、缓存和探测并发，适合少量节点。已在 256 MiB 内存、无交换空间的 Debian 和 Alpine 虚拟机上验证轻负载运行。

### Docker 完整版

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/OpenMili/Mili-UI/main/install.sh) --docker
```

需要 Docker Engine、`flock` 和 Docker 操作权限。默认使用主机网络、容器 `mili-ui` 和数据卷 `mili-ui-data`。旧版标准容器再次运行该命令只补装宿主机菜单。自定义容器名、数据卷或镜像时请沿用原参数。Compose 部署请继续用 Compose 管理。

<details>
<summary>Alpine 等只有 sh 的系统</summary>

```sh
sh -c "$(curl -fsSL https://raw.githubusercontent.com/OpenMili/Mili-UI/main/install.sh)" sh
```

默认新装 Linux 完整版。在末尾加 `--lite` 安装精简版，或加 `--docker` 安装 Docker 版。

</details>

## 首次设置

1. **选择语言**。回车使用简体中文。
2. **输入域名或 IP**。回车自动识别。网卡只有内网地址时，程序通过多个 HTTPS 服务核对公网出口 IP。若服务器使用共享出口、端口映射或反向代理，请填入实际访问地址。
3. **设置面板端口、网址后缀、管理员账号和密码**。每项都可以单独回车，自动选择空闲端口并随机生成后缀、账号和密码。随机密码为 14 位，避开 `0/O`、`1/I/l`。手动输入时屏幕不显示字符，输完按回车确认。
4. **申请 HTTPS 证书**。已有指向服务器的域名时输入 `y`。回车跳过。80 端口被占用或申请失败时继续安装，稍后可运行 `mili https` 重试。

安装完成后，复制终端里的**完整面板地址**到浏览器，填写「登录信息」里的账号和密码。登录页默认留空，密码只在首次安装结果中显示一次。忘记网址运行 `mili info`，忘记密码运行 `mili passwd`。保留数据重装会沿用原账号和网址。

## 终端控制菜单

```sh
mili
```

| 常用操作 | 快捷命令 |
|---|---|
| 查看面板地址和账号 | `mili info` |
| 修改登录网址里的域名或 IP、恢复自动识别 | `mili host`、`mili host auto` |
| 修改账号和密码 | `mili passwd` |
| 查看状态和日志 | `mili status` |
| 启动、停止、重启 | `mili start`、`mili stop`、`mili restart` |
| 检查更新、执行升级 | `mili check-updates`、`mili update` |
| 备份、恢复 | `mili backup`、`mili restore 文件路径` |
| 确认卸载，默认保留数据 | `mili uninstall` |

**卸载** 无需再输入面板密码。终端按回车取消，输入 `y` 确认。受管 Linux 面板也可在登录后进入「系统设置 → 账号安全」确认卸载。若要一并永久删除 Linux 面板数据和备份，须额外输入 `DELETE`。

`mili host` 只修改终端显示的 HTTP 地址，无需重启，不改变监听端口、证书或节点分享地址。HTTPS 优先显示证书域名。检测到 1Panel 时，请在「安全 → 防火墙」和云安全组核对面板端口和节点端口，面板端口仅放行自己的 IP。

**Linux** 在菜单按 `M` 展开更多操作。`mili https` 申请证书，`mili update panel` 只更新面板，`mili update core` 选择 sing-box 版本。

**Docker** 在宿主机运行菜单。若 `mili` 已由其他程序使用，改用 `mili-docker`。普通用户安装时，请以终端显示的路径为准。面板和 sing-box 随镜像一起更新。卸载保留数据卷。备份文件保存在宿主机，请妥善保管。

<details>
<summary>只修复菜单，保留现有服务和数据</summary>

Linux 完整版和精简版通用

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/OpenMili/Mili-UI/main/install.sh) --menu-only
```

Docker 宿主机

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/OpenMili/Mili-UI/main/install.sh) --docker --menu-only
```

`--menu-only` 仅接入已有的脚本安装实例。找不到实例时会停止，不会新建服务。

[一键安装入口](install.sh) · [Linux 安装脚本](deploy/install.sh) · [控制菜单源码](deploy/mili.sh) · [Docker 安装与宿主机菜单](deploy/install-docker.sh)

</details>

## 安装前确认

- [安装入口](install.sh) 获取最新正式发行版，校验安装脚本的 SHA-256 后执行。已安装 Linux 版时，省略版本参数会保留现有类型。
- 访问端口和后缀以安装结果为准。请在云防火墙或安全组中只允许自己的 IP 访问面板端口，公网登录前请启用 HTTPS。默认入站使用 `443`，首次安装时若已占用会另选端口。内核本地接口使用 `9090`。
- Linux 和 Docker 提供 x86-64（amd64）、x86 32 位（386）、ARM64 和 ARMv7 包。安装脚本支持 Debian、Ubuntu、Alpine、Fedora、Rocky Linux、AlmaLinux、Arch Linux 和 openSUSE 等系统的依赖安装。

[发行与测试说明](docs/RELEASE-PLAN.md) · [面板操作](docs/PANEL-FEEDBACK.md) · [开发文档](docs/DEVELOPMENT_DOC.md)
