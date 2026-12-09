import { CircleAlert, Clock3, Folder, HardDrive, LayoutGrid, LogOut, Plus, Upload } from 'lucide-react'
import { Brand } from '@/components/brand'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import type { Folder as FolderType } from '@/lib/api'
import { formatBytes } from '@/lib/format'
import { cn } from '@/lib/utils'

export type LibraryScope = 'ALL' | 'ACTIVE' | 'FAILED'

interface WorkspaceSidebarProps {
  folders: FolderType[]
  currentFolderId: string
  rootFolderId: string
  scope: LibraryScope
  activeCount: number
  failedCount: number
  totalBytes: number
  connected: boolean
  userName: string
  userInitials: string
  authModeLabel: string
  onSignOut?: () => void
  onNavigate: (folder: FolderType) => void
  onRoot: () => void
  onScope: (scope: LibraryScope) => void
  onUpload: () => void
  onNewFolder: () => void
}

export function WorkspaceSidebar(props: WorkspaceSidebarProps) {
  const {
    folders, currentFolderId, rootFolderId, scope, activeCount, failedCount,
    totalBytes, connected, userName, userInitials, authModeLabel, onSignOut,
    onNavigate, onRoot, onScope, onUpload, onNewFolder,
  } = props

  const scopeItems = [
    { id: 'ALL' as const, label: 'All assets', icon: LayoutGrid, count: undefined },
    { id: 'ACTIVE' as const, label: 'In progress', icon: Clock3, count: activeCount },
    { id: 'FAILED' as const, label: 'Needs attention', icon: CircleAlert, count: failedCount },
  ]

  return (
    <div className="flex h-full flex-col bg-sidebar px-4 py-5">
      <Brand className="px-2" />
      <div className="mt-7 flex items-center gap-3 rounded-xl border bg-card p-3">
        <Avatar className="size-9 rounded-lg">
          <AvatarFallback className="rounded-lg bg-primary/10 font-heading font-semibold text-primary">AS</AvatarFallback>
        </Avatar>
        <div className="flex min-w-0 flex-1 flex-col">
          <span className="truncate text-sm font-medium">Atelier Studio</span>
          <span className="truncate text-xs text-muted-foreground">Creative workspace</span>
        </div>
        <Badge variant="secondary" className="px-1.5 text-[10px]">{authModeLabel}</Badge>
      </div>

      <div className="mt-7 flex flex-col gap-1">
        <p className="mb-1.5 px-2 text-xs font-medium text-muted-foreground">Workspace</p>
        {scopeItems.map((item) => (
          <button
            key={item.id}
            type="button"
            className={cn(
              'flex h-9 cursor-pointer items-center gap-2.5 rounded-lg px-2.5 text-sm outline-none transition-colors hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring',
              scope === item.id ? 'bg-sidebar-accent font-medium text-sidebar-foreground' : 'text-muted-foreground',
            )}
            onClick={() => onScope(item.id)}
          >
            <item.icon className="size-4" />
            <span>{item.label}</span>
            {item.count !== undefined && item.count > 0 && (
              <span className="ml-auto text-xs tabular-nums text-muted-foreground">{item.count}</span>
            )}
          </button>
        ))}
      </div>

      <div className="mt-7 flex min-h-0 flex-1 flex-col">
        <div className="mb-1.5 flex items-center justify-between px-2">
          <p className="text-xs font-medium text-muted-foreground">Folders</p>
          <Button variant="ghost" size="icon-xs" aria-label="Create folder" onClick={onNewFolder}>
            <Plus />
          </Button>
        </div>
        <button
          type="button"
          className={cn(
            'flex h-9 cursor-pointer items-center gap-2.5 rounded-lg px-2.5 text-sm outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring',
            currentFolderId === rootFolderId ? 'text-foreground' : 'text-muted-foreground',
          )}
          onClick={onRoot}
        >
          <Folder className="size-4" />
          <span className="truncate">Library root</span>
        </button>
        <div className="mt-0.5 flex flex-col gap-0.5 overflow-y-auto">
          {folders.filter((folder) => folder.id !== rootFolderId).map((folder) => (
            <button
              key={folder.id}
              type="button"
              className={cn(
                'flex h-9 cursor-pointer items-center gap-2.5 rounded-lg px-2.5 text-sm outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring',
                currentFolderId === folder.id ? 'bg-sidebar-accent font-medium text-foreground' : 'text-muted-foreground',
              )}
              onClick={() => onNavigate(folder)}
            >
              <Folder className="size-4 shrink-0" />
              <span className="truncate">{folder.name}</span>
            </button>
          ))}
        </div>
      </div>

      <div className="mt-5 flex flex-col gap-4">
        <Button variant="outline" className="w-full" onClick={onUpload}>
          <Upload data-icon="inline-start" />Upload assets
        </Button>
        <div className="rounded-xl bg-secondary/60 p-3.5">
          <div className="flex items-center gap-2 text-sm font-medium">
            <HardDrive className="size-4 text-muted-foreground" />
            {formatBytes(totalBytes)}
          </div>
          <p className="mt-1 text-xs leading-relaxed text-muted-foreground">Original files in the open folder</p>
        </div>
        <Separator />
        <div className="flex items-center gap-2.5 px-1">
          <Avatar className="size-8">
            <AvatarFallback className="bg-foreground text-xs text-background">{userInitials}</AvatarFallback>
          </Avatar>
          <div className="flex min-w-0 flex-1 flex-col">
            <span className="truncate text-xs font-medium">{userName}</span>
            <span className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
              <span className={cn('size-1.5 rounded-full', connected ? 'bg-primary' : 'bg-destructive')} />
              {connected ? 'API connected' : 'API offline'}
            </span>
          </div>
          {onSignOut && (
            <Button variant="ghost" size="icon-xs" aria-label="Sign out" title="Sign out" onClick={onSignOut}>
              <LogOut />
            </Button>
          )}
        </div>
      </div>
    </div>
  )
}
