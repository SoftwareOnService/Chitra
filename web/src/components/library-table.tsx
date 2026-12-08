import { Download, Folder, FolderInput, MoreHorizontal } from 'lucide-react'
import { AssetVisual } from '@/components/asset-visual'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from '@/components/ui/table'
import type { Asset, Folder as FolderType } from '@/lib/api'
import { fileExtension, formatBytes, formatDate } from '@/lib/format'

interface LibraryTableProps {
  folders: FolderType[]
  assets: Asset[]
  onOpenFolder: (folder: FolderType) => void
  onOpenAsset: (asset: Asset) => void
  onDownload: (asset: Asset) => void
  onMove: (asset: Asset) => void
}

export function LibraryTable({ folders, assets, onOpenFolder, onOpenAsset, onDownload, onMove }: LibraryTableProps) {
  return (
    <div className="overflow-x-auto rounded-xl border bg-card">
      <Table>
        <TableHeader>
          <TableRow className="bg-secondary/40 hover:bg-secondary/40">
            <TableHead className="w-[48%] pl-4">Name</TableHead>
            <TableHead>Status</TableHead>
            <TableHead>Size</TableHead>
            <TableHead>Added</TableHead>
            <TableHead className="w-12"><span className="sr-only">Actions</span></TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {folders.map((folder) => (
            <TableRow key={folder.id} className="cursor-pointer" onClick={() => onOpenFolder(folder)}>
              <TableCell className="pl-4">
                <div className="flex items-center gap-3">
                  <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
                    <Folder className="size-4" />
                  </span>
                  <div className="flex min-w-0 flex-col">
                    <span className="truncate font-medium">{folder.name}</span>
                    <span className="text-xs text-muted-foreground">Folder</span>
                  </div>
                </div>
              </TableCell>
              <TableCell className="text-muted-foreground">—</TableCell>
              <TableCell className="text-muted-foreground">—</TableCell>
              <TableCell className="text-muted-foreground">{formatDate(folder.created_at)}</TableCell>
              <TableCell />
            </TableRow>
          ))}
          {assets.map((asset) => (
            <TableRow key={asset.id} className="cursor-pointer" onClick={() => onOpenAsset(asset)}>
              <TableCell className="pl-4">
                <div className="flex items-center gap-3">
                  <AssetVisual asset={asset} className="size-10 shrink-0 rounded-lg" />
                  <div className="flex min-w-0 flex-col">
                    <span className="truncate font-medium" title={asset.filename}>{asset.filename}</span>
                    <span className="text-xs text-muted-foreground">{fileExtension(asset.filename)}</span>
                  </div>
                </div>
              </TableCell>
              <TableCell><StatusBadge status={asset.status} /></TableCell>
              <TableCell className="whitespace-nowrap text-muted-foreground">{formatBytes(asset.size_bytes)}</TableCell>
              <TableCell className="whitespace-nowrap text-muted-foreground">{formatDate(asset.created_at)}</TableCell>
              <TableCell onClick={(event) => event.stopPropagation()}>
                <DropdownMenu>
                  <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${asset.filename}`} />}>
                    <MoreHorizontal />
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuGroup>
                      <DropdownMenuItem onClick={() => onOpenAsset(asset)}>View details</DropdownMenuItem>
                      <DropdownMenuItem onClick={() => onDownload(asset)}>
                        <Download />Download original
                      </DropdownMenuItem>
                      <DropdownMenuItem onClick={() => onMove(asset)}>
                        <FolderInput />Move to folder
                      </DropdownMenuItem>
                    </DropdownMenuGroup>
                  </DropdownMenuContent>
                </DropdownMenu>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
