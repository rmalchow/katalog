## Why

The owner's goal: "I can set up a workspace in the web UI, launch it in the browser, connect my agent and pick a
kata. My secrets (`~/.claude`) stay in the browser and are never uploaded to the workspace. … all workspace and
attempt data is pulled from / pushed to my Katalog account."

With the relay (change `workbench-relay`), the images (`workbench-images`) and the bridged CLI
(`workbench-bridged-cli`) in place, what is missing is the page that puts them together: the **workbench**, a
VS Code–shaped frame in the www app with the Linux machine underneath, the learner's coding agent in a terminal,
an editor (Monaco, VS Code's editor component) on the same files, and a clear account of what is pushed to Katalog
and what lives only in this browser. The learner journey and screens are in
`docs/proposals/browser-workbench/ux.html` (§ 1–4, 6, 8, 9); this change implements the machine, the frame and the
workspace-page entry. Picking katas and questionnaires in tabs follow in `workbench-katas-and-questions`.

## What Changes

- **Cross-origin isolation** of the public app (every document): `Cross-Origin-Opener-Policy: same-origin`,
  `Cross-Origin-Embedder-Policy: credentialless`, so unkernel can run several CPUs on `SharedArrayBuffer`.
- **Workspace page**, set-up section: tabs "In your browser" and "On your computer"; first-time setup dialog
  (check this browser, consent to storing data with sizes and a persistent-storage request, ready); the
  "This browser" card with Forget controls.
- **Route `/workbench/<workspace>`** (own workspaces; handle `workbench` reserved by `workbench-relay`): boot steps
  with named steps and a console under Details, then the frame: activity bar (Files, Sync; Kata and Questions come
  with the next change), editor tabs (Monaco), bottom panel with the agent terminal and shell terminals, status bar.
- **`MachineSession`**, a root service: one machine per tab, living in the app shell so in-app navigation does not
  stop it; a **session pill** in the top bar while it runs, with Back to workbench and Stop.
- **Device-local storage**, keyed by Katalog user: the agent's home (`/home/user`, holding `~/.claude`) on an OPFS
  data disk per (user, agent), never read by the page and never uploaded; the checkouts in `/work` mirrored to OPFS
  per (user, workspace) so they survive a reload.
- **Workspace in the machine**: `katalog setup … --no-start` and a fast-forward pull of every repository at boot, in
  bridged mode; Claude Code started in the workspace folder in the agent terminal.
- **Sync**: per repository where its work is (only this tab / this browser / on Katalog), Commit & push, a status-bar
  summary, and a guard when leaving with work not on Katalog.
- **Health and errors** (ux.html § 8): offline, relay down, Katalog down, Katalog session expired (sign-in popup,
  tunnel re-attached, machine kept), two tabs on one workspace (Web Lock with handover), crash with Restart.
- Guest → page host command `xdg-open`, so a URL the machine wants to open becomes a button for the learner.

## Capabilities

### New Capabilities
- `workbench`: the browser workbench in the www app.

### Modified Capabilities
(none: entry points on existing pages are stated as `workbench` requirements so that the long `web-app`
requirements stay untouched)

## Impact

- `frontend/projects/www/src/app/workbench/` (new, lazy-loaded), `frontend/projects/www/src/app/pages/workspace*`,
  `frontend/projects/shared/src/kit/shell/` (session pill slot), `frontend/package.json` (new: `unkernel` pinned
  to `vm/pins.sh`, `monaco-editor`, `@xterm/xterm`, `@xterm/addon-fit`), `angular.json` (assets for unkernel's
  kernel and workers).
- `development/docker-compose.yml` (Traefik header middleware on the ui router), `deployment/web/nginx.conf`
  (headers).
- `e2e/tests/workbench.spec.ts`.
- Legal page: unkernel (MIT and GPL-2.0 kernel) and the image contents with source links.
