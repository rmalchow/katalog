import type { Attempt, Crumb } from '@katalog/shared';

/**
 * Breadcrumbs of personal pages (page-breadcrumbs design.md): profile → workspace → attempt →
 * questionnaire, starting with `@bob`. A crumb carries a link only where the viewer may open the
 * page; kt-page never links the last one.
 */

/** `@bob`, linking to the profile (readable by every signed-in user). */
export function profileCrumb(handle: string): Crumb {
  return { label: '@' + handle, link: ['/', handle] };
}

/** `@bob / Workspaces / go-practice`: own pages only (workspaces are private). */
export function workspaceCrumbs(handle: string, ws: { id: string; name: string }): Crumb[] {
  return [profileCrumb(handle), { label: 'Workspaces', link: ['/', handle, 'workspaces'] }, { label: ws.name, link: ['/', handle, 'workspaces', ws.id] }];
}

/** The name part of `<owner>/<name>`. */
export const refName = (ref: string): string => ref.slice(ref.indexOf('/') + 1);

/**
 * An attempt's trail, ending with the attempt as one crumb named after its kata and linking to the
 * attempt page (Decision 3): below its workspace for the learner when it has one (Decision 4),
 * otherwise below `Attempts`, which only the learner may open.
 */
export function attemptCrumbs(a: Attempt, viewer: string | undefined): Crumb[] {
  const learner = a.learner === viewer;
  const trail =
    learner && a.workspace && a.workspaceId
      ? workspaceCrumbs(a.learner, { id: a.workspaceId, name: refName(a.workspace) })
      : [profileCrumb(a.learner), learner ? { label: 'Attempts', link: ['/', a.learner, 'attempts'] } : { label: 'Attempts' }];
  return [...trail, { label: a.kata.name, link: ['/attempts', a.id] }];
}
