// /work mirrored to the origin private file system (design.md Decision 5, "Crash-safe /work mirror"): the MemoryFs
// the guest mounts lives in tab memory; this keeps copies under katalog/<userId>/work/<workspaceId>/ so checkouts
// survive a reload, a closed tab and a crashed one.
//
//   katalog/<userId>/work/<workspaceId>/
//     blobs/<hh>/<hash>           file contents, named by their SHA-256 (first 32 hex digits); never rewritten
//     gens/<gen>.json             one generation: every path of /work at one instant. Line 1 is the manifest,
//                                 line 2 its SHA-256. Written last, after all its blobs: it is the commit marker.
//     tree/, .katalog-mirror.json the format before generations, read once and removed after the first commit
//
// A flush takes a point-in-time snapshot of /work in one synchronous pass (the guest's 9p requests are answered
// on this thread, so nothing changes during it), writes the blobs it lacks, then the generation file. A crash at
// any moment leaves either the new generation complete or the previous one current: never a mix of two instants,
// which is what broke a .git before. Restore takes the newest generation whose manifest and blobs check out.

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
  rm(path: string, opts?: { recursive?: boolean; force?: boolean }): void;
}

/** One generation: /work at one instant. Paths are /work-relative ("/h/bob/…"). */
export interface Manifest {
  v: 2;
  gen: number;
  /** When the snapshot was taken (ms since the epoch). */
  time: number;
  /** path → [blob hash, size, mode] */
  files: Record<string, [string, number, number]>;
  /** path → mode, every directory but the root */
  dirs: Record<string, number>;
  /** path → target */
  links: Record<string, string>;
}

/** What `load()` restored. */
export interface Restored {
  files: number;
  /** The generation restored (0: nothing stored yet, or the old format). */
  gen: number;
  time: number | null;
  /** Newer generations that were incomplete or damaged and so skipped. */
  skipped: number;
}

interface LegacyMeta {
  version: 1;
  links: Record<string, string>;
  modes: Record<string, number>;
}

const LEGACY_META = '.katalog-mirror.json';
const LEGACY_TREE = 'tree';
const BLOBS = 'blobs';
const GENS = 'gens';
const FILE_MODE = 0o644;
const DIR_MODE = 0o755;
const GEN_NAME = /^(\d{1,16})\.json$/;
const BLOB_NAME = /^[0-9a-f]{32}$/;
/** The newest generations always kept, and older ones spaced at least SPACING_MS apart (for the fallback). */
const KEEP_NEWEST = 3;
const KEEP_SPACED = 3;
const SPACING_MS = 60_000;
const READ_PARALLEL = 32;

/** The OPFS directory of a workspace's mirror (created when missing). */
export async function mirrorRoot(root: MirrorDir, userId: string, workspaceId: string, create = true): Promise<MirrorDir> {
  let d = await root.getDirectoryHandle('katalog', { create });
  for (const name of [userId, 'work', workspaceId]) d = await d.getDirectoryHandle(name, { create });
  return d;
}

const parts = (path: string) => path.split('/').filter(Boolean);
const norm = (path: string) => `/${parts(path).join('/')}`;
const isNotFound = (e: unknown) => (e as { name?: string } | null)?.name === 'NotFoundError';
const under = (path: string, prefix: string) => prefix === '/' || path === prefix || path.startsWith(`${prefix}/`);
const hex = (b: ArrayBuffer) => Array.from(new Uint8Array(b), (x) => x.toString(16).padStart(2, '0')).join('');

async function sha256(data: Uint8Array | string): Promise<string> {
  const bytes = typeof data === 'string' ? new TextEncoder().encode(data) : data;
  return hex(await crypto.subtle.digest('SHA-256', bytes as Uint8Array<ArrayBuffer>));
}
const blobHash = async (data: Uint8Array) => (await sha256(data)).slice(0, 32);

/** A generation file's text: the manifest and its checksum, so a torn or foreign file is never taken for one. */
export async function encodeManifest(m: Manifest): Promise<string> {
  const body = JSON.stringify(m);
  return `${body}\n${await sha256(body)}\n`;
}

/** The manifest in a generation file's text, or null when it is incomplete or damaged. */
export async function decodeManifest(text: string): Promise<Manifest | null> {
  const nl = text.indexOf('\n');
  if (nl < 0) return null;
  const body = text.slice(0, nl);
  if (text.slice(nl + 1).trim() !== (await sha256(body))) return null;
  try {
    const m = JSON.parse(body) as Manifest;
    if (m?.v !== 2 || !Number.isSafeInteger(m.gen) || typeof m.files !== 'object' || typeof m.dirs !== 'object' || typeof m.links !== 'object') return null;
    return m;
  } catch {
    return null;
  }
}

/**
 * The generations to keep, newest first: the KEEP_NEWEST newest, then up to KEEP_SPACED older ones each at least
 * SPACING_MS older than the last kept, so a fallback can reach a few minutes back.
 */
export function retained(gens: { gen: number; time: number }[]): number[] {
  const sorted = [...gens].sort((a, b) => b.gen - a.gen);
  const keep = sorted.slice(0, KEEP_NEWEST);
  let spaced = 0;
  for (const g of sorted.slice(KEEP_NEWEST)) {
    if (spaced >= KEEP_SPACED) break;
    if (g.time <= keep[keep.length - 1].time - SPACING_MS) {
      keep.push(g);
      spaced++;
    }
  }
  return keep.map((g) => g.gen);
}

/**
 * What git leaves behind when it is stopped mid-operation, as a crash leaves it: lock files (index.lock,
 * refs/heads/main.lock, …), temporary objects and packs (tmp_obj_*, tmp_pack_*, incoming-* quarantines), and a pack
 * renamed into place before its .idx was (git writes the .idx last, and removes the loose objects only after it, so
 * such a pack holds nothing that is not also loose). After a restore no git runs: all of it is removed from `fs`,
 * or a stale lock would make every later git command fail and the stray pack would fail `git fsck`. Returns the paths.
 */
export function repairInterruptedGit(fs: MirrorFs, root = '/'): string[] {
  const removed: string[] = [];
  const rm = (p: string) => {
    fs.rm(p, { recursive: true, force: true });
    removed.push(p);
  };
  const objects = (dir: string) => {
    for (const n of fs.list(dir)) {
      const p = `${dir}/${n}`;
      if (n.startsWith('incoming-') || n.startsWith('tmp_')) rm(p);
      else if (/^[0-9a-f]{2}$/.test(n) && fs.stat(p)?.type === 'dir') {
        for (const o of fs.list(p)) if (o.startsWith('tmp_')) rm(`${p}/${o}`);
      }
    }
    const pack = `${dir}/pack`;
    if (fs.stat(pack)?.type !== 'dir') return;
    const names = fs.list(pack);
    // Complete: both the pack and its index (either order of renames leaves the objects loose until both are there).
    const has = new Set(names);
    const indexed = new Set(names.filter((n) => n.endsWith('.idx')).map((n) => n.slice(0, -4)).filter((x) => has.has(`${x}.pack`)));
    for (const n of names) {
      const base = /^(pack-[0-9a-f]+)\./.exec(n)?.[1];
      if (n.startsWith('tmp_') || n.startsWith('.tmp-') || (base && !indexed.has(base))) rm(`${pack}/${n}`);
    }
  };
  const inGit = (dir: string) => {
    for (const n of fs.list(dir)) {
      const p = `${dir}/${n}`;
      const st = fs.stat(p);
      if (st?.type === 'dir') {
        if (n === 'objects') objects(p);
        else inGit(p);
      } else if (st?.type === 'file' && n.endsWith('.lock')) rm(p);
    }
  };
  const walk = (dir: string) => {
    for (const n of fs.list(dir)) {
      const p = dir === '/' ? `/${n}` : `${dir}/${n}`;
      if (fs.stat(p)?.type !== 'dir') continue;
      if (n === '.git') inGit(p);
      else walk(p);
    }
  };
  walk(norm(root));
  return removed;
}

type Entries = Pick<Manifest, 'files' | 'dirs' | 'links'>;

export class WorkMirror {
  private readonly dirty = new Set<string>();
  /** The last committed generation (what a crash now would restore). */
  private current: Manifest = { v: 2, gen: 0, time: 0, files: {}, dirs: {}, links: {} };
  /** Retained generations: number, time and the blobs they reference. */
  private readonly gens = new Map<number, { time: number; blobs: Set<string> }>();
  /** Blobs known to be stored. */
  private readonly stored = new Set<string>();
  private nextGen = 1;
  private legacy = false;
  private holdHistory = true;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private running: Promise<void> | null = null;
  /** The last flush error (QuotaExceededError: storage full), cleared by the next good flush. */
  error: unknown = null;
  onError: (e: unknown) => void = () => undefined;
  /** Called after each committed generation: its number, and how long ago its oldest change was marked (ms). */
  onCommit: (gen: number, latencyMs: number) => void = () => undefined;
  private firstMark: number | null = null;

  constructor(
    private readonly dir: MirrorDir,
    private readonly fs: MirrorFs,
    private readonly delayMs = 300,
  ) {}

  /** The generation a crash now would restore. */
  get committed(): number {
    return this.current.gen;
  }

  /**
   * Fill the MemoryFs from the newest complete generation (before the kernel mounts it). Older generations are kept
   * until `releaseHistory()`, for `restoreFrom()`.
   */
  async load(): Promise<Restored> {
    const gensDir = await this.child(GENS);
    const found: { gen: number; name: string }[] = [];
    if (gensDir) {
      for await (const [name, h] of gensDir.entries()) {
        const m = GEN_NAME.exec(name);
        if (m && h.kind === 'file') found.push({ gen: Number(m[1]), name });
      }
    }
    found.sort((a, b) => b.gen - a.gen);
    this.nextGen = (found[0]?.gen ?? 0) + 1;

    let chosen: { m: Manifest; blobs: Map<string, Uint8Array> } | null = null;
    let skipped = 0;
    const broken: string[] = [];
    for (const f of found) {
      const m = await this.readManifest(gensDir!, f.name);
      if (!chosen) {
        const blobs = m && (await this.readBlobs(m, '/'));
        if (m && blobs) chosen = { m, blobs };
        else {
          skipped++;
          broken.push(f.name);
        }
        continue;
      }
      if (m) this.gens.set(m.gen, { time: m.time, blobs: new Set(Object.values(m.files).map((e) => e[0])) });
      else broken.push(f.name);
    }

    if (!chosen) {
      const files = await this.loadLegacy();
      if (files) {
        this.legacy = true;
        this.mark('/');
      }
      this.sweep(broken);
      return { files, gen: 0, time: null, skipped };
    }
    const { m, blobs } = chosen;
    this.current = m;
    this.gens.set(m.gen, { time: m.time, blobs: new Set(Object.values(m.files).map((e) => e[0])) });
    for (const h of blobs.keys()) this.stored.add(h);
    const files = this.apply(m, '/', blobs);
    this.sweep(broken);
    return { files, gen: m.gen, time: m.time, skipped };
  }

  /** Generations older than `before` that are kept, newest first (for the fallback). */
  history(before: number): { gen: number; time: number }[] {
    return [...this.gens].filter(([g]) => g < before).map(([gen, { time }]) => ({ gen, time })).sort((a, b) => b.gen - a.gen);
  }

  /**
   * Replace the subtree `prefix` of the MemoryFs with its contents in generation `gen` (a fallback for a damaged
   * repository). Returns false when that generation cannot be read. The change is stored like any other.
   */
  async restoreFrom(prefix: string, gen: number): Promise<boolean> {
    const dir = await this.child(GENS);
    const m = dir && (await this.readManifest(dir, `${gen}.json`));
    const blobs = m && (await this.readBlobs(m, norm(prefix)));
    if (!m || !blobs) return false;
    const p = norm(prefix);
    if (this.fs.stat(p)) this.fs.rm(p, { recursive: true, force: true });
    this.apply(m, p, blobs);
    this.mark(p);
    return true;
  }

  /** The boot's checks are done: older generations may be pruned from now on. */
  releaseHistory(): void {
    this.holdHistory = false;
  }

  /** A path changed (by the guest or the page): stored within `delayMs` of the first unstored change. */
  mark(path: string): void {
    this.dirty.add(norm(path));
    this.firstMark ??= Date.now();
    this.timer ??= setTimeout(() => {
      this.timer = null;
      void this.flush();
    }, this.delayMs);
  }

  /** Store every dirty path now; resolves when a generation holding them is committed (or the write failed). */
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
    if (!this.dirty.size) return;
    const since = this.firstMark ?? Date.now();
    this.firstMark = null;
    // Parents first: a removed directory is dropped before a stale child path could be looked at.
    const paths = [...this.dirty].sort((a, b) => parts(a).length - parts(b).length || (a < b ? -1 : 1));
    this.dirty.clear();
    // The snapshot: one synchronous pass, so it is /work at one instant.
    const next: Manifest = {
      v: 2,
      gen: this.nextGen,
      time: Date.now(),
      files: { ...this.current.files },
      dirs: { ...this.current.dirs },
      links: { ...this.current.links },
    };
    const contents = new Map<string, Uint8Array>();
    for (const p of paths) this.capture(next, p, contents);
    try {
      const blobsDir = await this.dir.getDirectoryHandle(BLOBS, { create: true });
      const byHash = new Map<string, Uint8Array>();
      for (const [p, bytes] of contents) {
        const h = await blobHash(bytes);
        next.files[p][0] = h;
        byHash.set(h, bytes);
      }
      for (const [h, bytes] of byHash) {
        if (this.stored.has(h)) continue;
        const sub = await blobsDir.getDirectoryHandle(h.slice(0, 2), { create: true });
        await this.writeFile(sub, h, bytes);
        this.stored.add(h);
      }
      const gensDir = await this.dir.getDirectoryHandle(GENS, { create: true });
      await this.writeFile(gensDir, `${next.gen}.json`, await encodeManifest(next));
      // Committed.
      this.nextGen++;
      this.current = next;
      this.gens.set(next.gen, { time: next.time, blobs: new Set(Object.values(next.files).map((e) => e[0])) });
      this.error = null;
      this.onCommit(next.gen, Date.now() - since);
    } catch (e) {
      // Keep the paths for the next try; a full disk stays an error until space is freed.
      for (const p of paths) this.dirty.add(p);
      this.firstMark ??= since;
      this.error = e;
      this.onError(e);
      return;
    }
    await this.afterCommit().catch(() => undefined);
  }

  /** Record `path` as the MemoryFs has it now into `m` (recursively for a directory). */
  private capture(m: Manifest, path: string, contents: Map<string, Uint8Array>): void {
    if (path === '/' || path in m.dirs) {
      // It was a directory: everything below goes too (scans, so only for directories).
      for (const k of Object.keys(m.files)) if (under(k, path)) delete m.files[k];
      for (const k of Object.keys(m.dirs)) if (under(k, path)) delete m.dirs[k];
      for (const k of Object.keys(m.links)) if (under(k, path)) delete m.links[k];
      for (const k of [...contents.keys()]) if (under(k, path)) contents.delete(k);
    } else {
      delete m.files[path];
      delete m.links[path];
      contents.delete(path);
    }
    const visit = (p: string) => {
      const st = this.fs.stat(p);
      if (!st) return;
      if (st.type === 'symlink') m.links[p] = this.fs.readlink(p);
      else if (st.type === 'dir') {
        if (p !== '/') m.dirs[p] = st.mode ?? DIR_MODE;
        for (const n of this.fs.list(p)) visit(p === '/' ? `/${n}` : `${p}/${n}`);
      } else {
        const bytes = this.fs.readFile(p);
        m.files[p] = ['', bytes.length, st.mode ?? FILE_MODE];
        contents.set(p, bytes);
      }
    };
    if (!this.fs.stat(path)) return;
    // Its parents, which may be new and not marked themselves (an empty directory or a mode must not be lost).
    const segs = parts(path);
    for (let i = 1; i < segs.length; i++) {
      const a = `/${segs.slice(0, i).join('/')}`;
      const st = this.fs.stat(a);
      if (st?.type !== 'dir') return;
      m.dirs[a] = st.mode ?? DIR_MODE;
      delete m.files[a];
      delete m.links[a];
    }
    visit(path);
  }

  /** Write `m`'s entries under `prefix` into the MemoryFs. Returns the number of files. */
  private apply(m: Entries, prefix: string, blobs: Map<string, Uint8Array>): number {
    const sortedDirs = Object.keys(m.dirs).filter((p) => under(p, prefix)).sort((a, b) => parts(a).length - parts(b).length);
    for (const p of sortedDirs) this.fs.mkdirp(p, { mode: m.dirs[p] });
    let n = 0;
    for (const [p, [h, , mode]] of Object.entries(m.files)) {
      if (!under(p, prefix)) continue;
      this.fs.writeFile(p, blobs.get(h)!, { mode });
      n++;
    }
    for (const [p, target] of Object.entries(m.links)) {
      if (!under(p, prefix)) continue;
      try {
        this.fs.writeLink(p, target);
      } catch {
        // a link the file system refuses is left out
      }
    }
    return n;
  }

  private async afterCommit(): Promise<void> {
    if (this.legacy) {
      this.legacy = false;
      await this.dir.removeEntry(LEGACY_TREE, { recursive: true }).catch(() => undefined);
      await this.dir.removeEntry(LEGACY_META).catch(() => undefined);
    }
    if (this.holdHistory) return;
    const keep = new Set(retained([...this.gens].map(([gen, { time }]) => ({ gen, time }))));
    const drop = [...this.gens.keys()].filter((g) => !keep.has(g));
    if (!drop.length) return;
    const gensDir = await this.dir.getDirectoryHandle(GENS, { create: true });
    for (const g of drop) {
      await gensDir.removeEntry(`${g}.json`).catch((e: unknown) => {
        if (!isNotFound(e)) throw e;
      });
      this.gens.delete(g);
    }
    await this.collect([]);
  }

  /** `collect()` after the restore, in the flush queue: the launch does not wait for it, and no flush overlaps it. */
  private sweep(brokenGens: string[]): void {
    const run = this.collect(brokenGens).catch(() => undefined);
    this.running = run.finally(() => {
      if (this.running === run) this.running = null;
    });
  }

  /** Delete broken generation files, and blobs no kept generation references (also leftovers of a crashed flush). */
  private async collect(brokenGens: string[]): Promise<void> {
    const gensDir = await this.child(GENS);
    if (gensDir) for (const name of brokenGens) await gensDir.removeEntry(name).catch(() => undefined);
    const live = new Set<string>();
    for (const { blobs } of this.gens.values()) for (const h of blobs) live.add(h);
    const blobsDir = await this.child(BLOBS);
    if (!blobsDir) return;
    for await (const [sub, d] of blobsDir.entries()) {
      if (d.kind !== 'directory') {
        await blobsDir.removeEntry(sub).catch(() => undefined);
        continue;
      }
      for await (const [name] of d.entries()) {
        if (BLOB_NAME.test(name) && live.has(name)) continue;
        // Unreferenced, or not a blob (a swap file of a write the crash cut off).
        await d.removeEntry(name).catch(() => undefined);
        this.stored.delete(name);
      }
    }
  }

  private async readManifest(gensDir: MirrorDir, name: string): Promise<Manifest | null> {
    try {
      const f = await gensDir.getFileHandle(name);
      return await decodeManifest(new TextDecoder().decode(await (await f.getFile()).arrayBuffer()));
    } catch {
      return null;
    }
  }

  /** The blobs of `m`'s files under `prefix`, each checked against its hash; null when one is missing or wrong. */
  private async readBlobs(m: Manifest, prefix: string): Promise<Map<string, Uint8Array> | null> {
    const want = new Map<string, number>();
    for (const [p, [h, size]] of Object.entries(m.files)) if (under(p, prefix)) want.set(h, size);
    const out = new Map<string, Uint8Array>();
    if (!want.size) return out;
    const blobsDir = await this.child(BLOBS);
    if (!blobsDir) return null;
    // Many reads at once: one at a time, a checkout of a few thousand files spends seconds waiting on OPFS.
    const subs = new Map<string, Promise<MirrorDir>>();
    const queue = [...want];
    let ok = true;
    const worker = async () => {
      while (ok && queue.length) {
        const [h, size] = queue.pop()!;
        try {
          let sub = subs.get(h.slice(0, 2));
          if (!sub) subs.set(h.slice(0, 2), (sub = blobsDir.getDirectoryHandle(h.slice(0, 2))));
          const f = await (await sub).getFileHandle(h);
          const bytes = new Uint8Array(await (await f.getFile()).arrayBuffer());
          if (bytes.length !== size || (await blobHash(bytes)) !== h) ok = false;
          else out.set(h, bytes);
        } catch {
          ok = false;
        }
      }
    };
    await Promise.all(Array.from({ length: Math.min(READ_PARALLEL, want.size) }, worker));
    return ok ? out : null;
  }

  /** The format before generations (one copy of the tree, written file by file). */
  private async loadLegacy(): Promise<number> {
    let meta: LegacyMeta = { version: 1, links: {}, modes: {} };
    try {
      const f = await this.dir.getFileHandle(LEGACY_META);
      const m = JSON.parse(new TextDecoder().decode(await (await f.getFile()).arrayBuffer())) as LegacyMeta;
      if (m?.version === 1) meta = { version: 1, links: m.links ?? {}, modes: m.modes ?? {} };
    } catch (e) {
      if (!isNotFound(e) && !(e instanceof SyntaxError)) throw e;
    }
    let files = 0;
    const walk = async (d: MirrorDir, path: string) => {
      for await (const [name, h] of d.entries()) {
        const p = `${path}/${name}`;
        if (h.kind === 'directory') {
          this.fs.mkdirp(p, { mode: meta.modes[p] ?? DIR_MODE });
          await walk(h, p);
        } else {
          const bytes = new Uint8Array(await (await h.getFile()).arrayBuffer());
          this.fs.writeFile(p, bytes, { mode: meta.modes[p] ?? FILE_MODE });
          files++;
        }
      }
    };
    const tree = await this.child(LEGACY_TREE);
    if (!tree) return 0;
    await walk(tree, '');
    for (const [p, target] of Object.entries(meta.links)) {
      try {
        this.fs.writeLink(p, target);
      } catch {
        // dropped
      }
    }
    return files;
  }

  private async child(name: string): Promise<MirrorDir | null> {
    try {
      return await this.dir.getDirectoryHandle(name);
    } catch (e) {
      if (isNotFound(e) || (e as { name?: string }).name === 'TypeMismatchError') return null;
      throw e;
    }
  }

  /** createWritable writes to a swap file and replaces the file on close(): the file is old or new, never torn. */
  private async writeFile(dir: MirrorDir, name: string, data: Uint8Array | string): Promise<void> {
    const w = await (await dir.getFileHandle(name, { create: true })).createWritable();
    await w.write(typeof data === 'string' ? new TextEncoder().encode(data) : data);
    await w.close();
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
