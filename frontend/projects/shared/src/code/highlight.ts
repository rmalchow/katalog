/**
 * The highlighter chunk (code-blocks design.md Decision 3). Load ONLY through `import('./highlight')`,
 * never from a barrel: highlight.js core and the grammar loaders must stay out of the initial bundle.
 */
import type { LanguageFn } from 'highlight.js';
import hljs from 'highlight.js/lib/core';
import type { GrammarName } from './grammar-names';
import { splitHighlighted } from './lines';

/** One literal import per grammar: esbuild splits only literal paths, so each is its own chunk. */
export const GRAMMARS: Record<GrammarName, () => Promise<{ default: LanguageFn }>> = {
  bash: () => import('highlight.js/lib/languages/bash'),
  c: () => import('highlight.js/lib/languages/c'),
  clojure: () => import('highlight.js/lib/languages/clojure'),
  cmake: () => import('highlight.js/lib/languages/cmake'),
  cpp: () => import('highlight.js/lib/languages/cpp'),
  crystal: () => import('highlight.js/lib/languages/crystal'),
  csharp: () => import('highlight.js/lib/languages/csharp'),
  css: () => import('highlight.js/lib/languages/css'),
  d: () => import('highlight.js/lib/languages/d'),
  dart: () => import('highlight.js/lib/languages/dart'),
  diff: () => import('highlight.js/lib/languages/diff'),
  django: () => import('highlight.js/lib/languages/django'),
  dockerfile: () => import('highlight.js/lib/languages/dockerfile'),
  elixir: () => import('highlight.js/lib/languages/elixir'),
  elm: () => import('highlight.js/lib/languages/elm'),
  erlang: () => import('highlight.js/lib/languages/erlang'),
  fortran: () => import('highlight.js/lib/languages/fortran'),
  fsharp: () => import('highlight.js/lib/languages/fsharp'),
  go: () => import('highlight.js/lib/languages/go'),
  gradle: () => import('highlight.js/lib/languages/gradle'),
  graphql: () => import('highlight.js/lib/languages/graphql'),
  groovy: () => import('highlight.js/lib/languages/groovy'),
  haskell: () => import('highlight.js/lib/languages/haskell'),
  http: () => import('highlight.js/lib/languages/http'),
  ini: () => import('highlight.js/lib/languages/ini'),
  java: () => import('highlight.js/lib/languages/java'),
  javascript: () => import('highlight.js/lib/languages/javascript'),
  json: () => import('highlight.js/lib/languages/json'),
  julia: () => import('highlight.js/lib/languages/julia'),
  kotlin: () => import('highlight.js/lib/languages/kotlin'),
  less: () => import('highlight.js/lib/languages/less'),
  lisp: () => import('highlight.js/lib/languages/lisp'),
  lua: () => import('highlight.js/lib/languages/lua'),
  makefile: () => import('highlight.js/lib/languages/makefile'),
  markdown: () => import('highlight.js/lib/languages/markdown'),
  nginx: () => import('highlight.js/lib/languages/nginx'),
  nim: () => import('highlight.js/lib/languages/nim'),
  nix: () => import('highlight.js/lib/languages/nix'),
  ocaml: () => import('highlight.js/lib/languages/ocaml'),
  perl: () => import('highlight.js/lib/languages/perl'),
  pgsql: () => import('highlight.js/lib/languages/pgsql'),
  php: () => import('highlight.js/lib/languages/php'),
  powershell: () => import('highlight.js/lib/languages/powershell'),
  properties: () => import('highlight.js/lib/languages/properties'),
  protobuf: () => import('highlight.js/lib/languages/protobuf'),
  python: () => import('highlight.js/lib/languages/python'),
  r: () => import('highlight.js/lib/languages/r'),
  ruby: () => import('highlight.js/lib/languages/ruby'),
  rust: () => import('highlight.js/lib/languages/rust'),
  scala: () => import('highlight.js/lib/languages/scala'),
  scheme: () => import('highlight.js/lib/languages/scheme'),
  scss: () => import('highlight.js/lib/languages/scss'),
  shell: () => import('highlight.js/lib/languages/shell'),
  sql: () => import('highlight.js/lib/languages/sql'),
  swift: () => import('highlight.js/lib/languages/swift'),
  typescript: () => import('highlight.js/lib/languages/typescript'),
  vim: () => import('highlight.js/lib/languages/vim'),
  wasm: () => import('highlight.js/lib/languages/wasm'),
  xml: () => import('highlight.js/lib/languages/xml'),
  yaml: () => import('highlight.js/lib/languages/yaml'),
};

/**
 * Grammars that hand most of their text to another grammar (`subLanguage`) and are plain without it:
 * a `console` line's command is bash, a Dockerfile's RUN is bash, a Django template is HTML.
 * ponytail: optional embeds (CSS/JS in HTML, code fences in Markdown) are not loaded; they stay plain.
 */
const NEEDS: Partial<Record<GrammarName, GrammarName[]>> = { shell: ['bash'], dockerfile: ['bash'], django: ['xml'] };

const registered = new Map<string, Promise<boolean>>();

/** Load and register a grammar once; a failed load is forgotten so a later call retries it. */
function register(grammar: string): Promise<boolean> {
  let p = registered.get(grammar);
  if (!p) {
    const load = Object.hasOwn(GRAMMARS, grammar) ? GRAMMARS[grammar as GrammarName] : undefined;
    p = load
      ? load().then(
          (m) => (hljs.registerLanguage(grammar, m.default), true),
          () => (registered.delete(grammar), false),
        )
      : Promise.resolve(false);
    registered.set(grammar, p);
  }
  return p;
}

/** Highlighted lines of `code` (plain text, never HTML), or null when the grammar is unknown or fails. */
export async function highlight(code: string, grammar: string): Promise<string[] | null> {
  try {
    const needs = NEEDS[grammar as GrammarName] ?? [];
    const [ok] = await Promise.all([register(grammar), ...needs.map(register)]);
    if (!ok) return null;
    return splitHighlighted(hljs.highlight(code, { language: grammar, ignoreIllegals: true }).value);
  } catch {
    return null;
  }
}
