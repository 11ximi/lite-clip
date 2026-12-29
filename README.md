# Lite Clip

基于 Go + [MyGo 1.0](https://github.com/egoist/mygo) + [`lite-kit`](https://github.com/11ximi/lite-kit) + [`lite-ui`](https://github.com/11ximi/lite-ui) 构建的**极简、低内存、纯本地** Windows 原生剪贴板历史工具。

## 核心能力

- **全局快捷键秒出**：默认 `Alt+V`（可在设置中切换 4 组预设，不劫持系统 `Win+V`）在光标所在显示器弹出 Arc 毛玻璃悬浮面板，不占任务栏，按 `Esc` 或点击外部自动隐藏。
- **键盘零鼠标流**：
  - 唤出即聚焦搜索框，支持按文本、自定义别名、文件路径、来源应用实时搜索；
  - `↑`/`↓`/`Home`/`End` 选条目，`Tab`/`Shift+Tab` 切分类（全部 / 已固定 / 文本 / 图片 / 链接 / 文件）；
  - `Enter` 纯文本粘贴（图片粘贴图片、文件粘贴文件）并自动还原焦点发送粘贴：普通应用 `Ctrl+V`，Windows Terminal（含 WSL）`Ctrl+Shift+V`，Tern / 旧控制台 / Git Bash / WezTerm / Alacritty / PuTTY 等 `Shift+Insert`；
  - `Shift+Enter` 仅写回剪贴板；`Ctrl+Shift+Enter` 粘贴富文本 HTML（或以纯文本粘贴文件路径）；
  - `Alt+1~9` 瞬贴前 9 项、`Ctrl+P` 固定、`Del` 删除、`Ctrl+F` 聚焦搜索、`Ctrl+,` 打开设置。
- **左右分栏高密度预览与开发者变换**：
  - 支持纯文本、富文本 HTML、链接、`#RRGGBB`/`#RGB` 色值色卡、资源管理器文件列表（一键定位所在文件夹）与去重落盘 PNG 截图（一键另存为 PNG）；
  - 内联内容编辑、自动识别合法 JSON 并一键格式化、多行文本一键单行粘贴、搜索别名（设别名自动固定）。
- **100% 本地持久化与隐私守门**：
  - 遵守 Windows 剪贴板隐私标志（`ExcludeClipboardContentFromMonitorProcessing` / `CanIncludeInClipboardHistory`）；
  - 内置常见密码管理器进程黑名单、高置信度密钥/PEM 自动忽略、一键暂停记录；
  - 防手滑选中：仅由边框/分隔线字符组成的选中（如 `--------`、`──────`、`|---|---|`）不会写入历史，并自动恢复上一份剪贴板内容（可在隐私设置关闭）；
  - 支持条数上限 + 按天自动过期 TTL（固定项永不过期）、清空前二次确认、固定片段 JSON 导出/导入；
  - 面板隐藏后释放图片位图缓存并触发工作集内存裁剪。
- **完整 Lite 家族体验**：统一四栏设置（常规 / 外观 / 隐私与存储 / 软件更新）、Arc Light/Dark 与透明玻璃材质、中英实时切换、开机自启与静默启动、原生图形安装/卸载向导（`--setup` / `--uninstall`）。

## 坚决不做什么

- 不联网、不做云同步、不做账号登录；
- 不强改注册表劫持系统 `Win+V`；
- 不塞入 AI 改写、OCR 引擎、插件市场或表情包杂烩。

## 开发与构建

```sh
make dev          # 使用模拟历史预览界面（--demo）
make check        # gofmt + ci metadata + go mod verify + go vet + mygo vet + test + 6 平台交叉编译
make race         # -race 数据竞争检查
make package-win  # 构建 Windows x64 安装包、便携包与签名更新清单（dist/release）
make build-win    # 运行 scripts/build-windows.sh
```

详细工程约定见 [AGENTS.md](AGENTS.md)，发版与 Secrets 见 [RELEASING.md](RELEASING.md)，功能与验证边界见 [docs/FEATURE-MATRIX.md](docs/FEATURE-MATRIX.md) 与 [docs/VERIFICATION.md](docs/VERIFICATION.md)。
