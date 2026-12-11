export type MediaType = 'IMAGE' | 'VIDEO'
export type AssetStatus = 'PENDING' | 'PROCESSING' | 'READY' | 'FAILED'

export interface Folder {
  id: string
  org_id: string
  parent_id?: string
  name: string
  created_at: string
  updated_at: string
}

export interface Asset {
  id: string
  org_id: string
  folder_id: string
  filename: string
  content_type: string
  media_type: MediaType
  size_bytes: number
  status: AssetStatus
  width?: number
  height?: number
  duration_ms?: number
  created_at: string
  updated_at: string
}

export interface FolderContents {
  folders: Folder[] | null
  assets: Asset[] | null
  next_cursor?: string
}

interface UploadTarget {
  url: string
  method: string
  headers?: Record<string, string[]>
}

interface PartTarget {
  part_number: number
  url: string
  method: string
  offset: number
  length: number
}

interface InitUploadResponse {
  asset_id: string
  mode: 'single' | 'multipart'
  upload?: UploadTarget
  parts?: PartTarget[]
}

interface AssetURL {
  url: string
  expires_at: string
}

import { readOidcSettings, runtimeEnv } from '@/lib/auth-config'

const env = runtimeEnv()
const API_BASE = env.VITE_API_BASE_URL ?? ''
const ORG_ID = env.VITE_CHITRA_ORG_ID ?? 'local-org'
const USER_ID = env.VITE_CHITRA_USER_ID ?? 'local-user'
const OIDC_ENABLED = readOidcSettings(env, typeof window !== 'undefined' ? window.location.origin : 'http://localhost') !== null

let accessTokenProvider: () => Promise<string | null> = async () => null

/** Registers the OIDC access-token source used for every API request. */
export function setAccessTokenProvider(provider: () => Promise<string | null>) {
  accessTokenProvider = provider
}

export function isOidcEnabled() {
  return OIDC_ENABLED
}

export class ApiError extends Error {
  readonly status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

const wait = (milliseconds: number) =>
  new Promise((resolve) => window.setTimeout(resolve, milliseconds))

async function apiRequest<T>(path: string, init: RequestInit = {}, attempt = 0): Promise<T> {
  const headers = new Headers(init.headers)
  const token = await accessTokenProvider()
  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  } else if (OIDC_ENABLED) {
    window.dispatchEvent(new Event('chitra:unauthorized'))
    throw new ApiError('Your session has expired. Please sign in again.', 401)
  } else {
    // Local development only: the API trusts these headers in
    // development-header mode. They are never sent when OIDC is configured.
    headers.set('X-Chitra-Org-ID', ORG_ID)
    headers.set('X-Chitra-User-ID', USER_ID)
  }
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  let response: Response
  try {
    response = await fetch(`${API_BASE}${path}`, { ...init, headers })
  } catch {
    throw new ApiError('Cannot reach the Chitra API. Check that the local services are running.', 0)
  }

  if (!response.ok) {
    if (response.status === 401 && OIDC_ENABLED) {
      window.dispatchEvent(new Event('chitra:unauthorized'))
    }
    const body = await response.json().catch(() => null) as { message?: string } | null
    const message = body?.message ?? `Request failed with status ${response.status}`
    if (response.status === 409 && message.includes('authorization is synchronizing') && attempt < 6) {
      await wait(350 * (attempt + 1))
      return apiRequest<T>(path, init, attempt + 1)
    }
    throw new ApiError(message, response.status)
  }

  return response.json() as Promise<T>
}

export const api = {
  getFolder: (id: string) => apiRequest<Folder>(`/api/v1/folders/${id}`),

  getContents: (id: string, cursor?: string) => {
    const query = new URLSearchParams({ limit: '100' })
    if (cursor) query.set('cursor', cursor)
    return apiRequest<FolderContents>(`/api/v1/folders/${id}/contents?${query}`)
  },

  createFolder: (parentId: string, name: string) =>
    apiRequest<Folder>('/api/v1/folders', {
      method: 'POST',
      body: JSON.stringify({ parent_folder_id: parentId, name }),
    }),

  getAssetURL: (id: string, variant: 'preview' | 'original' = 'preview') =>
    apiRequest<AssetURL>(`/api/v1/assets/${id}/url?variant=${variant}`),

  moveAsset: (id: string, targetFolderId: string) =>
    apiRequest(`/api/v1/assets/${id}/move`, {
      method: 'PATCH',
      body: JSON.stringify({ target_folder_id: targetFolderId }),
    }),
}

const previewCache = new Map<string, { url?: string; expiresAt: number; promise?: Promise<string> }>()

export async function getPreviewURL(asset: Pick<Asset, 'id' | 'updated_at'>) {
  const cacheKey = `${asset.id}:${asset.updated_at}`
  const cached = previewCache.get(cacheKey)
  if (cached?.url && cached.expiresAt > Date.now() + 60_000) return cached.url
  if (cached?.promise) return cached.promise

  const promise = api.getAssetURL(asset.id).then((result) => {
    previewCache.set(cacheKey, {
      url: result.url,
      expiresAt: new Date(result.expires_at).getTime(),
    })
    return result.url
  }).catch((error: unknown) => {
    previewCache.delete(cacheKey)
    throw error
  })
  previewCache.set(cacheKey, { expiresAt: 0, promise })
  return promise
}

export async function downloadOriginal(asset: Asset) {
  const { url } = await api.getAssetURL(asset.id, 'original')
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = asset.filename
  anchor.rel = 'noopener'
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
}

const contentTypesByExtension: Record<string, string> = {
  jpg: 'image/jpeg', jpeg: 'image/jpeg', png: 'image/png', webp: 'image/webp',
  gif: 'image/gif', tif: 'image/tiff', tiff: 'image/tiff', heic: 'image/heic',
  heif: 'image/heif', avif: 'image/avif', mp4: 'video/mp4', mov: 'video/quicktime',
  webm: 'video/webm', mkv: 'video/x-matroska', avi: 'video/x-msvideo', mxf: 'video/mxf',
}
const supportedContentTypes = new Set(Object.values(contentTypesByExtension))

function contentTypeFor(file: File) {
  const normalizedType = file.type.toLowerCase().split(';')[0].trim()
  if (supportedContentTypes.has(normalizedType)) return normalizedType
  const extension = file.name.split('.').pop()?.toLowerCase()
  return extension ? contentTypesByExtension[extension] ?? '' : ''
}

export function validateUpload(file: File) {
  if (!contentTypeFor(file)) {
    return 'This file type is not supported. Choose an image or video.'
  }
  if (file.size === 0) return 'This file is empty.'
  return null
}

function xhrUpload(
  url: string,
  method: string,
  body: Blob,
  headers: Record<string, string[]> | undefined,
  onProgress: (loaded: number) => void,
): Promise<XMLHttpRequest> {
  return new Promise((resolve, reject) => {
    const request = new XMLHttpRequest()
    request.open(method, url)
    Object.entries(headers ?? {}).forEach(([name, values]) => {
      if (!['host', 'content-length'].includes(name.toLowerCase())) {
        request.setRequestHeader(name, values.join(', '))
      }
    })
    request.upload.addEventListener('progress', (event) => {
      if (event.lengthComputable) onProgress(event.loaded)
    })
    request.addEventListener('load', () => {
      if (request.status >= 200 && request.status < 300) resolve(request)
      else reject(new Error(request.responseText || `Storage upload failed (${request.status})`))
    })
    request.addEventListener('error', () => reject(new Error('Storage upload failed. Check the Floci connection and S3 CORS settings.')))
    request.addEventListener('abort', () => reject(new Error('Upload cancelled')))
    request.send(body)
  })
}

export async function uploadAsset(
  file: File,
  folderId: string,
  onProgress: (percentage: number) => void,
) {
  const contentType = contentTypeFor(file)
  const init = await apiRequest<InitUploadResponse>('/api/v1/assets/init-upload', {
    method: 'POST',
    body: JSON.stringify({
      folder_id: folderId,
      filename: file.name,
      content_type: contentType,
      size_bytes: file.size,
    }),
  })

  if (init.mode === 'single' && init.upload) {
    await xhrUpload(
      init.upload.url,
      init.upload.method,
      file,
      init.upload.headers,
      (loaded) => onProgress(Math.round((loaded / file.size) * 95)),
    )
  } else if (init.parts?.length) {
    const loadedByPart = new Map<number, number>()
    let completed = 0
    let nextPart = 0
    const completedParts: { part_number: number; etag: string }[] = []

    const uploadNext = async (): Promise<void> => {
      const index = nextPart++
      const part = init.parts?.[index]
      if (!part) return
      const body = file.slice(part.offset, part.offset + part.length)
      const response = await xhrUpload(part.url, part.method, body, undefined, (loaded) => {
        loadedByPart.set(part.part_number, loaded)
        const total = [...loadedByPart.values()].reduce((sum, value) => sum + value, 0)
        onProgress(Math.min(95, Math.round((total / file.size) * 95)))
      })
      const etag = response.getResponseHeader('ETag')
      if (!etag) throw new Error(`Storage did not return an ETag for part ${part.part_number}`)
      completedParts.push({ part_number: part.part_number, etag })
      completed++
      onProgress(Math.min(95, Math.round((completed / init.parts!.length) * 95)))
      await uploadNext()
    }

    await Promise.all(Array.from({ length: Math.min(3, init.parts.length) }, uploadNext))
    completedParts.sort((a, b) => a.part_number - b.part_number)
    await apiRequest(`/api/v1/assets/${init.asset_id}/complete-upload`, {
      method: 'POST',
      body: JSON.stringify({ parts: completedParts }),
    })
  } else {
    throw new Error('The API returned an invalid upload reservation')
  }

  if (init.mode === 'single') {
    await apiRequest(`/api/v1/assets/${init.asset_id}/complete-upload`, {
      method: 'POST',
      body: JSON.stringify({}),
    })
  }
  onProgress(100)
  return init.asset_id
}
