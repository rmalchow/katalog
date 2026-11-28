## ADDED Requirements

### Requirement: Abandoning attempts on the web
The attempt page SHALL offer the learner of an attempt that is not abandoned to abandon it, at the end of the page. For an attempt without submissions the action SHALL be "Abandon and delete" in a danger zone unlocked by typing the attempt's name, saying that nothing was submitted so the attempt disappears completely; once confirmed in place the attempt SHALL be deleted and the browser SHALL go to `/katas/attempts`. For an attempt with submissions the action SHALL be "Abandon", confirmed in place, with one line saying that the attempt has submissions and so cannot be deleted, only hidden. An abandoned attempt SHALL carry the badge "Abandoned" on its page, and its learner SHALL see a notice with "Restore". The My attempts list SHALL offer the toggle "Show abandoned", off by default and kept in the page URL as `abandoned=true`; when it is on the list SHALL include abandoned attempts, each row with the badge "Abandoned" and "Restore". The dashboard's open attempts SHALL leave abandoned attempts out. Pages that refresh on `attempt.updated` SHALL also refresh on `attempt.deleted`, and an open attempt page whose attempt is deleted SHALL say that it was deleted. Other users SHALL be offered no abandon, delete or restore action.

#### Scenario: Nothing submitted
- **WHEN** `bob` opens his attempt `go-worker-pool-3` without submissions, types `go-worker-pool-3` into the danger zone and confirms "Abandon and delete"
- **THEN** the api receives `DELETE /api/v1/attempts/{id}` and the browser shows `/katas/attempts` without the attempt

#### Scenario: Submitted attempt
- **WHEN** `bob` opens his attempt with `submission/1`
- **THEN** the page offers "Abandon", says that the attempt has submissions and cannot be deleted, and offers no deletion

#### Scenario: Abandoned and restored
- **WHEN** `bob` confirms "Abandon" on that attempt, then chooses "Restore"
- **THEN** the page shows the badge "Abandoned" and the restore notice, and after restoring neither

#### Scenario: Show abandoned
- **WHEN** `bob` turns on "Show abandoned" on `/katas/attempts`
- **THEN** the address becomes `/katas/attempts?abandoned=true`, the page requests `/api/v1/attempts` with `abandoned=include`, and the abandoned attempt is listed with the badge "Abandoned" and "Restore"

#### Scenario: Deleted elsewhere
- **WHEN** `bob` has his attempt page open and deletes the attempt with the CLI
- **THEN** the page says that the attempt was deleted

#### Scenario: Another user's attempt
- **WHEN** `alice` opens `bob`'s attempt
- **THEN** no abandon, delete or restore action is shown
