import { Copy, Download, FolderInput, MoreHorizontal } from 'lucide-react'
import { AssetVisual } from '@/components/asset-visual'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle, CardAction,
} from '@/components/ui/card'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import type { Asset } from '@/lib/api'
import { fileExtension, formatBytes, formatDate } from '@/lib/format'

interface AssetCardProps {
  asset: Asset
  onOpen: (asset: Asset) => void
  onDownload: (asset: Asset) => void
  onMove: (asset: Asset) => void
  onCopyID: (asset: Asset) => void
}

export function AssetCard({ asset, onOpen, onDownload, onMove, onCopyID }: AssetCardProps) {
  return (
    <Card className="asset-card gap-0 rounded-[14px] py-0 shadow-none transition-[box-shadow,transform] hover:-translate-y-0.5 hover:shadow-[0_12px_30px_-18px_color-mix(in_oklch,var(--foreground)_35%,transparent)] motion-reduce:hover:translate-y-0">
      <CardContent className="p-0">
        <button
          type="button"
          className="block w-full cursor-pointer rounded-t-[14px] text-left outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
          onClick={() => onOpen(asset)}
          aria-label={`Open ${asset.filename}`}
        >
          <AssetVisual asset={asset} className="aspect-[4/3] w-full rounded-t-[13px]" showBadges />
        </button>
      </CardContent>
      <CardHeader className="gap-1 px-3.5 py-3.5">
        <CardTitle className="min-w-0 text-sm">
          <button
            type="button"
            className="block w-full cursor-pointer truncate text-left font-medium outline-none hover:text-primary focus-visible:text-primary"
            onClick={() => onOpen(asset)}
            title={asset.filename}
          >
            {asset.filename}
          </button>
        </CardTitle>
        <CardDescription className="flex items-center gap-1.5 text-xs">
          <span>{fileExtension(asset.filename)}</span>
          <span aria-hidden="true">·</span>
          <span>{formatBytes(asset.size_bytes)}</span>
        </CardDescription>
        <CardAction>
          <DropdownMenu>
            <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${asset.filename}`} />}>
              <MoreHorizontal />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              <DropdownMenuGroup>
                <DropdownMenuItem onClick={() => onOpen(asset)}>View details</DropdownMenuItem>
                <DropdownMenuItem onClick={() => onDownload(asset)}>
                  <Download />Download original
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => onMove(asset)}>
                  <FolderInput />Move to folder
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => onCopyID(asset)}>
                  <Copy />Copy asset ID
                </DropdownMenuItem>
              </DropdownMenuGroup>
            </DropdownMenuContent>
          </DropdownMenu>
        </CardAction>
      </CardHeader>
      <CardFooter className="justify-between gap-2 border-border/70 bg-transparent px-3.5 py-2.5">
        <StatusBadge status={asset.status} />
        <span className="text-xs text-muted-foreground">{formatDate(asset.created_at)}</span>
      </CardFooter>
    </Card>
  )
}
