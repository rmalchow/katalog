import type { Routes } from '@angular/router';
import { adminGuard } from './admin-guard';

// design.md Decision 5. Every page sits under the guarded parent except /forbidden, which the
// guard itself sends people to. Paths are below the base href /admin/ (admin-path). Route params, query params and `data`
// reach pages as inputs (withComponentInputBinding): definitions gets `kind`.
export const routes: Routes = [
  {
    path: 'forbidden',
    title: 'Not an admin',
    data: { layout: 'auth' },
    loadComponent: () => import('./pages/forbidden/forbidden').then((m) => m.ForbiddenPage),
  },
  {
    path: '',
    canActivateChild: [adminGuard],
    children: [
      { path: '', pathMatch: 'full', redirectTo: 'users' },
      { path: 'users', title: 'Users', loadComponent: () => import('./pages/users/users').then((m) => m.UsersPage) },
      {
        path: 'users/new',
        title: 'Invite user',
        loadComponent: () => import('./pages/user-new/user-new').then((m) => m.UserNewPage),
      },
      { path: 'users/:id', title: 'User', loadComponent: () => import('./pages/user/user').then((m) => m.UserPage) },
      {
        path: 'approvals',
        title: 'Approvals',
        loadComponent: () => import('./pages/approvals/approvals').then((m) => m.ApprovalsPage),
      },
      {
        path: 'settings',
        title: 'Settings',
        loadComponent: () => import('./pages/settings/settings').then((m) => m.SettingsPage),
      },
      // kata-checks design.md Decision 20: the AI area, tabs Overview, Usage (ai-usage-limits Decision 12), Submissions, Settings.
      {
        path: 'ai',
        loadComponent: () => import('./pages/ai/area').then((m) => m.AiArea),
        children: [
          { path: '', pathMatch: 'full', title: 'AI', loadComponent: () => import('./pages/ai/overview').then((m) => m.AiOverview) },
          { path: 'usage', title: 'AI usage', loadComponent: () => import('./pages/ai/usage/usage').then((m) => m.AiUsage) },
          { path: 'submissions', title: 'AI submissions', loadComponent: () => import('./pages/ai/submissions').then((m) => m.AiSubmissions) },
          {
            path: 'submissions/:kind/:id',
            title: 'AI submission',
            loadComponent: () => import('./pages/ai/submission').then((m) => m.AiSubmission),
          },
          { path: 'settings', title: 'AI settings', loadComponent: () => import('./pages/ai/ai').then((m) => m.AiPage) },
        ],
      },
      { path: 'oidc', title: 'OIDC providers', loadComponent: () => import('./pages/oidc/oidc').then((m) => m.OidcPage) },
      {
        path: 'personas',
        title: 'Personas',
        data: { kind: 'persona' },
        loadComponent: () => import('./pages/definitions/definitions').then((m) => m.DefinitionsPage),
      },
      {
        path: 'agents',
        title: 'Agents',
        data: { kind: 'agent' },
        loadComponent: () => import('./pages/definitions/definitions').then((m) => m.DefinitionsPage),
      },
      {
        path: 'repositories',
        title: 'Repositories',
        loadComponent: () => import('./pages/repositories/repositories').then((m) => m.RepositoriesPage),
      },
      {
        path: '**',
        title: 'Not found',
        loadComponent: () => import('./pages/not-found/not-found').then((m) => m.NotFoundPage),
      },
    ],
  },
];
