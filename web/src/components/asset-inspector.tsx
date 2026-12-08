import { useState } from 'react'
import { AlertCircle, Copy, Download, FileVideo, FolderInput, Info, LoaderCircle } from 'lucide-react'
import { AssetVisual } from '@/components/asset-visual'
import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Separator } from '@/components/ui/separator'
import {
  Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle,
} from '@/components/ui/sheet'
import { Spinner } from '@/components/ui/spinner'
import type { Asset } from '@/lib/api'
import { fileExtension, formatBytes, formatDate, formatDuration } from '@/lib/format'

interface AssetInspectorProps {
  asset: Asset | null
  folderName?: string
  onOpenChange: (open: boolean) => void
  onDownload: (asset: Asset) => Promise<void>
  onMove: (asset: Asset) => void
  onCopyID: (asset: Asset) => void
}

export function AssetInspector({ asset, folderName, onOpenChange, onDownload, onMove, onCopyID }: AssetInspectorProps) {
  const [downloading, setDownloading] = useState(false)

  async function download() {
    if (!asset) return
    setDownloading(true)
    try {
      await onDownload(asset)
    } finally {
      setDownloading(false)
    }
  }

  return (
    <Sheet open={Boolean(asset)} onOpenChange={onOpenChange}>
      <SheetContent className="w-full gap-0 p-0 sm:max-w-[460px]">
        {asset && (
          <>
            <SheetHeader className="shrink-0 gap-2 border-b px-5 py-5 pr-12">
              <div className="flex items-center gap-2">
                <StatusBadge status={asset.status} />
                <span className="text-xs text-muted-foreground">{fileExtension(asset.filename)}</span>
              </div>
              <SheetTitle className="font-heading text-xl leading-tight tracking-tight break-words">{asset.filename}</SheetTitle>
              <SheetDescription>Asset details and preview</SheetDescription>
            </SheetHeader>

            <ScrollArea className="min-h-0 flex-1">
              <div className="flex flex-col gap-6 p-5">
                <AssetVisual
                  asset={asset}
                  className="aspect-[4/3] w-full rounded-xl border"
                  controls={asset.media_type === 'VIDEO'}
                />

                {['PENDING', 'PROCESSING'].includes(asset.status) && (
                  <Alert>
                    <LoaderCircle className="animate-spin" />
                    <AlertTitle>Making your preview</AlertTitle>
                    <AlertDescription>You can keep browsing. This page will update when processing finishes.</AlertDescription>
                  </Alert>
                )}
                {asset.status === 'FAILED' && (
                  <Alert variant="destructive">
                    <AlertCircle />
                    <AlertTitle>Processing did not finish</AlertTitle>
                    <AlertDescription>The original file is still stored. Check the worker logs for processing details.</AlertDescription>
                  </Alert>
                )}

                <div className="flex gap-2">
                  <Button className="flex-1" onClick={download} disabled={downloading || asset.status === 'PENDING'}>
                    {downloading ? <Spinner data-icon="inline-start" /> : <Download data-icon="inline-start" />}
                    Download original
                  </Button>
                  <Button variant="outline" size="icon" aria-label="Copy asset ID" onClick={() => onCopyID(asset)}>
                    <Copy />
                  </Button>
                </div>

                <Separator />

                <section className="flex flex-col gap-4" aria-labelledby="asset-information">
                  <div className="flex items-center gap-2">
                    <Info className="size-4 text-muted-foreground" />
                    <h3 id="asset-information" className="text-sm font-medium">Information</h3>
                  </div>
                  <dl className="grid grid-cols-[110px_1fr] gap-x-4 gap-y-3 text-sm">
                    <dt className="text-muted-foreground">Type</dt>
                    <dd className="flex items-center gap-1.5 truncate">
                      {asset.media_type === 'VIDEO' && <FileVideo className="size-4 text-muted-foreground" />}
                      {asset.content_type}
                    </dd>
                    <dt className="text-muted-foreground">File size</dt>
                    <dd>{formatBytes(asset.size_bytes)}</dd>
                    {asset.width !== undefined && asset.height !== undefined && (
                      <>
                        <dt className="text-muted-foreground">Dimensions</dt>
                        <dd>{asset.width} × {asset.height} px</dd>
                      </>
                    )}
                    {asset.duration_ms !== undefined && (
                      <>
                        <dt className="text-muted-foreground">Duration</dt>
                        <dd>{formatDuration(asset.duration_ms)}</dd>
                      </>
                    )}
                    <dt className="text-muted-foreground">Location</dt>
                    <dd className="truncate">{folderName ?? 'Current folder'}</dd>
                    <dt className="text-muted-foreground">Uploaded</dt>
                    <dd>{formatDate(asset.created_at)}</dd>
                    <dt className="text-muted-foreground">Asset ID</dt>
                    <dd className="truncate font-mono text-xs" title={asset.id}>{asset.id}</dd>
                  </dl>
                </section>
              </div>
            </ScrollArea>

            <SheetFooter className="shrink-0 border-t bg-background p-4">
              <Button variant="outline" className="w-full" onClick={() => onMove(asset)}>
                <FolderInput data-icon="inline-start" />Move to another folder
              </Button>
            </SheetFooter>
          </>
        )}
      </SheetContent>
    </Sheet>
  )
}
