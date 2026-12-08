/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string
  readonly VITE_CHITRA_ORG_ID?: string
  readonly VITE_CHITRA_USER_ID?: string
  readonly VITE_ROOT_FOLDER_ID?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
