import type { BadgeTone } from './kit/core/badge';
import type { IconName } from './kit/icons';
import type { AttemptStatus, UserStatus, Visibility } from './models';

export interface StatusEntry {
  label: string;
  tone: BadgeTone;
  icon?: IconName;
}
/** What <kt-status [map]> reads: one label, tone and icon per status value. */
export type StatusMap = Readonly<Record<string, StatusEntry>>;

export const ATTEMPT_STATUS: Readonly<Record<AttemptStatus, StatusEntry>> = {
  in_progress: { label: 'In progress', tone: 'info' },
  submitted: { label: 'Waiting for review', tone: 'warn', icon: 'clock' },
  needs_corrections: { label: 'Needs corrections', tone: 'bad', icon: 'alert' },
  passed: { label: 'Passed', tone: 'ok', icon: 'ok' },
};

export const USER_STATUS: Readonly<Record<UserStatus, StatusEntry>> = {
  active: { label: 'Active', tone: 'ok' },
  pending: { label: 'Pending approval', tone: 'warn', icon: 'clock' },
  disabled: { label: 'Disabled', tone: 'neutral', icon: 'lock' },
};

/** Who can see a profile or repository, in words (both apps). */
export const VISIBILITY_LABEL: Readonly<Record<Visibility, string>> = {
  public: 'Everyone',
  signed_in: 'Signed-in users',
  private: 'Owner and admins only',
};
