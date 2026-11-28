import {
  siAngular, siAnsible, siApachegroovy, siApachekafka, siApachemaven, siBun, siC, siClojure,
  siCmake, siCommonlisp, siCplusplus, siCrystal, siCss, siCurl, siCypress, siD, siDart, siDeno,
  siDjango, siDocker, siDotnet, siElixir, siElm, siErlang, siFastapi, siFlask, siFortran,
  siFsharp, siGit, siGithub, siGithubactions, siGitlab, siGleam, siGnubash, siGradle,
  siGrafana, siGraphql, siHashicorp, siHaskell, siHelm, siHtml5, siHtmx, siJavascript, siJest, siJson, siJulia,
  siJunit5, siJupyter, siKotlin, siKubernetes, siLaravel, siLinux, siLua, siMariadb, siMongodb,
  siMysql, siNeovim, siNextdotjs, siNginx, siNim, siNodedotjs, siNpm, siOcaml,
  siOpenapiinitiative, siOpentofu, siPerl, siPhp, siPostgresql, siPrometheus, siPytest, siPython,
  siPytorch, siR, siRabbitmq, siRacket, siReact, siRedis, siRuby, siRubyonrails, siRust, siScala,
  siSolidity, siSpring, siSqlite, siSvelte, siSwift, siTailwindcss, siTerraform, siToml, siTypescript,
  siVim, siVitest, siWebassembly, siYaml, siZig,
} from 'simple-icons';
import type { IconName } from '../icons';
import { GO_GOPHER_SVG, GO_GOPHER_VIEWBOX } from './custom/go-gopher';
import { JAVA_DUKE_SVG, JAVA_DUKE_VIEWBOX } from './custom/java-duke';

/** A Simple Icons logo: one path on a 24×24 canvas, its suggested colour and its credits. */
export interface Brand {
  title: string;
  hex: string;
  path: string;
  source: string;
  guidelines?: string;
  license?: { type?: string; url: string };
}

/**
 * Our own vendored artwork (not from Simple Icons), drawn in its own colours: never recoloured, so
 * TechColours' contrast choice does not apply. `svg` is the reviewed inner markup (paths only).
 */
export interface Art {
  title: string;
  viewBox: string;
  svg: string;
  source: string;
  /** Credit line shown on /legal/logos. */
  credit: string;
  /** The brand colour the technology's accent derives from (colour-accents design.md Decision 3); the art keeps its own. */
  hue?: string;
  licenses: readonly { type: string; url: string }[];
}

/** One recognised language or tool (tech-icons design.md Decision 2). */
export interface TechEntry {
  /** Canonical slug, e.g. 'postgresql'. */
  key: string;
  /** Display name, e.g. 'PostgreSQL'. */
  label: string;
  /** Only orders /_kit and the credits page; lookup ignores it. */
  kind: 'language' | 'tool';
  /** A Simple Icons logo, or */
  brand?: Brand;
  /** our own vendored artwork, or */
  art?: Art;
  /** a lucide glyph where no usable logo exists. */
  glyph?: IconName;
  aliases?: readonly string[];
}

/**
 * Every recognised technology. Named imports only (never `import *`): the bundle keeps exactly these
 * logos, and a logo removed from simple-icons fails the build. Adding a technology is one row;
 * registry.spec.ts checks aliases and licences.
 */
const GO_GOPHER: Art = {
  title: 'Go gopher',
  viewBox: GO_GOPHER_VIEWBOX,
  svg: GO_GOPHER_SVG,
  source: 'https://github.com/devicons/devicon/blob/v2.16.0/icons/go/go-original.svg',
  credit: 'Go gopher by Renée French, CC BY 4.0; icon from devicon (MIT)',
  hue: '00ADD8',
  licenses: [
    { type: 'CC-BY-4.0', url: 'https://go.dev/blog/gopher' },
    { type: 'MIT', url: 'https://github.com/devicons/devicon/blob/v2.16.0/LICENSE' },
  ],
};

/** Duke, not the Java coffee-cup logo (an Oracle trademark, removed from Simple Icons at Oracle's request). */
const JAVA_DUKE: Art = {
  title: 'Duke',
  viewBox: JAVA_DUKE_VIEWBOX,
  svg: JAVA_DUKE_SVG,
  source: 'https://github.com/openjdk/duke/blob/eacfa3a4ee49a5f1810238e8adb15430bf42688a/vector/Hips.svg',
  credit: 'Duke, the Java mascot, © Sun Microsystems / Oracle, open-sourced under the New BSD licence',
  hue: 'E76F00',
  licenses: [{ type: 'BSD-3-Clause', url: 'https://wiki.openjdk.org/display/duke/Main' }],
};

export const TECH: readonly TechEntry[] = [
  // Languages
  { key: 'go', label: 'Go', kind: 'language', art: GO_GOPHER, aliases: ['golang'] },
  { key: 'python', label: 'Python', kind: 'language', brand: siPython, aliases: ['py', 'python3'] },
  { key: 'javascript', label: 'JavaScript', kind: 'language', brand: siJavascript, aliases: ['js', 'ecmascript'] },
  { key: 'typescript', label: 'TypeScript', kind: 'language', brand: siTypescript, aliases: ['ts'] },
  { key: 'java', label: 'Java', kind: 'language', art: JAVA_DUKE },
  { key: 'kotlin', label: 'Kotlin', kind: 'language', brand: siKotlin, aliases: ['kt'] },
  { key: 'scala', label: 'Scala', kind: 'language', brand: siScala },
  { key: 'groovy', label: 'Groovy', kind: 'language', brand: siApachegroovy, aliases: ['apache-groovy'] },
  { key: 'clojure', label: 'Clojure', kind: 'language', brand: siClojure, aliases: ['clj'] },
  { key: 'rust', label: 'Rust', kind: 'language', brand: siRust, aliases: ['rs'] },
  { key: 'c', label: 'C', kind: 'language', brand: siC },
  { key: 'cpp', label: 'C++', kind: 'language', brand: siCplusplus, aliases: ['c++', 'cplusplus', 'c-plus-plus', 'cxx'] },
  { key: 'csharp', label: 'C#', kind: 'language', glyph: 'code', aliases: ['c#', 'c-sharp'] },
  { key: 'fsharp', label: 'F#', kind: 'language', brand: siFsharp, aliases: ['f#', 'f-sharp'] },
  { key: 'ruby', label: 'Ruby', kind: 'language', brand: siRuby, aliases: ['rb'] },
  { key: 'php', label: 'PHP', kind: 'language', brand: siPhp },
  { key: 'perl', label: 'Perl', kind: 'language', brand: siPerl },
  { key: 'swift', label: 'Swift', kind: 'language', brand: siSwift },
  { key: 'dart', label: 'Dart', kind: 'language', brand: siDart },
  { key: 'haskell', label: 'Haskell', kind: 'language', brand: siHaskell, aliases: ['hs'] },
  { key: 'ocaml', label: 'OCaml', kind: 'language', brand: siOcaml },
  { key: 'elm', label: 'Elm', kind: 'language', brand: siElm },
  { key: 'elixir', label: 'Elixir', kind: 'language', brand: siElixir },
  { key: 'erlang', label: 'Erlang', kind: 'language', brand: siErlang },
  { key: 'gleam', label: 'Gleam', kind: 'language', brand: siGleam },
  { key: 'lua', label: 'Lua', kind: 'language', brand: siLua },
  { key: 'r', label: 'R', kind: 'language', brand: siR, aliases: ['rlang'] },
  { key: 'julia', label: 'Julia', kind: 'language', brand: siJulia },
  { key: 'zig', label: 'Zig', kind: 'language', brand: siZig },
  { key: 'nim', label: 'Nim', kind: 'language', brand: siNim },
  { key: 'crystal', label: 'Crystal', kind: 'language', brand: siCrystal },
  { key: 'd', label: 'D', kind: 'language', brand: siD, aliases: ['dlang'] },
  { key: 'fortran', label: 'Fortran', kind: 'language', brand: siFortran },
  { key: 'commonlisp', label: 'Common Lisp', kind: 'language', brand: siCommonlisp, aliases: ['common-lisp'] },
  { key: 'racket', label: 'Racket', kind: 'language', brand: siRacket },
  { key: 'solidity', label: 'Solidity', kind: 'language', brand: siSolidity },
  { key: 'webassembly', label: 'WebAssembly', kind: 'language', brand: siWebassembly, aliases: ['wasm'] },
  { key: 'bash', label: 'Bash', kind: 'language', brand: siGnubash },
  { key: 'shell', label: 'Shell', kind: 'language', glyph: 'terminal', aliases: ['sh', 'posix-shell'] },
  { key: 'powershell', label: 'PowerShell', kind: 'language', glyph: 'terminal', aliases: ['pwsh'] },
  { key: 'sql', label: 'SQL', kind: 'language', glyph: 'database' },
  { key: 'html', label: 'HTML', kind: 'language', brand: siHtml5, aliases: ['html5'] },
  { key: 'css', label: 'CSS', kind: 'language', brand: siCss, aliases: ['css3'] },
  { key: 'yaml', label: 'YAML', kind: 'language', brand: siYaml, aliases: ['yml'] },
  { key: 'toml', label: 'TOML', kind: 'language', brand: siToml },
  { key: 'json', label: 'JSON', kind: 'language', brand: siJson },
  { key: 'hcl', label: 'HCL', kind: 'language', brand: siHashicorp },
  // Tools
  { key: 'docker', label: 'Docker', kind: 'tool', brand: siDocker, aliases: ['docker-compose', 'dockerfile'] },
  { key: 'kubernetes', label: 'Kubernetes', kind: 'tool', brand: siKubernetes, aliases: ['k8s'] },
  { key: 'helm', label: 'Helm', kind: 'tool', brand: siHelm },
  { key: 'terraform', label: 'Terraform', kind: 'tool', brand: siTerraform, aliases: ['tf'] },
  { key: 'opentofu', label: 'OpenTofu', kind: 'tool', brand: siOpentofu, aliases: ['tofu'] },
  { key: 'ansible', label: 'Ansible', kind: 'tool', brand: siAnsible },
  { key: 'git', label: 'Git', kind: 'tool', brand: siGit },
  { key: 'github', label: 'GitHub', kind: 'tool', brand: siGithub },
  { key: 'gitlab', label: 'GitLab', kind: 'tool', brand: siGitlab },
  { key: 'github-actions', label: 'GitHub Actions', kind: 'tool', brand: siGithubactions, aliases: ['githubactions'] },
  { key: 'postgresql', label: 'PostgreSQL', kind: 'tool', brand: siPostgresql, aliases: ['postgres', 'psql'] },
  { key: 'mysql', label: 'MySQL', kind: 'tool', brand: siMysql },
  { key: 'mariadb', label: 'MariaDB', kind: 'tool', brand: siMariadb },
  { key: 'sqlite', label: 'SQLite', kind: 'tool', brand: siSqlite, aliases: ['sqlite3'] },
  { key: 'redis', label: 'Redis', kind: 'tool', brand: siRedis },
  { key: 'mongodb', label: 'MongoDB', kind: 'tool', brand: siMongodb, aliases: ['mongo'] },
  { key: 'kafka', label: 'Kafka', kind: 'tool', brand: siApachekafka, aliases: ['apache-kafka'] },
  { key: 'rabbitmq', label: 'RabbitMQ', kind: 'tool', brand: siRabbitmq },
  { key: 'nginx', label: 'NGINX', kind: 'tool', brand: siNginx },
  { key: 'linux', label: 'Linux', kind: 'tool', brand: siLinux },
  { key: 'nodejs', label: 'Node.js', kind: 'tool', brand: siNodedotjs, aliases: ['node', 'node-js'] },
  { key: 'deno', label: 'Deno', kind: 'tool', brand: siDeno },
  { key: 'bun', label: 'Bun', kind: 'tool', brand: siBun },
  { key: 'npm', label: 'npm', kind: 'tool', brand: siNpm },
  { key: 'react', label: 'React', kind: 'tool', brand: siReact, aliases: ['reactjs', 'react-js'] },
  { key: 'angular', label: 'Angular', kind: 'tool', brand: siAngular },
  { key: 'vue', label: 'Vue', kind: 'tool', glyph: 'code', aliases: ['vuejs', 'vue-js'] },
  { key: 'svelte', label: 'Svelte', kind: 'tool', brand: siSvelte, aliases: ['sveltekit'] },
  { key: 'nextjs', label: 'Next.js', kind: 'tool', brand: siNextdotjs, aliases: ['next-js'] },
  { key: 'django', label: 'Django', kind: 'tool', brand: siDjango },
  { key: 'flask', label: 'Flask', kind: 'tool', brand: siFlask },
  { key: 'fastapi', label: 'FastAPI', kind: 'tool', brand: siFastapi },
  { key: 'spring', label: 'Spring', kind: 'tool', brand: siSpring, aliases: ['spring-boot', 'springboot'] },
  { key: 'rails', label: 'Rails', kind: 'tool', brand: siRubyonrails, aliases: ['ruby-on-rails', 'rubyonrails'] },
  { key: 'laravel', label: 'Laravel', kind: 'tool', brand: siLaravel },
  { key: 'dotnet', label: '.NET', kind: 'tool', brand: siDotnet },
  { key: 'gradle', label: 'Gradle', kind: 'tool', brand: siGradle },
  { key: 'maven', label: 'Maven', kind: 'tool', brand: siApachemaven, aliases: ['apache-maven'] },
  { key: 'cmake', label: 'CMake', kind: 'tool', brand: siCmake },
  { key: 'make', label: 'Make', kind: 'tool', glyph: 'terminal', aliases: ['gnu-make', 'makefile'] },
  { key: 'graphql', label: 'GraphQL', kind: 'tool', brand: siGraphql },
  { key: 'prometheus', label: 'Prometheus', kind: 'tool', brand: siPrometheus },
  { key: 'grafana', label: 'Grafana', kind: 'tool', brand: siGrafana },
  { key: 'pytest', label: 'pytest', kind: 'tool', brand: siPytest },
  { key: 'jest', label: 'Jest', kind: 'tool', brand: siJest },
  { key: 'vitest', label: 'Vitest', kind: 'tool', brand: siVitest },
  { key: 'junit', label: 'JUnit', kind: 'tool', brand: siJunit5, aliases: ['junit5'] },
  { key: 'cypress', label: 'Cypress', kind: 'tool', brand: siCypress },
  { key: 'jupyter', label: 'Jupyter', kind: 'tool', brand: siJupyter, aliases: ['jupyter-notebook'] },
  { key: 'pytorch', label: 'PyTorch', kind: 'tool', brand: siPytorch, aliases: ['torch'] },
  { key: 'vim', label: 'Vim', kind: 'tool', brand: siVim },
  { key: 'neovim', label: 'Neovim', kind: 'tool', brand: siNeovim, aliases: ['nvim'] },
  { key: 'tailwindcss', label: 'Tailwind CSS', kind: 'tool', brand: siTailwindcss, aliases: ['tailwind'] },
  { key: 'htmx', label: 'htmx', kind: 'tool', brand: siHtmx },
  { key: 'curl', label: 'curl', kind: 'tool', brand: siCurl },
  { key: 'openapi', label: 'OpenAPI', kind: 'tool', brand: siOpenapiinitiative, aliases: ['swagger'] },
];

/** A manifest value as displayed: its entry when recognised, else the value as written. */
export interface Tech {
  key: string;
  label: string;
  known: boolean;
  entry?: TechEntry;
}

let byName: Map<string, TechEntry> | undefined;

/** Built on first lookup, not at module load, so importing the module has no side effects. */
function lookup(): Map<string, TechEntry> {
  if (!byName) {
    byName = new Map();
    for (const e of TECH) for (const n of [e.key, ...(e.aliases ?? [])]) byName.set(n, e);
  }
  return byName;
}

/** Case-insensitive lookup by key or alias (Decision 4). Display only: never feed the result back into data. */
export function techFor(value: string): Tech {
  const lowered = value.trim().toLowerCase();
  const entry = lookup().get(lowered);
  return entry ? { key: entry.key, label: entry.label, known: true, entry } : { key: lowered, label: value.trim(), known: false };
}

/** The value a row leads with: the first language, else the first tool, else null (Decision 10). */
export function leadTech(k: { languages?: readonly string[] | null; tools?: readonly string[] | null } | null | undefined): string | null {
  return k?.languages?.[0] ?? k?.tools?.[0] ?? null;
}
