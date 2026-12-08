import { useEffect, useState, type FormEvent } from 'react'
import { FolderInput } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/components/ui/dialog'
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { api, type Asset, type Folder } from '@/lib/api'

interface MoveAssetDialogProps {
  asset: Asset | null
  folders: Folder[]
  onOpenChange: (open: boolean) => void
  onMoved: () => void
}

export function MoveAssetDialog({ asset, folders, onOpenChange, onMoved }: MoveAssetDialogProps) {
  const [targetId, setTargetId] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (asset) {
      setTargetId('')
      setError('')
    }
  }, [asset])

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!asset) return
    if (!targetId.trim()) {
      setError('Enter a destination folder ID.')
      return
    }
    if (targetId.trim() === asset.folder_id) {
      setError('Choose a different folder.')
      return
    }
    setBusy(true)
    setError('')
    try {
      await api.moveAsset(asset.id, targetId.trim())
      onMoved()
      onOpenChange(false)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not move the asset.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={Boolean(asset)} onOpenChange={(next) => !busy && onOpenChange(next)}>
      <DialogContent className="sm:max-w-md" showCloseButton={!busy}>
        <form onSubmit={submit} className="flex flex-col gap-5">
          <DialogHeader>
            <span className="mb-1 flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary">
              <FolderInput className="size-5" />
            </span>
            <DialogTitle className="text-xl tracking-tight">Move asset</DialogTitle>
            <DialogDescription className="truncate">Choose a new home for {asset?.filename}.</DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <Field data-invalid={Boolean(error) || undefined}>
              <FieldLabel htmlFor="target-folder">Destination folder ID</FieldLabel>
              <Input
                id="target-folder"
                value={targetId}
                onChange={(event) => setTargetId(event.target.value)}
                placeholder="Paste a folder ID"
                aria-invalid={Boolean(error) || undefined}
              />
              <FieldDescription>Permissions will synchronize before the asset appears in its new folder.</FieldDescription>
              {error && <FieldError>{error}</FieldError>}
            </Field>
            {folders.length > 0 && (
              <Field>
                <FieldLabel>Known folders</FieldLabel>
                <div className="flex max-h-36 flex-wrap gap-2 overflow-y-auto">
                  {folders.map((folder) => (
                    <Button
                      key={folder.id}
                      type="button"
                      variant="secondary"
                      size="sm"
                      disabled={folder.id === asset?.folder_id}
                      onClick={() => setTargetId(folder.id)}
                    >
                      {folder.name}
                    </Button>
                  ))}
                </div>
              </Field>
            )}
          </FieldGroup>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={busy}>Cancel</Button>
            <Button type="submit" disabled={busy || !targetId.trim()}>
              {busy && <Spinner data-icon="inline-start" />}
              Move asset
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
