# Changelog

All notable changes to Lite Clip will be documented in this file.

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
