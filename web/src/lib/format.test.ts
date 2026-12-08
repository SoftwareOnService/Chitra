import { describe, expect, it } from 'vitest'
import { fileExtension, formatBytes, formatDuration, statusLabel } from '@/lib/format'

describe('formatBytes', () => {
  it('formats binary file sizes', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(1024)).toBe('1.0 KB')
    expect(formatBytes(101 * 1024 * 1024)).toBe('101 MB')
  })
})

describe('media formatting', () => {
  it('formats durations without hours', () => {
    expect(formatDuration(125_000)).toBe('2:05')
    expect(formatDuration()).toBe('0:00')
  })

  it('provides readable status labels and extensions', () => {
    expect(statusLabel('READY')).toBe('Ready')
    expect(statusLabel('PENDING')).toBe('Queued')
    expect(fileExtension('campaign.final.jpg')).toBe('JPG')
  })
})
