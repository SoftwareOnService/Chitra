import type { AssetStatus } from '@/lib/api'

export function formatBytes(bytes: number) {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1)
  const value = bytes / 1024 ** index
  return `${value >= 10 || index === 0 ? value.toFixed(0) : value.toFixed(1)} ${units[index]}`
}

export function formatDate(value: string) {
  return new Intl.DateTimeFormat('en', {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  }).format(new Date(value))
}

export function formatDuration(milliseconds = 0) {
  const seconds = Math.floor(milliseconds / 1000)
  const minutes = Math.floor(seconds / 60)
  return `${minutes}:${String(seconds % 60).padStart(2, '0')}`
}

export function statusLabel(status: AssetStatus) {
  switch (status) {
    case 'READY': return 'Ready'
    case 'PENDING': return 'Queued'
    case 'PROCESSING': return 'Processing'
    case 'FAILED': return 'Needs attention'
  }
}

export function fileExtension(filename: string) {
  return filename.split('.').pop()?.toUpperCase() ?? 'FILE'
}
