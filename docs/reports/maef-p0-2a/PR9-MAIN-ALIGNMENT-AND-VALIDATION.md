# PR #9 Main Alignment and Validation

## Verified Git state

- Repository: `zwdjoin/filetrans`.
- Latest `origin/main` fetched from GitHub: `dcd18a23a761050efa7b72b883a17e227985d916` (PR #8 squash merge).
- PR #9 live head before rewrite / recovery point: `2591b4210d04ac9a9aded5aa361aae059778f867`.
- PR #9 branch: `experiment/filetrans-p0-2a-issue2-resource-bounds`.
- PR #8 source head `754277987df58078e1e16210f4641d6ad49bf2c0` and squash merge `dcd18a23a761050efa7b72b883a17e227985d916` have the same Git tree, `fb4a7326bc85ef183426eb3003125bb646bd7186`.
- The original PR #9 range contains six commits after `7542779…`. They were replayed with `git rebase --onto origin/main 754277987df58078e1e16210f4641d6ad49bf2c0 experiment/filetrans-p0-2a-issue2-resource-bounds`.
- Rebase completed without conflicts. `git range-diff` matched all six old/new patches exactly.
- Rebased local head: `b3a91a9f7830a6ec35af772ec81c8f7db5501dd2`.
- The original remote PR #9 head remains the recovery point until a guarded push succeeds.

## T1/T2 content check

PR #8 added core test coverage and a CI test step; its body explicitly says it does not change production implementation. The squash-merged main tree is byte-for-byte the same tree as PR #8 head, so T1 coverage is inherited from main. PR #9’s six replayed commits contain T2 and its evidence only. The post-rebase product diff against `origin/main` contains T2 edits in `quickpigeon/main.go`, `transfer.go`, `transfer_upload.go`, the related test files, E2E script and backlog documentation. T1 tests remain present in main; T2 adds tests to the existing `transfer_test.go` and `transfer_upload_test.go`. No T1 implementation was replayed as a duplicate.

## Local validation at rebased head

SDK: `/workspace/.cloud-build-tools/go/bin/go`, Go 1.22.12, Linux amd64. Tested commit: `b3a91a9f7830a6ec35af772ec81c8f7db5501dd2`.

| Check | Result | Evidence |
| --- | --- | --- |
| `CGO_ENABLED=0 go test -count=50 ./...` | PASS, exit 0 | `pr9-rebase-go-test-50.*` |
| `CGO_ENABLED=0 go vet ./...` | PASS, exit 0 | `pr9-rebase-go-vet.*` |
| `CGO_ENABLED=0 go build ./...` | PASS, exit 0 | `pr9-rebase-go-build-all.*` |
| `CGO_ENABLED=0 go build -o /tmp/qp-core-pr9-rebase-check .` | PASS, exit 0 | `pr9-rebase-core-build.*` |
| `./tests/kernel-e2e.sh /tmp/qp-core-pr9-rebase-check` | PASS, exit 0; concurrent same-target upload, 413 body limit and both legacy multipart forms passed | `pr9-rebase-e2e-core.*` |
| Targeted save/persistence/concurrency/resource tests, `CGO_ENABLED=0 go test -count=50 -run 'TestSaveStream|TestUploadBodyLimit|TestHandleOfferBounds|TestReserveOfferSlot|TestHandleUploadCaps|TestAddOfferCaps|TestScheduleBodyClose' ./...` | PASS, exit 0 | `pr9-rebase-specialized-tests.*` |
| `CGO_ENABLED=1 go test -race -vet=off -overlay=/tmp/filetrans-race-overlay.json ./...` | PASS, exit 0 for core package via temporary GUI overlay; native GUI source is not covered | `pr9-rebase-race-core-overlay.*` |
| Native `CGO_ENABLED=1 go test -race ./...` | BLOCKED, exit 1 because the Cloud image lacks Xft/X11/fontconfig/Xrender development packages | `pr9-rebase-race-native.*` |
| `git diff --check origin/main HEAD` | PASS, exit 0 | `pr9-rebase-diff-check.*` |

The first E2E attempt omitted a prebuilt CGO-disabled binary, so the script attempted a default GUI build and failed on the missing native libraries. The first targeted test invocation also omitted `CGO_ENABLED=0` and hit that same environment limitation. Both original failures are retained in `pr9-rebase-e2e-initial-harness.*` and `pr9-rebase-specialized-initial-harness.*`; corrected commands above passed. No packages were installed and no Cloud/system configuration changed.

## Remaining gates

At this report revision, the rewritten head is local. Do not merge based on historical CI/review. Push only if the remote still equals recovery point `2591b421…`, then require GitHub Actions and an independent technical review tied to the pushed head, plus fresh mergeability confirmation. PR #9 must remain open until those gates pass. The squash merge SHA is not available before merge and is recorded by GitHub only after an authorized merge.
