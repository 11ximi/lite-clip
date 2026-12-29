# 版本与发布流程

Lite Clip 使用 [`.github/workflows/build.yml`](.github/workflows/build.yml) 与 `tools/ci`（基于 `lite-kit/packaging`）完成检查、Windows x64 打包与公开发布。**推送 `v*` tag 后流水线会直接创建并公开 GitHub Release**；普通 PR 只跑 `Check and test`。

## 版本规则（SemVer）

- `mygo.json` 的 `version`、`CHANGELOG.md` 顶部对应 `## [X.Y.Z] - YYYY-MM-DD` 小节、Git tag `vX.Y.Z` 三者一致（CI 自动校验）。
- 已公开的 `v*` tag 不重打、不覆盖；修复直接发下一补丁号。
- 版本与 CHANGELOG 通过独立的 `chore/release-X.Y.Z` PR 更新，不与功能改动混合。
- `main` 保护要求所有改动走 PR 并通过 `Check and test`；功能 PR 使用 squash 合并。

## Tag 发版流程

1. 合并发版准备 PR：更新 `mygo.json` 的 `version` 与 `CHANGELOG.md`。
2. 在同步后的 `main` 上打 tag 并推送：

   ```sh
   git checkout main && git pull --ff-only origin main
   git tag vX.Y.Z
   git push origin vX.Y.Z
   ```

3. 观察流水线：

   ```sh
   gh run watch
   ```

   - `Check and test`（ubuntu）：tag 必须指向已合入 `main` 的提交；`go mod verify`；版本与 CHANGELOG 校验；`./tools/gofmt --check .`；`go vet` + `go tool mygo vet .`；cgo-free 与 `-race` 全量测试；六平台交叉编译；`actionlint`。
   - `Package windows-amd64`（windows-2022）：Windows 原生测试；`go run ./tools/ci build windows/amd64` 生成 NSIS 安装包 `lite-clip-setup-<version>-amd64.exe`、便携包 `lite-clip-<version>-windows-amd64.zip`、签名更新归档与 `update-windows-amd64.json`、`SHA256SUMS-windows-amd64.txt`。
   - `Publish GitHub release`：下载产物、校验 SHA-256、用 CHANGELOG 小节生成说明并创建/更新公开 Release（预发布版本自动标 prerelease），最后核对必需资产齐全。

4. 需要测试包但不想发版时，在 Actions 页面手动运行 `workflow_dispatch`：执行 `Check and test` 与 `Package windows-amd64`，产物从 Actions Artifacts 下载（保留 14 天），不会创建 Release。

## Secrets

| Secret | 用途 |
| --- | --- |
| `MYGO_UPDATER_PRIVATE_KEY` | MyGo 自动更新 Ed25519 私钥（对应 `mygo.json` 的 `updates.publicKey`）；`Package` job 缺失时直接失败。私钥只存密码管理器与 GitHub Actions Secret，禁止写入仓库、文档或日志。 |

Windows 安装包暂未配置代码签名，首次运行可能出现 SmartScreen 提示；发布说明会自动标注。

## 本地验证与打包

```sh
make check                 # 格式、版本/CHANGELOG、go mod verify、vet、mygo vet、全量测试、六平台交叉编译
make race                  # -race 全量测试
make package-win           # 本机运行 go run ./tools/ci build windows/amd64（需 MYGO_UPDATER_PRIVATE_KEY 才能产出更新清单）
make build-win             # 运行 scripts/build-windows.sh（同上并打印产物）
make previews              # 导出无头预览图用于目检
```

实时 Windows 剪贴板监听、UIPI 粘贴与管理員窗口、Acrylic 观感等仍需真机验收，不应以无头测试通过代替。
