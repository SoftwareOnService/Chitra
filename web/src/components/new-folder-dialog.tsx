import { useEffect, useState, type FormEvent } from 'react'
import { FolderPlus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/components/ui/dialog'
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { api, type Folder } from '@/lib/api'

interface NewFolderDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  parentId: string
  parentName: string
  onCreated: (folder: Folder) => void
}

export function NewFolderDialog({ open, onOpenChange, parentId, parentName, onCreated }: NewFolderDialogProps) {
  const [name, setName] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (open) {
      setName('')
      setError('')
    }
  }, [open])

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!name.trim()) {
      setError('Enter a folder name.')
      return
    }
    setBusy(true)
    setError('')
    try {
      const folder = await api.createFolder(parentId, name.trim())
      onCreated(folder)
      onOpenChange(false)
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not create the folder.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !busy && onOpenChange(next)}>
      <DialogContent className="sm:max-w-md" showCloseButton={!busy}>
        <form onSubmit={submit} className="flex flex-col gap-5">
          <DialogHeader>
            <span className="mb-1 flex size-10 items-center justify-center rounded-xl bg-primary/10 text-primary">
              <FolderPlus className="size-5" />
            </span>
            <DialogTitle className="text-xl tracking-tight">Create a folder</DialogTitle>
            <DialogDescription>Add a new place for assets inside {parentName}.</DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <Field data-invalid={Boolean(error) || undefined}>
              <FieldLabel htmlFor="folder-name">Folder name</FieldLabel>
              <Input
                id="folder-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder="e.g. Summer campaign"
                maxLength={255}
                aria-invalid={Boolean(error) || undefined}
                autoFocus
              />
              <FieldDescription>You can upload photos and videos after creating it.</FieldDescription>
              {error && <FieldError>{error}</FieldError>}
            </Field>
          </FieldGroup>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={busy}>Cancel</Button>
            <Button type="submit" disabled={busy || !name.trim()}>
              {busy && <Spinner data-icon="inline-start" />}
              Create folder
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
