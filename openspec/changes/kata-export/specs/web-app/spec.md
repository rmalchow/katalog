## ADDED Requirements

### Requirement: Kata export controls
For users who may write a kata, the kata page SHALL offer an export menu with a download of the selected version as zip (of `main` for a draft) and a download of the git bundle. `/katas/mine` SHALL offer the same menu on every kata and a control that downloads the export of all the user's katas. Export controls SHALL be links the browser downloads directly, authenticated by the session, without the page reading the file. No export control SHALL be shown to other users.

#### Scenario: Owner on the kata page
- **WHEN** `alice` opens `/katas/alice/go-worker-pool?version=v1.0.0`
- **THEN** the export menu offers a download linking to `/api/v1/katas/alice/go-worker-pool/export?format=zip&version=v1.0.0` and one linking to `/api/v1/katas/alice/go-worker-pool/export?format=bundle`, both marked for download

#### Scenario: Other user on the kata page
- **WHEN** `bob` opens `/katas/alice/go-worker-pool`
- **THEN** the page shows no export menu

#### Scenario: Draft row
- **WHEN** `alice` opens `/katas/mine` and owns the draft `rust-lifetimes`
- **THEN** its row's export menu offers the zip of `main` and the bundle, and the row's link and menu are separate controls

#### Scenario: Export all
- **WHEN** `alice` opens `/katas/mine` with at least one kata
- **THEN** the page header offers "Export all" linking to `/api/v1/me/katas/export`, marked for download
