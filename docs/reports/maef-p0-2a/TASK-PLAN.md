> Status snapshot captured 2026-12-24 13:41 UTC. It records GitHub state observed at that time; use the live PR page for later changes.

# P0-2A Frozen Execution Plan

Baseline is `91f34627668a3cc858fc755559b008021f8d48d6` on isolated branch `experiment/filetrans-p0-2a-continuous-dev`.

| Order | Task | Selection / dependency | Frozen write set | Acceptance and tests | State |
|---|---|---|---|---|---|
| T1 | Issue #1 — transfer core unit tests | P0; no dependency. First because Issue #2 explicitly requires core tests and will need race/failure regression coverage. | New/updated `quickpigeon/*_test.go`; add only `go test ./...` to the existing core job in `.github/workflows/build.yml`; evidence under `docs/reports/maef-p0-2a/`. | Path, collision and saveStream boundary tables; protect no-overwrite and partial-file invariants; CI includes `go test ./...`; `go test ./...`, `go vet ./...`, `CGO_ENABLED=0 go build -o /tmp/qp-core-test .`, E2E; race suite where useful. | COMPLETE for batch at `754277987df58078e1e16210f4641d6ad49bf2c0`; PR #8 open/unmerged; independent review PASS; CI run 51472483008 success after hosted runner capacity rerun. |
| T2 | Issue #2 — concurrent persistence/resource bounds | P0; started after T1 terminal CI and fresh Issue/PR check; stacked on PR #8. | `quickpigeon/transfer.go`, `quickpigeon/transfer_upload.go`, `quickpigeon/main.go` if necessary; tests under `quickpigeon/`; relevant E2E only; evidence records. | Repeatable same-target concurrency; failure preserves final and `.qpdownloading`; bounded requests/resources and explicit errors; legacy multipart compatibility; core tests, vet, build, E2E, race. | COMPLETE for batch at PR #9 head `73dd57c70bb7b185570c27bc0efcf43863878fc7`; independent review PASS; CI run 51492410479 terminal success; PR open/unmerged. |

### T2 resource-bound decisions (frozen before implementation)

- Keep the existing 2,000 files per offer ceiling; cap serialized offer JSON at 4 MiB; reject negative sizes and total declared file size over 1 TiB.
- Keep the existing 16 path levels; cap normalized relative paths at 1,024 UTF-8 bytes and each path component at 255 bytes.
- Cap pending offers at 16 and retained offer records at 64 (retained for the existing 10-minute expiry); cap simultaneous upload requests at 16.
- Cap each upload request body to declared offer bytes plus 8 MiB for multipart metadata, using the aggregate offer size for multipart. This preserves large-file and multipart compatibility while preventing bytes beyond an accepted offer from being written.
- Bound offer-body reads to 30 seconds and an individual upload request to two hours, matching the longest existing client timeout. These limits are code-level protocol guardrails, not new user settings.

PR budget: 2 maximum. No task from Issue #3–#7 is authorized by this batch. Each task gets a separate commit and PR, exact-head test/CI evidence and independent review. No direct main changes or release.

## PR #9 integration follow-up

- T1 / Issue #1 is merged through PR #8 at `dcd18a23a761050efa7b72b883a17e227985d916`; its tree matches the original T1 head.
- T2 / Issue #2 remains in existing PR #9. Six original post-T1 commits were rebased onto current main without patch changes or conflicts. Product fixes for symlink, case and Unicode-normalization aliases are at `c16a55525be3e1829bc71c4306ad4a441ade0d24`; same-directory targets now share a lock based on physical parent identity.
- Historical snapshot: head `daf6716bb90aa7f7b536da24622efaecf5d079f9` had Actions run `51592986633` success and product review passed at c16. Later docs-only commits are pushed; as of this update PR #9 head is `7659906f83e8de12465d19b280f732ac68270de7`, with Actions run `51595666936` now terminal SUCCESS (nine build/test jobs passed; Release skipped). The independent reviewer reported no product blocker; this snapshot records the status correction. Obtain fresh exact-head review of this docs-only head and verify live mergeability before the authorized squash merge. The existing two-product-PR cap remains unchanged.
