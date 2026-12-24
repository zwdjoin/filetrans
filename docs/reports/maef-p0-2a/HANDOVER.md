# MAEF P0-2A Handover

## Batch completion state

PR #8 is now merged. PR #9 was rebased onto the exact current main tree. Review at `85fb7b3…` found a P1 data-integrity race through directory symlink aliases; commit `4bf5933cc55d3ad9565a240ee4320500715ac6b7` fixes target lock canonicalization and adds a regression test. Full local tests and E2E pass at that product commit; fresh PR push, independent re-review, terminal CI, and mergeability remain pending. T2 scope remains Issue #2 only; no new product task is authorized.

## Authority and scope

Maintainer authorization covers Issues #1 and #2, up to two product PRs, in-scope fixes/tests and records, branch pushes, independent review, CI remediation, and (in the later explicit authorization) squash merging PR #9 after all gates. Do not make direct commits to main, publish, upgrade MAEF, or start other issues. Authority record: `AUTHORIZATION-RECORD.md`.

## Current PRs

- T1 / Issue #1: PR #8 https://github.com/zwdjoin/filetrans/pull/8; merged at `dcd18a23a761050efa7b72b883a17e227985d916`. Its merged tree exactly matches source head `754277987df58078e1e16210f4641d6ad49bf2c0`; previous CI run `51472483008` completed successfully after runner-capacity recovery and independent review passed at the source head.
- T2 / Issue #2: PR #9 https://github.com/zwdjoin/filetrans/pull/9; target base is `main` at `dcd18a23a761050efa7b72b883a17e227985d916`. Original head/recovery point `2591b4210d04ac9a9aded5aa361aae059778f867`; first rebased/docs head `85fb7b30725f7da1206ec04174bafe0a44cf9ffd`; symlink fix product commit `4bf5933cc55d3ad9565a240ee4320500715ac6b7`. Six original post-T1 patches are equivalent and no conflicts occurred. The symlink alias P1 was reproduced by independent review and locally fixed. Remote update, new-head Review/CI and merge remain pending.

## Exact-head validation

T2 tests, vet, build, kernel E2E, focused same-target/symlink-alias tests (50 runs), core race overlay and diff check passed at `4bf5933…`; native CGO race is blocked by missing development libraries. Logs are in `pr9-symlink-*`, and the independent reviewer’s original P1 finding is described in `PR9-MAIN-ALIGNMENT-AND-VALIDATION.md`. Earlier evidence remains in `t2-head-73dd-validation.md` and `t1-*`.

## Resume boundary

No further product implementation is planned. Re-check the remote PR #9 head before pushing the rebased branch; then require terminal CI and an exact-head independent review before the explicitly authorized squash merge. If a new review/CI finding arrives, fix it only on the existing PR #9 branch, re-run affected tests, update this handover and obtain fresh review/CI for the new head. Do not create a third product PR, work on Issue #3–#7, close Issues before acceptance, or release.
