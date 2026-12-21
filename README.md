<p align="center">
  <img src="docs/abyss.png" width="76" alt="Abyss Core 标志">
</p>

<h1 align="center">深渊中枢 · Abyss Core</h1>

<p align="center">
  <strong>《潜渊症》Barotrauma 的中文独立服务器管理面板</strong><br>
  在 Windows x64 或 Linux x64 上运行单个程序，用电脑或手机浏览器管理一台游戏服。
</p>

<p align="center">
  <a href="https://github.com/Casual05/AbyssCore/releases/latest"><strong>下载 Windows x64 版</strong></a>
  · <a href="https://github.com/Casual05/AbyssCore/releases/tag/v1.3.0-linux-preview"><strong>下载 Linux x64 预览版</strong></a>
  · <a href="部署说明.md">Windows 部署</a>
  · <a href="Linux改写/Linux面板使用说明.md">Linux 使用说明</a>
  · <a href="Linux改写/Linux部署说明.md">Linux 部署</a>
  · <a href="CHANGELOG.md">更新记录</a>
  · <a href="https://github.com/Casual05/AbyssCore/issues">反馈问题</a>
</p>

![深色主题的服务器总览，显示开停服操作、CPU、内存、在线观测和最近三分钟的 TPS 曲线](docs/dashboard.png)

开服前，检查哪些模组有更新，核对加载顺序。航行中，在实时控制台查询玩家，遇到卡顿可以直接下载低 TPS 前后的日志。停服后，备份战役存档，回看这一局的船员记录。

## Linux x64 预览版

**首次原生移植 · [下载运行包、源码与校验值](https://github.com/Casual05/AbyssCore/releases/tag/v1.3.0-linux-preview)**（GitHub 预发布）

Abyss Core 现在可以作为原生 Linux x86-64 程序运行。单个 ELF 已内置中文网页和 SQLite，无需 Wine、WSL、Go、Node.js 或桌面环境：在电脑或手机浏览器里开停服、发控制台命令、编辑服务器设置、管理工坊模组、备份和恢复战役，以及更新服务端和安装 EP。日志中心、TPS 曲线、定时任务和异常退出自动恢复也一并提供。

![Linux 版总览，显示开停服、资源占用、性能监测和实时控制台](Linux改写/面板预览.png)

*截图来自 Linux 运行包；船员、资源占用和游戏进程为测试数据。*

**先体验模拟服。** 解压运行包到可写目录，以普通用户运行 `./check-linux.sh` 和 `./AbyssCore -quiet -demo`，浏览器访问 <https://127.0.0.1:8844>。点击「开服」，在实时控制台输入 `clientlist`，应看到 `1 : Diver`。无需先安装游戏。

**再接入已有独立服。** 先停服并备份游戏目录、模组和存档，运行 `./AbyssCore -quiet -home "$HOME/abyss-state"`，打开 <https://127.0.0.1:8843>，设置包含可执行文件 `DedicatedServer` 的服务端根目录。面板按 `XDG_DATA_HOME` 核对存档目录，使用独立的 Linux 面板数据目录；远程管理建议先用 SSH 转发端口。

这是面向尝鲜和验证的预览版。隔离环境已核验真实 Linux 独立服的控制台回执、正常停服和配置修改，以及 SteamCMD 更新、工坊下载、EP 安装与回滚、TPS 读取和 Debian systemd 托管；详见 [移植核验](Linux改写/移植核验.md)。**完整的原生构建、第三方插件、长时间运行、玩家连接和正式战役写档尚未验收**，请先在独立副本上试用，不要直接替换正式服。

[Linux 面板使用说明](Linux改写/Linux面板使用说明.md) 带有界面截图，介绍开停服、战役恢复、模组、EP 和常见故障。解压运行包后也可打开 `GUIDE.md`，或下载发布页的单文件 HTML 说明。另见 [Linux 部署、SSH 隧道和 systemd](Linux改写/Linux部署说明.md) 及 [移植验证和限制](Linux改写/移植核验.md)。

## Windows 快速开始

从 [Releases](https://github.com/Casual05/AbyssCore/releases/latest) 选择文件名以 `-win-x64.zip` 结尾的运行包，解压到独立、可写的目录。网页已内置，无需安装 Go、Node.js 或浏览器扩展。

| 使用方式 | 先体验面板 | 接入自己的服务器 |
| --- | --- | --- |
| 启动文件 | `模拟体验.cmd` | `AbyssCore.exe` |
| 本机地址 | <https://127.0.0.1:8844> | <https://127.0.0.1:8843> |
| 准备工作 | 无需游戏，使用单独的模拟数据 | 准备好 Windows x64 游戏独立服，先停服并备份 |

首次访问时，核对启动窗口中的证书指纹，设置至少 12 位的管理员密码。**默认只允许本机访问。** 在其他设备上管理服务器前，请先按[部署说明](部署说明.md)配置 HTTPS 和访问范围。

1. 在 **面板设置 → 路径** 选择包含 `DedicatedServer.exe` 的服务端根目录并保存。要通过 Steam 下载模组或更新独立服，再填入 SteamCMD 路径。
2. 回到 **总览** 点击 **开服**，查看启动日志。
3. 在 **实时控制台** 输入 `cli`，按 <kbd>Tab</kbd> 补全为 `clientlist`，按 <kbd>Enter</kbd> 发送。看到游戏回执，就能确认命令通道可用。

> 已有旧版面板？先停服并退出面板，备份游戏目录和 `data`，再替换 EXE，保留原有 `data`。从 v1.1.0 之前的版本升级时，首次启动会按默认 50 MB 上限清理旧面板日志。

## 日常管理

### 配置服务器，更新模组

按中文名称或 XML 字段搜索设置。端口直接输入数字，时间和倍率标明单位与范围。保存前点 **仅看改动**，可以逐项撤回。运行中可先编辑，停服后再保存。

面板在后台每 30 分钟逐个查询 Steam 创意工坊。关掉网页后，面板进程仍会按时复查。打开 **模组管理 → 本地模组** 直接显示缓存、上次完成和下次检查时间。想马上复查，点击 **立即检查更新**。

确认更新后，面板跳过已是最新的模组，优先使用下载缓存。需要下载时，先完成一个模组的下载、校验和安装，再处理下一个。支持导入工坊合集、拖动排序、导出预设与 ZIP 整合包。

停服后可逐项或批量删除未启用的模组。选择 **批量删除**，勾选需要清理的项目或全选当前筛选结果，核对清单后确认。删除的文件夹移至隔离目录，可手动移回。

<details>
<summary>查看服务器参数、模组版本与更新进度</summary>

![仅看改动，核对两个端口、人数、延迟补偿和断线角色保留时间](docs/screenshots/server-settings.png)

![本地模组的缓存时间、串行更新进度和跳过数量](docs/screenshots/workshop.png)

![勾选已停用的模组，按当前筛选结果批量删除](docs/screenshots/batch-delete.png)

</details>

### 发命令，管理玩家

控制台保留彩色回执，可按事件、级别或关键词筛选。按 <kbd>Ctrl</kbd> + <kbd>K</kbd> 快速跳转页面。Tab 补全基于内置常用命令表，模组的自定义命令可以直接手动输入。玩家管理从 `Data/clientpermissions.xml` 读取已保存的权限和命令。权限选择默认留空，踢出和封禁单独操作。

在线人数由进出日志统计，可能有遗漏。操作前可用 `clientlist` 核对当前编号，尤其要注意同名玩家和纯数字昵称。

<details>
<summary>查看实时控制台、命令补全与已保存权限</summary>

![彩色控制台与 clientlist 命令补全提示](docs/screenshots/console.png)

![玩家管理中独立的踢出、封禁按钮与保存的权限和命令](docs/screenshots/players.png)

</details>

### 排查卡顿，回看每一局

支持本机性能接口的服务端可显示最近 3 分钟的 TPS 曲线。局内未暂停且低于 55 TPS 时，面板会记录资源用量和在线人数。到 **日志中心 → 低 TPS 前后 30 秒** 就能导出相关记录。没有兼容接口时，面板仍会识别游戏的低速警告。

日志默认保留 **50 MB、最多 30 天**，可调整容量并下载原文。配置可选的 OpenCode Go 分析后，**全船日记** 按时间整理船员行动、伤亡和任务结果，**错误报告** 汇总异常并列出排查步骤。

<details>
<summary>查看日志下载、全船日记、错误报告和局次统计</summary>

![日志中心并排展示示例日记和错误诊断，下方是玩家加入排行与最近局次](docs/screenshots/logs.png)

</details>

### 备份战役，安排维护

**战役与存档** 会将同名的 `.save` 和 `_CharacterData.xml` 作为一组。默认开启变更监测，文件稳定 6 秒后只备份有变化的战役。面板使用独立的 ZIP 备份，保留游戏自己的 `.bk0`、`.bk1`、`.bk2`。

每个战役默认保留最近 **20 份自动备份**。可在 **备份设置** 调整份数，超出后先删除本战役最早的自动备份。手动、删除前和恢复前备份不参与清理。

备份默认放在面板的 `data/backups` 下，也可在 **备份设置** 中指定目录。停服后可以备份全部战役，或给一份存档做 **单独备份**。点 **专属记录** 即可下载或恢复该战役。删除存档前会先创建并校验专属备份。

<details>
<summary>查看存档配对、自动监测和专属备份记录</summary>

![战役文件、配对的角色 XML、可选备份路径和按战役筛选的备份记录](docs/screenshots/campaigns.png)

</details>

在 **定时任务** 安排公告、重启和定时备份。定时备份需要预留停服时间，变更监测在游戏运行时也能工作。异常退出后的自动恢复可在 **面板设置 → 运行策略** 中配置。

### 可选安装 BarotraumaEP

**面板设置 → 路径** 可检查 [BarotraumaEP](https://github.com/NotAlwaysTrue/BarotraumaEP/releases/tag/Release) 的 Windows Server x64 标准补丁。停服后点击 **一键安装 EP**，面板会核对 GitHub SHA-256、补丁平台和游戏版本。版本不匹配或无法确认时会停止安装。

安装只替换有差异的文件，保留原启动器和 .NET 运行时。可通过 **恢复 EP 备份** 撤销上次安装。SteamCMD 校验游戏后可能覆盖补丁，请重新检查版本。

<details>
<summary>查看 EP 版本匹配与文件差异检查</summary>

![隔离测试中，本地服务端与 EP 所需版本均为 1.15.40.0，显示发布包 SHA-256 摘要与将新增或替换的 14 个文件](docs/screenshots/ep-check.png)

</details>

## 手机浏览器

支持浅色、深色和跟随系统。点击截图可查看原图。

<p align="center">
  <a href="docs/screenshots/mobile-overview.png"><img width="31%" src="docs/screenshots/mobile-overview.png" alt="手机总览和 TPS 曲线"></a>
  <a href="docs/screenshots/mobile-console.png"><img width="31%" src="docs/screenshots/mobile-console.png" alt="手机控制台筛选加入事件和补全命令"></a>
  <a href="docs/screenshots/mobile-mods.png"><img width="31%" src="docs/screenshots/mobile-mods.png" alt="手机搜索本地模组并查看可用更新"></a>
</p>

主要界面截图来自 v1.3.0 隔离测试。船员、模组、工坊状态、性能曲线和报告为演示数据。EP 截图使用真实发布包与测试目录，显示检查当时的摘要和文件差异，仅代表该次检查。

## 隐私与反馈

登录后可以查看和下载日志原文，其中可能含密码、令牌、账号和聊天内容。启用 AI 分析后，选中的日志片段会发送给服务商。面板会跳过识别出的敏感行，仍请避免在游戏里传递秘密。

[提交问题](https://github.com/Casual05/AbyssCore/issues)时，请附面板版本、游戏版本、复现步骤和已脱敏的日志片段。请勿上传运行目录、数据库、证书私钥或 API 密钥。

## 从源码构建

### Linux x64

使用 Go 1.27.5、Node.js 24 和 npm。Linux x86-64 主机在仓库根目录运行以下命令。

```sh
npm ci
sh ./build-linux.sh
```

构建脚本运行前端构建、Go 测试和静态检查，输出 `release/linux-x64/AbyssCore`、`.tar.gz` 运行包及其 SHA-256 文件。浏览器回归使用 Playwright Chromium，在有空闲本机端口 8843、8844 的测试机上执行 `npx playwright install chromium` 和 `npm test`。

Windows 开发机可运行 `.\build-linux.ps1` 交叉构建。该脚本会运行 Windows 回归测试，并编译 Linux 测试程序 `.tools/abyss-linux-amd64.test`，将它复制到 Linux x64 后执行 `./abyss-linux-amd64.test -test.v`。使用 `.\package.ps1 -LinuxSourceOnly` 可以单独生成跨平台源码包。在 PowerShell 7 中执行 `./scripts/export-linux-guide.ps1` 可生成内嵌截图的单文件 HTML 使用说明。真实游戏的运行测试需要单独启用，详见[在隔离环境中复测](Linux改写/移植核验.md#在隔离环境中复测)。

### Windows x64

在 Windows x64 上准备 Go 1.27.5、Node.js 24 和 npm。在仓库根目录打开 PowerShell。

```powershell
npm.cmd ci
.\build.ps1
```

构建脚本会编译前端、运行 Go 测试，并生成 `release/AbyssCore.exe`。浏览器测试需要 Chrome 和空闲的本机端口 8843、8844。

```powershell
npm.cmd test
.\package.ps1
```

运行包、源码包与校验文件位于 `release/v<版本号>/`。修改 `web/abyss.svg` 后，先用 `node scripts/icon.mjs` 重新生成图标（需要 Chrome），再构建。

---

[MIT 许可证](LICENSE) · 非官方社区项目，与《潜渊症》开发商无隶属关系。
