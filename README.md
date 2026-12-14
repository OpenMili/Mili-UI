# Mili-sing-box-ui

**米粒 sing-box 面板（Mili-UI）** 集中管理节点、订阅、路由和流量。内置多种免费出站服务，可按节点、端口或订阅选择全球不同地区的出口 IP。可用地区和速度取决于上游服务。

[下载发行版](https://github.com/OpenMili/Mili-UI/releases/latest) · [管理菜单](#终端控制菜单) · [桌面预览](docs/previews/login.png) · [手机预览](docs/previews/login-mobile.png) · [更新说明](docs/AUTOMATIC-UPDATES.md)

## 一键安装

在服务器的 **Bash 终端**选一条运行。需要 `curl`，Linux 版需要 root 或 sudo 权限。首次安装后请保存面板地址和登录凭据。以后输入 `mili` 打开菜单。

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

## 终端控制菜单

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
- 默认面板入口为 `http://服务器IP:8080/openmili`。请限制管理端口的访问来源，公网使用时启用 HTTPS。默认入站使用 `443`，内核本地接口使用 `9090`，请先检查端口占用。
- Linux 和 Docker 提供 x86-64（amd64）、x86 32 位（386）、ARM64 和 ARMv7 包。安装脚本支持 Debian、Ubuntu、Alpine、Fedora、Rocky Linux、AlmaLinux、Arch Linux 和 openSUSE 等系统的依赖安装。

[发行与测试说明](docs/RELEASE-PLAN.md) · [面板操作](docs/PANEL-FEEDBACK.md) · [开发文档](docs/DEVELOPMENT_DOC.md)
