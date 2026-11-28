## MODIFIED Requirements

### Requirement: AI usage tab
The admin application SHALL offer at `/ai/usage`, the AI area's tab after Overview, the calls, tokens and cost of today, of the last 7 days and of this month; each set cap with the spend against it, the warning threshold and an exhausted cap named; a filter bar for task, model, outcome and range (Today, Last 7 days, Last 30 days, This month) kept in the URL; charts of cost and of tokens over the range per hour or per day, stacked by task, drawn as SVG in the kit's chart colours with a table of the same numbers as text alternative; the invalid rate of each task with answers in the range; a table of the range by model and task across the full width of its card, text columns left and number columns right-aligned in tabular digits; and the matching calls, newest first, with the numbered pager, each with time, task, the job kind above the model, the tokens above the duration, cost, and the outcome with a note when the answer was cut off at the output limit, its error text wrapping within its column. Times SHALL be labelled UTC. The tab SHALL refresh on `ai.job.updated`, at most once every 5 seconds.

#### Scenario: Range filter
- **WHEN** an admin chooses Today in the range filter
- **THEN** the URL carries `range=today`, `GET /api/v1/admin/ai/usage?range=today` and `GET /api/v1/admin/ai/calls?range=today&offset=0&limit=20` are sent, and both charts show 24 hourly bars

#### Scenario: Task filter
- **WHEN** an admin chooses the task Repairs
- **THEN** the charts, the breakdown and the calls show only repair calls, and the totals of today, the last 7 days and the month stay unfiltered

#### Scenario: No cap set
- **WHEN** neither cap is set
- **THEN** the tab shows the spend of today and of the month and says that no cap is set

#### Scenario: Calls paging
- **WHEN** an admin goes to page 2 of the calls with 20 per page
- **THEN** `GET /api/v1/admin/ai/calls` is sent with `offset=20` and the current filters

#### Scenario: Invalid rate
- **WHEN** 1 of the 8 review answers of the range was invalid
- **THEN** the tab shows 12.5 % for Reviews with "1 of 8 answers invalid"

#### Scenario: Long error text
- **WHEN** a call's error message is 300 characters long without spaces
- **THEN** it wraps within the outcome column and the calls list does not scroll sideways
