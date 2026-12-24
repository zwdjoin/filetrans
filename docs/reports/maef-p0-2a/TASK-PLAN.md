# P0-2A Frozen Execution Plan

Baseline is `91f34627668a3cc858fc755559b008021f8d48d6` on isolated branch `experiment/filetrans-p0-2a-continuous-dev`.

| Order | Task | Selection / dependency | Frozen write set | Acceptance and tests | State |
|---|---|---|---|---|---|
| T1 | Issue #1 — transfer core unit tests | P0; no dependency. First because Issue #2 explicitly requires core tests and will need race/failure regression coverage. | New/updated `quickpigeon/*_test.go`; add only `go test ./...` to the existing core job in `.github/workflows/build.yml`; evidence under `docs/reports/maef-p0-2a/`. | Path, collision and saveStream boundary tables; protect no-overwrite and partial-file invariants; CI includes `go test ./...`; `go test ./...`, `go vet ./...`, `CGO_ENABLED=0 go build -o /tmp/qp-core-test .`, E2E; race suite where useful. | SELECTED, authorized by batch record. |
| T2 | Issue #2 — concurrent persistence/resource bounds | P0; begins only after T1 and a fresh main/Issue/PR check. | `quickpigeon/transfer.go`, `quickpigeon/transfer_upload.go`, `quickpigeon/main.go` if necessary; tests under `quickpigeon/`; relevant E2E only; evidence records. | Repeatable same-target concurrency; failure preserves final and `.qpdownloading`; bounded requests/resources and explicit errors; legacy multipart compatibility; core tests, vet, build, E2E, race. | AUTHORIZED, dependency pending. |

PR budget: 2 maximum. No task from Issue #3–#7 is authorized by this batch. Each task gets a separate commit and PR, exact-head test/CI evidence and independent review. No direct main changes or release.
