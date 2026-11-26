import { ApiError } from './api';

/** Error codes the pages handle (design.md Decision 5), in the app's voice. */
export const messages: Record<string, string> = {
  unavailable: 'The service is not reachable. Try again in a moment.',
  invalid_credentials: 'Email or password is wrong.',
  email_unverified: 'Your email address is not verified yet.',
  account_pending: 'Your account waits for approval by an admin.',
  account_disabled: 'Your account is disabled.',
  password_auth_disabled: 'Password sign-in is turned off on this instance.',
  handle_taken: 'This handle is taken.',
  invalid_handle: 'Handles are 2 to 39 lowercase letters, digits or single hyphens, and some names are reserved.',
  weak_password: 'Passwords need 10 to 256 characters.',
  signup_disabled: 'Sign-up is closed on this instance.',
  invalid_token: 'This link is used or expired.',
  last_identity: 'This is your only way to sign in. Set a password or link another provider first.',
  invalid_scope: 'Choose at least one valid scope.',
  repository_exists: 'You already have a repository with this name.',
  invalid_repository: 'This name is not allowed for a repository.',
  unknown_persona: 'This persona does not exist.',
  unknown_agent: 'This agent does not exist.',
  git_unavailable: 'Git hosting is not reachable right now. Try again in a moment.',
  invalid_review: 'The review is incomplete.',
  forbidden: 'You are not allowed to do this.',
  not_found: 'This does not exist, or you cannot see it.',
  idp_unavailable: 'The sign-in provider is not reachable. Try again in a moment.',
  idp_error: 'The sign-in provider reported an error.',
  state_mismatch: 'The sign-in took too long or was started elsewhere. Please start again.',
  not_provisioned: 'There is no account for this sign-in, and this instance does not create one.',
  email_in_use: 'An account with this email address exists. Sign in to it and link the provider in your account.',
  identity_in_use: 'This sign-in is already linked to another account.',
  invalid_user_code: 'No login request has this code. Check it against your terminal.',
  expired_user_code: 'This code has expired. Run the command in your terminal again.',
  already_decided: 'This request was already approved or denied.',
  too_many_attempts: 'Too many wrong codes. Wait a few minutes and try again.',
  link_requires_session: 'Sign in first to link a provider.',
};

/**
 * The sentence for an error: an ApiError by its code (unknown codes show the api's message), a
 * string as a code (e.g. `?error=` on /signin), anything else a generic sentence.
 */
export function messageFor(err: unknown): string {
  if (err instanceof ApiError) return messages[err.code] ?? err.message;
  if (typeof err === 'string') return messages[err] ?? 'Something went wrong.';
  return 'Something went wrong.';
}
