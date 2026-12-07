import { describeUnpushed, hostDir, layout, parsePorcelainV2, placeOf, repoState, repoSummary, suggestMessage, worstPlace } from './sync';

// Captured from git 2.52 in the machine (`git status --porcelain=v2 --branch`).
const CLEAN = `# branch.oid 4f2c0a1d9e7b6c5a4f3e2d1c0b9a8f7e6d5c4b3a
# branch.head main
# branch.upstream origin/main
# branch.ab +0 -0
`;

const WORKING = `# branch.oid 9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b
# branch.head attempt
# branch.upstream origin/attempt
# branch.ab +1 -0
1 .M N... 100644 100644 100644 3b18e512dba79e4c8300dd08aeb37f8e728b8dad 3b18e512dba79e4c8300dd08aeb37f8e728b8dad pool.go
1 A. N... 000000 100644 100644 0000000000000000000000000000000000000000 e69de29bb2d1d6434b8b29ae775ad8c2e48c5391 pool_test.go
2 R. N... 100644 100644 100644 e69de29bb2d1d6434b8b29ae775ad8c2e48c5391 e69de29bb2d1d6434b8b29ae775ad8c2e48c5391 R100 docs/new name.md\tdocs/old.md
? notes with space.txt
`;

const DIVERGED = `# branch.oid 1111111111111111111111111111111111111111
# branch.head main
# branch.upstream origin/main
# branch.ab +2 -3
u UU N... 100644 100644 100644 100644 aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb cccccccccccccccccccccccccccccccccccccccc go.mod
`;

const NO_UPSTREAM = `# branch.oid 2222222222222222222222222222222222222222
# branch.head feature
`;

describe('parsePorcelainV2', () => {
  it('reads a clean branch', () => {
    expect(parsePorcelainV2(CLEAN)).toEqual({ branch: 'main', upstream: 'origin/main', ahead: 0, behind: 0, changed: [] });
  });

  it('reads changes of every kind, paths with spaces included', () => {
    const s = parsePorcelainV2(WORKING);
    expect(s.ahead).toBe(1);
    expect(s.changed).toEqual([
      { code: '.M', path: 'pool.go' },
      { code: 'A.', path: 'pool_test.go' },
      { code: 'R.', path: 'docs/new name.md' },
      { code: '??', path: 'notes with space.txt' },
    ]);
  });

  it('reads unmerged entries and a diverged branch', () => {
    const s = parsePorcelainV2(DIVERGED);
    expect(s).toMatchObject({ ahead: 2, behind: 3, changed: [{ code: 'UU', path: 'go.mod' }] });
    expect(placeOf(s, false)).toBe('conflict');
  });
});

describe('places', () => {
  it('follows design.md Decision 7', () => {
    expect(placeOf(parsePorcelainV2(CLEAN), false)).toBe('katalog');
    expect(placeOf(parsePorcelainV2(CLEAN), true)).toBe('conflict');
    expect(placeOf(parsePorcelainV2(WORKING), false)).toBe('browser');
  });

  it('counts a branch without upstream as not pushed', () => {
    const r = repoState('/work/h/bob/attempts/x-1', 'attempt', parsePorcelainV2(NO_UPSTREAM), false);
    expect(r).toMatchObject({ name: 'x-1', place: 'browser', ahead: 1 });
  });

  it('summarises', () => {
    const ws = repoState('/work/h/bob/workspaces/go-practice', 'workspace', parsePorcelainV2(CLEAN), false);
    const at = repoState('/work/h/bob/attempts/go-worker-pool-1', 'attempt', parsePorcelainV2(WORKING), false);
    expect(worstPlace([ws])).toBe('katalog');
    expect(worstPlace([ws, at])).toBe('browser');
    expect(describeUnpushed([ws, at])).toBe('1 commit and 4 changed files');
    expect(repoSummary(at)).toBe('1 commit not pushed · 4 changed files');
    expect(repoSummary(ws)).toBe('nothing to push');
    expect(suggestMessage(at)).toBe('Update pool.go, pool_test.go, new name.md and 1 more');
  });
});

describe('layout', () => {
  it('matches the CLI host folder', () => {
    expect(hostDir('https://www.katalog.acmealias.org')).toBe('katalog.acmealias.org');
    expect(hostDir('http://localhost:8280')).toBe('localhost_8280');
    expect(layout('https://www.katalog.localhost', 'bob').workspace('go-practice')).toBe('/work/katalog.localhost/bob/workspaces/go-practice');
  });
});
