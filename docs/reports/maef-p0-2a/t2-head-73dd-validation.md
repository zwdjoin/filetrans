# T2 exact-head local validation

- Product HEAD: `73dd57c70bb7b185570c27bc0efcf43863878fc7`.
- Branch: `experiment/filetrans-p0-2a-issue2-resource-bounds`.
- Go toolchain: `/workspace/.cloud-build-tools/go/bin/go`, Go 1.22.12, user-level Cloud SDK. `/usr/bin/go` remains a broken wrapper unless the Cloud SDK environment is sourced; no system files or packages were changed.
- All listed successful commands ran from `quickpigeon/` after sourcing `/workspace/.cloud-build-tools/env.sh`.

| Check | Command | Exit | Evidence |
|---|---|---:|---|
| Unit tests | `CGO_ENABLED=0 go test -count=50 ./...` | 0 | `t2-head-73dd-sdk-go-test.log`, `.exit` |
| Vet | `CGO_ENABLED=0 go vet ./...` | 0 | `t2-head-73dd-sdk-go-vet.log`, `.exit` |
| Build | `CGO_ENABLED=0 go build -o /tmp/qp-core-p0-2a-t2-head-73dd .` | 0 | `t2-head-73dd-sdk-go-build.log`, `.exit` |
| Kernel E2E | `./tests/kernel-e2e.sh /tmp/qp-core-p0-2a-t2-head-73dd` | 0 | `t2-head-73dd-sdk-e2e.log`, `.exit` |
| Race test with temporary GUI overlay | `CGO_ENABLED=1 go test -race -vet=off -overlay=/tmp/filetrans-race-overlay-head73dd.json ./...` | 0 | `t2-head-73dd-race-overlay.log`, `.exit` |
| Diff check | `git diff 754277987df58078e1e16210f4641d6ad49bf2c0..73dd57c70bb7b185570c27bc0efcf43863878fc7 --check` | 0 | no output |

The overlay replaces Linux GUI entry/source with temporary no-op stubs so the core package can use the race detector without X11/Xft development libraries. It does not validate native GUI code; no GUI code changed.

## Invocation issues retained

- Initial `go test` and `go vet` invocations used `/usr/bin/go` and failed with `Go: Unknown option`; those output/exit files are retained as `t2-head-73dd-go-test.*` and `t2-head-73dd-go-vet.*`. Those invocations did not start Go tests. Sourcing the existing user-level SDK environment and rerunning produced the successful evidence above.
- An initial E2E invocation ran from the repository root rather than `quickpigeon/` and returned exit 127; retained as `t2-head-73dd-e2e.*`. The correctly scoped E2E run passed.
- The first race overlay omitted a GUI entry shim and failed at compile time. It was a harness setup error; the corrected overlay run passed. The reproduced diagnostic is retained in `t2-head-73dd-race-overlay-incomplete.*`. No product change was made for these environment/harness issues.
