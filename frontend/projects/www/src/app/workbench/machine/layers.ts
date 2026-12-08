import type { VmIndex } from './machine-session';

// Which image layers a machine attaches (owner report 2026-12-07: a Python kata said "python is not installed").
// Each image may name what it provides (`provides`, lowercase language and tool names, as katas declare them);
// an index without it falls back to the image's name (go → go, node → javascript/typescript/node).

type Image = VmIndex['images'][number];

const BY_NAME: Record<string, string[]> = {
  go: ['go', 'golang'],
  node: ['node', 'nodejs', 'javascript', 'typescript', 'npm'],
  python: ['python', 'python3', 'pip'],
  rust: ['rust', 'cargo'],
  java: ['java', 'javac', 'jdk', 'maven', 'mvn', 'junit'],
};

/** What an image provides, lowercase. */
export function provides(image: Image): string[] {
  const p = image.provides?.length ? image.provides : (BY_NAME[image.name] ?? [image.name]);
  return p.map((x) => x.toLowerCase());
}

/** A kata's languages and tools, normalized. */
export function needsOf(kata: { languages?: string[]; tools?: string[] }): string[] {
  return [...(kata.languages ?? []), ...(kata.tools ?? [])].map((x) => x.toLowerCase());
}

export interface LayerChoice {
  /** The layers to attach, in index order. */
  layers: Image[];
  /** Needs no image provides: unsupported in the browser. */
  unsupported: string[];
  /** Layers attached only because another names them in `requires` (kotlin → java). */
  required: Set<Image>;
}

/**
 * The layers for `needs` (and the layer names in `extra`, chosen earlier on this browser). When nothing is known
 * (no attempt yet) every layer is attached: layers are read lazily over HTTP, so an unused one costs nothing but its
 * mount, and an agent that starts a kata finds its tools.
 */
export function chooseLayers(index: VmIndex, needs: string[], extra: string[] = []): LayerChoice {
  if (!needs.length && !extra.length) return { layers: bootOrder(index, index.images.filter((i) => i.role === 'layer')), unsupported: [], required: new Set() };
  return pick(index, needs, extra);
}

function pick(index: VmIndex, needs: string[], extra: string[]): LayerChoice {
  const all = index.images.filter((i) => i.role === 'layer');
  const inDistro = new Set(index.images.filter((i) => i.role === 'distro').flatMap((i) => i.provides?.map((x) => x.toLowerCase()) ?? []));
  const chosen = new Set<Image>(all.filter((l) => extra.includes(l.name)));
  const unsupported: string[] = [];
  for (const n of new Set(needs)) {
    if (inDistro.has(n)) continue;
    const l = all.find((x) => provides(x).includes(n));
    if (l) chosen.add(l);
    else if (isLanguage(n)) unsupported.push(n);
  }
  const layers = bootOrder(index, [...chosen]);
  return { layers, unsupported, required: new Set(layers.filter((l) => !chosen.has(l))) };
}

/**
 * `layers` plus the images they name in `requires`, transitively and once each, in index order except that a required
 * image always comes before the one that requires it. Unknown names are skipped with a warning.
 */
function bootOrder(index: VmIndex, layers: Image[]): Image[] {
  const out: Image[] = [];
  const seen = new Set<Image>();
  const visit = (l: Image) => {
    if (seen.has(l)) return;
    seen.add(l);
    for (const r of l.requires ?? []) {
      const dep = index.images.find((i) => i.name === r && i.role === 'layer');
      if (dep) visit(dep);
      else console.warn(`vm index: ${l.name} requires unknown layer ${r}`);
    }
    out.push(l);
  };
  index.images.filter((i) => layers.includes(i)).forEach(visit);
  return out;
}

/**
 * Needs that only count as unsupported when they are programming languages: a tool the distro has but does not list
 * (make, curl) must not be reported as missing.
 */
const LANGUAGES = new Set(['go', 'golang', 'python', 'javascript', 'typescript', 'node', 'rust', 'java', 'kotlin', 'c', 'c++', 'cpp', 'csharp', 'c#', 'ruby', 'php', 'swift', 'scala', 'elixir', 'haskell', 'zig', 'dart', 'lua', 'perl', 'r', 'julia', 'ocaml', 'clojure', 'erlang', 'sql', 'hcl']);
function isLanguage(n: string): boolean {
  return LANGUAGES.has(n);
}

/** "Python", "TypeScript": the label for a need in a notice. */
export function needLabel(n: string): string {
  const special: Record<string, string> = { javascript: 'JavaScript', typescript: 'TypeScript', node: 'Node.js', csharp: 'C#', cpp: 'C++', php: 'PHP' };
  return special[n] ?? n.charAt(0).toUpperCase() + n.slice(1);
}

/** What a running machine lacks for `needs`: layers to add (with their size) and unsupported needs. */
export function missingFor(index: VmIndex, attached: string[], needs: string[]): ToolsNotice {
  const c = pick(index, needs, []);
  const add = c.layers.filter((l) => !attached.includes(l.name));
  return { add: add.map((l) => ({ name: l.name, size: l.size, provides: provides(l), ...(c.required.has(l) ? { required: true } : {}) })), unsupported: c.unsupported };
}

/** What the workbench tells the learner about missing tools (MachineSession.tools). */
export interface ToolsNotice {
  /** In boot order; `required` marks a layer added only for another's `requires`: counted in sizes, not named. */
  add: { name: string; size: number; provides: string[]; required?: boolean }[];
  unsupported: string[];
}

/** The layers a notice names ("Kotlin", not "Java and Kotlin"). */
export function named(add: ToolsNotice['add']): ToolsNotice['add'] {
  return add.filter((l) => !l.required);
}

const key = (uid: string, wsId: string) => `katalog-workbench:${uid}:${wsId}:layers`;

/** Layer names chosen with "Restart with … tools" for this workspace on this browser. */
export function rememberedLayers(uid: string, wsId: string): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(key(uid, wsId)) ?? '[]') as unknown;
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [];
  } catch {
    return [];
  }
}

export function rememberLayers(uid: string, wsId: string, names: string[]): void {
  localStorage.setItem(key(uid, wsId), JSON.stringify(names));
}
