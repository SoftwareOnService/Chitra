import { ArrowUpRight, FolderClosed } from 'lucide-react'
import { Card, CardContent } from '@/components/ui/card'
import type { Folder } from '@/lib/api'

export function FolderCard({ folder, onOpen }: { folder: Folder; onOpen: (folder: Folder) => void }) {
  return (
    <Card className="gap-0 rounded-[14px] bg-secondary/45 py-0 shadow-none ring-border/80 transition-colors hover:bg-secondary/80">
      <CardContent className="p-0">
        <button
          type="button"
          className="flex aspect-[4/3] w-full cursor-pointer flex-col justify-between rounded-[14px] p-4 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
          onClick={() => onOpen(folder)}
        >
          <div className="flex items-start justify-between">
            <span className="flex size-11 items-center justify-center rounded-xl bg-primary/10 text-primary">
              <FolderClosed className="size-5" />
            </span>
            <ArrowUpRight className="size-4 text-muted-foreground" />
          </div>
          <div className="flex min-w-0 flex-col gap-1">
            <span className="truncate text-sm font-medium" title={folder.name}>{folder.name}</span>
            <span className="text-xs text-muted-foreground">Folder</span>
          </div>
        </button>
      </CardContent>
    </Card>
  )
}
