import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import {
  ATTEMPT_STATUS, Action, Avatar, Badge, Card, Confirm, CopyCommand, DangerOp, DangerZone, Dialog, Field,
  FilterBar, ICON_NAMES, Icon, Identifier, List, Menu, MenuItem, ObjectivesProgress, Page, Progress, Props, Row, SearchInput,
  Section, State, Combobox, ConnectionHint, FollowPill, type ComboOption, Status, Subnav, Time, Toasts, Toggle, Tooltip, USER_STATUS, Pager, Notice, Segmented,
  ChoiceGroup, type ChoiceOption, type ChoiceValue, Scale, Stepper, type StepperStep,
  FileTree, FileView, type RepoFile, type RepoTreeEntry, Prose, Heatmap, type HeatmapDay, StackedBars, type BarGroup, Stat, TagCloud, type Tag, type TagCategory, TECH, TECH_ACCENT_TOKENS, TECH_TOKEN_READER, TechColours, TechIcon, TechPill, TechTile, Difficulty, contrastRatio, type ThemeMode,
  ILLUSTRATION_NAMES, Illustration, KataCard, Passed, type KataCardData,
} from '@katalog/shared';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { renderMarkdown } from '@katalog/shared/markdown';

const CODE_TOKENS = ['keyword', 'string', 'number', 'comment', 'title', 'type', 'attr', 'meta', 'regexp', 'variable', 'addition', 'deletion'];

const SEMANTIC = [
  'bg', 'surface', 'surface-hover', 'surface-sunken', 'band-bg', 'border', 'border-strong', 'text', 'text-muted',
  'text-inverse', 'on-solid', 'link', 'primary', 'primary-hover', 'primary-selected', 'primary-subtle', 'danger',
  'danger-hover', 'danger-subtle', 'skeleton', 'tooltip-bg', 'tooltip-text', 'topbar-bg', 'nav-bg', 'nav-text',
  'nav-muted', 'nav-active-bg', 'ember', 'ember-hover', 'ember-subtle', 'on-ember', ...CODE_TOKENS.map((t) => `code-${t}`),
].map((n) => `--color-${n}`).concat(
  ['neutral', 'info', 'ok', 'warn', 'bad', 'beginner', 'intermediate', 'advanced'].flatMap((n) => [`--tone-${n}`, `--tone-${n}-bg`]),
  [0, 1, 2, 3, 4].map((n) => `--heat-${n}`),
  [1, 2, 3, 4, 5].map((n) => `--chart-${n}`),
  ['--la-line', '--la-soft'],
);

/** What the line of a drawing must stand out from (line-art-illustrations design.md Decision 2). */
const LINE_BACKDROPS = ['--color-surface', '--color-band-bg', '--color-surface-sunken', '--color-bg'];

const CHART_KINDS = ['started', 'submitted', 'passed', 'published', 'reviewed'].map((k) => ({ key: k, label: k }));
const DAY = 86_400_000;
const iso = (ms: number) => new Date(ms).toISOString().slice(0, 10);

/** A year of made-up activity ending today, deterministic (no Math.random). */
function demoHeat() {
  const today = Date.parse(`${iso(Date.now())}T00:00:00Z`);
  const monday = today - ((new Date(today).getUTCDay() + 6) % 7) * DAY;
  const from = monday - 52 * 7 * DAY;
  const days: HeatmapDay[] = [];
  for (let ms = from, i = 0; ms <= today; ms += DAY, i++) {
    const n = (i * 7919) % 11;
    if (n < 6) continue;
    days.push({ date: iso(ms), started: n % 2, submitted: n - 5, passed: n > 8 ? 1 : 0, published: i % 29 === 0 ? 1 : 0, reviewed: i % 17 === 0 ? 2 : 0 });
  }
  return { from: iso(from), to: iso(today), days };
}

const MARKDOWN = `## Prose sample

A paragraph with \`inline code\`, a [link](/_kit) and **bold** text.

- first item
- second item

\`\`\`go
if a != b { return a -> b }
\`\`\`
`;

const F = '```';
const fence = (lang: string, body: string) => `${F}${lang}\n${body}\n${F}\n\n`;
const LONG_URL = 'https://example.com/api/v1/search?' + Array.from({ length: 20 }, (_, i) => `param${i}=value-${i}-abcdef`).join('&');
const BIG = ['package main', '', ...Array.from({ length: 198 }, (_, i) => `fmt.Println("line ${i + 1}")`)].join('\n');
const GO = `// Run starts n workers and returns when jobs is drained.
func Run(ctx context.Context, n int, jobs <-chan Job) error

func greet(name string) string {
\t// a comment
\treturn "hello, " + name + "!" // 42
}`;

const CODE_MARKDOWN = '## Code block samples\n\n'
  + fence('go', GO)
  + fence('java', '@Service\npublic class Greeter {\n    @Override\n    public String greet(String name) { return "hello " + name; }\n}')
  + fence('yaml', 'apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: api\nspec:\n  replicas: 2\n  template:\n    spec:\n      containers:\n        - name: api\n          image: harbor.rand0m.me/public/katalog-api:latest')
  + fence('brainfuck', '++[>+<-]>.')
  + fence('', 'plain text without a language\nsecond line')
  + fence('diff', '--- a/main.go\n+++ b/main.go\n@@ -1,3 +1,3 @@\n-old line\n+new line\n unchanged')
  + fence('console', '$ go test ./...\nok  \texample.com/pool\t0.012s')
  + 'A single very long line:\n\n' + fence('console', `curl -sS -H 'Accept: application/json' '${LONG_URL}'`)
  + '200 lines:\n\n' + fence('go', BIG);

const SETUP_MARKDOWN = [
  '1. Create the cluster.', '', '   A short paragraph that keeps the reading measure.', '',
  `   ${F}console`, '   $ kind create cluster --name katalog-dev',
  '   # kind: kind load docker-image postgres:17.6-alpine --name katalog-dev && kubectl rollout status statefulset/bestand-db --timeout=120s',
  `   ${F}`, '',
  '2. Check the services.', '',
  '   | Service | Port | Notes |', '   | --- | --- | --- |',
  '   | api | 8080 | the backend, serving every request from the website and the command line client |',
  '   | mcp | 8090 | reaches data only through the api, never the database directly |', '',
  '3. Done.', '',
].join('\n');

/** Demo repository for the Files section: path → content (null = binary). */
const FILES: Record<string, string | null> = {
  'README.md': '# Worker pool\n\nImplement `Run` in **pool.go** so that every job runs exactly once.\n\n```console\n$ go test ./...\n```\n',
  'go.mod': 'module example.com/pool\n\ngo 1.25\n',
  'katalog.yaml': 'title: Worker pool\nlanguages: [go]\nobjectives:\n  - id: runs-all\n    title: Every job runs once\n',
  'pool.go': BIG,
  'internal/queue/queue.go': GO,
  'deploy/Dockerfile': 'FROM golang:1.25-alpine\nCOPY . /src\nRUN go build -C /src ./...\n',
  'docs/diagram.png': null,
};

const THEMES: ThemeMode[] = ['light', 'dark'];

/** Reads the code tokens and the sunken surface of both themes from hidden scoped probes ("" where there is no CSS, as in jsdom). */
function readCodeTokens() {
  const out = {} as Record<ThemeMode, { bg: string; tokens: Record<string, string> }>;
  for (const mode of THEMES) {
    const probe = document.createElement('div');
    probe.setAttribute('data-theme-scope', mode);
    probe.hidden = true;
    document.body.appendChild(probe);
    const style = getComputedStyle(probe);
    const get = (n: string) => style.getPropertyValue(n).trim();
    out[mode] = { bg: get('--color-surface-sunken'), tokens: Object.fromEntries(CODE_TOKENS.map((t) => [t, get(`--color-code-${t}`)])) };
    probe.remove();
  }
  return out;
}

/** Living style guide (/_kit): every kit component and state with static data; no api calls. */
@Component({
  selector: 'kt-kit-page',
  imports: [
    Action, Avatar, Badge, Card, Confirm, CopyCommand, DangerOp, DangerZone, Dialog, Field, FilterBar, Icon,
    Identifier, List, Menu, Pager, Notice, ObjectivesProgress, Page, Segmented, Progress, Props, Row, SearchInput, Section, State, Status, Subnav, Time,
    Toggle, Tooltip, Combobox, ChoiceGroup, Scale, Stepper, Heatmap, StackedBars, Stat, TagCloud, ConnectionHint, FollowPill, ReactiveFormsModule, TechIcon, TechPill, TechTile, Difficulty, Prose, FileTree, FileView, Illustration, KataCard, Passed,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './kit.html',
  styleUrl: './kit.scss',
})
export class KitPage {
  protected readonly toasts = inject(Toasts);
  protected readonly colors = SEMANTIC;
  protected readonly icons = ICON_NAMES;
  protected readonly attemptStatuses = Object.keys(ATTEMPT_STATUS);
  protected readonly userStatuses = Object.keys(USER_STATUS);
  protected readonly attemptMap = ATTEMPT_STATUS;
  protected readonly userMap = USER_STATUS;
  protected readonly dialogOpen = signal(false);
  /** kt-kata-card (landing-story): a known language, a tool only, and neither. */
  protected readonly kataCards: KataCardData[] = [
    {
      owner: 'katalog', name: 'go-worker-pool', title: 'Worker pool with channels', languages: ['go'], topics: ['concurrency'],
      summary: 'Process a batch of jobs with a fixed number of goroutines, keep every result, and stop cleanly when the context is cancelled.',
      difficulty: 'intermediate', estimatedMinutes: 60, latestVersion: { version: '1.0.0' },
    },
    {
      owner: 'smoke', name: 'three-copies', title: 'Three Copies of Rohrpost', tools: ['terraform'], topics: ['modules'],
      summary: 'Three environments, three copy-pasted stacks. Turn them into one module without destroying anything.',
      difficulty: 'advanced', estimatedMinutes: 75, latestVersion: { version: '1.0.0' },
    },
    { owner: 'alice', name: 'notes', title: 'Notes without a language', summary: 'No languages or tools: a neutral edge and the kata glyph.', difficulty: 'beginner' },
  ];
  protected readonly q = signal('');
  protected readonly notPassed = signal(false);
  protected readonly segments: { value: string | null; label: string }[] = [{ value: null, label: 'All' }, { value: 'open', label: 'Open' }, { value: 'completed', label: 'Completed' }];
  protected readonly segment = signal<string | null>('open');
  protected readonly steps: StepperStep[] = [
    { label: 'Goroutines', done: true, required: true },
    { label: 'Practise', done: true },
    { label: 'What prints?', required: true },
    { label: 'A rather long question label that wraps onto a second line' },
    { label: 'Review', unnumbered: true },
  ];
  protected readonly step = signal(2);
  protected readonly choiceOptions: ChoiceOption[] = [
    { value: 'chan', label: 'Channels' }, { value: 'ctx', label: 'context.Context' }, { value: 'wg', label: 'sync.WaitGroup' },
  ];
  protected readonly single = signal<ChoiceValue>('chan');
  protected readonly singleOther = signal<ChoiceValue>({ other: 'errgroup' });
  protected readonly several = signal<ChoiceValue>(['chan', 'wg']);
  protected readonly scale = signal<number | null>(null);
  protected readonly html = renderMarkdown(MARKDOWN);
  protected readonly codeHtml = renderMarkdown(CODE_MARKDOWN);
  protected readonly setupHtml = renderMarkdown(SETUP_MARKDOWN);
  protected readonly goHtml = renderMarkdown(fence('go', GO));
  protected readonly codeRows = (() => {
    const t = readCodeTokens();
    return CODE_TOKENS.map((name) => ({
      name,
      themes: THEMES.map((mode) => {
        const value = t[mode].tokens[name];
        let ratio: number | null = null;
        try { ratio = value && t[mode].bg ? contrastRatio(value, t[mode].bg) : null; } catch { /* unparsable value: show – */ }
        return { mode, value, ratio };
      }),
    }));
  })();
  protected readonly now = new Date().toISOString();
  protected readonly past = new Date(Date.now() - 3 * 3600_000).toISOString();
  protected readonly subnav = [
    { label: 'Tokens', link: '/_kit' },
    { label: 'Buttons', link: '/_kit' },
    { label: 'Technology icons', link: '/_kit' },
    { label: 'Code blocks', link: '/_kit' },
  ];
  protected readonly props = [
    { label: 'Language', value: 'Go' },
    { label: 'Id', value: '3f9c0a1e-77b2', mono: true, copy: true },
    { label: 'Level', value: 'Intermediate' },
  ];
  protected readonly menuItems: MenuItem[] = [
    { label: 'Edit', icon: 'edit', run: () => this.toasts.info('Edit') },
    { label: 'Locked', icon: 'lock', disabledReason: 'You need a role for this' },
    { label: 'Delete', icon: 'delete', tone: 'danger', run: () => this.toasts.error('Deleted') },
  ];
  /** The many-pages pager demo: page 99 → 100 shows the widths stay put. */
  protected readonly demoPage = signal(99);
  protected readonly rows = [
    { name: 'go-worker-pool', lang: 'Go', status: 'passed' },
    { name: 'rust-lifetimes', lang: 'Rust', status: 'submitted' },
    { name: 'ts-generics', lang: 'TypeScript', status: 'needs_corrections' },
  ];
  protected readonly err = new Error('Something went wrong');
  protected readonly chartKinds = CHART_KINDS;
  protected readonly heat = demoHeat();
  protected readonly weeks: BarGroup[] = Array.from({ length: 12 }, (_, i) => ({
    label: `W${37 + i}`,
    values: { started: i % 3, submitted: (i * 5) % 7, passed: i % 2, published: i === 9 ? 2 : 0, reviewed: i % 4 === 0 ? 1 : 0 },
  }));
  protected readonly cloudCategories: TagCategory[] = [
    { key: 'language', label: 'Languages and tools', kind: 'language' },
    { key: 'topic', label: 'Topics', kind: 'topic' },
    { key: 'difficulty', label: 'Difficulty', kind: 'difficulty' },
  ];
  protected readonly cloudTags: Tag[] = [
    ...([['go', 'Go', 12], ['typescript', 'TypeScript', 4], ['rust', 'Rust', 1], ['python', 'Python', 2]] as const).map(
      ([tech, label, count]): Tag => ({ category: 'language', tech, label, count, link: '/_kit', query: { language: tech } }),
    ),
    { category: 'language', kind: 'tool', tech: 'docker', label: 'Docker', count: 3, link: '/_kit', query: { tool: 'docker' } },
    ...([['concurrency', 9], ['channels', 6], ['generics', 2], ['testing', 5], ['context', 1]] as const).map(
      ([label, count]): Tag => ({ category: 'topic', prefix: '#', label, count, link: '/_kit', query: { topic: label } }),
    ),
    { category: 'difficulty', label: 'Beginner', count: 6 },
    { category: 'difficulty', label: 'Intermediate', count: 10 },
    { category: 'difficulty', label: 'Advanced', count: 3 },
  ];
  private readonly router = inject(Router);
  private readonly fileParam = toSignal(inject(ActivatedRoute).queryParamMap, { requireSync: true });
  protected readonly fileEntries: RepoTreeEntry[] = Object.entries(FILES).map(([path, c]) => ({ path, size: c === null ? 48211 : c.length, kind: 'file' }));
  protected readonly filePath = computed(() => this.fileParam().get('file') ?? 'README.md');
  protected readonly fileLink = (path: string) => this.router.createUrlTree(['/_kit'], { queryParams: { file: path } });
  protected readonly file = computed((): RepoFile | null => {
    const path = this.filePath();
    if (!(path in FILES)) return null;
    const content = FILES[path];
    return { path, ref: 'v1.0.0', commit: '3f1c', size: content === null ? 48211 : content.length, kind: 'file', ...(content === null ? { binary: true } : { content }) };
  });
  protected readonly tooLargeFile: RepoFile = { path: 'testdata/corpus.json', ref: 'main', commit: '3f1c', size: 3_400_000, kind: 'file', tooLarge: true };
  protected readonly cloneCommand = 'git clone https://www.katalog.acmealias.org/git/alice/go-worker-pool.git';
  protected readonly sizes = ['2xl', 'xl', 'l', 'm', 's', 'xs'];

  protected readonly langs: ComboOption[] = [
    { value: 'go', count: 3 }, { value: 'python', count: 1 }, { value: 'rust', count: 1 }, { value: 'typescript', count: 2 },
  ];
  protected readonly byLang = (t: string) => this.langs.filter((o) => o.value.includes(t.trim().toLowerCase()));
  protected readonly slowLang = (t: string) => new Promise<ComboOption[]>((r) => setTimeout(() => r(this.byLang(t)), 1500));
  protected readonly failLang = () => Promise.reject(new Error('unavailable'));
  protected readonly presets: ComboOption[] = [15, 30, 60, 120].map((n) => ({ value: String(n), label: `≤ ${n} min` }));
  protected readonly byPreset = (t: string) => this.presets.filter((o) => o.value.startsWith(t.trim()));
  protected readonly whole = (t: string) => (/^\d+$/.test(t.trim()) ? String(Number(t)) : null);
  protected readonly filledLang = new FormControl('typescript');
  protected readonly filledTopic = new FormControl('build-configuration');
  protected readonly atMost = (v: string) => `≤ ${v} min`;

  protected readonly tech = TECH;
  protected readonly modes: ThemeMode[] = ['light', 'dark'];
  private readonly techColours = inject(TechColours);
  private readonly readTokens = inject(TECH_TOKEN_READER);
  /** Computed live from the running tokens, not from design.md: chosen colour (null = currentColor) and worst ratio per theme. */
  protected readonly techRows = TECH.map((e) => ({
    e,
    source: e.brand ? `Simple Icons: ${e.brand.title}` : e.art ? `vendored: ${e.art.title}` : `glyph: ${e.glyph}`,
    licence: e.brand
      ? (e.brand.license?.type ?? e.brand.license?.url ?? 'none recorded')
      : e.art
        ? e.art.licenses.map((l) => l.type).join(' + ')
        : 'ISC (lucide)',
    themes: this.modes.map((mode) => {
      const colour = this.techColours.colour(e, mode);
      // The brand hex's worst ratio, also when it lost to currentColor (design.md Decision 2's "text (2.0)").
      const hex = e.brand ? `#${e.brand.hex}` : null;
      const worst = hex ? Math.min(...this.readTokens(mode).map((bg) => contrastRatio(hex, bg))) : null;
      return { mode, colour, worst };
    }),
  }));
  /** The contrast probe for technology accents (colour-accents design.md Decision 6), from the running tokens. */
  protected readonly accentRows = TECH.map((e) => ({
    key: e.key,
    themes: this.modes.map((mode) => {
      const a = this.techColours.accent(e, mode);
      const muted = this.readTokens(mode, TECH_ACCENT_TOKENS)[2];
      return { mode, a, inkTint: a ? contrastRatio(a.ink, a.tint).toFixed(2) : '', mutedTint: a ? contrastRatio(muted, a.tint).toFixed(2) : '' };
    }),
  }));
  protected readonly illustrations = ILLUSTRATION_NAMES;
  /** Line ratios per theme from the running tokens: the line on each backdrop (≥ 3), and the soft line on the surface. */
  protected readonly lineRows = this.modes.map((mode) => {
    const [line, soft, ...bgs] = this.readTokens(mode, ['--la-line', '--la-soft', ...LINE_BACKDROPS]);
    return {
      mode,
      ratios: LINE_BACKDROPS.map((name, i) => ({ name, ratio: contrastRatio(line, bgs[i]) })),
      soft: contrastRatio(soft, bgs[0]),
    };
  });
}
