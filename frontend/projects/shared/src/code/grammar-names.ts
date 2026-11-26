/**
 * Every highlight.js grammar the language resolution can name (code-blocks design.md Decision 2).
 * A small non-lazy module: `language.ts` maps onto these names, `highlight.ts` (lazy) has exactly one
 * loader per name, and the type keeps the two in step at compile time.
 */
export const GRAMMAR_NAMES = [
  'bash', 'c', 'clojure', 'cmake', 'cpp', 'crystal', 'csharp', 'css', 'd', 'dart', 'diff', 'django',
  'dockerfile', 'elixir', 'elm', 'erlang', 'fortran', 'fsharp', 'go', 'gradle', 'graphql', 'groovy',
  'haskell', 'http', 'ini', 'java', 'javascript', 'json', 'julia', 'kotlin', 'less', 'lisp', 'lua',
  'makefile', 'markdown', 'nginx', 'nim', 'nix', 'ocaml', 'perl', 'pgsql', 'php', 'powershell',
  'properties', 'protobuf', 'python', 'r', 'ruby', 'rust', 'scala', 'scheme', 'scss', 'shell', 'sql',
  'swift', 'typescript', 'vim', 'wasm', 'xml', 'yaml',
] as const;

export type GrammarName = (typeof GRAMMAR_NAMES)[number];
