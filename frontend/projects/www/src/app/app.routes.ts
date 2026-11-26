import { inject } from '@angular/core';
import { Router, type Routes } from '@angular/router';
import { Session, authGuard } from '@katalog/shared';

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
  { path: 'katas', title: 'Katas', loadComponent: () => import('./pages/katas/katas').then((m) => m.KatasPage) },
  {
    path: 'katas/mine',
    title: 'My katas',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/my-katas/my-katas').then((m) => m.MyKatasPage),
  },
  {
    path: 'katas/:owner/:name',
    title: (r) => `${r.paramMap.get('owner')}/${r.paramMap.get('name')}`,
    loadComponent: () => import('./pages/kata/kata').then((m) => m.KataPage),
  },
  {
    path: 'attempts',
    title: 'Attempts',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/attempts/attempts').then((m) => m.AttemptsPage),
  },
  {
    path: 'attempts/:id',
    title: 'Attempt',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/attempt/attempt').then((m) => m.AttemptPage),
  },
  {
    path: 'workspaces',
    title: 'Workspaces',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/workspaces/workspaces').then((m) => m.WorkspacesPage),
  },
  {
    path: 'workspaces/new',
    title: 'New workspace',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/workspace-new/workspace-new').then((m) => m.WorkspaceNewPage),
  },
  {
    path: 'workspaces/:id',
    title: 'Workspace',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/workspace/workspace').then((m) => m.WorkspacePage),
  },
  {
    path: 'dashboard',
    title: 'Dashboard',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/dashboard/dashboard').then((m) => m.DashboardPage),
  },
  {
    path: 'account',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/account/account').then((m) => m.AccountPage),
    children: [
      { path: '', pathMatch: 'full', redirectTo: 'profile' },
      {
        path: 'profile',
        title: 'Account profile',
        loadComponent: () => import('./pages/account/profile/profile').then((m) => m.AccountProfilePage),
      },
      {
        path: 'security',
        title: 'Security',
        loadComponent: () => import('./pages/account/security/security').then((m) => m.AccountSecurityPage),
      },
      {
        path: 'tokens',
        title: 'Access tokens',
        loadComponent: () => import('./pages/account/tokens/tokens').then((m) => m.AccountTokensPage),
      },
      {
        path: 'applications',
        title: 'Connected applications',
        loadComponent: () => import('./pages/account/applications/applications').then((m) => m.AccountApplicationsPage),
      },
    ],
  },
  {
    path: 'device',
    data: { layout: 'auth' },
    title: 'Log in a device',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/device/device').then((m) => m.DevicePage),
  },
  // Not linked from any navigation; handles cannot contain "_".
  { path: '_kit', title: 'Kit', loadComponent: () => import('./pages/kit/kit').then((m) => m.KitPage) },
  { path: 'legal/logos', title: 'Logo credits', loadComponent: () => import('./pages/legal-logos/legal-logos').then((m) => m.LegalLogosPage) },
  {
    path: ':handle',
    title: (r) => `@${r.paramMap.get('handle')}`,
    loadComponent: () => import('./pages/profile/profile').then((m) => m.ProfilePage),
  },
  { path: '**', title: 'Not found', loadComponent: () => import('./pages/not-found/not-found').then((m) => m.NotFoundPage) },
];
