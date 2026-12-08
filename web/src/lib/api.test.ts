import { describe, expect, it } from 'vitest'
import { validateUpload } from '@/lib/api'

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
