import { UserManager, WebStorageStateStore, type User } from 'oidc-client-ts'
import { googleIdpScope, readOidcSettings, runtimeEnv } from '@/lib/auth-config'

const settings = readOidcSettings(runtimeEnv(), window.location.origin)

export const oidcEnabled = settings !== null
export const oidcSettings = settings

/**
 * PKCE authorization-code client for Zitadel. Tokens live in sessionStorage so
 * they disappear when the tab closes and are never shared across tabs.
 */
export const userManager = settings
  ? new UserManager({
      authority: settings.issuer,
      client_id: settings.clientId,
      redirect_uri: settings.redirectUri,
      post_logout_redirect_uri: settings.postLogoutRedirectUri,
      silent_redirect_uri: settings.silentRedirectUri,
      response_type: 'code',
      scope: settings.scope,
      userStore: new WebStorageStateStore({ store: window.sessionStorage }),
      automaticSilentRenew: true,
      monitorSession: false,
      loadUserInfo: false,
    })
  : null

export async function getCurrentUser(): Promise<User | null> {
  if (!userManager) return null
  return userManager.getUser()
}

/** Returns a usable access token, or null when the session has expired. */
export async function getAccessToken(): Promise<string | null> {
  const user = await getCurrentUser()
  if (!user || user.expired) return null
  return user.access_token
}

/**
 * Starts the hosted login flow. When Google is configured in Zitadel, the
 * Google button jumps straight to that identity provider instead of showing
 * the Zitadel account picker.
 */
export async function signInWithGoogle(): Promise<void> {
  if (!userManager || !settings) return
  const googleScope = googleIdpScope(settings.googleIdpId)
  await userManager.signinRedirect({
    scope: googleScope ? `${settings.scope} ${googleScope}` : settings.scope,
  })
}

export async function signInWithEmail(loginHint?: string): Promise<void> {
  if (!userManager) return
  const trimmed = loginHint?.trim()
  await userManager.signinRedirect(trimmed ? { extraQueryParams: { login_hint: trimmed } } : undefined)
}

export async function signOut(): Promise<void> {
  if (!userManager) return
  try {
    await userManager.signoutRedirect()
  } catch {
    // If the provider does not expose an end-session endpoint, still clear the
    // local session so a shared device cannot resume it.
    await userManager.removeUser()
    window.location.assign('/')
  }
}

export function displayName(user: User | null): string {
  if (!user) return 'Local user'
  const profile = user.profile as unknown as Record<string, unknown>
  const name = [profile.name, profile.given_name, profile.email, profile.preferred_username]
    .find((value): value is string => typeof value === 'string' && value.trim() !== '')
  return name ?? 'Signed in'
}

export function initials(user: User | null): string {
  const name = displayName(user)
  const parts = name.replace(/@.*$/, '').split(/[\s._-]+/).filter(Boolean)
  if (parts.length === 0) return 'CH'
  const letters = parts.length === 1 ? parts[0].slice(0, 2) : `${parts[0][0]}${parts[parts.length - 1][0]}`
  return letters.toUpperCase()
}
