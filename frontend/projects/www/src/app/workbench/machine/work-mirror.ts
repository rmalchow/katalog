// /work mirrored to the origin private file system (design.md Decision 5): the MemoryFs the guest mounts lives in
// tab memory; this keeps a copy under katalog/<userId>/work/<workspaceId>/ so checkouts survive a reload.
//
//   katalog/<userId>/work/<workspaceId>/
//     tree/…                      the files and directories of /work
//     .katalog-mirror.json        symbolic links and non-default modes, which OPFS cannot hold

/** The part of FileSystemDirectoryHandle used here (a test passes an in-memory one). */
export interface MirrorDir {
  readonly kind: 'directory';
  readonly name: string;
  getDirectoryHandle(name: string, opts?: { create?: boolean }): Promise<MirrorDir>;
  getFileHandle(name: string, opts?: { create?: boolean }): Promise<MirrorFile>;
  removeEntry(name: string, opts?: { recursive?: boolean }): Promise<void>;
  entries(): AsyncIterable<[string, MirrorDir | MirrorFile]>;
}

export interface MirrorFile {
  readonly kind: 'file';
  readonly name: string;
  getFile(): Promise<{ arrayBuffer(): Promise<ArrayBuffer>; size: number }>;
  createWritable(): Promise<{ write(data: Uint8Array): Promise<void>; close(): Promise<void> }>;
}

/** The part of unkernel's MemoryFs used here. */
export interface MirrorFs {
  stat(path: string): { type: string; mode?: number; size?: number } | undefined;
  readFile(path: string): Uint8Array;
  readlink(path: string): string;
  list(path?: string): string[];
  writeFile(path: string, content: Uint8Array, opts?: { mode?: number }): void;
  mkdirp(path: string, opts?: { mode?: number }): void;
  writeLink(path: string, target: string): void;
}

interface MirrorMeta {
  version: 1;
  links: Record<string, string>;
  modes: Record<string, number>;
}

const META = '.katalog-mirror.json';
const TREE = 'tree';
const FILE_MODE = 0o644;
const DIR_MODE = 0o755;

/** The OPFS directory of a workspace's mirror (created when missing). */
export async function mirrorRoot(root: MirrorDir, userId: string, workspaceId: string, create = true): Promise<MirrorDir> {
  let d = await root.getDirectoryHandle('katalog', { create });
  for (const name of [userId, 'work', workspaceId]) d = await d.getDirectoryHandle(name, { create });
  return d;
}

const parts = (path: string) => path.split('/').filter(Boolean);
const isNotFound = (e: unknown) => (e as { name?: string } | null)?.name === 'NotFoundError';

export class WorkMirror {
  private readonly dirty = new Set<string>();
  private meta: MirrorMeta = { version: 1, links: {}, modes: {} };
  private metaDirty = false;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private running: Promise<void> | null = null;
  /** The last flush error (QuotaExceededError: storage full), cleared by the next good flush. */
  error: unknown = null;
  onError: (e: unknown) => void = () => undefined;

  constructor(
    private readonly dir: MirrorDir,
    private readonly fs: MirrorFs,
    private readonly delayMs = 500,
  ) {}

  /** Fill the MemoryFs from the mirror (before the kernel mounts it). Returns the number of files restored. */
  async load(): Promise<number> {
    try {
      const f = await this.dir.getFileHandle(META);
      const m = JSON.parse(new TextDecoder().decode(await (await f.getFile()).arrayBuffer())) as MirrorMeta;
      if (m?.version === 1) this.meta = { version: 1, links: m.links ?? {}, modes: m.modes ?? {} };
    } catch (e) {
      if (!isNotFound(e) && !(e instanceof SyntaxError)) throw e;
    }
    let files = 0;
    const walk = async (d: MirrorDir, path: string) => {
      for await (const [name, h] of d.entries()) {
        const p = `${path}/${name}`;
        if (h.kind === 'directory') {
          this.fs.mkdirp(p, { mode: this.meta.modes[p] ?? DIR_MODE });
          await walk(h, p);
        } else {
          const bytes = new Uint8Array(await (await h.getFile()).arrayBuffer());
          this.fs.writeFile(p, bytes, { mode: this.meta.modes[p] ?? FILE_MODE });
          files++;
        }
      }
    };
    try {
      await walk(await this.dir.getDirectoryHandle(TREE), '');
    } catch (e) {
      if (!isNotFound(e)) throw e;
    }
    for (const [p, target] of Object.entries(this.meta.links)) {
      try {
        this.fs.writeLink(p, target);
      } catch {
        delete this.meta.links[p];
      }
    }
    return files;
  }

  /** A path changed (by the guest or the page): it is written within `delayMs`. For a rename, both paths. */
  mark(path: string): void {
    this.dirty.add(path);
    this.timer ??= setTimeout(() => {
      this.timer = null;
      void this.flush();
    }, this.delayMs);
  }

  /** Write every dirty path now; resolves when the mirror holds what the MemoryFs holds for them. */
  flush(): Promise<void> {
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = null;
    }
    const prev = this.running ?? Promise.resolve();
    const next = prev.then(() => this.flushOnce());
    this.running = next.finally(() => {
      if (this.running === next) this.running = null;
    });
    return next;
  }

  get pending(): number {
    return this.dirty.size;
  }

  private async flushOnce(): Promise<void> {
    if (!this.dirty.size && !this.metaDirty) return;
    // Parents before children, so a removed directory is not recreated by a stale child path.
    const paths = [...this.dirty].sort((a, b) => parts(a).length - parts(b).length || (a < b ? -1 : 1));
    this.dirty.clear();
    try {
      const tree = await this.dir.getDirectoryHandle(TREE, { create: true });
      for (const p of paths) await this.sync(tree, p);
      if (this.metaDirty) {
        this.metaDirty = false;
        const w = await (await this.dir.getFileHandle(META, { create: true })).createWritable();
        await w.write(new TextEncoder().encode(JSON.stringify(this.meta)));
        await w.close();
      }
      this.error = null;
    } catch (e) {
      // Keep the paths for the next try; a full disk stays an error until space is freed.
      for (const p of paths) this.dirty.add(p);
      this.error = e;
      this.onError(e);
    }
  }

  /** Make the mirror's entry for `path` match the MemoryFs (recursively for a directory). */
  private async sync(tree: MirrorDir, path: string): Promise<void> {
    const segs = parts(path);
    if (!segs.length) return;
    const st = this.fs.stat(path);
    const parent = await this.parent(tree, segs, !!st);
    const name = segs[segs.length - 1];
    this.setLink(path, undefined);
    this.setMode(path, undefined);
    if (!st) {
      this.forgetBelow(path);
      if (parent) {
        await parent.removeEntry(name, { recursive: true }).catch((e: unknown) => {
          if (!isNotFound(e)) throw e;
        });
      }
      return;
    }
    if (!parent) return;
    if (st.type === 'symlink') {
      await parent.removeEntry(name, { recursive: true }).catch(() => undefined);
      this.setLink(path, this.fs.readlink(path));
      return;
    }
    if (st.type === 'dir') {
      const d = await this.dirOrReplace(parent, name);
      if ((st.mode ?? DIR_MODE) !== DIR_MODE) this.setMode(path, st.mode);
      const names = new Set(this.fs.list(path));
      for await (const [child] of d.entries()) if (!names.has(child)) await d.removeEntry(child, { recursive: true });
      for (const child of names) await this.sync(tree, `${path}/${child}`);
      return;
    }
    const file = await parent.getFileHandle(name, { create: true }).catch(async (e) => {
      if ((e as { name?: string }).name !== 'TypeMismatchError') throw e;
      await parent.removeEntry(name, { recursive: true });
      return parent.getFileHandle(name, { create: true });
    });
    const w = await file.createWritable();
    await w.write(this.fs.readFile(path));
    await w.close();
    if ((st.mode ?? FILE_MODE) !== FILE_MODE) this.setMode(path, st.mode);
  }

  private async dirOrReplace(parent: MirrorDir, name: string): Promise<MirrorDir> {
    try {
      return await parent.getDirectoryHandle(name, { create: true });
    } catch (e) {
      if ((e as { name?: string }).name !== 'TypeMismatchError') throw e;
      await parent.removeEntry(name);
      return parent.getDirectoryHandle(name, { create: true });
    }
  }

  /** The directory holding the last segment; created along the way when `create`, else null when missing. */
  private async parent(tree: MirrorDir, segs: string[], create: boolean): Promise<MirrorDir | null> {
    let d = tree;
    for (const s of segs.slice(0, -1)) {
      try {
        d = create ? await this.dirOrReplace(d, s) : await d.getDirectoryHandle(s);
      } catch (e) {
        if (isNotFound(e)) return null;
        throw e;
      }
    }
    return d;
  }

  private setLink(path: string, target: string | undefined) {
    if (this.meta.links[path] === target) return;
    if (target === undefined) delete this.meta.links[path];
    else this.meta.links[path] = target;
    this.metaDirty = true;
  }

  private setMode(path: string, mode: number | undefined) {
    if (this.meta.modes[path] === mode) return;
    if (mode === undefined) delete this.meta.modes[path];
    else this.meta.modes[path] = mode;
    this.metaDirty = true;
  }

  private forgetBelow(path: string) {
    const prefix = `${path}/`;
    for (const k of Object.keys(this.meta.links)) if (k.startsWith(prefix)) this.setLink(k, undefined);
    for (const k of Object.keys(this.meta.modes)) if (k.startsWith(prefix)) this.setMode(k, undefined);
  }
}

/** Bytes a mirror keeps (file sizes), for the "This browser" card. */
export async function mirrorBytes(dir: MirrorDir): Promise<number> {
  let n = 0;
  const walk = async (d: MirrorDir) => {
    for await (const [, h] of d.entries()) {
      if (h.kind === 'directory') await walk(h);
      else n += (await h.getFile()).size;
    }
  };
  await walk(dir);
  return n;
}
