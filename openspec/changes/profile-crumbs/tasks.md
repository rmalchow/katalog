## 1. Api

- [ ] 1.1 `GET /api/v1/questionnaires`: `workspace=<id>`, and `none` for `attempt` and `workspace`; tests
- [ ] 1.2 Navigate target `questionnaires` → `/<handle>`, label `@<handle>`; test

## 2. Web app: crumbs

- [ ] 2.1 Profile layout: `@bob / <Tab>` on every tab, `@bob / Settings / <Section>` on settings
- [ ] 2.2 Inbox detail: `@bob / Inbox / <title>`
- [ ] 2.3 Kata page: `Katas / <name> / <Tab>`, the name linking to the Overview
- [ ] 2.4 Questionnaire page: leftovers under `@bob / Overview`; delete returns to the parent crumb

## 3. Web app: questionnaire lists

- [ ] 3.1 `kt-questionnaires-section` (filter, newest 100, live refresh, absent when empty); attempt page uses it
- [ ] 3.2 Workspace page section (`workspace=<id>`)
- [ ] 3.3 Own Overview section (`attempt=none&workspace=none`), not requested on other profiles
- [ ] 3.4 Remove the Questionnaires tab and its component; `/<handle>/questionnaires` redirects to `/<handle>`
- [ ] 3.5 Unit specs for 2.x and 3.x

## 4. e2e and checks

- [ ] 4.1 e2e: `Profiles / @…`, `Katas / <name>` and `/…/questionnaires` assertions updated (not run)
- [ ] 4.2 `frontend/scripts/check.sh`; backend gofmt, vet, check.sh, test.sh
