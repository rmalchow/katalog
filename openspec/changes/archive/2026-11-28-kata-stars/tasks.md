All paths are relative to the repository root. Read `design.md` first. Implement after
`kata-page-layout` (the star toggle goes into its Stats card). Each group ends green with
`development/dev check` and, for backend groups, `development/dev test`.

## 1. Migration and api

- [x] 1.1 `backend/migrations/00013_kata_stars.sql`: table `kata_stars`, index on `kata_id`, column `katas.star_count` (Decision 2); Down drops both
- [x] 1.2 `backend/internal/katas/stars.go`: `PUT`/`DELETE /api/v1/katas/{owner}/{name}/star` through `h.find` and `RequireUser`; insert/delete and counter update in one transaction; answer `{stars, starred}`
- [x] 1.3 `views.go`: `Summary.Stars` (`json:"stars"`) from `star_count` in list, detail and the summaries search builds; `Detail.Starred` (`json:"starred,omitempty"`) for a signed-in requester
- [x] 1.4 Tests: star, star twice, unstar, unstar without star, owner stars, draft of another user 404, anonymous 401, private kata hides and keeps stars, counter equals `count(*)` after sequences

## 2. Search order

- [x] 2.1 `backend/internal/search/params.go`: accept `sort=stars`; error message lists it
- [x] 2.2 `fulltext.go` `browseOrder["stars"]` = `k.star_count DESC, k.id DESC`
- [x] 2.3 Integration test "By stars" with ties broken by newer kata

## 3. CLI

- [x] 3.1 `backend/internal/cli/cmd_kata.go`: `kata star` and `kata unstar <owner>/<name>`, human and `--json` output; usage text and the command list
- [x] 3.2 Tests against the fake api: request path and method, output, 404 → exit 1, no credentials → exit 3, malformed reference → exit 2 without a request

## 4. Web

- [x] 4.1 `pages/kata/sidebar.ts`: star toggle (`aria-pressed`, busy, error shown, count from the answer); signed-out count and sign-in link
- [x] 4.2 `pages/katas/`: order choice "Most starred" (`sort=stars`); "★ n" on rows with stars
- [x] 4.3 Specs for both; on the stack star a kata as two users and sort the catalogue by stars
