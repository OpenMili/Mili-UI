# Mili-sing-box-ui

**米粒 sing-box 面板（Mili-UI）** 集中管理节点、订阅、路由和流量。内置多种免费出站服务，可按节点、端口或订阅选择全球不同地区的出口 IP。可用地区和速度取决于上游服务。

[下载发行版](https://github.com/OpenMili/Mili-UI/releases/latest) · [管理菜单](#终端控制菜单) · [桌面预览](docs/previews/login.png) · [手机预览](docs/previews/login-mobile.png) · [更新说明](docs/AUTOMATIC-UPDATES.md)

## 一键安装 Linux 版本

在服务器终端选一条运行。需要 `curl` 和 root 或 sudo 权限。首次安装可设置账号、密码和 HTTPS。安装结束后请保存终端显示的地址和凭据。

### 完整版

```sh
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/OpenMili/Mili-UI/releases/latest/download/install.sh -o "$f" && sh "$f" --full --lang zh-CN)
```

### 精简版（256M）

```sh
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/OpenMili/Mili-UI/releases/latest/download/install.sh -o "$f" && sh "$f" --lite --lang zh-CN)
```

精简版保留面板功能，减少日志、缓存、并发探测和监控刷新。适合少量节点、轻负载。已在整机 256 MiB、无交换空间的 Debian 和 Alpine 虚拟机上验证安装、登录、转发和重启。更新会保留版本类型。

## 一键安装 Docker 版本

### 完整发行版

在已安装 Docker Engine 的 Linux 主机上运行。需要 `curl`、`flock` 和 Docker 操作权限。

```sh
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/OpenMili/Mili-UI/releases/latest/download/install-docker.sh -o "$f" && sh "$f")
```

默认容器名为 `mili-ui`，使用主机网络和 `mili-ui-data` 数据卷。已用旧版脚本安装？**重新运行上面的 Docker 命令即可补装菜单**，原容器继续运行，原账号和数据保留。自定义容器名、数据卷或镜像时请沿用原参数。Compose 部署请继续使用 Compose 管理。

## 终端控制菜单

安装后，在服务器终端输入一条命令即可打开菜单。

```sh
mili
```

| 常用操作 | 快捷命令 |
|---|---|
| 查看面板地址和账号 | `mili info` |
| 修改账号和密码 | `mili passwd` |
| 查看状态和日志 | `mili status` |
| 启动、停止、重启 | `mili start`、`mili stop`、`mili restart` |
| 检查更新、执行升级 | `mili check-updates`、`mili update` |
| 备份、恢复 | `mili backup`、`mili restore 文件路径` |
| 验证管理员密码后卸载 | `mili uninstall` |

**Linux** 在菜单按 `M` 展开更多操作。`mili https` 申请证书，`mili update panel` 只更新面板，`mili update core` 选择 sing-box 版本。

**Docker** 在宿主机运行菜单。若 `mili` 已由其他程序使用，改用 `mili-docker`。普通用户安装时，请以终端显示的路径为准。面板和 sing-box 随镜像一起更新。卸载保留数据卷。备份文件保存在宿主机，请妥善保管。

<details>
<summary>只修复菜单，保留现有服务和数据</summary>

Linux 完整版和精简版通用

```sh
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/OpenMili/Mili-UI/releases/latest/download/install.sh -o "$f" && sh "$f" --menu-only --lang zh-CN)
```

Docker 宿主机

```sh
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/OpenMili/Mili-UI/releases/latest/download/install-docker.sh -o "$f" && sh "$f" --menu-only)
```

`--menu-only` 仅接入已有的脚本安装实例。找不到实例时会停止，不会新建服务。

[Linux 安装脚本](deploy/install.sh) · [控制菜单源码](deploy/mili.sh) · [Docker 安装与宿主机菜单](deploy/install-docker.sh)

</details>

## 安装前确认

- 默认面板入口为 `http://服务器IP:8080/openmili`。请限制管理端口的访问来源，公网使用时启用 HTTPS。默认入站使用 `443`，内核本地接口使用 `9090`，请先检查端口占用。
- Linux 和 Docker 提供 x86-64（amd64）、x86 32 位（386）、ARM64 和 ARMv7 包。安装脚本支持 Debian、Ubuntu、Alpine、Fedora、Rocky Linux、AlmaLinux、Arch Linux 和 openSUSE 等系统的依赖安装。

[发行与测试说明](docs/RELEASE-PLAN.md) · [面板操作](docs/PANEL-FEEDBACK.md) · [开发文档](docs/DEVELOPMENT_DOC.md)
