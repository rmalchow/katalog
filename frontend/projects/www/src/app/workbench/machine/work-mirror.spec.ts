import { WorkMirror, decodeManifest, encodeManifest, mirrorBytes, mirrorRoot, repairInterruptedGit, retained, type Manifest, type MirrorDir, type MirrorFile, type MirrorFs } from './work-mirror';

/** An in-memory FileSystemDirectoryHandle, enough for WorkMirror. */
class MemDir implements MirrorDir {
  readonly kind = 'directory' as const;
  readonly children = new Map<string, MemDir | MemFile>();
  constructor(readonly name: string) {}
  async getDirectoryHandle(name: string, opts?: { create?: boolean }): Promise<MirrorDir> {
    const c = this.children.get(name);
    if (c instanceof MemDir) return c;
    if (c) throw Object.assign(new Error('file'), { name: 'TypeMismatchError' });
    if (!opts?.create) throw Object.assign(new Error(name), { name: 'NotFoundError' });
    const d = new MemDir(name);
    this.children.set(name, d);
    return d;
  }
  async getFileHandle(name: string, opts?: { create?: boolean }): Promise<MirrorFile> {
    const c = this.children.get(name);
    if (c instanceof MemFile) return c;
    if (c) throw Object.assign(new Error('dir'), { name: 'TypeMismatchError' });
    if (!opts?.create) throw Object.assign(new Error(name), { name: 'NotFoundError' });
    const f = new MemFile(name);
    this.children.set(name, f);
    return f;
  }
  async removeEntry(name: string, opts?: { recursive?: boolean }): Promise<void> {
    const c = this.children.get(name);
    if (!c) throw Object.assign(new Error(name), { name: 'NotFoundError' });
    if (c instanceof MemDir && c.children.size && !opts?.recursive) throw Object.assign(new Error('not empty'), { name: 'InvalidModificationError' });
    this.children.delete(name);
  }
  async *entries(): AsyncIterable<[string, MirrorDir | MirrorFile]> {
    for (const e of [...this.children.entries()]) yield e;
  }
  /** Test helper: the tree as paths. */
  paths(prefix = ''): string[] {
    return [...this.children].flatMap(([n, c]) => (c instanceof MemDir ? [`${prefix}/${n}/`, ...c.paths(`${prefix}/${n}`)] : [`${prefix}/${n}`]));
  }
}

class MemFile implements MirrorFile {
  readonly kind = 'file' as const;
  data = new Uint8Array();
  constructor(readonly name: string) {}
  async getFile() {
    const data = this.data;
    return { size: data.length, arrayBuffer: async () => data.slice().buffer };
  }
  async createWritable() {
    const chunks: Uint8Array[] = [];
    return {
      write: async (d: Uint8Array) => void chunks.push(d.slice()),
      close: async () => {
        this.data = new Uint8Array(chunks.reduce((n, c) => n + c.length, 0));
        let o = 0;
        for (const c of chunks) {
          this.data.set(c, o);
          o += c.length;
        }
      },
    };
  }
}

type Node = { type: 'file'; data: Uint8Array; mode: number } | { type: 'dir'; mode: number } | { type: 'symlink'; target: string };

/** A MemoryFs stand-in: flat map of paths. */
class FakeFs implements MirrorFs {
  readonly nodes = new Map<string, Node>([['/', { type: 'dir', mode: 0o755 }]]);
  stat(path: string) {
    const n = this.nodes.get(path);
    if (!n) return undefined;
    return n.type === 'symlink' ? { type: 'symlink', mode: 0o777 } : n.type === 'file' ? { type: 'file', mode: n.mode, size: n.data.length } : { type: 'dir', mode: n.mode };
  }
  readFile(path: string) {
    const n = this.nodes.get(path);
    if (n?.type !== 'file') throw new Error(`not a file: ${path}`);
    return n.data.slice();
  }
  readlink(path: string) {
    const n = this.nodes.get(path);
    if (n?.type !== 'symlink') throw new Error('not a link');
    return n.target;
  }
  list(path = '/') {
    const prefix = path === '/' ? '/' : `${path}/`;
    return [...this.nodes.keys()].filter((p) => p !== '/' && p.startsWith(prefix) && !p.slice(prefix.length).includes('/')).map((p) => p.slice(prefix.length));
  }
  private parents(path: string) {
    const segs = path.split('/').filter(Boolean);
    for (let i = 1; i < segs.length; i++) {
      const p = `/${segs.slice(0, i).join('/')}`;
      if (!this.nodes.has(p)) this.nodes.set(p, { type: 'dir', mode: 0o755 });
    }
  }
  writeFile(path: string, content: Uint8Array | string, opts?: { mode?: number }) {
    this.parents(path);
    this.nodes.set(path, { type: 'file', data: typeof content === 'string' ? new TextEncoder().encode(content) : content, mode: opts?.mode ?? 0o644 });
  }
  mkdirp(path: string, opts?: { mode?: number }) {
    this.parents(`${path}/x`);
    this.nodes.set(path, { type: 'dir', mode: opts?.mode ?? 0o755 });
  }
  writeLink(path: string, target: string) {
    this.parents(path);
    this.nodes.set(path, { type: 'symlink', target });
  }
  rm(path: string, _opts?: { recursive?: boolean; force?: boolean }) {
    for (const p of [...this.nodes.keys()]) if (p === path || p.startsWith(`${path}/`)) this.nodes.delete(p);
  }
}

const text = (d: Uint8Array) => new TextDecoder().decode(d);

/** A directory tree whose writes stop for good after `budget` closes: a tab killed in the middle of a flush. */
function crashAfter(root: MemDir, budget: number): MirrorDir {
  let left = budget;
  const wrapDir = (d: MirrorDir): MirrorDir => ({
    kind: 'directory',
    name: d.name,
    getDirectoryHandle: async (n, o) => wrapDir(await d.getDirectoryHandle(n, o)),
    getFileHandle: async (n, o) => wrapFile(await d.getFileHandle(n, o)),
    removeEntry: async (n, o) => {
      if (left <= 0) throw new Error('killed');
      return d.removeEntry(n, o);
    },
    entries: () => d.entries(),
  });
  const wrapFile = (f: MirrorFile): MirrorFile => ({
    kind: 'file',
    name: f.name,
    getFile: () => f.getFile(),
    createWritable: async () => {
      const w = await f.createWritable();
      return {
        write: (b: Uint8Array) => w.write(b),
        close: async () => {
          if (left-- <= 0) throw new Error('killed');
          return w.close();
        },
      };
    },
  });
  return wrapDir(root);
}

async function restore(dir: MirrorDir) {
  const fs = new FakeFs();
  const m = new WorkMirror(dir, fs);
  const r = await m.load();
  await m.flush(); // waits for the sweep that follows a load
  return { fs, r };
}

describe('WorkMirror', () => {
  it('keys the mirror by user and workspace', async () => {
    const root = new MemDir('');
    await mirrorRoot(root, 'u1', 'w1');
    expect(root.paths()).toEqual(['/katalog/', '/katalog/u1/', '/katalog/u1/work/', '/katalog/u1/work/w1/']);
  });

  it('writes files, directories, links and modes as a generation, and restores them into a new file system', async () => {
    const dir = new MemDir('w1');
    const fs = new FakeFs();
    fs.writeFile('/h/bob/workspaces/ws/AGENTS.md', 'hello');
    fs.writeFile('/h/bob/workspaces/ws/run.sh', '#!/bin/sh', { mode: 0o755 });
    fs.writeFile('/h/bob/workspaces/ws/copy.md', 'hello');
    fs.mkdirp('/h/bob/attempts/empty', { mode: 0o700 });
    fs.writeLink('/h/bob/workspaces/ws/attempts', '../../attempts');
    const m = new WorkMirror(dir, fs, 0);
    m.mark('/h');
    await m.flush();
    expect(m.committed).toBe(1);
    expect(dir.paths()).toContain('/gens/1.json');
    // Equal contents are one blob.
    expect(dir.paths().filter((p) => p.startsWith('/blobs/') && !p.endsWith('/'))).toHaveLength(2);

    const { fs: fresh, r } = await restore(dir);
    expect(r).toEqual(expect.objectContaining({ files: 3, gen: 1, skipped: 0 }));
    expect(text(fresh.readFile('/h/bob/workspaces/ws/AGENTS.md'))).toBe('hello');
    expect(fresh.stat('/h/bob/workspaces/ws/run.sh')?.mode).toBe(0o755);
    expect(fresh.readlink('/h/bob/workspaces/ws/attempts')).toBe('../../attempts');
    expect(fresh.stat('/h/bob/attempts/empty')).toEqual({ type: 'dir', mode: 0o700 });
  });

  it('follows writes, removals, renames and type changes', async () => {
    const dir = new MemDir('w1');
    const fs = new FakeFs();
    fs.writeFile('/a/one.txt', '1');
    fs.writeFile('/a/two.txt', '2');
    const m = new WorkMirror(dir, fs, 0);
    m.mark('/a');
    await m.flush();

    fs.writeFile('/a/one.txt', 'one');
    m.mark('/a/one.txt');
    fs.rm('/a/two.txt');
    m.mark('/a/two.txt');
    fs.writeFile('/b/c/moved.txt', 'x');
    m.mark('/b/c/moved.txt'); // parents not marked on their own
    await m.flush();
    let { fs: fresh } = await restore(dir);
    expect(text(fresh.readFile('/a/one.txt'))).toBe('one');
    expect(fresh.stat('/a/two.txt')).toBeUndefined();
    expect(text(fresh.readFile('/b/c/moved.txt'))).toBe('x');

    fs.writeLink('/l', '/a');
    m.mark('/l');
    await m.flush();
    fs.rm('/a');
    m.mark('/a');
    fs.nodes.delete('/l');
    fs.writeFile('/l', 'now a file');
    m.mark('/l');
    await m.flush();
    ({ fs: fresh } = await restore(dir));
    expect(fresh.stat('/a')).toBeUndefined();
    expect(text(fresh.readFile('/l'))).toBe('now a file');
  });

  it('a crash at any point of a flush restores the previous generation or the new one, never a mix', async () => {
    // A commit in miniature: an object, then the ref pointing to it; the ref alone would be a broken repository.
    const setup = () => {
      const fs = new FakeFs();
      fs.writeFile('/r/.git/objects/aa/1', 'commit 1');
      fs.writeFile('/r/.git/refs/heads/main', 'aa1');
      return fs;
    };
    for (let budget = 0; budget < 8; budget++) {
      const root = new MemDir('w1');
      const fs = setup();
      const m = new WorkMirror(root, fs, 0);
      m.mark('/');
      await m.flush();
      const killed = new WorkMirror(crashAfter(root, budget), fs, 0);
      await killed.load();
      fs.writeFile('/r/.git/objects/bb/2', 'commit 2');
      killed.mark('/r/.git/objects/bb/2');
      fs.writeFile('/r/.git/refs/heads/main', 'bb2');
      killed.mark('/r/.git/refs/heads/main');
      await killed.flush();

      const { fs: fresh, r } = await restore(root);
      const ref = text(fresh.readFile('/r/.git/refs/heads/main'));
      if (ref === 'bb2') expect(text(fresh.readFile('/r/.git/objects/bb/2'))).toBe('commit 2');
      else {
        expect(ref).toBe('aa1');
        expect(fresh.stat('/r/.git/objects/bb/2')).toBeUndefined();
      }
      expect(r.gen === 2 ? ref : 'aa1').toBe(ref);
    }
  });

  it('skips a damaged or incomplete newest generation and says so', async () => {
    const dir = new MemDir('w1');
    const fs = new FakeFs();
    fs.writeFile('/f', 'v1');
    const m = new WorkMirror(dir, fs, 0);
    m.mark('/f');
    await m.flush();
    fs.writeFile('/f', 'v2');
    m.mark('/f');
    await m.flush();
    fs.writeFile('/f', 'v3');
    m.mark('/f');
    await m.flush();

    const gens = (await dir.getDirectoryHandle('gens')) as MemDir;
    // gen 3 torn (half its text), gen 2 references a blob that is gone
    const g3 = gens.children.get('3.json') as MemFile;
    g3.data = g3.data.slice(0, g3.data.length >> 1);
    const m2 = (await decodeManifest(text((gens.children.get('2.json') as MemFile).data)))!;
    const blobs = (await dir.getDirectoryHandle('blobs')) as MemDir;
    const h = m2.files['/f'][0];
    await ((await blobs.getDirectoryHandle(h.slice(0, 2))) as MemDir).removeEntry(h);

    const { fs: fresh, r } = await restore(dir);
    expect(r).toEqual(expect.objectContaining({ gen: 1, skipped: 2 }));
    expect(text(fresh.readFile('/f'))).toBe('v1');
    // The broken generations are gone; the next flush numbers past them.
    expect(gens.children.has('3.json')).toBe(false);
    expect(gens.children.has('2.json')).toBe(false);
    const again = new WorkMirror(dir, fresh, 0);
    await again.load();
    fresh.writeFile('/f', 'v4');
    again.mark('/f');
    await again.flush();
    expect(again.committed).toBe(2);
  });

  it('a blob whose bytes do not match its name is not trusted', async () => {
    const dir = new MemDir('w1');
    const fs = new FakeFs();
    fs.writeFile('/f', 'good');
    const m = new WorkMirror(dir, fs, 0);
    m.mark('/f');
    await m.flush();
    fs.writeFile('/f', 'newer');
    m.mark('/f');
    await m.flush();
    const gensDir = (await dir.getDirectoryHandle('gens')) as MemDir;
    const m2 = (await decodeManifest(text((gensDir.children.get('2.json') as MemFile).data)))!;
    const h = m2.files['/f'][0];
    const blob = ((await (await dir.getDirectoryHandle('blobs')).getDirectoryHandle(h.slice(0, 2))) as MemDir).children.get(h) as MemFile;
    blob.data = new TextEncoder().encode('newe');
    const { fs: fresh } = await restore(dir);
    expect(text(fresh.readFile('/f'))).toBe('good');
  });

  it('manifests carry a checksum', async () => {
    const m: Manifest = { v: 2, gen: 7, time: 1, files: { '/a': ['00'.repeat(16), 1, 0o644] }, dirs: {}, links: {} };
    const t = await encodeManifest(m);
    expect(await decodeManifest(t)).toEqual(m);
    expect(await decodeManifest(t.replace('"gen":7', '"gen":8'))).toBeNull();
    expect(await decodeManifest(t.slice(0, -10))).toBeNull();
    expect(await decodeManifest('')).toBeNull();
  });

  it('keeps the newest generations and a few spaced ones', () => {
    const min = 60_000;
    const gens = [
      { gen: 10, time: 100 * min },
      { gen: 9, time: 100 * min - 500 },
      { gen: 8, time: 100 * min - 1000 },
      { gen: 7, time: 100 * min - 1500 }, // too close to 8
      { gen: 6, time: 99 * min - 1000 },
      { gen: 5, time: 98 * min }, // less than a minute before 6
      { gen: 4, time: 97 * min - 1000 },
      { gen: 3, time: 90 * min },
      { gen: 2, time: 80 * min },
    ];
    expect(retained(gens)).toEqual([10, 9, 8, 6, 4, 3]);
    expect(retained(gens.slice(0, 2))).toEqual([10, 9]);
  });

  it('prunes old generations and unreferenced blobs once the history is released', async () => {
    const dir = new MemDir('w1');
    const fs = new FakeFs();
    const m = new WorkMirror(dir, fs, 0);
    await m.load();
    for (let i = 0; i < 4; i++) {
      fs.writeFile('/f', `v${i}`);
      m.mark('/f');
      await m.flush();
    }
    expect([...((await dir.getDirectoryHandle('gens')) as MemDir).children.keys()]).toHaveLength(4);
    m.releaseHistory();
    for (let i = 4; i < 10; i++) {
      fs.writeFile('/f', `v${i}`);
      m.mark('/f');
      await m.flush();
    }
    const gens = [...((await dir.getDirectoryHandle('gens')) as MemDir).children.keys()].sort();
    expect(gens).toEqual(['10.json', '8.json', '9.json']);
    const blobFiles = dir.paths().filter((p) => p.startsWith('/blobs/') && !p.endsWith('/'));
    expect(blobFiles).toHaveLength(3);
    // A leftover of a crashed write is removed at the next load.
    const sub = (await (await dir.getDirectoryHandle('blobs')).getDirectoryHandle('ab', { create: true })) as MemDir;
    await sub.getFileHandle('abc.crswap', { create: true });
    const { fs: fresh } = await restore(dir);
    expect(text(fresh.readFile('/f'))).toBe('v9');
    expect(sub.children.size).toBe(0);
  });

  it('falls back a subtree to an older generation, leaving the rest', async () => {
    const dir = new MemDir('w1');
    const fs = new FakeFs();
    fs.writeFile('/repo/.git/HEAD', 'old');
    fs.writeFile('/other/notes', 'n1');
    const m = new WorkMirror(dir, fs, 0);
    m.mark('/');
    await m.flush();
    fs.writeFile('/repo/.git/HEAD', 'broken');
    fs.writeFile('/repo/.git/extra', 'x');
    fs.writeFile('/other/notes', 'n2');
    m.mark('/');
    await m.flush();

    const fresh = new FakeFs();
    const again = new WorkMirror(dir, fresh, 0);
    const r = await again.load();
    expect(again.history(r.gen)).toEqual([{ gen: 1, time: expect.any(Number) }]);
    expect(await again.restoreFrom('/repo', 1)).toBe(true);
    expect(text(fresh.readFile('/repo/.git/HEAD'))).toBe('old');
    expect(fresh.stat('/repo/.git/extra')).toBeUndefined();
    expect(text(fresh.readFile('/other/notes'))).toBe('n2');
    await again.flush();
    const { fs: third } = await restore(dir);
    expect(text(third.readFile('/repo/.git/HEAD'))).toBe('old');
    expect(await again.restoreFrom('/repo', 99)).toBe(false);
  });

  it('reads the format before generations once, then replaces it', async () => {
    const dir = new MemDir('w1');
    const tree = (await dir.getDirectoryHandle('tree', { create: true })) as MemDir;
    const w = await (await (await tree.getDirectoryHandle('a', { create: true })).getFileHandle('run.sh', { create: true })).createWritable();
    await w.write(new TextEncoder().encode('#!/bin/sh'));
    await w.close();
    const meta = await (await dir.getFileHandle('.katalog-mirror.json', { create: true })).createWritable();
    await meta.write(new TextEncoder().encode(JSON.stringify({ version: 1, links: { '/l': '/a' }, modes: { '/a/run.sh': 0o755 } })));
    await meta.close();

    const fs = new FakeFs();
    const m = new WorkMirror(dir, fs, 0);
    expect((await m.load()).files).toBe(1);
    expect(fs.stat('/a/run.sh')?.mode).toBe(0o755);
    expect(m.pending).toBe(1);
    await m.flush();
    expect(dir.children.has('tree')).toBe(false);
    expect(dir.children.has('.katalog-mirror.json')).toBe(false);
    const { fs: fresh } = await restore(dir);
    expect(fresh.stat('/a/run.sh')?.mode).toBe(0o755);
    expect(fresh.readlink('/l')).toBe('/a');
  });

  it('flushes on its own after the delay, reports the latency, and counts bytes', async () => {
    vi.useFakeTimers();
    try {
      const dir = new MemDir('w1');
      const fs = new FakeFs();
      fs.writeFile('/f', '12345');
      const m = new WorkMirror(dir, fs, 300);
      const commits: number[] = [];
      m.onCommit = (_g, ms) => commits.push(ms);
      m.mark('/f');
      expect(m.pending).toBe(1);
      await vi.advanceTimersByTimeAsync(400);
      expect(m.pending).toBe(0);
      await m.flush(); // the timer's flush hashes with crypto.subtle, which no fake timer drives
      expect(commits).toHaveLength(1);
      expect(commits[0]).toBeGreaterThanOrEqual(300);
      expect(await mirrorBytes(dir)).toBeGreaterThanOrEqual(5);
    } finally {
      vi.useRealTimers();
    }
  });

  it('keeps dirty paths after a failed write (storage full) and reports it', async () => {
    const dir = new MemDir('w1');
    const fs = new FakeFs();
    fs.writeFile('/f', 'x');
    const m = new WorkMirror(dir, fs, 0);
    const errors: unknown[] = [];
    m.onError = (e) => errors.push(e);
    const orig = dir.getDirectoryHandle.bind(dir);
    dir.getDirectoryHandle = async () => {
      throw Object.assign(new Error('full'), { name: 'QuotaExceededError' });
    };
    m.mark('/f');
    await m.flush();
    expect(errors).toHaveLength(1);
    expect(m.pending).toBe(1);
    expect(m.committed).toBe(0);
    dir.getDirectoryHandle = orig;
    await m.flush();
    expect(m.error).toBeNull();
    expect(m.pending).toBe(0);
    expect(m.committed).toBe(1);
  });
});

describe('repairInterruptedGit', () => {
  it('removes locks, temporary objects and packs without an index, inside .git directories only', () => {
    const fs = new FakeFs();
    fs.writeFile('/h/ws/.git/index.lock', '');
    fs.writeFile('/h/ws/.git/refs/heads/main.lock', '');
    fs.writeFile('/h/ws/.git/index', 'i');
    fs.writeFile('/h/ws/.git/objects/ab/cdef', 'obj');
    fs.writeFile('/h/ws/.git/objects/ab/tmp_obj_x1', 'half');
    fs.writeFile('/h/ws/.git/objects/pack/pack-aa.pack', 'p');
    fs.writeFile('/h/ws/.git/objects/pack/pack-aa.idx', 'i');
    fs.writeFile('/h/ws/.git/objects/pack/pack-bb.pack', 'renamed, idx not yet');
    fs.writeFile('/h/ws/.git/objects/pack/pack-bb.rev', 'r');
    fs.writeFile('/h/ws/.git/objects/pack/tmp_pack_x', 'half');
    fs.writeFile('/h/ws/.git/objects/pack/pack-cc.idx', 'index of a pack not renamed yet');
    fs.writeFile('/h/ws/.git/objects/incoming-x/pack/p', 'q');
    fs.writeFile('/h/ws/yarn.lock', 'mine');
    fs.writeFile('/h/attempts/a/.git/HEAD.lock', '');
    expect(repairInterruptedGit(fs).sort()).toEqual([
      '/h/attempts/a/.git/HEAD.lock',
      '/h/ws/.git/index.lock',
      '/h/ws/.git/objects/ab/tmp_obj_x1',
      '/h/ws/.git/objects/incoming-x',
      '/h/ws/.git/objects/pack/pack-bb.pack',
      '/h/ws/.git/objects/pack/pack-bb.rev',
      '/h/ws/.git/objects/pack/pack-cc.idx',
      '/h/ws/.git/objects/pack/tmp_pack_x',
      '/h/ws/.git/refs/heads/main.lock',
    ]);
    for (const kept of ['/h/ws/yarn.lock', '/h/ws/.git/index', '/h/ws/.git/objects/ab/cdef', '/h/ws/.git/objects/pack/pack-aa.pack']) expect(fs.stat(kept)).toBeDefined();
  });
});
