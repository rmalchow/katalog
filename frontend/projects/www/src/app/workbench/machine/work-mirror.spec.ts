import { WorkMirror, mirrorBytes, mirrorRoot, type MirrorDir, type MirrorFile, type MirrorFs } from './work-mirror';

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
  rm(path: string) {
    for (const p of [...this.nodes.keys()]) if (p === path || p.startsWith(`${path}/`)) this.nodes.delete(p);
  }
}

const text = (d: Uint8Array) => new TextDecoder().decode(d);

describe('WorkMirror', () => {
  it('keys the mirror by user and workspace', async () => {
    const root = new MemDir('');
    await mirrorRoot(root, 'u1', 'w1');
    expect(root.paths()).toEqual(['/katalog/', '/katalog/u1/', '/katalog/u1/work/', '/katalog/u1/work/w1/']);
  });

  it('writes files, directories, links and modes, and restores them into a new file system', async () => {
    const dir = new MemDir('w1');
    const fs = new FakeFs();
    fs.writeFile('/h/bob/workspaces/ws/AGENTS.md', 'hello');
    fs.writeFile('/h/bob/workspaces/ws/run.sh', '#!/bin/sh', { mode: 0o755 });
    fs.mkdirp('/h/bob/attempts/empty');
    fs.writeLink('/h/bob/workspaces/ws/attempts', '../../attempts');
    const m = new WorkMirror(dir, fs, 0);
    m.mark('/h');
    await m.flush();
    expect(dir.paths()).toContain('/tree/h/bob/workspaces/ws/AGENTS.md');
    expect(dir.paths()).toContain('/tree/h/bob/attempts/empty/');
    expect(dir.paths()).not.toContain('/tree/h/bob/workspaces/ws/attempts');

    const fresh = new FakeFs();
    const n = await new WorkMirror(dir, fresh).load();
    expect(n).toBe(2);
    expect(text(fresh.readFile('/h/bob/workspaces/ws/AGENTS.md'))).toBe('hello');
    expect(fresh.stat('/h/bob/workspaces/ws/run.sh')?.mode).toBe(0o755);
    expect(fresh.readlink('/h/bob/workspaces/ws/attempts')).toBe('../../attempts');
    expect(fresh.stat('/h/bob/attempts/empty')?.type).toBe('dir');
  });

  it('follows writes, removals and renames', async () => {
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
    fs.writeFile('/b/moved.txt', 'x');
    m.mark('/b/moved.txt');
    await m.flush();

    const fresh = new FakeFs();
    await new WorkMirror(dir, fresh).load();
    expect(text(fresh.readFile('/a/one.txt'))).toBe('one');
    expect(fresh.stat('/a/two.txt')).toBeUndefined();
    expect(text(fresh.readFile('/b/moved.txt'))).toBe('x');

    // A directory removed with everything in it, and a link replaced by a file.
    fs.writeLink('/l', '/a');
    m.mark('/l');
    await m.flush();
    fs.rm('/a');
    m.mark('/a');
    fs.nodes.delete('/l');
    fs.writeFile('/l', 'now a file');
    m.mark('/l');
    await m.flush();
    const again = new FakeFs();
    await new WorkMirror(dir, again).load();
    expect(again.stat('/a')).toBeUndefined();
    expect(text(again.readFile('/l'))).toBe('now a file');
  });

  it('flushes on its own after the delay, and counts bytes', async () => {
    vi.useFakeTimers();
    try {
      const dir = new MemDir('w1');
      const fs = new FakeFs();
      fs.writeFile('/f', '12345');
      const m = new WorkMirror(dir, fs, 500);
      m.mark('/f');
      expect(m.pending).toBe(1);
      await vi.advanceTimersByTimeAsync(600);
      expect(m.pending).toBe(0);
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
    dir.getDirectoryHandle = orig;
    await m.flush();
    expect(m.error).toBeNull();
    expect(m.pending).toBe(0);
  });
});
