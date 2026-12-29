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

## 仍需 Windows 真机验收的边界

- Win11 22H2+ 原生 DWM Acrylic 与 Win10 着色器毛玻璃实际视觉观感
- 全局快捷键（`Alt+V` 等）在全屏/多屏混合 DPI 下的弹出定位与响应速度
- 真实 `mygo.Clipboard.OnChanged` 捕获 Explorer 文件、浏览器富文本与截图工具图片
- `winclip.RestoreAndPaste` 在普通窗口与管理员窗口（UIPI）下的焦点还原与 `Ctrl+V` 行为
- 原生保存/打开文件对话框及 `--setup` / `--uninstall` 注册表与快捷方式实机往返
