import {
  Bot, BookOpen, Check, ChevronDown, ChevronLeft, ChevronRight, Circle, CircleCheck, Code,
  CircleExclamationPoint, CircleQuestionMark, CircleUser, Clock, Copy, Database, Download, Drama, Dumbbell,
  Ellipsis, ExternalLink, Eye, EyeOff, FingerprintPattern, FolderGit, FolderGit2, GitBranch,
  GitCommitHorizontal, House, Info, KeyRound, LayoutDashboard, LoaderCircle, Lock, LockOpen, LogOut,
  Mail, Maximize2, Menu, Monitor, Moon, PenLine, Pencil, Plug, Plus, RefreshCw, Search, Settings, Shield,
  SquareTerminal, Star, Sun, Tags, Target, Trash, TriangleExclamationPoint, Upload, User, UserCheck,
  Users, WrapText, X, type IconNode,
} from 'lucide';

/**
 * Our icon names → lucide icons (design.md Decision 3). Named imports keep the bundle to these icons;
 * swapping the icon set is a change to this file only. Lucide 1.70.0 renamed a few icons; the old
 * names (Trash2, CircleAlert, TriangleAlert, CircleHelp, Fingerprint) are deprecated aliases there.
 */
export const ICONS = {
  menu: Menu,
  home: House,
  search: Search,
  dashboard: LayoutDashboard,
  kata: Dumbbell,
  attempt: Target,
  'my-katas': PenLine,
  workspace: FolderGit2,
  book: BookOpen,
  user: User,
  users: Users,
  account: CircleUser,
  settings: Settings,
  key: KeyRound,
  shield: Shield,
  app: Plug,
  lock: Lock,
  unlock: LockOpen,
  logout: LogOut,
  add: Plus,
  edit: Pencil,
  delete: Trash,
  copy: Copy,
  check: Check,
  close: X,
  more: Ellipsis,
  'chevron-down': ChevronDown,
  'chevron-left': ChevronLeft,
  'chevron-right': ChevronRight,
  external: ExternalLink,
  ok: CircleCheck,
  alert: CircleExclamationPoint,
  warn: TriangleExclamationPoint,
  info: Info,
  question: CircleQuestionMark,
  clock: Clock,
  loader: LoaderCircle,
  refresh: RefreshCw,
  sun: Sun,
  moon: Moon,
  system: Monitor,
  branch: GitBranch,
  commit: GitCommitHorizontal,
  terminal: SquareTerminal,
  tag: Tags,
  eye: Eye,
  'eye-off': EyeOff,
  mail: Mail,
  circle: Circle,
  approvals: UserCheck,
  persona: Drama,
  agent: Bot,
  repository: FolderGit,
  oidc: FingerprintPattern,
  star: Star,
  download: Download,
  upload: Upload,
  expand: Maximize2,
  wrap: WrapText,
  // Technology glyphs (kit/tech/registry.ts) for languages and tools without a usable logo.
  code: Code,
  database: Database,
} as const satisfies Record<string, IconNode>;

export type IconName = keyof typeof ICONS;

/** Every registered name, for the /_kit page. */
export const ICON_NAMES = Object.keys(ICONS) as IconName[];
