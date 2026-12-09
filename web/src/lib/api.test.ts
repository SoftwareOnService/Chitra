import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, setAccessTokenProvider, validateUpload } from '@/lib/api'

describe('validateUpload', () => {
  it('accepts supported image and video types', () => {
    expect(validateUpload(new File(['image'], 'photo.jpg', { type: 'image/jpeg' }))).toBeNull()
    expect(validateUpload(new File(['video'], 'clip.mp4', { type: 'video/mp4' }))).toBeNull()
  })

  it('infers a supported type when the browser omits it', () => {
    expect(validateUpload(new File(['image'], 'photo.webp'))).toBeNull()
  })

  it('rejects unsupported and empty files', () => {
    expect(validateUpload(new File(['text'], 'notes.txt', { type: 'text/plain' }))).toContain('not supported')
    expect(validateUpload(new File([], 'empty.jpg', { type: 'image/jpeg' }))).toBe('This file is empty.')
  })
})

describe('api authentication', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    setAccessTokenProvider(async () => null)
  })

  it('sends a bearer token and never the development identity headers', async () => {
    const fetchMock = vi.fn(async () => new Response(JSON.stringify({
      id: 'folder-1', org_id: 'org-1', name: 'Campaign', created_at: '', updated_at: '',
    }), { status: 200, headers: { 'content-type': 'application/json' } }))
    vi.stubGlobal('fetch', fetchMock)
    setAccessTokenProvider(async () => 'access-token')

    await api.getFolder('folder-1')

    const init = (fetchMock.mock.calls[0] as unknown as [string, RequestInit])[1]
    const headers = new Headers(init.headers)
    expect(headers.get('Authorization')).toBe('Bearer access-token')
    expect(headers.get('X-Chitra-Org-ID')).toBeNull()
    expect(headers.get('X-Chitra-User-ID')).toBeNull()
  })

  it('uses development identity headers only without a token', async () => {
    const fetchMock = vi.fn(async () => new Response(JSON.stringify({
      id: 'folder-1', org_id: 'local-org', name: 'Campaign', created_at: '', updated_at: '',
    }), { status: 200, headers: { 'content-type': 'application/json' } }))
    vi.stubGlobal('fetch', fetchMock)

    await api.getFolder('folder-1')

    const init = (fetchMock.mock.calls[0] as unknown as [string, RequestInit])[1]
    const headers = new Headers(init.headers)
    expect(headers.get('Authorization')).toBeNull()
    expect(headers.get('X-Chitra-Org-ID')).toBe('local-org')
    expect(headers.get('X-Chitra-User-ID')).toBe('local-user')
  })
})
