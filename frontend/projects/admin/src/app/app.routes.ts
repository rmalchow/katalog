import type { Routes } from '@angular/router';
import { adminGuard } from './admin-guard';

// design.md Decision 5. Every page sits under the guarded parent except /forbidden and
// /not-configured, which the guard itself sends people to. Route params, query params and `data`
// reach pages as inputs (withComponentInputBinding): definitions gets `kind`.
export const routes: Routes = [
  {
    path: 'forbidden',
    title: 'Not an admin',
    data: { layout: 'auth' },
    loadComponent: () => import('./pages/forbidden/forbidden').then((m) => m.ForbiddenPage),
  },
  {
    path: 'not-configured',
    title: 'Admin app not configured',
    data: { layout: 'auth' },
    loadComponent: () => import('./pages/not-configured/not-configured').then((m) => m.NotConfiguredPage),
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
