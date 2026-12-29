## Summary
-

## Verification
- [ ] `make check`
- [ ] `CGO_ENABLED=1 go test -race -count=1 ./...`
- [ ] Changes stay scoped to a single feature/fix without unrelated refactors
- [ ] UI changes: `LITE_CLIP_PREVIEW_DIR=/tmp/lite-clip-previews go test -run TestExportPreviews ./internal/app` screenshots reviewed
- [ ] Real-device-only behavior not covered by headless tests is listed below

## Platform / manual notes
-
