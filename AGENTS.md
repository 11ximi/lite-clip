# AGENTS.md — Lite Clip 开发与工程规范

Lite Clip 是 Lite 家族（Layer 2）中基于 Go + [MyGo 1.0](https://github.com/egoist/mygo) Native UI + [`lite-kit`](https://github.com/11ximi/lite-kit)（Layer 0）+ [`lite-ui`](https://github.com/11ximi/lite-ui)（Layer 1）构建的**纯本地、低内存、Arc 原生玻璃**剪贴板历史工具。

本文件约定 Lite Clip 的依赖红线、架构边界、测试纪律与发布流程；完整的家族三层归属规范见 `lite-kit/ARCHITECTURE.md` / `lite-ui/ARCHITECTURE.md`。

## 1. 技术栈与版本锁定

| 项 | 版本 / 约定 |
| --- | --- |
| Go | `1.27.4` |
| MyGo | `github.com/egoist/mygo v1.0.0-beta.15`（与 `lite-ui` 锁定一致，禁止引入 WebView / HTML 前端页） |
| 底座库 | `github.com/11ximi/lite-kit v0.6.0`、`github.com/11ximi/lite-ui v0.8.0` |
| 构建约束 | `CGO_ENABLED=0`；Windows 构建固定 `-tags mygo_nowebview -gcflags=all=-l` 与 `-H=windowsgui` |
| 版本来源 | `mygo.json` 的 `version` 为单一事实来源，需与 `CHANGELOG.md` 顶部发行节一致 |

## 2. 目录结构与依赖方向

```text
main.go                  入口、单实例、全局快捷键、60ms 防抖剪贴板监听、托盘、自动更新、Setup CLI
internal/
├── clip/                纯 Go 剪贴板模型、分类、JSON/单行变换、TTL 过期、导出导入、原子持久化（零 MyGo 依赖）
├── settings/            纯 Go 偏好设置校验与原子持久化（零 MyGo 依赖）
├── winclip/             无 cgo Win32 系统调用（前景进程识别、隐私标志检测、UIPI 安全粘贴）（零 MyGo 依赖）
├── i18n/                中英双语目录（复用 lite-kit/i18n，由 i18ncheck 静态审计）
└── app/                 MyGo 1.0 保留式 UI（Arc 玻璃面板、预览、内联编辑、确认弹窗、四栏设置、自动更新桥接）
tools/ci/                包装 lite-kit/packaging 的本地与 CI 校验/打包命令
scripts/                 Windows 原子替换构建脚本与图标生成工具
assets/                  Windows 多分辨率图标 LiteClip.ico
docs/                    FEATURE-MATRIX.md 与 VERIFICATION.md
```

**严格依赖红线**：
- `internal/clip`、`internal/settings`、`internal/winclip`、`internal/i18n` **严禁** import `github.com/egoist/mygo` 或 `mygo/ui`，确保在 Linux 无头环境下纯 Go 快速单测与 `-race` 检查。
- 业务图标只通过 `internal/app/icons.go` 的 `icons.RegisterAll(...)` 在启动期注入，不得污染 `lite-ui/icons`。
- 通用设置块（外观、语言、开机自启、软件更新）和安装/卸载窗口/CLI 一律复用 `lite-ui`（`appearanceui`、`languageui`、`startupui`、`updateui`、`setupui`、`appkit`），禁止在本仓库重新实现。

## 3. MyGo 1.0 与视觉纪律

- 视图函数只执行一次，状态变更通过 `ui.Signal` 驱动；`ui.NewTester` 回归必须保持 `Untracked() == 0`、`OwnedWrites() == 0`、`StaticEffects() == 0`。
- `mygo vet .` 必须保持零警告。
- 必须兼容 `c.Vibrancy()` 开关两种状态（Win11 原生 Acrylic / Win10 着色器玻璃 / Linux 不透明回退），以及 `ReduceMotion` 与 `TextScale`（1.25×/1.5×）无障碍缩放。
- 面板隐藏后必须释放图片位图缓存（`ReleaseImageCache`）并触发 `appkit.NewWindowIdleTrimmer` 回收工作集内存。
- **反膨胀红线**：不联网上传历史、不劫持系统 `Win+V`、不塞入 OCR/AI 改写/插件市场/表情包全家桶。

## 4. 提交前必跑验证

```sh
make check
CGO_ENABLED=1 go test -race -count=1 ./...
```

涉及界面布局修改时，必须导出无头预览图并逐张目检：

```sh
LITE_CLIP_PREVIEW_DIR=/tmp/lite-clip-previews CGO_ENABLED=0 go test -run TestExportPreviews -count=1 ./internal/app
```
