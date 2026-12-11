/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string
  readonly VITE_CHITRA_ORG_ID?: string
  readonly VITE_CHITRA_USER_ID?: string
  readonly VITE_ROOT_FOLDER_ID?: string
  readonly VITE_OIDC_ISSUER?: string
  readonly VITE_OIDC_CLIENT_ID?: string
  readonly VITE_OIDC_AUDIENCE?: string
  readonly VITE_OIDC_GOOGLE_IDP_ID?: string
  readonly VITE_OIDC_SCOPE?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

interface Window {
  __CHITRA_ENV__?: Record<string, string | undefined>
}
