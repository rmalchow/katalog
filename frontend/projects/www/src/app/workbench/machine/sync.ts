// Sync state of the repositories in /work (design.md Decision 7): which ones there are, and where their work is.
import type { RepoPlace, RepoState } from './types';

/** What `git status --porcelain=v2 --branch` says about a repository. */
export interface PorcelainStatus {
  branch: string | null;
  upstream: string | null;
  ahead: number;
  behind: number;
  changed: { path: string; code: string }[];
}

/**
 * Parses `git status --porcelain=v2 --branch` (git-status(1), "Porcelain Format Version 2"). `code` is the
 * two-letter XY of tracked entries (`.M`, `A.`, `R.` …), `??` for untracked and `UU`-style codes for unmerged.
 */
export function parsePorcelainV2(out: string): PorcelainStatus {
  const s: PorcelainStatus = { branch: null, upstream: null, ahead: 0, behind: 0, changed: [] };
  for (const line of out.split('\n')) {
    if (!line) continue;
    if (line.startsWith('# branch.head ')) {
      const b = line.slice('# branch.head '.length);
      s.branch = b === '(detached)' ? null : b;
    } else if (line.startsWith('# branch.upstream ')) {
      s.upstream = line.slice('# branch.upstream '.length);
    } else if (line.startsWith('# branch.ab ')) {
      const m = /^# branch\.ab \+(\d+) -(\d+)/.exec(line);
      if (m) {
        s.ahead = Number(m[1]);
        s.behind = Number(m[2]);
      }
    } else if (line.startsWith('1 ')) {
      // 1 XY sub mH mI mW hH hI path
      const f = line.split(' ');
      s.changed.push({ code: f[1], path: f.slice(8).join(' ') });
    } else if (line.startsWith('2 ')) {
      // 2 XY sub mH mI mW hH hI Xscore path<TAB>origPath
      const f = line.split(' ');
      s.changed.push({ code: f[1], path: f.slice(9).join(' ').split('\t')[0] });
    } else if (line.startsWith('u ')) {
      // u XY sub m1 m2 m3 mW h1 h2 h3 path
      const f = line.split(' ');
      s.changed.push({ code: f[1], path: f.slice(10).join(' ') });
    } else if (line.startsWith('? ')) {
      s.changed.push({ code: '??', path: line.slice(2) });
    }
  }
  return s;
}

/**
 * The place of design.md Decision 7: conflict when the boot pull was refused or the branch diverged; in this
 * browser with changes or unpushed commits; else on Katalog. A branch without upstream that has commits counts as
 * not pushed (`ahead` is then unknown: treated as 1 so that it is never shown as on Katalog).
 */
export function placeOf(s: PorcelainStatus, pullRefused: boolean): RepoPlace {
  if (pullRefused || (s.ahead > 0 && s.behind > 0)) return 'conflict';
  if (s.changed.length > 0 || s.ahead > 0) return 'browser';
  return 'katalog';
}

export function repoState(path: string, kind: RepoState['kind'], status: PorcelainStatus, pullRefused: boolean): RepoState {
  const ahead = status.upstream === null && status.branch !== null ? Math.max(status.ahead, 1) : status.ahead;
  const s = { ...status, ahead };
  return {
    path,
    kind,
    name: path.slice(path.lastIndexOf('/') + 1),
    place: placeOf(s, pullRefused),
    ahead,
    behind: status.behind,
    branch: status.branch,
    changed: status.changed,
  };
}

/** The worst place first: conflict, then browser, then katalog. */
export function worstPlace(repos: readonly RepoState[]): RepoPlace {
  if (repos.some((r) => r.place === 'conflict')) return 'conflict';
  if (repos.some((r) => r.place === 'browser')) return 'browser';
  return 'katalog';
}

/** "1 commit and 2 changed files" (ux.html wording). */
export function describeUnpushed(repos: readonly RepoState[]): string {
  const commits = repos.reduce((n, r) => n + (r.place === 'katalog' ? 0 : r.ahead), 0);
  const files = repos.reduce((n, r) => n + r.changed.length, 0);
  const parts: string[] = [];
  if (commits) parts.push(`${commits} commit${commits === 1 ? '' : 's'}`);
  if (files) parts.push(`${files} changed file${files === 1 ? '' : 's'}`);
  return parts.join(' and ') || 'nothing';
}

/** One repository's line: "1 commit not pushed · 2 changed files". */
export function repoSummary(r: RepoState): string {
  if (r.place === 'conflict') return r.behind ? `${r.behind} commit${r.behind === 1 ? '' : 's'} on Katalog, ${r.ahead} here` : 'changed on Katalog and here';
  const parts: string[] = [];
  if (r.ahead) parts.push(`${r.ahead} commit${r.ahead === 1 ? '' : 's'} not pushed`);
  if (r.changed.length) parts.push(`${r.changed.length} changed file${r.changed.length === 1 ? '' : 's'}`);
  return parts.join(' · ') || 'nothing to push';
}

/**
 * The CLI's host folder for an instance URL (backend/internal/cli/layout.go hostDir): the lowercased host without
 * one leading "www.", with "_<port>" when the URL names a port.
 */
export function hostDir(instance: string): string {
  try {
    const u = new URL(instance);
    let h = u.hostname.toLowerCase().replace(/^www\./, '');
    if (u.port) h += `_${u.port}`;
    return h;
  } catch {
    return instance.toLowerCase().replace('://', '_').replace(/[:/]/g, '_');
  }
}

/** Guest paths of the CLI layout under KATALOG_BASE_DIR=/work. */
export function layout(instance: string, handle: string) {
  const owner = `/work/${hostDir(instance)}/${handle}`;
  return {
    owner,
    workspaces: `${owner}/workspaces`,
    attempts: `${owner}/attempts`,
    workspace: (name: string) => `${owner}/workspaces/${name}`,
  };
}

/** A commit message prefilled from the changed files (ux.html § 6). */
export function suggestMessage(r: RepoState): string {
  const names = r.changed.map((c) => c.path.slice(c.path.lastIndexOf('/') + 1));
  if (!names.length) return `Work in ${r.name}`;
  const shown = names.slice(0, 3).join(', ');
  return `Update ${shown}${names.length > 3 ? ` and ${names.length - 3} more` : ''}`;
}
