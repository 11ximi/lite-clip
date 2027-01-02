# Changelog

All notable changes to Lite Clip will be documented in this file.

## [0.1.16] - 2027-01-02

### Changed
- 设置页侧栏迁移到共享 `lite-ui v0.13.0` 的 `settingsui.Sidebar`：统一 192 DIP 宽度、标题区、搜索框、分组导航与页脚样式，与 Lite 家族其它应用保持一致。

### Notes
- 已通过本地 `gofmt`、`go vet ./...` 与测试；CI 执行全量验证。

## [0.1.15] - 2027-01-02

### Changed
- 自动安装更新默认开启，与 Lite 家族其它应用保持一致；已有配置中显式保存的关闭状态保持不变。

### Notes
- 已通过本地 `gofmt`、`go vet ./...` 与测试；CI 执行全量验证。

## [0.1.14] - 2027-01-02

### Fixed
- 自动检查更新改为与 Lite 家族一致：启动 15 秒后首次检查，之后每 6 小时检查一次（此前未设置 `CheckInterval`，只在启动后检查一次）。

### Notes
- 已通过本地 `gofmt`、`go vet ./...` 与测试；CI 执行全量验证。

## [0.1.13] - 2027-01-02

### Changed
- 设置页按 Lite 家族结构分组：使用体验（唤出与粘贴、历史与隐私）+ 应用设置（常规、外观、关于与更新），原「常规」拆分为「唤出与粘贴」与「常规（语言与启动）」。
- 新增跨页设置搜索（`lite-ui v0.12.0` 的 `settingsui`）：支持快捷键、中文别名与多关键词搜索，结果展示所属页面路径，点击直接跳转并提示定位目标；支持清空搜索与 Esc 关闭。
- 同步 `THIRD_PARTY_NOTICES.txt` 中的 `lite-ui` 版本到 `v0.12.0`。

### Notes
- 已通过本地 `gofmt`、`go vet ./...`、`go tool mygo vet .`、`CGO_ENABLED=0 go test -count=1 ./...` 与 CI。

## [0.1.12] - 2027-01-02

### Fixed
- 界面与安装向导的初始语言改为从系统首选语言列表（`mygo.App.PreferredLanguages()`）解析，优先匹配中文/英文；不再使用 `mygo.App.Locale()`（它返回应用自身语言，未配置目录时为英文），修复系统为中文时首次启动仍显示英文的问题。

### Notes
- 已通过本地 `gofmt`、`go vet ./...`、`go tool mygo vet .`、`CGO_ENABLED=0 go test -count=1 ./...` 与 CI。

## [0.1.11] - 2027-01-02

### Changed
- 托盘面板接入 `lite-ui v0.11.1` 的统一 Lite 家族骨架（`trayui.FamilyPanel`）：显示窗口（带全局快捷键提示）→ 暂停/恢复录制 → 设置… → 退出。
- 无图标行保留图标列，所有标签左缘对齐；快捷键提示位于行按钮内，悬停与点击覆盖整行。
- 移除托盘中的「清空未固定」危险操作；清空入口仍保留在主面板与设置窗口。

### Notes
- 已通过本地 `gofmt`、`go vet ./...`、`CGO_ENABLED=0 go test -count=1 ./...` 与 CI；Windows 真机托盘观感待升级确认。

## [0.1.10] - 2026-12-31

### Changed
- 托盘面板宽度改为按内容自适应（最小 168 DIP、最大 248 DIP，`lite-ui v0.10.0`），短菜单不再在右侧保留大块空白。
- 托盘操作项精简文案：「打开 Lite Clip」改为「打开」，「清空未固定记录」改为「清空未固定」。

### Notes
- 已通过本地 `gofmt`、`go vet ./...`、`CGO_ENABLED=0 go test -count=1 ./...` 与 CI；Windows 真机托盘宽度与观感待升级确认。

## [0.1.9] - 2026-12-31

### Changed
- 托盘右键菜单升级至共享 `lite-ui v0.9.0` 的紧凑操作菜单：移除顶部应用名/状态与正在播放媒体区，只保留打开 Lite Clip、暂停/恢复录制、设置、清除未固定历史与退出等操作行；面板宽度与行高收紧，Linux 原生菜单同步只保留操作项。

### Notes
- 已通过本地 `gofmt`、`go vet ./...`、`CGO_ENABLED=0 go test -count=1 ./...` 与 CI；Windows 真机托盘 Flyout 观感与 Acrylic 材质待升级确认。

## [0.1.8] - 2026-12-30

### Changed
- 升级基础库依赖至 `github.com/11ximi/lite-kit v0.6.1`（同步 `THIRD_PARTY_NOTICES.txt`），接入按内容哈希的 Windows Shell 图标缓存自动刷新机制（[#13](https://github.com/11ximi/lite-clip/pull/13)、[lite-kit #6](https://github.com/11ximi/lite-kit/pull/6)）：安装、覆盖升级及自动更新后自动提取并生成带内容哈希的 `app-icon-<hash>.ico`，仅在图标变化时更新已存在的桌面/开始菜单快捷方式与 `DisplayIcon` 并触发 `SHChangeNotify`，避免旧图标残留缓存，卸载时同步清理。

### Notes
- 上游 `lite-kit v0.6.1` 已在 `ubuntu-24.04` 与 `windows-2022` 通过真实 MyGo 自动更新互操作测试；本仓库已通过 `go run ./tools/ci version`、`go vet` 与全量单元测试。

## [0.1.7] - 2026-12-29

### Fixed
- 修复浮动面板四角出现粗亮边/双层圆角的问题：Windows 11 将窗口圆角裁切为 8 DIP，而面板根节点原先固定按 16 DIP 画圆角与描边，两者不一致时圆角外侧会露出系统材质形成亮弧。现在根节点半径读取 `Window.CornerRadius()`（Windows 11 为 8、macOS 为配置值、Windows 10/Linux 回退 16），与系统窗口轮廓同心对齐。

### Notes
- 本地 `make check`、`-race` 全量测试通过（新增 `TestWindowRadiusMatchesOSCornerRadius`）；Windows 11 真机圆角观感待升级确认。

## [0.1.6] - 2026-12-29

### Fixed
- 统一设置窗口与 Lite 家族 Arc 布局：移除顶部单独的灰色标题栏色带，侧栏与右侧内容区通顶铺满，应用图标与「Lite Clip 设置」并入侧栏头部，右侧顶部只保留透明窗口拖拽条并为系统标题按钮预留安全区；解决设置页上方出现一大块边框/空白横带的问题。

### Notes
- 本地 `make check`、`-race` 全量测试通过，并导出深/浅色设置页预览目检；Windows 真机标题栏拖拽与系统按钮叠放待升级后确认。

## [0.1.5] - 2026-12-29

### Fixed
- 按 `Alt+V` 打开面板时始终默认选中最新一条（列表同时滚回顶部），不再沿用上次关闭前的选中条目；`PrepareForShow` 会清空旧选中并回到最新条目，新增 `TestPrepareForShowSelectsNewestEntry`。

### Notes
- 本地 `make check` 与 `-race` 全量测试通过；升级后可观察每次唤出是否都定位在最新记录。

## [0.1.4] - 2026-12-29

### Fixed
- 修复在 Tern（`tern.exe` / `StencilWindow`）终端及 pi / Claude 等 agent 对话中无法自动粘贴的问题：Tern 在 Windows 上用 `Shift+Insert`（或 `Ctrl+Shift+V`）粘贴，`Ctrl+V` 会交给内部程序（Claude Code 用它粘贴图片）。现在检测到 Tern 时改发 `Shift+Insert`。

### Notes
- 本地 `make check` 通过，`TestPasteChordForTerminals` 覆盖 Tern；Windows 真机粘贴需升级后确认。

## [0.1.3] - 2026-12-29

### Fixed
- 终端自动粘贴按目标窗口自适应按键：Windows Terminal（含 WSL）使用 `Ctrl+Shift+V`，旧控制台、cmd/PowerShell/wsl、Git Bash（mintty）、WezTerm、Alacritty、PuTTY、kitty 等使用 `Shift+Insert`，普通应用保持 `Ctrl+V`，解决在终端里按回车后无法粘贴的问题。
- 防手滑选中：仅由边框/分隔线字符组成的选中复制（如 `-----`、`─────`、`|---|`、`┌───┐`）不再写入历史，并自动将上一份剪贴板内容（文本 / HTML / 图片 / 文件列表）恢复到系统剪贴板，避免误拖边框覆盖刚复制的文字。

### Added
- 隐私防护新增「忽略边框/分隔线选中」开关（`ignoreSelectionNoise`，默认开启），可关闭该保护。

### Notes
- 本地 `make check`、`-race` 全量测试通过；新增 `TestPasteChordForTerminals`、`TestIsBorderNoise`、`TestBorderNoiseRestoresPreviousClipboard` 等测试。各终端真实粘贴与恢复剪贴板时序仍待 Windows 真机验证。

## [0.1.2] - 2026-12-29

### Added
- 补齐 GitHub Actions 发布工作流 `.github/workflows/build.yml`：依赖校验、格式与静态检查、cgo-free 与 `-race` 全量测试、六平台交叉编译、`actionlint`；tag 触发 Windows x64 原生测试与打包（NSIS 安装包、便携 zip、签名更新归档/清单与 SHA-256 校验），校验通过后自动创建并公开 GitHub Release；`workflow_dispatch` 可手动构建 Artifacts。
- 启用签名自动更新：`mygo.json` 增加 `updates`（Ed25519 公钥与 GitHub 更新源），发布流水线使用 `MYGO_UPDATER_PRIVATE_KEY` Secret 生成 `update-windows-amd64.json`、更新归档与安装包，已安装版本可从设置页升级。
- 新增 `tools/ci build <os/arch>`（MyGo 构建 + NSIS 安装包 + 收集/校验产物）、`RELEASING.md`、PR/Issue 模板、`.githooks/pre-commit` 与 `tools/gofmt`。

### Changed
- `scripts/build-windows.sh` 与 `Makefile` 统一走 `tools/ci build windows/amd64`，`make check` 增加 `go mod verify` 与 `tools/ci notes` 校验。

### Notes
- 本地已通过 `make check`、`-race` 全量测试、`actionlint` 与 `tools/ci build windows/amd64` 打包验证（含安装包、便携包、更新清单与校验和）；Windows 原生 runner 测试、tag 发版与真机安装/自动更新重启由本版本发布流水线首次验证。

## [0.1.1] - 2026-12-28

### Added
- 托盘右键改为共享 `lite-ui/trayui` Arc 风格面板：显示应用图标与状态摘要（记录条数 / 已暂停 / 快捷键冲突）、打开 Lite Clip（附快捷键提示）、暂停或恢复记录（随状态切换文案与图标）、设置、清空未固定记录（危险色）与退出；Linux 使用同一快照生成原生菜单。
- 通过 `lite-ui/e2e` 接入按构建标签启用的 MyGo 自动化调试钩子，`make e2e-bin` 可产出带 `plugins/automation` 与无头 `apptest` 的 e2e 二进制。

### Changed
- 升级 `lite-ui` 至 v0.8.0。

### Notes
- Linux 无头测试、`go vet`、`go tool mygo vet .`、六平台交叉编译与 `-race` 检查通过；Windows 11 真机托盘点击、Flyout 定位与 Acrylic 材质观感待实机验证。

## [0.1.0] - 2026-12-28

### Added
- Native MyGo 1.0 floating Arc Glass clipboard panel summoned via global hotkey (`Alt+V`, customizable without hijacking `Win+V`) on the cursor's active monitor.
- Keyboard-first workflow: instant search across text, aliases, file paths, and source apps; `Enter` plain-text paste with focus restoration & `Ctrl+V`; `Shift+Enter` copy-only; `Ctrl+Shift+Enter` formatted HTML / file-path paste; `Alt+1–9` quick paste; `Ctrl+P` pin; `Del` delete; `Home`/`End` navigation; layered `Esc` dismiss.
- Rich content support: plain text, rich HTML, HTTP(S) links, `#RRGGBB`/`#RGB` color swatches, Explorer file lists (`CF_HDROP`), and deduplicated on-disk PNG screenshots with lazy bitmap caching.
- Developer preview transforms: inline content editing, automatic pretty-print JSON formatter, single-line paste, reveal file in folder, and PNG export.
- Local-only privacy guard: honors Windows `ExcludeClipboardContentFromMonitorProcessing` and `CanIncludeInClipboardHistory` flags, built-in password manager process blocklist, high-confidence API key / PEM secret filter, one-click pause recording, configurable count + day TTL retention, and pinned snippet JSON export/import.
- Unified Lite family settings modal (`General`, `Appearance`, `Privacy`, `Updates`), native Windows installer/uninstaller (`--setup` / `--uninstall` via `lite-ui/appkit`), system tray, idle working-set memory trimming, and full EN/zh-CN localization verified by `i18ncheck`.
