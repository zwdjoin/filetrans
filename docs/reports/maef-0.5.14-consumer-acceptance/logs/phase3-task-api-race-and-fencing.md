# Phase 3 Task API race and fencing evidence

Fixture repository: `/workspace/maef-p3-task-fixture`
Fixture base commit: `dbb3fcd59ef43efc52ed821fbcd3f8cab54661e3`
MAEF CLI: `/workspace/filetrans-maef-0.5.14-venv/bin/maef` (0.5.14)
Database: `/workspace/maef-p3-task-fixture/.maef/runtime/state.sqlite3` (fixture-only; never created under FileTrans). The database was read-only inspected for the final event snapshot; it was not hand-edited or removed.

## Independent tasks on distinct Worktrees

- P3-A: Agent A leased at revision 1, token 1; `start` accepted at revision 2, resulting RUNNING/revision 3. Marker commit `15ce02815ed5e1824c2dba5049753e093a5a951c` on branch `maef-p3-task-a`, path `agent-markers/task-a.json`.
- P3-B: Agent B leased at revision 1, token 1; `start` accepted at revision 2, resulting RUNNING/revision 3. Marker commit `61c90d6383621ac3231fd35c70e74b1eba900e69` on branch `maef-p3-task-b`, path `agent-markers/task-b.json`.
- Both Worktrees were created from fixture commit `dbb3fcd...`, remained distinct, and were clean after their own single-file commit. The two marker paths were absent from the other Worktree. `git diff --check` passed in both.
- These were two distinct spawned collaboration Agent IDs (`/root/fixture_task_a` and `/root/fixture_task_b`), separate from the primary Agent. Host Session IDs were unavailable. Parent-visible spawn/assignment/result attribution is in `evidence/phase3-agent-run-attribution.md`; both coordination calls targeted one shared fixture database explicitly. Worktree-local `.maef/runtime` directories were not used for coordination.

## Simultaneous same-task lease attempt

Both Agents waited for the same external GO file before issuing one lease command against P3-RACE with `expected-revision=1`.

- Agent A call: exit 0; accepted, status LEASED, revision 2, fencing token 1, owner `phase3-agent-a-race`.
- Agent B call: exit 2; rejected with `MAEF 错误: revision 冲突，先读取最新状态`.
- Read-only database inspection found one `task.leased` event for P3-RACE and one active lease row, confirming one winner.

## Expiry and fencing recovery

- At `2026-12-25T09:01:45Z`, the 60-second lease had expired.
- Old owner `phase3-agent-a-race` attempted `start` with token 1/revision 2: exit 2, `MAEF 错误: 无效或已过期的 fencing token`.
- `task recover` with revision 2 transitioned P3-RACE to BLOCKED/revision 3 and emitted `task.recovered` event 12; event records previous token 1 and fencing token 2.
- Recovery evidence `quality/reports/P3-RACE-recovery.json` bound the subsequent BLOCKED→READY transition to event 12. Transition succeeded at revision 4.
- New owner `phase3-agent-c` leased at expected revision 4: accepted at revision 5 with fencing token 3.
- Old owner/token 1 attempted start again: exit 2, `MAEF 错误: 无效或已过期的 fencing token`.
- New owner/token 3 started successfully at expected revision 5: status RUNNING/revision 6.

## Limits

This fixture confirms SQLite-backed Task API mutual exclusion, optimistic revision checks, expiry rejection, recovery, and monotonically increasing fencing tokens for this tested path. It does not validate lease renewal, successful `verify`/`finish` with a current Progress Test Record, release after completion, or an OS-level/filesystem write guard. The API is coordination state, not a general host write interceptor. Fixture tasks remain RUNNING because no valid Test Record/evidence was created; they are not reported as DONE.
