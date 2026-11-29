// JSON shapes of the api, field names exactly as the Go JSON tags (backend/internal/**).
// Timestamps are RFC 3339 strings. List endpoints wrap their arrays in an object
// ({"katas": [...]}, {"tokens": [...]}, ...); the *List types below name those wrappers.

/** GET /api/v1/instance (instance/instance.go). */
export interface Instance {
  name: string;
  passwordAuth: boolean;
  selfSignup: boolean;
  legal: { imprint: string; privacy: string };
  cliInstall: string;
  /** null without a published CLI build. */
  cliVersion: string | null;
  installScript: string | null;
  /** admin is always `<public>/admin` (admin-path); the apps link to the local path `/admin`. */
  urls: { public: string; admin: string };
  /** Public aggregate (landing-story): `learners` null below the api's threshold; absent from an older api. */
  stats?: { learners: number | null };
  /** What the instance is configured to do with a language model (ai-provider Decision 18); absent from an older api. */
  ai?: InstanceAi;
}

/** The `ai` block of GET /api/v1/instance (ai-provider design.md Decision 18). */
export interface InstanceAi {
  reviews: 'off' | 'on_request' | 'on_submit';
  kataChecks: 'on' | 'off';
  /** Display name ("OpenRouter"); null when off. */
  provider: string | null;
  /** First model per task, null per task when that task is off; null altogether when off. */
  models: { review: string | null; kataCheck: string | null } | null;
  dataPolicy: AiDataPolicy | null;
  /** The model runs on the instance's own infrastructure. */
  local: boolean;
}

/** Item of GET /api/v1/auth/providers → {providers: Provider[]}. */
export interface Provider {
  id: string;
  name: string;
}

export type Role = 'user' | 'admin';
export type Visibility = 'public' | 'signed_in' | 'private';

export interface Identity {
  id: string;
  provider: string;
  email: string;
  createdAt: string;
}

/** GET/PATCH /api/v1/me (identity/me.go). */
export interface Me {
  id: string;
  handle: string;
  displayName: string;
  /** One line of plain text, at most 80 characters; "" when none. */
  tagline: string;
  email: string | null;
  emailVerified: boolean;
  role: Role;
  hasPassword: boolean;
  identities: Identity[];
  /** null = the instance default applies. */
  profileVisibility: Visibility | null;
  profileVisibilityDefault: Visibility;
  /** Whether others see the activity heatmap on the profile (profile-activity). */
  showActivity: boolean;
  createdAt: string;
}

/** GET /api/v1/users/{handle} (profiles/profiles.go). */
export interface Profile {
  handle: string;
  displayName: string;
  /** "" when none. */
  tagline: string;
  createdAt: string;
  /** Over the user's published, non-private katas; the same for every requester (profile-hub Decision 6). */
  stats?: ProfileStats;
}

export interface ProfileStats {
  katas: number;
  stars: number;
  attemptsStarted: number;
}

/** Item of GET /api/v1/me/tokens → {tokens}; POST answers one with `token` set (shown once). */
export interface Token {
  id: string;
  name: string;
  scopes: string[];
  createdAt: string;
  expiresAt: string;
  lastUsedAt: string | null;
  token?: string;
}

/** Item of GET /api/v1/me/applications → {applications}. */
export interface Application {
  id: string;
  clientId: string;
  clientName: string;
  clientKind: string;
  scopes: string[];
  resource: string | null;
  createdAt: string;
  lastUsedAt: string;
}

export interface KataMeta {
  title: string;
  summary: string;
  license: string;
  languages: string[];
  tools: string[];
  topics: string[];
  difficulty: string;
  estimatedMinutes: number;
}

export interface LatestRef {
  version: string;
  commit: string;
  publishedAt: string;
}

/**
 * Item of GET /api/v1/katas?owner= → {katas} and of search results (katas/views.go Summary).
 * A kata without a published version has no metadata fields and latestVersion null.
 */
export interface KataSummary extends Partial<KataMeta> {
  id: string;
  owner: string;
  name: string;
  draft: boolean;
  /** `private`: visible only to those who may write it (a draft, or a published kata made private). */
  visibility?: 'signed_in' | 'private';
  latestVersion: LatestRef | null;
  /** Number of users who starred the kata (kata-stars). */
  stars?: number;
  /** Attempt counts of the listing (kata-lists); `openReviewRequests` only where the api sends it. */
  stats?: KataStats;
}

export interface Author {
  name: string;
  email?: string;
  url?: string;
}

export interface Objective {
  id: string;
  title: string;
  description?: string;
  /** Only in version content (signed in). */
  checks?: string[];
}

export interface KataDetailMeta {
  authors: Author[];
  prerequisites: string[];
  objectives: Objective[];
  suggestedPersona?: string;
}

/** GET /api/v1/katas/{owner}/{name}; detail fields absent without a published version. */
export interface Kata extends KataSummary, Partial<KataDetailMeta> {
  cloneUrl: string;
  createdAt: string;
  /** Eight-character stable id and its link, `<public URL>/k/<shortId>`. */
  shortId: string;
  shortUrl: string;
  /** The signed-in user starred the kata; omitted when false or signed out. */
  starred?: boolean;
  /**
   * The instance's automated kata check reviewed the latest version (kata-checks Decision 11): its newest
   * finished check is ok, warnings, or a cleared flag. Neutral: no outcome, no findings. Absent from an older api.
   */
  checked?: boolean;
}

export type KataCheckTrigger = 'publish' | 'dry_run' | 'recheck' | 'deferred';
export type KataCheckJobState = 'queued' | 'running' | 'done' | 'failed';
export type KataCheckOutcome = 'ok' | 'advice' | 'flagged';
export type KataCheckSeverity = 'flag' | 'advice' | 'info';
/** Why a `pending_check` version waits (kata-checks Decision 11); computed per read. */
export type KataCheckWaitReason = 'checking' | 'budget_exhausted' | 'provider_unavailable' | 'check_failed' | 'checks_off';
export type KataVersionStateName = 'pending_check' | 'published' | 'held';
/**
 * Why a check of outcome `flagged` holds its version (kata-check-quality-gate): `safety` for a safety flag,
 * `quality` when only quality flags were found (the kata cannot be achieved as written).
 */
export type KataCheckHoldReason = 'safety' | 'quality';
/** How the hold reason is shown to authors and admins. */
export const HOLD_REASON: Record<KataCheckHoldReason, string> = {
  safety: 'Safety concerns',
  quality: 'Does not meet our quality criteria',
};
export type KataCheckCounts = { flag: number; advice: number; info: number };

/** Human names of the finding categories (katacheck.Categories), for the findings tables. */
export const FINDING_CATEGORY: Record<string, string> = {
  checkability: 'Checkability',
  coherence: 'Coherence',
  plausibility: 'Plausibility',
  licence: 'Licence',
  safety: 'Safety',
};

/** A finding category's human name; an unknown one as it came. */
export function categoryLabel(category: string): string {
  return FINDING_CATEGORY[category] ?? category;
}

/** Another check of the same result (held-acknowledge Decision 4): a reuse names its original, an original its reuses. */
export interface KataCheckRef {
  id: string;
  trigger: KataCheckTrigger;
  /** null for a check of `main`. */
  version: string | null;
  commit: string;
  createdAt: string;
}

const REF_TRIGGER: Record<KataCheckTrigger, string> = { dry_run: 'dry run', publish: 'publish check', recheck: 're-check', deferred: 'deferred check' };
const hhmm = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false });

/** "also used for publishing v1.0.0" for an original whose result versions reused, else ''. */
export function usedForText(refs: readonly KataCheckRef[] | null | undefined): string {
  const tags = (refs ?? []).map((r) => r.version).filter((v): v is string => !!v);
  return tags.length ? `also used for publishing ${tags.join(', ')}` : '';
}

/**
 * "v1.0.0 published from commit 02e5d46 — no changes since the dry run of 22:19; result reused (flagged)": the note
 * on a version whose check reused `original`'s result.
 */
export function reuseNote(version: string | null, commit: string, original: KataCheckRef, outcome: KataCheckOutcome | null): string {
  const what = version ? `${version} published` : 'main';
  const of = REF_TRIGGER[original.trigger] ?? 'check';
  const since = original.version ? `the ${of} of ${original.version} at ${hhmm(original.createdAt)}` : `the ${of} of ${hhmm(original.createdAt)}`;
  return `${what} from commit ${commit.slice(0, 7)} — no changes since ${since}; result reused${outcome ? ` (${outcome})` : ''}`;
}

/** A finding of a kata check: from the deterministic pre-checks or from the model (kata-checks Decisions 4, 6). */
export interface KataCheckFinding {
  source: 'precheck' | 'model';
  /** Pre-check rule or model `kind` (`hidden_html_comment`, `reviewer_steering`); null when the model gave none. */
  rule: string | null;
  category: string;
  severity: KataCheckSeverity;
  path: string | null;
  line: number | null;
  /** An objective check reference (`clean-cancellation#2`). */
  ref: string | null;
  /** Model-written: rendered only through renderReviewMarkdown. */
  message: string;
  /** What to change; a string for `advice` and `flag`, null or a string for `info`. Model-written. */
  recommendation: string | null;
}

/** A version's current state as CheckView and the admin detail carry it (Decision 7). */
export interface KataVersionState {
  state: KataVersionStateName;
  waitReason: KataCheckWaitReason | null;
  unchecked: boolean;
  publishedAt: string | null;
  /** `by.handle` null for a deleted account. */
  released: { at: string; by: { handle: string | null } | null; note: string | null } | null;
}

/**
 * A low-confidence answer re-run once with the task's escalation model (review-escalation Decision 7):
 * `fromModel` is the configured model of the first answer, `model` the escalation model as configured.
 */
export interface AiEscalation {
  fromModel: string;
  fromConfidence: 'low' | 'medium' | 'high';
  model: string;
}

/** CheckView: one kata check on every endpoint (kata-checks design.md Decision 7). */
export interface KataCheck {
  id: string;
  kata: { id: string; owner: string; name: string };
  target: { type: 'version' | 'main'; version: string | null; commit: string };
  /** null for a check of `main`. */
  versionState: KataVersionState | null;
  trigger: KataCheckTrigger;
  /** null for `publish` and `deferred`; `handle` null for a deleted account. */
  requestedBy: { handle: string | null } | null;
  state: KataCheckJobState;
  /** Queued and waiting for the monthly AI budget. */
  budgetWait: boolean;
  outcome: KataCheckOutcome | null;
  /** Set for outcome `flagged`; absent from an older api. */
  holdReason?: KataCheckHoldReason | null;
  counts: KataCheckCounts | null;
  confidence: 'low' | 'medium' | 'high' | null;
  /** null until `done` and when not escalated; absent from an older api (review-escalation). */
  escalation?: AiEscalation | null;
  summary: string | null;
  findings: KataCheckFinding[];
  model: string | null;
  modelLabel: string | null;
  promptVersion: string;
  input: { omitted: string[]; skipped: { path: string; reason: string }[] } | null;
  /** Id of the check whose result this one reuses (same commit). */
  reusedFrom: string | null;
  /** The check whose result this one reuses, null when it made its own call; absent from an older api. */
  original?: KataCheckRef | null;
  /** The checks (versions) that reused this one's result, oldest first; absent from an older api. */
  usedFor?: KataCheckRef[];
  error: { code: string; message: string } | null;
  createdAt: string;
  finishedAt: string | null;
}

/** Dry runs per author in a rolling 24 hours; null for an admin reading someone else's kata. */
export interface KataCheckQuota {
  perDay: number;
  usedToday: number;
}

/** POST /api/v1/katas/{owner}/{name}/checks and GET …/checks/{id} (Decision 7). */
export interface KataCheckState {
  check: KataCheck;
  kataChecks: 'on' | 'off';
  disclosure: string | null;
  quota: KataCheckQuota | null;
}

/** GET /api/v1/katas/{owner}/{name}/checks?version=&offset=&limit= (Decision 7). */
export interface KataCheckList {
  checks: KataCheck[];
  total: number;
  nextOffset: number | null;
  kataChecks: 'on' | 'off';
  disclosure: string | null;
  quota: KataCheckQuota | null;
}

export type AdminAiItemKind = 'kata_check' | 'review';
export type AdminAiItemStatus = 'pending' | 'held' | 'acknowledged' | 'ok' | 'advice' | 'flagged' | 'failed' | 'needs_work' | 'passed';

/** An admin's acknowledgement of a held version (held-acknowledge Decision 1); `by.handle` null for a deleted account. */
export interface KataVersionAcknowledgement {
  at: string;
  by: { handle: string | null } | null;
  note: string | null;
}

/** Item of GET /api/v1/admin/ai/submissions (Decisions 7, 22): a kata check or a platform review job. */
export interface AdminAiItem {
  kind: AdminAiItemKind;
  /** The kata_checks id, or the ai_jobs id of a review. */
  id: string;
  subject: {
    kata: { id: string; owner: string; name: string } | null;
    version: string | null;
    commit: string | null;
    attempt: { id: string; name: string } | null;
    submission: { id: string; number: number } | null;
    learner: string | null;
  };
  status: AdminAiItemStatus;
  flagged: boolean;
  trigger: string | null;
  /** Kata check: severity counts; review: objectives met of total. */
  counts: Partial<KataCheckCounts> & { met?: number; total?: number } | null;
  waitReason: KataCheckWaitReason | null;
  /** A kata check of outcome `flagged`: why it holds its version; absent from an older api. */
  holdReason?: KataCheckHoldReason | null;
  /** Set while the held version is acknowledged (status `acknowledged`). */
  acknowledged?: KataVersionAcknowledgement | null;
  /** Kata check: the versions that reused its result. */
  usedFor?: KataCheckRef[];
  createdAt: string;
  finishedAt: string | null;
}

/** GET /api/v1/admin/ai/submissions/{kind}/{id}. */
export interface AdminAiItemDetail extends AdminAiItem {
  check?: KataCheck | null;
  review?: Review | null;
  versionState?: KataVersionState | null;
}

/** GET /api/v1/admin/ai/submissions → items, total, nextOffset. */
export interface AdminAiItemList {
  items: AdminAiItem[];
  total: number;
  nextOffset: number | null;
}

/** GET /api/v1/admin/ai/overview (Decision 22). */
export interface AdminAiOverview {
  checksWaiting: { total: number; items: AdminAiItem[] };
  spend: {
    todayUsd: number;
    monthUsd: number;
    month: string;
    capUsd: number | null;
    percent: number | null;
    warnPercent: number;
    warning: boolean;
    exhausted: boolean;
    /** ai-usage-limits Decision 9: the daily cap and today's state against it; null/false without a daily cap. */
    dailyCapUsd: number | null;
    dailyPercent?: number | null;
    dailyWarning?: boolean;
    dailyExhausted?: boolean;
  };
  flagged: AdminAiItem[];
  status: { state: 'off' | 'ready' | 'not_ready'; problems: AiProblem[]; breaker: { state: 'closed' | 'open'; openUntil: string | null } };
}

/** 202 of POST /api/v1/admin/katas/{owner}/{name}/recheck (drop-bulk-recheck Decision 2). */
export interface AdminRecheckResult {
  /** False when the kata's latest version already has a queued or running check. */
  queued: boolean;
}

/** Answer of PUT/DELETE /api/v1/katas/{owner}/{name}/star. */
export interface StarState {
  stars: number;
  starred: boolean;
}

export interface KataStats {
  attemptsStarted: number;
  attemptsPassed: number;
  /** Waiting requests for a human review (review-requests); 0 for a draft. */
  openReviewRequests?: number;
}

/** Item of GET /api/v1/katas/{owner}/{name}/versions → {versions}. */
export interface KataVersionItem {
  version: string;
  commit: string;
  /** null while the version is not published (kata-checks Decision 7). */
  publishedAt: string | null;
  title: string;
  /** Absent from an older api: published. Others than writers and admins only receive published versions. */
  state?: KataVersionStateName;
  /** Published without a check. */
  unchecked?: boolean;
  /** Writers and admins: the version's newest check; null without one. */
  check?: {
    id: string;
    state: KataCheckJobState;
    outcome: KataCheckOutcome | null;
    holdReason?: KataCheckHoldReason | null;
    counts: KataCheckCounts | null;
    waitReason: KataCheckWaitReason | null;
  } | null;
}

/** GET /api/v1/katas/{owner}/{name}/versions/{version|latest}. */
export interface KataVersion extends KataMeta, KataDetailMeta {
  version: string;
  commit: string;
  publishedAt: string;
  instructions: { learner: string; teacher?: string };
  /** The version's quizzes (questionnaires-in-git); absent from an older api. */
  quizzes?: KataQuiz[];
}

export interface SearchResult {
  kata: KataSummary;
  score: number;
  matchedBy: 'filters' | 'fulltext' | 'semantic' | 'both';
  ranks?: { fulltext?: number; semantic?: number };
}

/** GET /api/v1/search/katas. */
export interface SearchResponse {
  results: SearchResult[];
  semantic: 'used' | 'off' | 'unavailable';
  total: number;
  nextOffset: number | null;
}

export type SearchSort = 'newest' | 'title' | 'popular' | 'stars';

/** GET /api/v1/katas: `total` and `nextOffset` only when `offset` was sent (kata-list-filters Decision 4). */
export interface KataListPage {
  katas: KataSummary[];
  total?: number;
  nextOffset?: number | null;
}

/** `sort` of GET /api/v1/attempts; `status` takes an `AttemptStatus`. */
export type AttemptSort = 'activity' | 'started' | 'title';

/** Item of GET /api/v1/search/katas/facets → {values: FacetValue[]}. */
export interface FacetValue {
  value: string;
  count: number;
}

export interface FacetsResponse {
  values: FacetValue[];
}

/** GET /api/v1/search?q=&limit=: the top-bar quick search (global-search). */
export interface QuickSearch {
  katas: KataSummary[];
  users: { handle: string; displayName: string }[];
}

export type AttemptStatus = 'in_progress' | 'submitted' | 'needs_corrections' | 'passed';
export type ReviewerKind = 'ai' | 'human' | 'server_ai';
export type Verdict = 'passed' | 'needs_work';
export type Trust = 'self_reported' | 'reviewer' | 'trusted';

/** Item of GET /api/v1/attempts → {attempts} (attempts/views.go Item). */
export interface Attempt {
  id: string;
  learner: string;
  /** languages/tools: the attempted version's; optional because an api older than tech-icons omits them. */
  kata: {
    owner: string;
    name: string;
    title: string;
    available?: boolean;
    languages?: string[];
    tools?: string[];
    humanReviewers?: boolean;
    /** From the attempted version's manifest (kata-lists). */
    summary?: string;
    topics?: string[];
    difficulty?: string;
    estimatedMinutes?: number;
  };
  version: string;
  name: string;
  branch: string;
  cloneUrl: string;
  status: AttemptStatus;
  progress: { met: number; total: number };
  startedAt: string;
  lastActivityAt: string;
  passedAt: string | null;
  /** How the pass was earned (platform-reviews Decision 14): null unless passed; absent from an older api. */
  passedTrust?: Trust | null;
  submissionCount: number;
  /** Set while the learner has abandoned (hidden) the attempt (attempt-abandon); absent from an older api. */
  abandonedAt?: string | null;
  /**
   * The workspace the attempt is worked in, `<owner>/<name>`, and its id (page-breadcrumbs); null without
   * one and for every viewer but the learner, absent from an older api.
   */
  workspace?: string | null;
  workspaceId?: string | null;
}

/** GET /api/v1/katas/{owner}/{name}/attempts. */
export interface KataAttempts {
  started: number;
  passed: number;
  attempts: Attempt[];
}

export interface ObjectiveResult {
  id: string;
  met: boolean;
  comment?: string;
}

export interface Review {
  id: string;
  submissionId: string;
  reviewerKind: ReviewerKind;
  reviewer: string;
  trust: Trust;
  verdict: Verdict;
  met: number;
  total: number;
  objectives: ObjectiveResult[];
  summary: string;
  createdAt: string;
  deciding?: boolean;
  /** Platform review details (`server_ai` only; null for `ai` and `human`): platform-reviews Decision 12. */
  details?: ReviewDetails | null;
}

/** One citation of a check; `valid` is false when the server rejected it (file not sent, lines past the end). */
export interface ReviewEvidence {
  path: string;
  lines: string;
  valid: boolean;
}

export interface ReviewCheck {
  index: number;
  /** `<objective id>#<index>`. */
  ref: string;
  /** The check text from the manifest. */
  text: string;
  /** Counted by the server: claimed and with valid evidence. */
  satisfied: boolean;
  /** The model's own answer. */
  claimed: boolean;
  reasoning: string;
  evidence: ReviewEvidence[];
}

export interface ReviewDetailObjective {
  id: string;
  met: boolean;
  comment: string;
  checks: ReviewCheck[];
}

export type ReviewPriority = 'high' | 'medium' | 'low';

export interface ReviewRecommendation {
  objective: string;
  priority: ReviewPriority;
  hint: string;
  path: string | null;
  lines: string | null;
}

/**
 * `source` model: `possible_prompt_injection`, `cannot_judge`; server: `evidence_rejected`,
 * `input_truncated`, `invisible_text_removed`. Unknown kinds are shown by their note.
 */
export interface ReviewFlag {
  kind: string;
  source: 'model' | 'server';
  path?: string | null;
  lines?: string | null;
  note: string;
}

export interface ReviewInputFile {
  path: string;
  status: 'added' | 'modified' | 'unchanged' | (string & {});
  sent: 'full' | 'omitted' | 'skipped' | (string & {});
  reason?: string;
}

export interface ReviewDetails {
  version: number;
  promptVersion: string;
  jobId: string;
  model: string;
  provider: string;
  local: boolean;
  /** "<model> via <provider>", or "<model> on this instance". */
  modelLabel: string;
  confidence: 'high' | 'medium' | 'low';
  /** Set when the stored answer is the escalation model's; null or absent otherwise (review-escalation). */
  escalation?: AiEscalation | null;
  /** The injection notice alone (the review's summary carries it as a prefix too); null without one. */
  notice: string | null;
  /** All objectives in manifest order, each with all its checks. */
  objectives: ReviewDetailObjective[];
  /** Ordered high, medium, low. */
  recommendations: ReviewRecommendation[];
  flags: ReviewFlag[];
  input: {
    digest: string;
    versionCommit: string;
    submissionCommit: string;
    tokens: number;
    maxTokens: number;
    files: ReviewInputFile[];
    /** `commits`: the submission's commit list was sent (questionnaires-in-git Decision 12). */
    parts: { diff: boolean; learnerInstructions: boolean; teacherInstructions: boolean; previousReview: boolean; commits: boolean };
    invisible: { path: string; rune: string; count: number; lines: number[] }[];
  };
}

export type AiReviewJobState = 'queued' | 'running' | 'done' | 'failed';

/** `error` of a failed platform review job (Decision 15). */
export interface AiReviewError {
  code: string;
  message: string;
}

/** `aiReview` of a submission in the attempt detail: its most recent platform review job. */
export interface AiReviewState {
  state: AiReviewJobState;
  jobId: string;
  error: AiReviewError | null;
  /** When the job was queued and started (review-on-submit Decision 6); absent from an older api. */
  createdAt?: string;
  startedAt?: string | null;
}

/**
 * Why no platform review is coming for a submission or none may be requested (review-on-submit Decision 3):
 * the refusal codes of POST …/ai-review, plus `on_request` and `not_queued`.
 */
export interface AiReviewReason {
  code:
    | 'ai_off'
    | 'not_latest_submission'
    | 'ai_quota_submission'
    | 'ai_quota_daily'
    | 'ai_budget_exhausted'
    | 'on_request'
    | 'not_queued'
    | (string & {});
  message: string;
}

/** `aiReviewAvailability` of a submission in the attempt detail: the state's `canRequest` and `reason`. */
export interface AiReviewAvailability {
  canRequest: boolean;
  reason: AiReviewReason | null;
}

export interface AiReviewQuota {
  perDay: number;
  usedToday: number;
  perSubmission: number;
  usedForSubmission: number;
}

/** GET|POST /api/v1/submissions/{id}/ai-review (platform-reviews Decision 5). */
export interface AiReviewResponse {
  submission: { id: string; number: number; attemptId: string };
  state: 'none' | AiReviewJobState;
  job: {
    id: string;
    state: AiReviewJobState;
    trigger: 'request' | 'submit';
    createdAt: string;
    startedAt: string | null;
    finishedAt: string | null;
  } | null;
  review: Review | null;
  error: AiReviewError | null;
  mode: AiReviewMode;
  disclosure: string | null;
  canRequest: boolean;
  /** null for everyone but the learner. */
  quota: AiReviewQuota | null;
  /** null while a review is queued or running, or when another may be requested; absent from an older api. */
  reason?: AiReviewReason | null;
}

export interface Submission {
  id: string;
  number: number;
  tag: string;
  commit: string;
  submittedAt: string;
  reviews: Review[];
  reviewRequest?: ReviewRequestState | null;
  /** The submission's most recent platform review job; null without one, absent from an older api. */
  aiReview?: AiReviewState | null;
  /** Whether the viewer may request a platform review now, and why not; absent from an older api. */
  aiReviewAvailability?: AiReviewAvailability | null;
}

export type ReviewRequestStatus = 'open' | 'answered' | 'withdrawn';

/** A review request as the attempt detail carries it per submission. */
export interface ReviewRequestState {
  id: string;
  state: ReviewRequestStatus;
  message: string;
  createdAt: string;
  closedAt: string | null;
}

/** Item of GET /api/v1/katas/{o}/{n}/review-requests and POST /api/v1/submissions/{id}/review-requests. */
export interface ReviewRequest extends ReviewRequestState {
  learner: string;
  attempt: { id: string; name: string };
  submission: { id: string; number: number };
  kata: { owner: string; name: string; title: string };
}

/** GET /api/v1/attempts/{id}, POST /api/v1/attempts. */
/** GET /api/v1/attempts with `limit`: a page; `nextOffset` is null on the last. */
export interface AttemptPage {
  attempts: Attempt[];
  total: number;
  nextOffset: number | null;
}

export interface AttemptDetail extends Attempt {
  /** met is null before any review. */
  objectives: { id: string; title: string; met: boolean | null }[];
  submissions: Submission[];
  /** One per quiz of the attempted version, read from the tip of `main`; [] without quizzes, absent from an older api. */
  quizzes?: QuizStatus[];
}

/** When a kata quiz is asked (questionnaires-in-git Decision 1). */
export type QuizWhen = 'before_work' | 'before_submit' | 'after_pass';

/**
 * A quiz's answer file at the tip of the attempt's `main` (questionnaires-in-git Decision 11): `missing` (no
 * file), `unanswered`, `partial` (a required answer missing), `answered`, or `unknown` (the read failed).
 */
export type QuizState = 'missing' | 'unanswered' | 'partial' | 'answered' | 'unknown';

/** What the check of an answer file found (Decision 10). */
export interface QuizProblem {
  file: string;
  line?: number;
  question?: string;
  message: string;
}

/** Item of AttemptDetail.quizzes: no prompts; those come with the version's quizzes. */
export interface QuizStatus {
  id: string;
  title: string;
  when: QuizWhen;
  /** `answers/<id>.yaml`. */
  path: string;
  state: QuizState;
  submittedAt: string | null;
  answers: Record<string, AnswerValue> | null;
  problems: QuizProblem[];
}

/** Item of KataVersion.quizzes: a quiz as the version declares it (Decision 1). */
export interface KataQuiz {
  id: string;
  when: QuizWhen;
  file: string;
  answerPath: string;
  title: string;
  intro?: string;
  expiresIn?: string;
  questions: Question[];
}

/** Item of GET /api/v1/personas → {personas}. */
export interface Persona {
  owner: string;
  name: string;
  title: string;
  summary: string;
}

/** GET /api/v1/personas/{owner}/{name}. */
export interface PersonaDetail extends Persona {
  instructions: string;
  commit: string;
  cloneUrl: string;
}

/** Item of GET /api/v1/agents → {agents}. */
export type Agent = Persona;

/** Item of GET /api/v1/workspaces (WorkspaceListPage), GET/POST …/workspaces/{id}, POST …/regenerate (with `changed`). */
export interface Workspace {
  id: string;
  owner: string;
  name: string;
  /** The owner's goal, one line of at most 280 characters; '' when none. */
  objective: string;
  cloneUrl: string;
  persona: { owner: string; name: string; title: string };
  agent: { owner: string; name: string; title: string };
  generatedCommit: string | null;
  generatedAt: string | null;
  outdated: boolean;
  createdAt: string;
  changed?: boolean;
}

/** GET /api/v1/workspaces?q&outdated&offset&limit: `nextOffset` null on the last page. */
export interface WorkspaceListPage {
  workspaces: Workspace[];
  total: number;
  nextOffset: number | null;
}

export type UserStatus = 'pending' | 'active' | 'disabled';

/** Item of GET /api/v1/admin/users → {users}, and GET /api/v1/admin/users/{id} (identity/admin.go adminItem). */
export interface AdminUser {
  id: string;
  handle: string;
  email: string | null;
  emailVerified: boolean;
  displayName: string;
  role: Role;
  status: UserStatus;
  /** Provider ids of the linked OIDC identities. */
  providers: string[];
  hasPassword: boolean;
  createdAt: string;
  /** Latest use of a live session, OAuth grant or access token; null when none. */
  lastSeenAt: string | null;
  /** Katas the user owns, drafts included. */
  katas: number;
  attempts: number;
}

/** GET/PATCH /api/v1/admin/instance (identity/admin_instance.go). */
export interface AdminInstance {
  name: string;
  passwordAuth: boolean;
  selfSignup: boolean;
  legal: { imprint: string; privacy: string };
  profileVisibility: Visibility;
}

export type AiProtocol = 'off' | 'openai' | 'anthropic';
export type AiDataPolicy = 'none' | 'no_training' | 'zdr';
export type AiReviewMode = 'off' | 'on_request' | 'on_submit';
/** USD per million tokens, used only when the provider reports no cost. */
export interface AiPrice {
  input: number;
  cachedInput: number;
  output: number;
}

/** The effective AI settings (ai-provider design.md Decisions 3, 9). */
export interface AdminAiSettings {
  provider: AiProtocol;
  providerName: string;
  baseUrl: string;
  /** Ordered: the first is used, the rest are fallbacks. */
  models: { review: string[]; kataCheck: string[] };
  /** Escalation model per task for low-confidence answers, `""` = off (review-escalation Decision 2); absent from an older api. */
  escalation?: { review: string; kataCheck: string };
  prices: Record<string, AiPrice>;
  dataPolicy: AiDataPolicy;
  timeoutSeconds: number;
  maxInputTokens: number;
  reviewMode: AiReviewMode;
  kataChecks: boolean;
  /** callsPerMinute / callsPerJob: ai-usage-limits Decision 11; absent from an older api. */
  limits: { reviewsPerUserPerDay: number; reviewsPerSubmission: number; checksPerAuthorPerDay: number; callsPerMinute?: number; callsPerJob?: number };
  /** monthlyUsd / dailyUsd null = no cap; warnPercent applies to both (ai-usage-limits Decision 10). */
  budget: { monthlyUsd: number | null; dailyUsd?: number | null; warnPercent: number };
  /** kata-checks Decision 12: what happens to a new version when no check can run; absent from an older api. */
  uncheckedPublish?: 'hold' | 'allow';
}

/** PATCH /api/v1/admin/ai and POST /api/v1/admin/ai/test: any subset; arrays and prices replace, limits and budget merge. */
export type AdminAiPatch = Partial<Omit<AdminAiSettings, 'models' | 'limits' | 'budget' | 'escalation'>> & {
  models?: Partial<AdminAiSettings['models']>;
  escalation?: Partial<NonNullable<AdminAiSettings['escalation']>>;
  limits?: Partial<AdminAiSettings['limits']>;
  budget?: Partial<AdminAiSettings['budget']>;
  /** A new key, write-only. */
  apiKey?: string;
};

/** The write-only key's state (Decision 5): never the key itself. */
export interface AiApiKey {
  set: boolean;
  source: 'stored' | 'environment' | null;
  last4: string | null;
  updatedAt: string | null;
  /** Handle of the admin who stored it. */
  updatedBy: string | null;
  /** false when the stored ciphertext no longer opens under KATALOG_SECRETS_KEY. */
  readable: boolean;
}

/** ai-usage-limits Decision 9 split `budget_exhausted` into the daily and the monthly cap; kept for an older api. */
export type AiProblem =
  | 'api_key_missing'
  | 'api_key_unreadable'
  | 'no_review_model'
  | 'no_check_model'
  | 'daily_budget_exhausted'
  | 'monthly_budget_exhausted'
  | 'budget_exhausted';

export interface AiStatus {
  state: 'off' | 'ready' | 'not_ready';
  problems: AiProblem[];
  spend: { month: string; usd: number; capUsd: number | null; percent: number | null };
  /** ai-usage-limits Decision 9: today's (UTC) spend against the daily cap; absent from an older api. */
  daySpend?: { day: string; usd: number; capUsd: number | null; percent: number | null };
  jobs24h: { queued: number; running: number; done: number; failed: number };
  breaker: { state: 'closed' | 'open'; openUntil: string | null };
  lastError: { at: string; code: string; message: string } | null;
}

/** GET|PATCH /api/v1/admin/ai, DELETE /api/v1/admin/ai/key (Decision 9). */
export interface AdminAi {
  settings: AdminAiSettings;
  derivedProviderName: string;
  /** JSON paths set by environment ("baseUrl", "models.review", "apiKey", …). */
  locked: string[];
  apiKey: AiApiKey;
  secretsKey: boolean;
  version: number;
  status: AiStatus;
}

export type AiTask = 'review' | 'kataCheck';

/** POST /api/v1/admin/ai/test → {results: AiTestResult[]}. */
export interface AiTestResult {
  task: AiTask;
  model: string;
  ok: boolean;
  usedModel: string | null;
  latencyMs: number;
  error: { code: string; message: string } | null;
}

/** Item of GET /api/v1/admin/ai/jobs → {jobs, total, nextOffset}, newest first. */
export interface AiJob {
  id: string;
  kind: string;
  state: 'queued' | 'running' | 'done' | 'failed' | 'cancelled';
  subject: { type: string | null; id: string | null };
  user: { id: string; handle: string } | null;
  tries: number;
  model: string;
  settingsVersion: number | null;
  usage: { input: number; cachedInput: number; output: number };
  costUsd: number;
  costSource: 'none' | 'provider' | 'prices' | 'unknown';
  /** Model calls of the job over its whole life (ai-usage-limits Decision 3); absent from an older api. */
  calls?: number;
  error: { code: string; message: string } | null;
  createdAt: string;
  startedAt: string | null;
  finishedAt: string | null;
}

/** Why a model call was sent (ai-usage-limits Decision 3); `escalation` is reserved for review-escalation. */
export type AiUsageTask = 'review' | 'kata_check' | 'dry_run' | 'test' | 'repair' | 'escalation';
export type AiCallOutcome = 'ok' | 'invalid' | 'error' | 'refused';
export type AiUsageRange = 'today' | '7d' | '30d' | 'month';

/** Sums over model calls of a period or of one model × task (Decision 9). */
export interface AiUsageTotals {
  calls: number;
  /** Outcome `error` or `refused`. */
  failedCalls: number;
  inputTokens: number;
  cachedInputTokens: number;
  outputTokens: number;
  /** Part of outputTokens. */
  reasoningTokens: number;
  costUsd: number;
  unknownCostCalls: number;
}

export interface AiBudgetCap {
  /** `day` on the daily cap, `month` on the monthly one. */
  day?: string;
  month?: string;
  usd: number;
  capUsd: number | null;
  percent: number | null;
  state: 'ok' | 'warning' | 'exhausted';
  resetsAt: string;
}

export interface AiUsageBucket {
  start: string;
  byTask: Partial<Record<AiUsageTask, { calls: number; tokens: number; costUsd: number }>>;
}

export interface AiUsageBreakdownRow extends AiUsageTotals {
  model: string;
  task: AiUsageTask;
  avgLatencyMs: number | null;
}

/** GET /api/v1/admin/ai/usage?range=&task=&model=&outcome= (Decision 9). */
export interface AdminAiUsage {
  range: AiUsageRange;
  bucket: 'hour' | 'day';
  /** Not filtered. */
  totals: { today: AiUsageTotals; last7Days: AiUsageTotals; month: AiUsageTotals };
  budget: { warnPercent: number; daily: AiBudgetCap; monthly: AiBudgetCap; exhausted: 'daily' | 'monthly' | null };
  limits: { callsPerMinute: number; callsLastMinute: number; callsPerJob: number };
  tasks: AiUsageTask[];
  /** Oldest first; a bucket without calls has `byTask: {}`. */
  series: AiUsageBucket[];
  /** By costUsd descending, then model, then task. */
  breakdown: AiUsageBreakdownRow[];
  /** Per task with answers in the range, in task order: invalid answers of the answers (ok or invalid); not filtered by outcome. */
  invalidRates: AiInvalidRate[];
}

/** How often a task's answers were invalid (ai-answer-tolerance design.md Decision 6). */
export interface AiInvalidRate {
  task: AiUsageTask;
  answers: number;
  invalid: number;
  /** invalid / answers, 0 to 1, rounded to 3 decimals; null without answers. */
  rate: number | null;
}

/** Item of GET /api/v1/admin/ai/calls → {calls, total, nextOffset}, newest first (Decision 9). */
export interface AiCall {
  id: string;
  jobId: string | null;
  jobKind: string | null;
  task: AiUsageTask;
  attempt: number;
  provider: string | null;
  protocol: string | null;
  model: string;
  providerModel: string | null;
  startedAt: string;
  /** null while the call is in flight. */
  endedAt: string | null;
  /** null while the call is in flight and for carried-over rows recorded without one. */
  latencyMs: number | null;
  inputTokens: number;
  cachedInputTokens: number;
  outputTokens: number;
  reasoningTokens: number;
  costUsd: number;
  costSource: 'none' | 'provider' | 'prices' | 'unknown';
  /** null while the call is in flight. */
  outcome: AiCallOutcome | null;
  error: { code: string; message: string } | null;
  /** The provider's reason the answer ended ("stop", "length", "end_turn", "max_tokens", …); null without an answer. */
  finishReason: string | null;
}

export interface AdminAiCallList {
  calls: AiCall[];
  total: number;
  nextOffset: number | null;
}

/** Item of GET /api/v1/admin/instance/history → {entries, total, nextOffset} (Decision 8). */
export interface SettingsHistoryEntry {
  id: string;
  at: string;
  /** null for a deleted account (the contract carries no separate handle snapshot then). */
  by: { id: string | null; handle: string } | null;
  changes: { field: string; old: unknown; new: unknown }[];
}

/** Item of GET /api/v1/admin/oidc-providers → {providers} (identity/admin_oidc.go). */
export interface OidcProviderInfo {
  id: string;
  name: string;
  issuer: string;
  clientId: string;
  provisioning: 'off' | 'on' | 'approval';
  redirectUri: string;
}

export type RepositoryKind = 'kata' | 'attempt' | 'persona' | 'agent';

/** Item of GET /api/v1/admin/repositories → {repositories}; POST answers one (repos/admin.go). */
export interface Repository {
  id: string;
  owner: string;
  name: string;
  kind: RepositoryKind;
  visibility: Visibility;
  cloneUrl: string;
  createdAt: string;
}

/** GET /api/v1/auth/device/{userCode} (one-step-setup design.md Decision 9). */
export interface DeviceAuthorization {
  userCode: string;
  client: { clientId: string; name: string; kind: string };
  scopes: { scope: string; description: string }[];
  resource: string;
  resourceName: string;
  requestedAt: string;
  expiresAt: string;
  status: 'pending' | 'approved' | 'denied';
}

export type ActivityKind = 'started' | 'submitted' | 'passed' | 'published' | 'reviewed';

/** One day with activity; a type alias (not an interface) so it fits kt-heatmap's `HeatmapDay`. */
export type ActivityDay = { date: string } & Record<ActivityKind, number>;

export interface CoverageCount {
  slug: string;
  katas: number;
}

/** GET /api/v1/me/activity?tz=… (dashboard-insights design.md Decision 1). Only active days are listed. */
export interface Activity {
  timeZone: string;
  from: string;
  to: string;
  days: ActivityDay[];
  totals: {
    katasPassed: number;
    openAttempts: number;
    submissions: number;
    versionsPublished: number;
    reviewsPosted: number;
    practiceMinutes: number;
  };
  streaks: { current: number; longest: number };
  coverage: {
    languages: CoverageCount[];
    tools: CoverageCount[];
    topics: CoverageCount[];
    difficulty: { beginner: number; intermediate: number; advanced: number };
  };
}

/** GET /api/v1/users/{handle}/activity?tz=… (profile-activity): days and streaks only. */
export interface SharedActivity {
  timeZone: string;
  from: string;
  to: string;
  days: ActivityDay[];
  streaks: { current: number; longest: number };
}

/** A tree entry's kind: submodules are listed but cannot be read (kata-files design.md Decision 3). */
export type RepoEntryKind = 'file' | 'symlink' | 'submodule';

export interface RepoTreeEntry {
  path: string;
  size: number;
  kind: RepoEntryKind;
}

/**
 * GET /api/v1/katas/{owner}/{name}/tree?ref=… (kata-files design.md Decision 1): every entry with its
 * full path, ordered by path. `commit` is null for an empty `main`; `truncated` past 5000 entries.
 */
export interface RepoTree {
  ref: string;
  commit: string | null;
  entries: RepoTreeEntry[];
  truncated?: boolean;
}

/**
 * GET /api/v1/katas/{owner}/{name}/files/{path}?ref=…: `content` only for text up to 1 MiB, else
 * `binary` or `tooLarge`. For a symlink, `content` is its target.
 */
export interface RepoFile {
  path: string;
  ref: string;
  commit: string;
  size: number;
  kind: Exclude<RepoEntryKind, 'submodule'>;
  content?: string;
  binary?: boolean;
  tooLarge?: boolean;
}

/** One inbox notification, rendered by the api (notifications design.md Decision 5); `href` is a www path. */
export interface NotificationLink {
  label: string;
  href: string;
}
export interface Notification {
  id: string;
  type: string;
  createdAt: string;
  read: boolean;
  title: string;
  text: string;
  link: NotificationLink;
  links: NotificationLink[];
}

/** GET /api/v1/me/notifications (Decision 6): a page, newest first; `next` is the `after` of the next page. */
export interface NotificationPage {
  items: Notification[];
  unread: number;
  next: string | null;
  /** With `offset` only (numbered-paging). */
  total?: number;
  nextOffset?: number | null;
}

/** One type in GET/PUT /api/v1/me/notification-preferences (Decision 3). */
export interface NotificationPreference {
  type: string;
  label: string;
  description: string;
  inbox: boolean;
  email: boolean;
  defaults: { inbox: boolean; email: boolean };
}

/** questionnaires design.md Decision 4: `open`, then one final state. */
export type QuestionnaireStatus = 'open' | 'submitted' | 'declined' | 'cancelled' | 'expired';

export type QuestionType = 'single' | 'multiple' | 'text' | 'scale';

/** A choice of a `single` or `multiple` question; `label` is plain text. */
export interface QuestionOption {
  id: string;
  label: string;
}

/**
 * One question as the api returns it, every default filled in (questionnaires design.md Decision 2).
 * `prompt` is Markdown; `label` (optional) names the question in the stepper. Per type: `options` and
 * `other` (single), `options`, `min`, `max` (multiple), `multiline`, `maxLength` (text), `min`, `max`,
 * `minLabel`, `maxLabel` (scale).
 */
export interface Question {
  id: string;
  type: QuestionType;
  prompt: string;
  label?: string;
  required: boolean;
  options?: QuestionOption[];
  other?: boolean;
  min?: number;
  max?: number;
  multiline?: boolean;
  maxLength?: number;
  minLabel?: string;
  maxLabel?: string;
}

/**
 * An answer: an option id or `{other}` (single), option ids (multiple), a string (text), an integer
 * (scale). Saved as a draft with `PUT …/answers/{q}` `{value}`; null, `""` or `[]` clears it.
 */
export type AnswerValue = string | { other: string } | string[] | number;

/**
 * GET /api/v1/questionnaires/{id} (questionnaires design.md Decision 1). `client` is null when created
 * in the browser; `answers` and `answered` reach session requests always, bearer requests only once
 * submitted (Decision 5). `attempt` is a UUID, `kata` the current `owner/name`.
 */
export interface Questionnaire {
  id: string;
  url: string;
  title: string;
  intro: string;
  questions: Question[];
  status: QuestionnaireStatus;
  client: string | null;
  attempt: string | null;
  kata: string | null;
  /** The workspace an ad-hoc questionnaire is journaled in, `<owner>/<name>`, and its id (page-breadcrumbs). */
  workspace?: string | null;
  workspaceId?: string | null;
  createdAt: string;
  expiresAt: string;
  endedAt?: string | null;
  submittedAt?: string | null;
  answers?: Record<string, AnswerValue>;
  answered?: number;
  /** For a kata quiz (questionnaires-in-git Decision 6): the quiz id and the attempted version; null otherwise. */
  quiz?: string | null;
  version?: string | null;
  /** When an agent first fetched the submitted answers (Decision 9); null before. */
  fetchedAt?: string | null;
}

/** GET /api/v1/questionnaires (Decision 16): items without answers, offset paging like the catalogue. */
export interface QuestionnairePage {
  items: Questionnaire[];
  total: number;
  nextOffset: number | null;
}

/** PUT /api/v1/questionnaires/{id}/answers/{q} (Decision 6); `value` null when cleared. */
export interface SavedAnswer {
  question: string;
  value: AnswerValue | null;
  updatedAt?: string;
}
