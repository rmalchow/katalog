import { techFor } from '../kit/tech/registry';
import type { GrammarName } from './grammar-names';

/** What a fence word resolves to (code-blocks design.md Decision 2). */
export interface CodeLanguage {
  /** The fence word as written, null for an unlabelled fence. */
  word: string | null;
  /** Header label; '' when unlabelled. */
  label: string;
  /** Registry key for kt-tech-icon, null when the registry does not know the word. */
  tech: string | null;
  /** highlight.js grammar name, null = plain text. */
  grammar: GrammarName | null;
}

const same = <K extends GrammarName>(...keys: K[]) => Object.fromEntries(keys.map((k) => [k, k])) as Record<K, K>;

/** Registry key → highlight.js grammar. A key not listed here is shown plain. */
export const GRAMMAR_BY_TECH: Readonly<Record<string, GrammarName>> = {
  ...same('go', 'python', 'javascript', 'typescript', 'java', 'kotlin', 'scala', 'groovy', 'clojure', 'rust', 'c', 'cpp',
    'csharp', 'fsharp', 'ruby', 'php', 'perl', 'swift', 'dart', 'haskell', 'ocaml', 'elm', 'elixir', 'erlang', 'lua', 'r',
    'julia', 'nim', 'crystal', 'd', 'fortran', 'bash', 'powershell', 'sql', 'css', 'yaml', 'json', 'nginx', 'cmake',
    'gradle', 'graphql', 'vim', 'django'),
  commonlisp: 'lisp',
  racket: 'scheme',
  webassembly: 'wasm',
  shell: 'bash', // code written in sh; a session with prompts is `console`
  html: 'xml', vue: 'xml', svelte: 'xml', maven: 'xml',
  toml: 'ini',
  docker: 'dockerfile',
  kubernetes: 'yaml', helm: 'yaml', ansible: 'yaml', 'github-actions': 'yaml',
  postgresql: 'pgsql',
  mysql: 'sql', mariadb: 'sql', sqlite: 'sql',
  make: 'makefile',
  nodejs: 'javascript', react: 'javascript',
  deno: 'typescript', bun: 'typescript', angular: 'typescript',
};

/** Lower-case fence words common in Markdown that are not technologies of the registry. */
export const FENCE_ONLY: Readonly<Record<string, { label: string; grammar: GrammarName | null }>> = (() => {
  const rows: [string[], string, GrammarName | null][] = [
    [['diff', 'patch'], 'Diff', 'diff'],
    [['xml', 'svg'], 'XML', 'xml'],
    [['ini', 'cfg', 'conf'], 'INI', 'ini'],
    [['properties'], 'Properties', 'properties'],
    [['proto', 'protobuf'], 'Protocol Buffers', 'protobuf'],
    [['console', 'shell-session', 'terminal'], 'Console', 'shell'],
    [['zsh'], 'Zsh', 'bash'],
    [['markdown', 'md'], 'Markdown', 'markdown'],
    [['jsx'], 'JSX', 'javascript'],
    [['tsx'], 'TSX', 'typescript'],
    [['http'], 'HTTP', 'http'],
    [['scss'], 'SCSS', 'scss'],
    [['less'], 'Less', 'less'],
    [['nix'], 'Nix', 'nix'],
    [['text', 'txt', 'plain', 'plaintext'], 'Text', null],
  ];
  return Object.fromEntries(rows.flatMap(([words, label, grammar]) => words.map((w) => [w, { label, grammar }])));
})();

/** Resolve a fence word: registry first, then FENCE_ONLY, else the word as written, plain. */
export function codeLanguage(word: string | null): CodeLanguage {
  if (!word) return { word: null, label: '', tech: null, grammar: null };
  const t = techFor(word);
  if (t.known) return { word, label: t.label, tech: t.key, grammar: GRAMMAR_BY_TECH[t.key] ?? null };
  const f = Object.hasOwn(FENCE_ONLY, t.key) ? FENCE_ONLY[t.key] : undefined;
  if (f) return { word, label: f.label, tech: null, grammar: f.grammar };
  return { word, label: word, tech: null, grammar: null };
}

/** The fence word marked put into `<code class="language-…">`, or null for an unlabelled fence. */
export function fenceWord(code: Element): string | null {
  return /(?:^|\s)language-(\S+)/.exec(code.getAttribute('class') ?? '')?.[1] ?? null;
}

/**
 * The fence word for a file: its extension, or the whole name when it has none (`Dockerfile`, `Makefile`),
 * resolved like a fence word (kata-files design.md Decision 6); null when unknown, so the file shows plain.
 */
export function fileLanguage(path: string): string | null {
  const name = path.slice(path.lastIndexOf('/') + 1).toLowerCase();
  const dot = name.lastIndexOf('.');
  const word = dot > 0 ? name.slice(dot + 1) : name;
  const l = codeLanguage(word);
  return l.tech || l.grammar || Object.hasOwn(FENCE_ONLY, word) ? word : null;
}
