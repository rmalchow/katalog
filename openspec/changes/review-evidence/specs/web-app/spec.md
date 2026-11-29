## ADDED Requirements

### Requirement: Review evidence on the attempt page
On the platform review card, a check SHALL show one of three results, satisfied, not satisfied or can't be verified, each with its own icon and text label, a check that can't be verified naming the evidence it lacked; an objective met beside checks that can't be verified SHALL say how many; and the flags `checks_unverifiable` and `evidence_withheld` SHALL be shown as notices. The card SHALL list the evidence sources the review used; evidence citing a run result SHALL link to that result on the page, and a questionnaire source SHALL link to its questionnaire for readers who receive its id. A submission with run results SHALL show them, labelled as self-reported and as run by the katalog CLI or reported by the agent, each command with its exit code, whether it timed out, its duration and its output collapsed. Reviews whose details lack an outcome SHALL be shown by their `satisfied` value.

#### Scenario: Can't be verified
- **WHEN** a platform review has `predict#0` unverifiable with missing evidence `history`
- **THEN** the card shows `predict#0` with the can't-be-verified icon and label and says that the order of work was not available, and the result is not conveyed by colour alone

#### Scenario: Run results shown
- **WHEN** `bob` opens his attempt whose `submission/3` carries run results from the CLI with `go test ./...` exiting 1
- **THEN** `submission/3` shows "Run on the learner's machine (self-reported)" with `go test ./...`, exit code 1 and a control expanding its output

#### Scenario: Evidence in run output
- **WHEN** a satisfied check cites `katalog:run/2` lines 4-9
- **THEN** the citation links to the second command's result of that submission

#### Scenario: Old review
- **WHEN** a platform review stored before this change has a check with `satisfied` false
- **THEN** the card shows it as not satisfied

### Requirement: Questionnaires read by platform reviews
The questionnaire page of a questionnaire linked to an attempt SHALL say, before it is submitted, what the attempt's platform reviews read: the answers for a questionnaire created from a kata quiz, otherwise only when it was submitted and which questions were answered.

#### Scenario: Notice on a linked questionnaire
- **WHEN** `bob` opens an open questionnaire his agent created and linked to his attempt
- **THEN** the page says that platform reviews of his attempt see when he submitted and which questions he answered, not his answers
