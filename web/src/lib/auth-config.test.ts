import { describe, expect, it } from 'vitest'
import { googleIdpScope, isAuthCallbackPath, readOidcSettings } from '@/lib/auth-config'

describe('readOidcSettings', () => {
  it('returns null when the issuer or client id is missing', () => {
    expect(readOidcSettings({}, 'https://app.example.com')).toBeNull()
    expect(readOidcSettings({ VITE_OIDC_ISSUER: 'https://id.example.com' }, 'https://app.example.com')).toBeNull()
    expect(readOidcSettings({ VITE_OIDC_CLIENT_ID: 'chitra-web' }, 'https://app.example.com')).toBeNull()
  })

  it('builds redirect settings from the current origin', () => {
    const settings = readOidcSettings(
      {
        VITE_OIDC_ISSUER: ' https://id.example.com ',
        VITE_OIDC_CLIENT_ID: ' chitra-web ',
        VITE_OIDC_GOOGLE_IDP_ID: ' google-123 ',
      },
      'https://app.example.com',
    )

    expect(settings).toEqual({
      issuer: 'https://id.example.com',
      clientId: 'chitra-web',
      googleIdpId: 'google-123',
      scope: 'openid profile email',
      redirectUri: 'https://app.example.com/auth/callback',
      silentRedirectUri: 'https://app.example.com/auth/silent-callback',
      postLogoutRedirectUri: 'https://app.example.com/',
    })
  })

  it('strips trailing slashes from the issuer', () => {
    const settings = readOidcSettings(
      {
        VITE_OIDC_ISSUER: 'https://id.example.com/',
        VITE_OIDC_CLIENT_ID: 'chitra-web',
      },
      'https://app.example.com',
    )

    expect(settings?.issuer).toBe('https://id.example.com')
  })

  it('honours a custom scope', () => {
    const settings = readOidcSettings(
      {
        VITE_OIDC_ISSUER: 'https://id.example.com',
        VITE_OIDC_CLIENT_ID: 'chitra-web',
        VITE_OIDC_SCOPE: 'openid profile email urn:zitadel:iam:org:project:id:chitra:aud',
      },
      'https://app.example.com',
    )

    expect(settings?.scope).toContain('urn:zitadel:iam:org:project:id:chitra:aud')
  })

  it('adds Zitadel project audience and org scopes when VITE_OIDC_AUDIENCE is set', () => {
    const settings = readOidcSettings(
      {
        VITE_OIDC_ISSUER: 'http://localhost:8081',
        VITE_OIDC_CLIENT_ID: 'client-123',
        VITE_OIDC_AUDIENCE: 'proj-456',
      },
      'http://localhost:5173',
    )

    expect(settings?.scope).toBe(
      'openid profile email urn:zitadel:iam:org:project:id:proj-456:aud urn:zitadel:iam:org:id',
    )
  })
})

describe('googleIdpScope', () => {
  it('builds the Zitadel direct-IdP scope', () => {
    expect(googleIdpScope('google-123')).toBe('urn:zitadel:iam:org:idp:id:google-123')
  })

  it('returns undefined without an IdP id', () => {
    expect(googleIdpScope('')).toBeUndefined()
    expect(googleIdpScope(undefined)).toBeUndefined()
  })
})

describe('isAuthCallbackPath', () => {
  it('recognises redirect and silent callback paths', () => {
    expect(isAuthCallbackPath('/auth/callback')).toBe(true)
    expect(isAuthCallbackPath('/auth/silent-callback')).toBe(true)
    expect(isAuthCallbackPath('/')).toBe(false)
    expect(isAuthCallbackPath('/auth/callback/extra')).toBe(false)
  })
})
