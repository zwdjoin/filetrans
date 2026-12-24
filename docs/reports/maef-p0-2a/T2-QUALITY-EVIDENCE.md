# T2 Quality Evidence

Product commit under test: `691ac8929219d1f75fa471fdcd3eb948d21be7a8`.

| Check | Command | Result |
| --- | --- | --- |
| Core unit tests | `CGO_ENABLED=0 go test -count=50 ./...` | PASS, exit 0 |
| Vet | `CGO_ENABLED=0 go vet ./...` | PASS, exit 0 |
| Core build | `CGO_ENABLED=0 go build -o /tmp/qp-core-p0-2a-t2 .` | PASS, exit 0 |
| Kernel E2E | `./tests/kernel-e2e.sh /tmp/qp-core-p0-2a-t2` | PASS, exit 0; multipart, same-target concurrency, and oversized body checks pass |
| Race detector | `CGO_ENABLED=1 go test -race ./...` | BLOCKED, exit 1 because pkg-config cannot find xft, x11, fontconfig, or xrender; no system packages installed |
| Race detector with GUI overlay | `CGO_ENABLED=1 go test -race -vet=off -overlay=/tmp/filetrans-race-overlay.json ./...` | PASS, exit 0; core package only, GUI source replaced in temporary test overlay |
| Diff whitespace | `git diff --check` | PASS |

Raw outputs are in `t2-go-test.log`, `t2-go-vet.log`, `t2-go-build.log`, `t2-e2e.log`, `t2-race-cgo-environment.log`, and `t2-race-overlay.log`. Each log records the tested product SHA and exit code. The overlay race run does not validate native GUI code; no GUI source was changed.


## Final exact-head revalidation (PR #9)

The T2 branch was later amended with two in-scope offer-reservation fixes. Final PR #9 head is `73dd57c70bb7b185570c27bc0efcf43863878fc7`. At that exact head, local repeated tests (50 runs), vet, CGO-disabled build, kernel E2E, core race test with a temporary GUI overlay, and `git diff --check` all passed. Command logs and exit files are listed in `t2-head-73dd-validation.md`.

GitHub Actions run `51492410479` completed on the same head with nine successful checks and one expected skipped Release check. Independent review PASS is recorded in PR comment `https://github.com/zwdjoin/filetrans/pull/9#issuecomment-8024023438`. This is not a formal GitHub account approval or a merge.
