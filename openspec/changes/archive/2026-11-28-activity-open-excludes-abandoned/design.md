## Context

`Service.Activity` (`backend/internal/attempts/activity.go`) loads one list of events for the user:
`started` (each attempt's `created_at`), `submitted`, `passed` (`attempts.passed_at`), `published`,
`reviewed`. It buckets them into days for the heatmap and, in the same loop, derived
`OpenAttempts = started − passed`. A deleted attempt has no row, so it vanished from both counts; an
abandoned attempt keeps its row and its events, so it stayed "open".

## Decisions

### Decision 1: Count open attempts with their own query

```sql
SELECT count(*) FROM attempts a JOIN repositories r ON r.id = a.id
WHERE r.owner_id = ? AND a.passed_at IS NULL AND a.abandoned_at IS NULL
```

This is the same notion of "open" as `GET /api/v1/attempts?state=open` (`passed_at IS NULL`) with
its default `abandoned=exclude` (`abandoned_at IS NULL`), so the tile and the Continue list agree:

| bob's attempts | Continue list | tile before | tile after |
|---|---|---|---|
| 3 started, 0 passed, 1 abandoned | 2 | 3 | 2 |
| 2 started, 1 passed (then abandoned) | 1 | 1 | 1 |

**Rejected:** adding an `abandoned` event kind to the event list and subtracting it. The events feed
the heatmap, where an abandoned attempt must keep counting on the days its work happened, and an
abandoned *passed* attempt would be subtracted twice. A separate count is one indexed query on the
user's attempts and cannot drift.

### Decision 2: Only the open total changes

Days, streaks, submissions, katas passed and practice time keep counting an abandoned attempt: the
learner did that work. Abandoning says "I am not working on this any more", which is exactly what
"open" asks.

## Risks / Trade-offs

- None beyond one more small query per dashboard load.
