# Mili-sing-box-ui

**米粒 sing-box 面板（Mili-UI）** 把节点、订阅、路由和流量管理放在一个面板里。内置多种免费出站服务，可选用全球不同地区的出口 IP，按节点、端口或订阅分流。可用地区与速度取决于上游服务。

[下载发行版](https://github.com/OpenMili/Mili-UI/releases/latest) · [桌面预览](docs/previews/login.png) · [手机预览](docs/previews/login-mobile.png) · [版本更新](docs/AUTOMATIC-UPDATES.md)

## 一键安装 Linux 版本

在服务器终端选一条运行。需要 `curl` 和 root 或 sudo 权限。脚本自动识别架构，下载面板和 sing-box，首次安装可设置账号、密码和 HTTPS。

### 完整版

```sh
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/OpenMili/Mili-UI/releases/latest/download/install.sh -o "$f" && sh "$f" --full --lang zh-CN)
```

### 精简版（256M）

```sh
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/OpenMili/Mili-UI/releases/latest/download/install.sh -o "$f" && sh "$f" --lite --lang zh-CN)
```

精简版保留面板功能，减少日志、缓存、并发探测和页面刷新。适合少量节点、轻负载。已在整机内存 256 MiB、无交换空间的 Debian 和 Alpine 虚拟机上验证安装、登录、转发和重启。实际容量取决于系统、规则库和连接数。

安装完成后，终端会显示面板地址和首次登录凭据。以后输入 `mili` 打开管理菜单，可更新、改密码或卸载。更新时自动保留当前版本类型。

## 一键安装 Docker 版本

### 完整发行版

在已安装 Docker Engine 的 Linux 主机上运行，需要有 Docker 操作权限。

```sh
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/OpenMili/Mili-UI/releases/latest/download/install-docker.sh -o "$f" && sh "$f")
```

镜像包含 sing-box。容器使用主机网络，数据保存在 `mili-ui-data` 卷。输入 `docker exec -it mili-ui mili` 打开菜单。已有同名容器时安装脚本会停止，保留现有服务和数据。

## 安装前确认

- 默认面板入口为 `http://服务器IP:8080/openmili`。请限制管理端口的访问来源，公网使用时启用 HTTPS。默认入站使用 `443`，内核本地接口使用 `9090`，请先检查端口占用。
- Linux 和 Docker 均提供 x86-64（amd64）、x86 32 位（386）、ARM64 和 ARMv7 包。安装脚本支持 Debian、Ubuntu、Alpine、Fedora、Rocky Linux、AlmaLinux、Arch Linux 和 openSUSE 等系统的依赖安装。
- 以上命令读取 GitHub 最新正式发行版。可在 [发行与测试说明](docs/RELEASE-PLAN.md) 查看构建、校验和测试范围。

[面板操作](docs/PANEL-FEEDBACK.md) · [开发文档](docs/DEVELOPMENT_DOC.md)
