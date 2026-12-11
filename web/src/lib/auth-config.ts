export interface OidcEnv {
  VITE_OIDC_ISSUER?: string
  VITE_OIDC_CLIENT_ID?: string
  VITE_OIDC_AUDIENCE?: string
  VITE_OIDC_GOOGLE_IDP_ID?: string
  VITE_OIDC_SCOPE?: string
  VITE_API_BASE_URL?: string
  VITE_CHITRA_ORG_ID?: string
  VITE_CHITRA_USER_ID?: string
  VITE_ROOT_FOLDER_ID?: string
}

/**
 * Returns Vite build-time env merged with runtime container env injected via
 * /config.js (window.__CHITRA_ENV__). Non-empty runtime values take precedence.
 */
export function runtimeEnv(): OidcEnv {
  const buildEnv = import.meta.env as OidcEnv
  const injected = typeof window !== 'undefined' ? window.__CHITRA_ENV__ : undefined
  if (!injected) return buildEnv

  const merged: Record<string, string | undefined> = { ...buildEnv }
  for (const [key, value] of Object.entries(injected)) {
    if (typeof value === 'string' && value.trim() !== '') {
      merged[key] = value
    }
  }
  return merged as OidcEnv
}

export interface OidcSettings {
  issuer: string
  clientId: string
  googleIdpId: string
  scope: string
  redirectUri: string
  silentRedirectUri: string
  postLogoutRedirectUri: string
}

export const CALLBACK_PATH = '/auth/callback'
export const SILENT_CALLBACK_PATH = '/auth/silent-callback'
export const DEFAULT_SCOPE = 'openid profile email'

/**
 * Reads the OIDC configuration from Vite environment variables. When the
 * issuer or client id is absent the app runs in local development mode with
 * trusted identity headers instead of a hosted identity provider.
 */
export function readOidcSettings(env: OidcEnv, origin: string): OidcSettings | null {
  // Issuers are compared literally by the token `iss` claim, so drop any
  // trailing slashes a copy-pasted value might carry.
  const issuer = (env.VITE_OIDC_ISSUER?.trim() ?? '').replace(/\/+$/, '')
  const clientId = env.VITE_OIDC_CLIENT_ID?.trim() ?? ''
  if (!issuer || !clientId) return null

  const explicitScope = env.VITE_OIDC_SCOPE?.trim()
  const audience = env.VITE_OIDC_AUDIENCE?.trim()
  const scope = explicitScope
    || (audience
      ? `${DEFAULT_SCOPE} urn:zitadel:iam:org:project:id:${audience}:aud urn:zitadel:iam:org:id`
      : DEFAULT_SCOPE)

  return {
    issuer,
    clientId,
    googleIdpId: env.VITE_OIDC_GOOGLE_IDP_ID?.trim() ?? '',
    scope,
    redirectUri: `${origin}${CALLBACK_PATH}`,
    silentRedirectUri: `${origin}${SILENT_CALLBACK_PATH}`,
    postLogoutRedirectUri: `${origin}/`,
  }
}

/**
 * Zitadel can jump straight to a configured identity provider when the
 * authorization request carries this scope.
 */
export function googleIdpScope(idpId: string | undefined): string | undefined {
  const trimmed = idpId?.trim()
  return trimmed ? `urn:zitadel:iam:org:idp:id:${trimmed}` : undefined
}

export function isAuthCallbackPath(pathname: string): boolean {
  return pathname === CALLBACK_PATH || pathname === SILENT_CALLBACK_PATH
}
