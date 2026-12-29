# Lite Clip 验证记录（Verification）

本文件如实记录当前自动化验证覆盖范围与尚未实机验证的边界。

## 已执行并通过的验证（Linux 无头环境）

- 格式检查：`test -z "$(gofmt -l .)"`
- 元数据与变更日志校验：`go run ./tools/ci version`、`go run ./tools/ci notes`
- 静态分析：`go vet ./...`、`go tool mygo vet .`（零警告）
- 国际化 AST 审计：`internal/i18n/catalog_test.go`（`lite-kit/i18n/i18ncheck`）
- 无 cgo 全量单元测试：`CGO_ENABLED=0 go test -count=1 ./...`
- 数据竞争检查：`CGO_ENABLED=1 go test -race -count=1 ./...`
- MyGo 1.0 响应式诊断：`ui.NewTester` 校验 `Untracked() == 0`、`OwnedWrites() == 0`、`StaticEffects() == 0`，覆盖暗色/亮色、玻璃开关、减弱动效、`TextScale: 1.5` 与最小尺寸 `620×400`
- 6 桌面目标平台无 cgo 交叉编译：`windows/amd64`、`windows/arm64`、`darwin/arm64`、`darwin/amd64`、`linux/amd64`、`linux/arm64`
- Windows 生产参数构建与打包：`MYGO_UPDATER_PRIVATE_KEY=<lite-clip 私钥> go run ./tools/ci build windows/amd64` 生成 `dist/windows-amd64/LiteClip.exe`、NSIS 安装包 `lite-clip-setup-<version>-amd64.exe`、便携包 `lite-clip-<version>-windows-amd64.zip`、签名更新归档 `lite-clip-<version>-windows-amd64.tar.gz` + `update-windows-amd64.json` 与 `SHA256SUMS-windows-amd64.txt`（本机以 0.1.1 验证产物齐全且签名清单生成成功）
- 工作流静态校验：`go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12` 零警告
- Windows 原生 runner 测试、tag 自动发版与安装包真机安装/自动更新重启尚未在 CI/真机执行（待在 GitHub Actions 上由下一个 tag 验证）

## 终端自适应粘贴与防误触选中（0.1.3）

- 终端粘贴：`winclip.pasteChordFor` 按目标进程/窗口类选择按键序列——Windows Terminal（含 WSL）用 `Ctrl+Shift+V`，Tern（`tern.exe` / `StencilWindow`，含其终端与 agent 对话）、旧控制台（`ConsoleWindowClass`）、cmd/PowerShell/wsl、mintty（Git Bash）、Alacritty、WezTerm、PuTTY、kitty 等用 `Shift+Insert`，普通应用仍用 `Ctrl+V`；`winclip/terminal_test.go` 覆盖映射；`internal/winclip/winclip_windows.go` 合成对应按键事件。
- 防误触选中：`clip.IsBorderNoise` 识别仅由边框/分隔线字符组成且存在重复（如 `-----`、`=====`、`---------`、`┌───┐`、`|---|---|`）的文本；命中时不写入历史并调用 `App.RestorePreviousClipboard` 恢复上一份剪贴板条目（文本/HTML/图片/文件列表），可通过「隐私防护 → 忽略边框/分隔线选中」开关关闭。
- 本地验证：`make check`（含 `go mod verify`、`go vet`、`go tool mygo vet .`、全量测试与六平台交叉编译）与 `CGO_ENABLED=1 go test -race -count=1 ./...` 通过；新增 `TestIsBorderNoise`、`TestPasteChordForTerminals`、`TestBorderNoiseRestoresPreviousClipboard`、`TestBorderNoiseWithoutHistoryIsSkipped`。
- 未验证：新增设置行在 Windows 设置窗口实机视觉、Windows Terminal/旧控制台/Git Bash 等终端的真实粘贴焦点时序与恢复剪贴板在多格式应用间的实机表现，仍需 Windows 真机确认。

## 设置窗口与 Lite 家族统一（0.1.6）

- 移除设置窗口顶部单独的灰色标题栏色带：侧栏与右侧内容区从窗口顶部通顶铺满，品牌标题并入侧栏头部（`settings-titlebar`），右侧顶部只保留透明拖拽条并为系统标题按钮预留 `TitleBar().Right` 安全区；内容区去掉原先独立背景层，避免出现大块顶部“边框”视觉。
- 本地验证：`make check`、`-race` 全量测试与 `-tags e2e` 交叉编译通过；已导出并目检深/浅色设置页预览（`764×571`，含 `Right: 138` 伪标题按钮安全区）。
- 未验证：真实 Windows 上标题栏拖拽区域、系统最小化/最大化/关闭按钮叠放与 DWM 圆角观感仍需实机确认。

## 面板圆角与系统窗口圆角对齐（0.1.7）

- 问题：Windows 11 由 DWM 把窗口圆角裁切为 8 DIP，而面板根节点此前固定按 16 DIP 画圆角与描边，两个半径不一致，圆角外侧露出 DWM/材质形成一圈粗亮边（截图底部两角最明显）。
- 修复：`App.windowRadius()` 通过 `Window.CornerRadius()` 读取当前窗口实际圆角（Windows 11 为 8、macOS 为配置的 14；Windows 10/Linux 返回 0 时回退 `WorkspaceRadius` 16），`clip-root` 使用该动态半径，使面板背景与描边和系统窗口轮廓同心对齐。
- 本地验证：`make check`、`-race` 全量测试通过；新增 `TestWindowRadiusMatchesOSCornerRadius`。
- 未验证：Windows 11 真机圆角对齐后的实际观感待升级确认。

## 仍需 Windows 真机验收的边界

- Win11 22H2+ 原生 DWM Acrylic 与 Win10 着色器毛玻璃实际视觉观感
- 全局快捷键（`Alt+V` 等）在全屏/多屏混合 DPI 下的弹出定位与响应速度
- 真实 `mygo.Clipboard.OnChanged` 捕获 Explorer 文件、浏览器富文本与截图工具图片
- `winclip.RestoreAndPaste` 在普通窗口与管理员窗口（UIPI）下的焦点还原与 `Ctrl+V` 行为
- 原生保存/打开文件对话框及 `--setup` / `--uninstall` 注册表与快捷方式实机往返
