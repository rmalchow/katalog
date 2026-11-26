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
  /** admin is null when the api has no KATALOG_ADMIN_URL. */
  urls: { public: string; admin: string | null };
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
  email: string | null;
  emailVerified: boolean;
  role: Role;
  hasPassword: boolean;
  identities: Identity[];
  /** null = the instance default applies. */
  profileVisibility: Visibility | null;
  profileVisibilityDefault: Visibility;
  createdAt: string;
}

/** GET /api/v1/users/{handle} (profiles/profiles.go). */
export interface Profile {
  handle: string;
  displayName: string;
  createdAt: string;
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
  latestVersion: LatestRef | null;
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
}

/** Item of GET /api/v1/katas/{owner}/{name}/versions → {versions}. */
export interface KataVersionItem {
  version: string;
  commit: string;
  publishedAt: string;
  title: string;
}

/** GET /api/v1/katas/{owner}/{name}/versions/{version|latest}. */
export interface KataVersion extends KataMeta, KataDetailMeta {
  version: string;
  commit: string;
  publishedAt: string;
  instructions: { learner: string; teacher?: string };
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

export type SearchSort = 'newest' | 'title' | 'popular';

/** Item of GET /api/v1/search/katas/facets → {values: FacetValue[]}. */
export interface FacetValue {
  value: string;
  count: number;
}

export interface FacetsResponse {
  values: FacetValue[];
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
  kata: { owner: string; name: string; title: string; languages?: string[]; tools?: string[] };
  version: string;
  name: string;
  branch: string;
  cloneUrl: string;
  status: AttemptStatus;
  progress: { met: number; total: number };
  startedAt: string;
  lastActivityAt: string;
  passedAt: string | null;
  submissionCount: number;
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
}

export interface Submission {
  id: string;
  number: number;
  tag: string;
  commit: string;
  submittedAt: string;
  reviews: Review[];
}

/** GET /api/v1/attempts/{id}, POST /api/v1/attempts. */
export interface AttemptDetail extends Attempt {
  /** met is null before any review. */
  objectives: { id: string; title: string; met: boolean | null }[];
  submissions: Submission[];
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

/** GET /api/v1/workspaces → {workspaces}, GET/POST …/workspaces/{id}, POST …/regenerate (with `changed`). */
export interface Workspace {
  id: string;
  owner: string;
  name: string;
  cloneUrl: string;
  persona: { owner: string; name: string; title: string };
  agent: { owner: string; name: string; title: string };
  generatedCommit: string | null;
  generatedAt: string | null;
  outdated: boolean;
  createdAt: string;
  changed?: boolean;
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
}

/** GET/PATCH /api/v1/admin/instance (identity/admin_instance.go). */
export interface AdminInstance {
  name: string;
  passwordAuth: boolean;
  selfSignup: boolean;
  legal: { imprint: string; privacy: string };
  profileVisibility: Visibility;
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
