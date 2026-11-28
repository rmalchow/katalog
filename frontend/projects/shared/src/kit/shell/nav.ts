import type { IconName } from '../icons';

/** One side-nav entry: a router `link`, or an external `href` (shows the external icon). */
export interface NavEntry {
  label: string;
  icon: IconName;
  link?: string;
  href?: string;
  /** Current only on the exact URL (when another entry's link lies under this one). */
  exact?: boolean;
  /** A count pill, e.g. "3" or "99+"; `badgeLabel` is read after it: "3 waiting". */
  badge?: string | null;
  badgeLabel?: string;
}

/** A group of entries; `label` is the small uppercase group name. */
export interface NavSection {
  label?: string;
  entries: NavEntry[];
}

/** One `kt-menu` item: a router `link`, an external `href`, or a `run` callback. */
export interface MenuItem {
  label: string;
  icon?: IconName;
  link?: string;
  href?: string;
  run?: () => void;
  tone?: 'danger';
  /** Disables the item and says why (tooltip). */
  disabledReason?: string;
  /** Adjacent items with the same group are choices (`menuitemradio`) in a group of that name. */
  group?: string;
  /** The current choice of its group. */
  checked?: boolean;
}
