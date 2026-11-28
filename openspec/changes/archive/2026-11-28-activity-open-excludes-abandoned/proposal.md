## Why

The dashboard (`frontend/projects/www/src/app/pages/dashboard/dashboard.html`) shows a stat tile
"Open attempts". Its number is `totals.openAttempts` of `GET /api/v1/me/activity`, computed in
`backend/internal/attempts/activity.go` as *attempts started minus attempts passed*, from the same
event list that feeds the heatmap.

Since `attempt-abandon` a learner can *abandon* an attempt (`PUT /api/v1/attempts/{id}/abandoned`):
it stays readable and pushable but drops out of the attempts list and the dashboard's "Continue"
section by default. The tile still counted it. Example: `bob` started three attempts, passed none and
abandoned one. The Continue section lists two attempts; the tile said 3. The owner (2026-11-29): the
open attempts number must not count abandoned attempts.

The specs said so the other way round: `attempts` "Abandoning attempts" says abandoning changes
nothing about "the learner's activity", and `activity` says the activity of an abandoned attempt
counts "as before". Both were written for the heatmap days and streaks, which should indeed stay
(the work was done on those days), but their wording also covers the open-attempts total.

## What Changes

- An *open attempt* in the activity totals is an attempt that is neither passed nor abandoned.
  Restoring an abandoned attempt makes it open again.
- Days, streaks and the other totals still count an abandoned attempt as before.
- The two spec sentences that said abandoning changes nothing about the activity name this one
  exception.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `activity`: Activity totals and streaks (open = not passed, not abandoned); Activity of abandoned
  and deleted attempts (the exception).
- `attempts`: Abandoning attempts (the exception).

## Impact

- `backend/internal/attempts/activity.go`: the open count is its own query; test in
  `activity_test.go`.
- No API shape change, no frontend change: the tile shows the corrected number.
