# FileTrans MAEF P0-2A Batch Authorization Record

## Authority source

This record transcribes the maintainer's explicit authorization in the current Codex conversation (user message titled “MAEF × FileTrans 持续自主研发正式执行授权”). It is not a GitHub Issue comment, PR review, or external approval. No external approval is fabricated.

- Repository: `zwdjoin/filetrans`.
- Authorized Issues: #1 and #2 only.
- MAEF: existing Skill 0.5.2 and Runtime 0.5.2; do not upgrade.
- Execution: one primary agent, one continuous Codex session. Within this batch, the primary agent may select and approve qualifying tasks without asking per-Issue approval.
- Batch cap: at most two product PRs.
- Baseline: `origin/main` `91f34627668a3cc858fc755559b008021f8d48d6`, verified by read-only GitHub query/fetch on 2026-12-23.
- Isolated worktree/branch: `/workspace/filetrans-p0-2a`, `experiment/filetrans-p0-2a-continuous-dev`.

## Allowed Git and work actions

- Read/fetch GitHub and repository data; create local feature branches/worktrees from verified main; edit authorized paths; run tests; commit and push feature branches; create at most two PRs.
- Address ordinary code review and CI feedback inside the Issue #1/#2 scope and authorized paths.
- Update this batch record, task/evidence records, Progress/HANDOVER-equivalent records, and the existing backlog documentation as needed to reflect actual state.
- Do not commit or push to `main`; do not release/publish; do not change formal product acceptance or MAEF Runtime/Skill versions; do not fabricate external approvals or review/CI evidence.

## Frozen task scope and write sets

### T1 — Issue #1: transfer-core unit tests

- Requirement: GitHub Issue #1, “为传输核心算法补充 Go 单元测试”.
- Product change: deterministic table-driven tests for path sanitization/target resolution/name collision and `saveStream` completion, interruption, chunk-final and offset boundaries. Preserve “never overwrite user files” and “partial data never becomes a final file”.
- Allowed product paths: new/updated Go test files under `quickpigeon/`; `.github/workflows/build.yml` only to invoke `go test ./...` in the existing core regression job, so CI actually runs T1 tests. This was found necessary because the current CI only ran vet/build/E2E. No workflow permission/event/build matrix changes. A production-code fix is not part of T1; if a test exposes a production defect, record it and implement only if it falls within T2.
- Acceptance: tests do not require LAN/external services; CI runs `go test ./...`, `go vet ./...`, pure core build and existing kernel E2E. Tests assert the two named invariants.
- Dependency: none. T1 is selected first because it supplies focused regression coverage required by T2 acceptance.

### T2 — Issue #2: concurrent persistence and resource bounds

- Requirement: GitHub Issue #2, “加固并发传输落盘与资源边界”.
- Product change: audit and minimally fix same-target offer/upload races, repeated/final requests, failure/low-storage handling and explicit file/request/path/concurrency/time limits; retain legacy multipart upload.
- Allowed product paths: `quickpigeon/transfer.go`, `quickpigeon/transfer_upload.go`, `quickpigeon/main.go` only where required by the Issue; test files under `quickpigeon/`; `quickpigeon/tests/kernel-e2e.sh` only for the relevant E2E coverage.
- Acceptance: repeatable concurrent same-target tests with no cross-write/truncation/overwrite; failures preserve prior final files and incomplete temporary files; over-limit requests fail explicitly without unbounded resource use; multipart compatibility; core tests and E2E pass.
- Dependency: T1 regression tests complete first unless live state shows equivalent coverage already exists. Re-check main, Issues and PRs before start.

## Quality and review gates

For each task, preserve logs bound to exact tested commit; run relevant `go test ./...`, `go vet ./...`, `CGO_ENABLED=0 go build`, and `./tests/kernel-e2e.sh`; add `go test -race ./...` when concurrency code/tests are affected. Inspect `git diff --check` and exact write set. Each task requires its own commit and PR, independent review and exact-head CI. No PR is considered reviewed or CI-passing until GitHub shows that state. Do not merge without explicit authorization; no main mutation is permitted.

## Termination

The batch ends when both Issues have qualifying PRs and required checks/review are complete, when two product PRs have been created, or immediately on authorization revocation, unsafe/unrecoverable integrity/security condition, unresolved ambiguity, material out-of-scope architecture decision, or unmet dependency. No automatic renewal. Any blocked task does not authorize work on Issue #3–#7.

## Subsequent integration authorization

The maintainer later explicitly authorized, in the current Codex conversation, resolving PR #9’s history against the latest `main` after PR #8’s squash merge, preserving T2, running the complete gates, updating the existing PR #9 branch with `--force-with-lease` only if the recorded remote head is unchanged, and squash-merging PR #9 only after exact-head local tests, independent review, required CI and mergeability all pass. This supersedes the earlier “do not merge without explicit authorization” clause only for PR #9 and only after those gates. It does not authorize direct writes to `main`, a third product PR, Issues #3–#7, release, or MAEF rule changes.
