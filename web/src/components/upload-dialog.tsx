import { useEffect, useRef, useState, type DragEvent } from 'react'
import { CheckCircle2, FileImage, FileVideo, UploadCloud, XCircle } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/components/ui/dialog'
import { Progress } from '@/components/ui/progress'
import { Spinner } from '@/components/ui/spinner'
import { uploadAsset, validateUpload } from '@/lib/api'
import { formatBytes } from '@/lib/format'
import { cn } from '@/lib/utils'

interface QueueItem {
  id: string
  file: File
  progress: number
  status: 'queued' | 'uploading' | 'complete' | 'error'
  error?: string
  canRetry?: boolean
}

interface UploadDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  folderId: string
  folderName: string
  onUploaded: () => void
}

export function UploadDialog({ open, onOpenChange, folderId, folderName, onUploaded }: UploadDialogProps) {
  const [queue, setQueue] = useState<QueueItem[]>([])
  const [dragging, setDragging] = useState(false)
  const [uploading, setUploading] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (open) {
      setQueue([])
      setUploading(false)
      setDragging(false)
    }
  }, [open, folderId])

  function addFiles(files: File[]) {
    const additions = files.map((file): QueueItem => {
      const validationError = validateUpload(file)
      return {
        id: crypto.randomUUID(),
        file,
        progress: 0,
        status: validationError ? 'error' : 'queued',
        error: validationError ?? undefined,
      }
    })
    setQueue((current) => [...current, ...additions])
  }

  function drop(event: DragEvent) {
    event.preventDefault()
    setDragging(false)
    if (!uploading) addFiles(Array.from(event.dataTransfer.files))
  }

  function updateItem(id: string, update: Partial<QueueItem>) {
    setQueue((current) => current.map((item) => item.id === id ? { ...item, ...update } : item))
  }

  async function startUpload() {
    const pending = queue.filter((item) => item.status === 'queued' || (item.status === 'error' && item.canRetry))
    if (!pending.length) return
    setUploading(true)
    let completedAny = false

    for (const item of pending) {
      updateItem(item.id, { status: 'uploading', progress: 0, error: undefined })
      try {
        await uploadAsset(item.file, folderId, (progress) => updateItem(item.id, { progress }))
        updateItem(item.id, { status: 'complete', progress: 100 })
        completedAny = true
      } catch (reason) {
        updateItem(item.id, {
          status: 'error',
          error: reason instanceof Error ? reason.message : 'Upload failed. Try again.',
          canRetry: true,
        })
      }
    }

    setUploading(false)
    if (completedAny) onUploaded()
  }

  const queuedCount = queue.filter((item) => item.status === 'queued').length
  const completeCount = queue.filter((item) => item.status === 'complete').length
  const retryCount = queue.filter((item) => item.status === 'error' && item.canRetry).length
  const allFinished = queue.length > 0 && queuedCount === 0 && retryCount === 0 && !uploading

  return (
    <Dialog open={open} onOpenChange={(next) => !uploading && onOpenChange(next)}>
      <DialogContent className="flex max-h-[90svh] flex-col overflow-hidden sm:max-w-xl" showCloseButton={!uploading}>
        <DialogHeader className="shrink-0">
          <DialogTitle className="text-xl tracking-tight">Upload to {folderName}</DialogTitle>
          <DialogDescription>Files go directly to secure storage. Chitra creates previews in the background.</DialogDescription>
        </DialogHeader>

        <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto py-1">
          <div
            className={cn(
              'flex min-h-48 flex-col items-center justify-center gap-3 rounded-xl border border-dashed bg-secondary/35 px-6 py-8 text-center transition-colors',
              dragging && 'border-primary bg-primary/5',
            )}
            onDragOver={(event) => { event.preventDefault(); if (!uploading) setDragging(true) }}
            onDragLeave={() => setDragging(false)}
            onDrop={drop}
          >
            <span className="flex size-12 items-center justify-center rounded-2xl bg-primary text-primary-foreground shadow-sm">
              <UploadCloud className="size-6" />
            </span>
            <div className="flex flex-col gap-1">
              <p className="font-medium">Drop photos or videos here</p>
              <p className="text-xs leading-relaxed text-muted-foreground">JPEG, PNG, WebP, GIF, TIFF, HEIC, AVIF, MP4, MOV, WebM, MKV, AVI, or MXF</p>
            </div>
            <input
              ref={inputRef}
              type="file"
              className="hidden"
              multiple
              accept="image/jpeg,image/png,image/webp,image/gif,image/tiff,image/heic,image/heif,image/avif,video/mp4,video/quicktime,video/webm,video/x-matroska,video/x-msvideo,video/mxf"
              onChange={(event) => {
                addFiles(Array.from(event.target.files ?? []))
                event.target.value = ''
              }}
            />
            <Button type="button" variant="outline" onClick={() => inputRef.current?.click()} disabled={uploading}>
              Choose files
            </Button>
          </div>

          {queue.length > 0 && (
            <div className="flex flex-col gap-2">
              <div className="flex items-center justify-between px-1">
                <p className="text-sm font-medium">{queue.length} {queue.length === 1 ? 'file' : 'files'}</p>
                {!uploading && (
                  <Button variant="ghost" size="sm" onClick={() => setQueue([])}>Clear list</Button>
                )}
              </div>
              <div className="flex max-h-56 flex-col gap-2 overflow-y-auto pr-1">
                {queue.map((item) => (
                  <div key={item.id} className="rounded-xl border bg-card p-3">
                    <div className="flex items-center gap-3">
                      <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-secondary text-muted-foreground">
                        {item.file.type.startsWith('video/') ? <FileVideo className="size-4" /> : <FileImage className="size-4" />}
                      </span>
                      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                        <span className="truncate text-sm font-medium" title={item.file.name}>{item.file.name}</span>
                        <span className="text-xs text-muted-foreground">
                          {formatBytes(item.file.size)}
                          {item.status === 'uploading' && ` · ${item.progress}%`}
                          {item.status === 'complete' && ' · Uploaded'}
                        </span>
                      </div>
                      {item.status === 'uploading' && <Spinner className="shrink-0 text-primary" />}
                      {item.status === 'complete' && <CheckCircle2 className="size-5 shrink-0 text-primary" />}
                      {item.status === 'error' && <XCircle className="size-5 shrink-0 text-destructive" />}
                    </div>
                    {(item.status === 'uploading' || item.status === 'complete') && (
                      <Progress className="mt-2.5" value={item.progress} aria-label={`Upload progress for ${item.file.name}`} />
                    )}
                    {item.error && <p className="mt-2 text-xs leading-relaxed text-destructive">{item.error}</p>}
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>

        <DialogFooter className="shrink-0">
          {allFinished ? (
            <Button onClick={() => onOpenChange(false)}>Done{completeCount > 0 ? ` (${completeCount})` : ''}</Button>
          ) : (
            <>
              <Button variant="outline" onClick={() => onOpenChange(false)} disabled={uploading}>Cancel</Button>
              <Button onClick={startUpload} disabled={(!queuedCount && !retryCount) || uploading}>
                {uploading ? <Spinner data-icon="inline-start" /> : <UploadCloud data-icon="inline-start" />}
                {uploading
                  ? 'Uploading…'
                  : queuedCount
                    ? `Upload ${queuedCount} ${queuedCount === 1 ? 'file' : 'files'}`
                    : retryCount
                      ? `Retry ${retryCount} ${retryCount === 1 ? 'upload' : 'uploads'}`
                      : 'Upload files'}
              </Button>
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
