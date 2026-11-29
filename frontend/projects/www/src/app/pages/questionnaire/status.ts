import type { QuestionnaireStatus, StatusEntry } from '@katalog/shared';

/** What <kt-status [map]> reads for a questionnaire's state. */
export const QUESTIONNAIRE_STATUS: Readonly<Record<QuestionnaireStatus, StatusEntry>> = {
  open: { label: 'Open', tone: 'info', icon: 'clock' },
  submitted: { label: 'Submitted', tone: 'ok', icon: 'ok' },
  declined: { label: 'Declined', tone: 'neutral' },
  cancelled: { label: 'Withdrawn', tone: 'neutral' },
  expired: { label: 'Expired', tone: 'neutral', icon: 'clock' },
};
