import { inject } from '@angular/core';
import { type CanActivateFn, type CanMatchFn, Router, type Route, type Routes } from '@angular/router';
import { Session, authGuard } from '@katalog/shared';
import { kataWriter } from './pages/kata/kata-writer';
import { filesMatcher } from './pages/kata/matcher';
import { ownTab } from './pages/profile/own-tab';

/**
 * profile-hub design.md Decision 8: `/account/tokens?x=1` → `/<me>/settings/tokens?x=1`. A guard after `authGuard`
 * rather than `redirectTo`, because Angular applies redirects before any guard runs; the guards' results are taken
 * in order, so signed out `authGuard`'s sign-in redirect (with the old address as `returnTo`) wins.
 */
function toMe(path: (url: string[]) => string[]): Pick<Route, 'canActivate' | 'children'> {
  const redirect: CanActivateFn = async (route) => {
    const session = inject(Session);
    const router = inject(Router);
    if (session.me() === undefined) await session.load();
    const me = session.me();
    const url = route.url.map((s) => s.path);
    return !me || router.createUrlTree(['/', me.handle, ...path(url)], { queryParams: route.queryParams });
  };
  return { canActivate: [authGuard, redirect], children: [] };
}

const SETTINGS_TABS = ['profile', 'security', 'tokens', 'applications', 'notifications', 'administration'];

/** settings-tabs design.md Decision 2: `/<h>/settings?x=1#tokens` → `/<h>/settings/tokens?x=1`; no or another anchor → Profile. */
export const settingsTab: CanActivateFn = (route) => {
  const tab = SETTINGS_TABS.includes(route.fragment ?? '') ? route.fragment! : 'profile';
  const handle = route.pathFromRoot.find((r) => r.paramMap.has('handle'))?.paramMap.get('handle');
  return inject(Router).createUrlTree(['/', handle, 'settings', tab], { queryParams: route.queryParams });
};

/** settings-tabs design.md Decision 4, admin-path: Administration only for an admin. */
export const adminTab: CanMatchFn = () => inject(Session).me()?.role === 'admin';

// design.md Decision 4. Order matters: `:handle` after every fixed path, `**` last.
// Route params and query params reach pages as inputs (withComponentInputBinding).
export const routes: Routes = [
  {
    path: '',
    pathMatch: 'full',
    title: 'Home',
    canActivate: [() => (inject(Session).me() ? inject(Router).createUrlTree(['/dashboard']) : true)],
    loadComponent: () => import('./pages/home/home').then((m) => m.HomePage),
  },
  // workbench-machine design.md Decision 8: where the workbench's sign-in popup ends.
  {
    path: 'signin/done',
    data: { layout: 'auth' },
    title: 'Signed in',
    loadComponent: () => import('./pages/signin/signin-done').then((m) => m.SigninDonePage),
  },
  { path: 'signin', data: { layout: 'auth' }, title: 'Sign in', loadComponent: () => import('./pages/signin/signin').then((m) => m.SigninPage) },
  { path: 'signup', data: { layout: 'auth' }, title: 'Sign up', loadComponent: () => import('./pages/signup/signup').then((m) => m.SignupPage) },
  {
    path: 'verify-email',
    data: { layout: 'auth' },
    title: 'Verify your email',
    loadComponent: () => import('./pages/verify-email/verify-email').then((m) => m.VerifyEmailPage),
  },
  {
    path: 'reset-password',
    data: { layout: 'auth' },
    title: 'Set your password',
    loadComponent: () => import('./pages/reset-password/reset-password').then((m) => m.ResetPasswordPage),
  },
  // kata-lists design.md Decision 1b: the attempts list moved under /katas; keep old links working.
  {
    path: 'attempts',
    pathMatch: 'full',
    redirectTo: ({ queryParams }) => inject(Router).createUrlTree(['/katas/attempts'], { queryParams }),
  },
  // kata-lists design.md Decision 2: the three tabs under one layout; before `katas/:owner/:name`.
  {
    path: 'katas',
    loadComponent: () => import('./pages/katas-layout/katas-layout').then((m) => m.KatasLayout),
    children: [
      { path: '', pathMatch: 'full', title: 'Katas', loadComponent: () => import('./pages/katas/katas').then((m) => m.KatasPage) },
      {
        path: 'mine',
        title: 'My katas',
        canActivate: [authGuard],
        loadComponent: () => import('./pages/my-katas/my-katas').then((m) => m.MyKatasPage),
      },
      {
        path: 'attempts',
        title: 'My attempts',
        canActivate: [authGuard],
        loadComponent: () => import('./pages/attempts/attempts').then((m) => m.AttemptsPage),
      },
    ],
  },
  {
    path: 'katas/:owner/:name',
    title: (r) => `${r.paramMap.get('owner')}/${r.paramMap.get('name')}`,
    loadComponent: () => import('./pages/kata/kata').then((m) => m.KataPage),
    // kata-settings-tab design.md Decision 5: room for the sidebar beside the full content column.
    data: { layout: 'aside' },
    // kata-files design.md Decision 5: Overview and Files tabs; `files/<path…>` through a matcher.
    children: [
      { path: '', pathMatch: 'full', loadComponent: () => import('./pages/kata/overview').then((m) => m.KataOverviewPage) },
      { matcher: filesMatcher, loadComponent: () => import('./pages/kata/files').then((m) => m.KataFilesPage) },
      { path: 'reviews', loadComponent: () => import('./pages/kata/reviews').then((m) => m.KataReviewsPage) },
      // kata-settings-tab design.md Decision 2: another user's falls through to `**`, signed out to sign-in.
      {
        path: 'settings',
        canMatch: [kataWriter],
        canActivate: [authGuard],
        loadComponent: () => import('./pages/kata/settings').then((m) => m.KataSettingsPage),
      },
    ],
  },
  {
    path: 'attempts/:id',
    title: 'Attempt',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/attempt/attempt').then((m) => m.AttemptPage),
  },
  {
    path: 'dashboard',
    title: 'Dashboard',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/dashboard/dashboard').then((m) => m.DashboardPage),
  },
  // profile-hub design.md Decision 8: permanent handle-free addresses (emails and the CLI print them).
  { path: 'account', pathMatch: 'full', ...toMe(() => ['settings', 'profile']) },
  { path: 'account/profile', pathMatch: 'full', ...toMe(() => ['settings', 'profile']) },
  { path: 'account/security', pathMatch: 'full', ...toMe(() => ['settings', 'security']) },
  { path: 'account/tokens', pathMatch: 'full', ...toMe(() => ['settings', 'tokens']) },
  { path: 'account/applications', pathMatch: 'full', ...toMe(() => ['settings', 'applications']) },
  { path: 'account/notifications', pathMatch: 'full', ...toMe(() => ['settings', 'notifications']) },
  { path: 'account/inbox', pathMatch: 'full', ...toMe((url) => url.slice(1)) },
  { path: 'account/inbox/:id', pathMatch: 'full', ...toMe((url) => url.slice(1)) },
  { path: 'workspaces', pathMatch: 'full', ...toMe((url) => url) },
  { path: 'workspaces/:id', pathMatch: 'full', ...toMe((url) => url) }, // also /workspaces/new
  {
    path: 'device',
    data: { layout: 'auth' },
    title: 'Log in a device',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/device/device').then((m) => m.DevicePage),
  },
  // questionnaires design.md Decision 15: the short link target of toasts, the inbox, the CLI and MCP;
  // `q` cannot be a handle (two or more characters).
  {
    path: 'q/:id',
    title: 'Questionnaire',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/questionnaire/questionnaire').then((m) => m.QuestionnairePage),
  },
  // workbench-machine: the browser workbench, own workspaces only (`workbench` is a reserved handle). Full-bleed
  // layout keeping the top bar; everything it imports (unkernel loader, Monaco, xterm.js) is in its lazy chunk.
  {
    path: 'workbench/:workspace',
    title: (r) => `${r.paramMap.get('workspace')} · Workbench`,
    data: { layout: 'workbench' },
    canActivate: [authGuard],
    loadComponent: () => import('./workbench/workbench-page').then((m) => m.WorkbenchPage),
  },
  // Not linked from any navigation; handles cannot contain "_".
  { path: '_kit', title: 'Kit', loadComponent: () => import('./pages/kit/kit').then((m) => m.KitPage) },
  { path: 'legal/logos', title: 'Logo credits', loadComponent: () => import('./pages/legal-logos/legal-logos').then((m) => m.LegalLogosPage) },
  {
    path: 'legal/workbench',
    title: 'Software in the browser workbench',
    loadComponent: () => import('./pages/legal-workbench/legal-workbench').then((m) => m.LegalWorkbenchPage),
  },
  { path: 'legal/ai', title: 'AI on this instance', loadComponent: () => import('./pages/legal-ai/legal-ai').then((m) => m.LegalAiPage) },
  // profile-hub design.md Decision 2: one layout route, after every fixed path. Own-only tabs carry
  // `data.own`; `ownTab` lets another user's fall through to `**` (Decision 3).
  {
    path: ':handle',
    title: (r) => `@${r.paramMap.get('handle')}`,
    loadComponent: () => import('./pages/profile/profile').then((m) => m.ProfileLayout),
    children: [
      { path: '', pathMatch: 'full', loadComponent: () => import('./pages/profile/overview').then((m) => m.ProfileOverview) },
      { path: 'katas', loadComponent: () => import('./pages/profile/katas').then((m) => m.ProfileKatas) },
      {
        path: 'inbox',
        title: 'Inbox',
        data: { own: true },
        canMatch: [ownTab],
        canActivate: [authGuard],
        loadComponent: () => import('./pages/profile/inbox/inbox').then((m) => m.ProfileInbox),
        children: [
          { path: '', loadComponent: () => import('./pages/profile/inbox/inbox').then((m) => m.InboxNone) },
          { path: ':id', title: 'Notification', loadComponent: () => import('./pages/profile/inbox/detail').then((m) => m.InboxDetail) },
        ],
      },
      {
        path: 'attempts',
        title: 'My attempts',
        data: { own: true },
        canMatch: [ownTab],
        canActivate: [authGuard],
        loadComponent: () => import('./pages/attempts/attempts').then((m) => m.AttemptsPage),
      },
      // profile-crumbs design.md Decision 4: the tab is gone; old links land on the Overview, without the query.
      { path: 'questionnaires', pathMatch: 'full', redirectTo: ({ params }) => inject(Router).createUrlTree(['/', params['handle']]) },
      {
        path: 'workspaces',
        title: 'Workspaces',
        data: { own: true },
        canMatch: [ownTab],
        canActivate: [authGuard],
        loadComponent: () => import('./pages/profile/workspaces/workspaces').then((m) => m.WorkspacesPage),
      },
      {
        path: 'workspaces/new',
        title: 'New workspace',
        data: { own: true },
        canMatch: [ownTab],
        canActivate: [authGuard],
        loadComponent: () => import('./pages/profile/workspaces/workspace-new').then((m) => m.WorkspaceNewPage),
      },
      {
        path: 'workspaces/:id',
        title: 'Workspace',
        data: { own: true },
        canMatch: [ownTab],
        canActivate: [authGuard],
        loadComponent: () => import('./pages/profile/workspaces/workspace').then((m) => m.WorkspacePage),
      },
      {
        path: 'settings',
        title: 'Settings',
        data: { own: true },
        canMatch: [ownTab],
        canActivate: [authGuard],
        loadComponent: () => import('./pages/settings/settings').then((m) => m.SettingsPage),
        // settings-tabs design.md Decision 1: one child per section.
        children: [
          { path: '', pathMatch: 'full', canActivate: [settingsTab], children: [] },
          { path: 'profile', loadComponent: () => import('./pages/settings/profile-section').then((m) => m.ProfileSection) },
          { path: 'security', loadComponent: () => import('./pages/settings/security-section').then((m) => m.SecuritySection) },
          { path: 'tokens', loadComponent: () => import('./pages/settings/tokens-section').then((m) => m.TokensSection) },
          { path: 'applications', loadComponent: () => import('./pages/settings/applications-section').then((m) => m.ApplicationsSection) },
          { path: 'notifications', loadComponent: () => import('./pages/settings/notifications-section').then((m) => m.NotificationsSection) },
          { path: 'administration', canMatch: [adminTab], loadComponent: () => import('./pages/settings/settings').then((m) => m.AdministrationSection) },
          { path: '**', redirectTo: 'profile' },
        ],
      },
      { path: '**', title: 'Not found', data: { notFound: true }, loadComponent: () => import('./pages/not-found/not-found').then((m) => m.NotFoundPage) },
    ],
  },
  { path: '**', title: 'Not found', loadComponent: () => import('./pages/not-found/not-found').then((m) => m.NotFoundPage) },
];
