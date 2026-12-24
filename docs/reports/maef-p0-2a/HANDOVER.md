# MAEF P0-2A Handover

## Batch completion state

PR #8 is now merged. PR #9 was rebased onto the exact current main tree. Independent reviews found P1 data-integrity races through directory symlink aliases and case/Unicode-normalization aliases. Product commit `c16a55525be3e1829bc71c4306ad4a441ade0d24` resolves parent-directory identity with `os.SameFile`, folds fallback keys, and tests all three alias classes. Full local tests and E2E pass at this product commit; native CGO race remains blocked by missing development libraries. The final push, independent re-review, terminal CI and mergeability remain pending. T2 scope remains Issue #2 only.

## Authority and scope

Maintainer authorization covers Issues #1 and #2, up to two product PRs, in-scope fixes/tests and records, branch pushes, independent review, CI remediation, and (in the later explicit authorization) squash merging PR #9 after all gates. Do not make direct commits to main, publish, upgrade MAEF, or start other issues. Authority record: `AUTHORIZATION-RECORD.md`.

## Current PRs

- T1 / Issue #1: PR #8 https://github.com/zwdjoin/filetrans/pull/8; merged at `dcd18a23a761050efa7b72b883a17e227985d916`. Its merged tree exactly matches source head `754277987df58078e1e16210f4641d6ad49bf2c0`; previous CI run `51472483008` completed successfully after runner-capacity recovery and independent review passed at the source head.
- T2 / Issue #2: PR #9 https://github.com/zwdjoin/filetrans/pull/9; target base is `main` at `dcd18a23a761050efa7b72b883a17e227985d916`. Original head/recovery point `2591b4210d04ac9a9aded5aa361aae059778f867`; previous reviewed/docs head `d7cd9ecebba77054f9d436d3c0ebb4be7e41f422`; current local product head `c16a55525be3e1829bc71c4306ad4a441ade0d24`. Six original post-T1 patches are equivalent and no conflicts occurred. Symlink and case/Unicode-normalization alias P1 findings have in-scope fixes and tests. Remote update, new-head Review/CI and merge remain pending.

## Exact-head validation

T2 tests, vet, build, kernel E2E, same-target/symlink/case/Unicode alias tests (50 runs), core race overlay and diff check passed at `c16a555…`; native CGO race is blocked by missing development libraries. Logs are in `pr9-filesystem-id-*`. Earlier review findings and fixes are in `PR9-MAIN-ALIGNMENT-AND-VALIDATION.md`; historical evidence remains in `t2-head-73dd-validation.md` and `t1-*`.

## Resume boundary

No further product implementation is planned. Re-check the remote PR #9 head before pushing the rebased branch; then require terminal CI and an exact-head independent review before the explicitly authorized squash merge. If a new review/CI finding arrives, fix it only on the existing PR #9 branch, re-run affected tests, update this handover and obtain fresh review/CI for the new head. Do not create a third product PR, work on Issue #3–#7, close Issues before acceptance, or release.
