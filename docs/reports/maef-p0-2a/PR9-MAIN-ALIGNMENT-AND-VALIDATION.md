> Status snapshot captured 2026-12-24 13:41 UTC. It records GitHub state observed at that time; use the live PR page for later changes.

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

## Independent review finding and fix

Independent review at PR #9 head `85fb7b30725f7da1206ec04174bafe0a44cf9ffd` found a P1 integrity gap: `lockTarget` used `filepath.Abs`, so `real/file.bin` and `alias/file.bin` where `alias -> real` acquired different mutexes while writing the same physical partial/final file. The reviewer reproduced two accepted concurrent HTTP uploads with status 200 and 409; the resulting 2 MiB file contained bytes from both payloads. This is a blocking data-integrity failure; `85fb7b3…` is not mergeable on quality grounds.

Commit `4bf5933cc55d3ad9565a240ee4320500715ac6b7` first fixed the Linux symlink case by canonicalizing target lock keys through resolved parent directories and adding `TestSaveStreamConcurrentSymlinkAliasIsSerialized`.

Independent review then found a second P1: case-folding the basename did not collapse Unicode-normalization aliases on default macOS APFS (for example `é.bin` vs `e` + combining acute). The final filesystem-identity fix is commit `c16a55525be3e1829bc71c4306ad4a441ade0d24`. It shares a lock among active targets whose parent directories satisfy `os.SameFile`, regardless of basename spelling; distinct physical directories retain separate locks. It also keeps conservative case-folded path keys as a fallback and adds `TestSaveStreamConcurrentUnicodeNameAliasesShareDirectoryLock`.

Validation at product commit `c16a555…`:

| Check | Result | Evidence |
| --- | --- | --- |
| `CGO_ENABLED=0 go test -count=50 ./...` | PASS, exit 0 | `pr9-symlink-go-test-50.*` |
| `CGO_ENABLED=0 go vet ./...` | PASS, exit 0 | `pr9-symlink-go-vet.*` |
| `CGO_ENABLED=0 go build -o /tmp/qp-core-pr9-symlink-fix .` | PASS, exit 0 | `pr9-symlink-core-build.*` |
| Kernel E2E | PASS, exit 0; same-target concurrent uploads and multipart compatibility passed | `pr9-symlink-kernel-e2e.*` |
| Same-target, symlink, case and Unicode-normalization alias regression, `CGO_ENABLED=0 go test -count=50 -run 'TestSaveStreamConcurrent(SameTarget|SymlinkAlias)IsSerialized|TestTargetLockKeyCaseAliasesShareLock|TestSaveStreamConcurrentUnicodeNameAliasesShareDirectoryLock' ./...` | PASS, exit 0; verbose Unicode test PASS and did not skip | `pr9-filesystem-id-focused-alias-50.*`, `pr9-filesystem-id-unicode-alias-verbose.*` |
| Native race detector | BLOCKED by missing Xft/X11/fontconfig/Xrender development packages | `pr9-filesystem-id-race-native.*` |
| Race detector with temporary GUI overlay | PASS, exit 0 for core package; native GUI code is not covered | `pr9-filesystem-id-race-core-overlay.*` |
| `git diff --check origin/main HEAD` | PASS, exit 0 | `pr9-filesystem-id-diff-check.*` |

The earlier reviewer reported no raw log artifact for its HTTP reproduction; its observed result is attributed to the independent reviewer, not presented as a locally captured raw log. The deterministic symlink/case/Unicode regressions and final logs are retained here. One preliminary Unicode test invocation used the existing `testOffer` helper with a mismatched relative-path key and wrote 100 temporary files into the worktree; the files were identified as test-generated and removed. The fixture was corrected with `testOfferPath`, the exact regression was rerun 50 times, and the full final test run left the worktree clean. Only the corrected `c16a555…` results count as validation.

## Pushed-head snapshot and remaining gates

At the most recent remote snapshot before this documentation correction, PR #9 was OPEN with Head `daf6716bb90aa7f7b536da24622efaecf5d079f9`, base `main` at `dcd18a23a761050efa7b72b883a17e227985d916`, and GitHub reported mergeable. Actions run `51592986633` for that exact Head reached SUCCESS: nine build/test jobs succeeded and the Release job was SKIPPED for the PR event. The independent product review at `c16a555…` was PASS. The reviewer’s follow-up of `daf6716…` found only stale report wording that still described the push as pending; the product diff was unchanged. This document update corrects that wording.

This documentation record has subsequent docs-only updates; the latest checked live PR Head is `7659906f83e8de12465d19b280f732ac68270de7`, with run `51595666936` terminal SUCCESS (nine build/test jobs passed; Release skipped). The reviewer found no product blocker; this point-in-time status snapshot records its correction. Recheck live Head, fresh exact-head independent review, and confirm the PR still targets `main` and is mergeable before the authorized squash merge. Do not reuse prior-head CI/review for a new Head. The squash merge SHA is only available from GitHub after merge.
