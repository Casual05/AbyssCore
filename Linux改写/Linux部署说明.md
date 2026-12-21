# 深渊中枢 · Linux x64 部署说明

适用于 Abyss Core 1.3.0 的 Linux 移植预览版。面板是独立的 x86-64 ELF，内置中文网页和 SQLite。运行面板无需 Go、Node.js 或桌面环境。游戏独立服、SteamCMD、模组及 EP 均需另行准备。

第一次使用或要查找具体操作，请看[带截图的 Linux 面板使用说明](Linux面板使用说明.md)。

## 先在本机或 SSH 隧道里体验

将运行包和同名的 `.sha256` 文件放到 Linux 服务器上的同一目录。用普通用户执行以下命令。请选择新的可写目录，避免覆盖已有安装。

```sh
sha256sum -c AbyssCore-1.3.0-linux-x64.tar.gz.sha256 &&
mkdir abyss-core-linux &&
tar -xzf AbyssCore-1.3.0-linux-x64.tar.gz -C abyss-core-linux &&
cd abyss-core-linux &&
sha256sum -c SHA256SUMS &&
./check-linux.sh &&
./AbyssCore -quiet -demo
```

浏览器访问 <https://127.0.0.1:8844>。演示模式把面板数据放在 `demo/data/`，游戏进程和战役都是模拟的。点击「开服」，到「实时控制台」发送 `clientlist`，应看到 `1 : Diver`。发送 `crash` 可以验证自动恢复。退出面板按 Ctrl+C。

远程服务器可在自己电脑上打开 SSH 隧道，保持窗口开启。替换命令中的 SSH 用户名和主机名。

```sh
ssh -N -L 127.0.0.1:8843:127.0.0.1:8843 -L 127.0.0.1:8844:127.0.0.1:8844 user@server
```

**首次初始化仅允许来自服务器本机的请求。** 核对启动输出或服务日志中的 SHA-256 证书指纹，再设置至少 12 位的管理员密码。模拟和正式环境各有一份证书和密码。默认使用自签 HTTPS，仅监听回环地址。通过 SSH 隧道管理时无需在防火墙开放面板端口。面板允许读取日志原文、操作文件和启动程序，请限制管理员访问范围。

## 接入已有独立服

先备份独立服、模组和存档，停止其他启动脚本或守护进程。用同一普通账户运行面板和游戏。需要 Linux 原生可执行文件 `DedicatedServer`，保留服务端完整目录及其运行库。

```sh
./check-linux.sh /srv/barotrauma /srv/steamcmd/steamcmd.sh
./AbyssCore -quiet -home "$HOME/abyss-state"
```

未安装 SteamCMD 时可省略检查命令的最后一个参数。检查脚本只读，能发现架构、基本 PTY 设备、路径和权限问题。它不会启动游戏或验证全部游戏依赖。

正式地址为 <https://127.0.0.1:8843>。面板配置、账号和日志位于 `-home` 指定目录下的 `data/`。省略 `-home` 会使用程序所在目录。`-quiet` 关闭自动打开浏览器，`-local` 本次强制恢复回环 HTTPS 默认端口。

1. 在「面板设置 → 路径」填服务端根目录，点击「自动识别路径」。检查以下目录后保存。输入完整的绝对路径，区分大小写，含空格的路径在表单中不加引号。若路径含符号链接，先用 `realpath` 获取实际路径。
2. 在「总览」开服，检查控制台是否报缺少库或无法写入。首次启动可能需要让游戏生成 XML，随后正常停服再编辑。发送 `clientlist` 验证游戏回执。
3. 在「战役与存档」确认看到的是目标战役，先做一次手动备份并下载验证，再安排定时任务。服务端正在运行时请勿直接修改游戏文件。
4. 「运行策略」的兼容输入模式会给游戏追加 `-simpleio`，仍使用 PTY。若出现启动 PTY 失败，请检查 `/dev/ptmx`、`/dev/pts`、挂载的 `noexec` 选项和程序执行权限。面板需要读取 `/proc` 来识别重复进程和采样。

| 路径字段 | 填写方式 |
| --- | --- |
| 服务端根目录 | 例如 `/srv/barotrauma`。启动进程的工作目录，默认加载 `LocalMods/` 和 `ServerLogs/`。 |
| 自定义 DedicatedServer | 仅用于另一个同名可执行启动器。EP 自动安装要求使用根目录的标准启动器。 |
| 数据根目录 | 填 `XDG_DATA_HOME` 本身。留空按环境变量或 `$HOME/.local/share` 补全。面板会将这个值传给游戏子进程。 |
| 战役存档目录 | 通常是数据根目录下的 `Daedalic Entertainment GmbH/Barotrauma/Multiplayer`。若配置有自定义 `savepath`，则检查该路径下的 `Multiplayer`。 |
| 配置文件目录 | 默认先找根目录中的 `serversettings.xml`、`config_player.xml` 和 `Data/clientpermissions.xml`，缺失时再找 XDG 游戏数据目录。可指定包含这些文件的目录。 |
| 额外模组目录 | 已存在的 `WorkshopMods/Installed` 可以自动发现。下载同步的写入目标仍为 `<服务端根目录>/LocalMods`。 |
| SteamCMD 程序 | 可执行的 `steamcmd.sh`、`steamcmd` 或包含它的目录。发行版包装脚本与 Steam 库可能在不同位置。 |
| Steam 库根目录 | 填包含 `steamapps` 的可写目录。填写后，下载模组时也会把此目录作为安装位置参数交给 SteamCMD。 |
| 工坊下载目录 | 指向真实的 `steamapps/workshop/content/602960`，内部应为工坊 ID 子目录。面板优先使用此值，实际下载位置不符时请核对 SteamCMD 输出。 |

配置文件、存档和日志路径只改变面板访问的位置。更换游戏安装位置或 XDG 目录时，请清空需要重新推导的旧值，再点自动识别。若游戏自定义了存档路径，请先确认该目录存在并可写。

## 可选的 systemd 托管

示例使用独立的 `barotrauma` 账户。已有游戏账户时，请按实际情况修改 unit 的 `User`、`Group`、`HOME` 和 `XDG_DATA_HOME`，确保能看到原存档。首次新装可执行以下命令。已有同名账户时跳过创建账户的命令。安装前请先退出手动启动的面板。

```sh
sudo useradd --system --user-group --home-dir /var/lib/abyss-core --create-home --shell /usr/sbin/nologin barotrauma
sudo install -d -m 0755 /opt/abyss-core
sudo install -m 0755 AbyssCore /opt/abyss-core/AbyssCore
sudo install -m 0644 abyss-core.service /etc/systemd/system/abyss-core.service
sudo systemctl daemon-reload
sudo systemctl enable --now abyss-core.service
sudo systemctl status abyss-core.service
sudo journalctl -u abyss-core.service -n 30 --no-pager
```

面板数据在 `/var/lib/abyss-core/data`，游戏目录需由该账户单独准备并授权写入。面板开机自启由 systemd 管理，游戏是否随面板启动可在「运行策略」选择。停止服务可用 `sudo systemctl stop abyss-core`。面板收到 SIGTERM 后发送 `exit`，等待约 30 秒，超时会强制结束受管游戏进程组。请优先在网页正常停服并等待备份、更新和回滚结束。

## SteamCMD、EP 与模组

- 面板可更新已安装的 Linux 独立服。首次安装请按发行版安装 [SteamCMD](https://developer.valvesoftware.com/wiki/SteamCMD)，补齐所需的 32 位库。用运行游戏的用户执行 `/srv/steamcmd/steamcmd.sh +force_install_dir /srv/barotrauma +login anonymous +app_update 1026340 validate +quit`。如果程序报告缺少 `steamclient.so`，请核对该账户的 `$HOME/.steam/sdk64/` 和 Steam 运行库。系统和游戏版本不同，按实际缺失的库处理。
- 更新前面板会备份可读取的 `serversettings.xml` 和 `config_player.xml`。只有收到 SteamCMD 对 `1026340` 的安装完成或已是最新版本回执才报告成功。如果显示「未确认服务端更新成功」，请查看同一次操作的前几行输出，检查网络、磁盘、Steam 登录情况和游戏文件后再开服。
- 工坊查询使用 Steam Web API。工坊项目是否允许匿名下载由 Steam 决定。同步缓存会读本地文件，建议先核对版本。Windows 专有插件以及文件名大小写问题需要逐个检查。
- [BarotraumaEP](https://github.com/NotAlwaysTrue/BarotraumaEP/releases/tag/Release) 只取 `BarotraumaEP-linux-Server-x64.tar.gz` 标准包。核对发布摘要、文件清单、Linux x64 原生库、依赖平台和 DLL 四段版本后才安装。安装更改的文件先备份到游戏目录下的 `.abyss-ep-backups`。若安装中断，先在面板中恢复。SteamCMD 校验可能覆盖已有补丁。
- 需要 TPS 监测时，用 EP 首次开服生成 `HTTPPanelSettings.xml`，再正常停服。在「总览」点击「启用本机 TPS 监测」，确认后重新开服。面板会备份这个文件，将接口设在 `127.0.0.1`，启用令牌并关闭游戏 HTTP 管理功能。请勿对公网开放该接口或分享配置文件中的令牌。普通原版独立服没有这个接口。
- TPS 图表需要游戏提供兼容的 `HTTPPanelSettings.xml` 和本机 `/api/performance`。接口缺失时仍可使用控制台与日志，不会自动开放游戏管理接口。

## 升级与迁移

在原机器升级时先停服、退出面板，完整备份 `data/`、游戏配置、模组及存档，再替换可执行文件。保持原来的 `-home`、运行账户和 XDG 目录。Linux 的 `data/` 需归运行用户所有，权限为 `0700`。`data/abyss.key` 是 32 字节的本机密钥，权限为 `0600`，用于 AES-256-GCM 加密 API Key 和识别出的敏感日志行。密钥和数据库应一起备份并限制访问。持有两者的人可以解密相关数据，整库及导出日志不应公开。

从 Windows 迁移时建议使用全新的 Linux `-home`。重新设置管理密码、Linux 路径和 API Key，先在副本上确认存档配对。Windows DPAPI 密文不能在 Linux 上解密。导出的日志可能包含密码、令牌及玩家信息。不要把 Windows 数据库、服务端目录或自定义插件直接当作已验证的 Linux 安装。
