import { useEffect, useState } from 'react'
import { FileWarning, Image as ImageIcon, LoaderCircle, Play } from 'lucide-react'
import type { Asset } from '@/lib/api'
import { getPreviewURL } from '@/lib/api'
import { formatDuration } from '@/lib/format'
import { cn } from '@/lib/utils'

export function usePreviewURL(asset: Asset) {
  const [url, setUrl] = useState<string>()
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    let active = true
    setUrl(undefined)
    setFailed(false)
    if (asset.status !== 'READY') return

    getPreviewURL({ id: asset.id, updated_at: asset.updated_at }).then((result) => {
      if (active) setUrl(result)
    }).catch(() => {
      if (active) setFailed(true)
    })
    return () => { active = false }
  }, [asset.id, asset.status, asset.updated_at])

  return { url, failed }
}

interface AssetVisualProps {
  asset: Asset
  className?: string
  controls?: boolean
  showBadges?: boolean
}

export function AssetVisual({ asset, className, controls = false, showBadges = false }: AssetVisualProps) {
  const { url, failed } = usePreviewURL(asset)
  const isReady = asset.status === 'READY'

  return (
    <div className={cn('media-placeholder relative flex items-center justify-center overflow-hidden bg-muted', className)}>
      {isReady && url && asset.media_type === 'IMAGE' && (
        <img className="size-full object-cover" src={url} alt={asset.filename} loading="lazy" />
      )}
      {isReady && url && asset.media_type === 'VIDEO' && (
        <video
          className="size-full object-cover"
          src={url}
          controls={controls}
          muted={!controls}
          playsInline
          preload="metadata"
        />
      )}
      {isReady && !url && !failed && (
        <LoaderCircle className="size-6 animate-spin text-muted-foreground" aria-label="Loading preview" />
      )}
      {(failed || (!isReady && asset.status === 'FAILED')) && (
        <div className="flex flex-col items-center gap-2 px-4 text-center text-muted-foreground">
          <FileWarning className="size-7" />
          {asset.status === 'FAILED' && <span className="text-xs">Preview unavailable</span>}
        </div>
      )}
      {!isReady && asset.status !== 'FAILED' && (
        <div className="flex flex-col items-center gap-2 text-muted-foreground">
          {asset.media_type === 'IMAGE' ? <ImageIcon className="size-7" /> : <Play className="size-7" />}
          <LoaderCircle className="size-4 animate-spin" />
        </div>
      )}
      {showBadges && (
        <>
          <span className="absolute top-2.5 left-2.5 rounded-md bg-background/90 px-2 py-1 text-[11px] font-medium text-foreground shadow-sm backdrop-blur-sm">
            {asset.media_type === 'IMAGE' ? 'Image' : 'Video'}
          </span>
          {asset.media_type === 'VIDEO' && (
            <span className="absolute right-2.5 bottom-2.5 flex items-center gap-1 rounded-md bg-foreground/80 px-2 py-1 text-[11px] font-medium text-background">
              <Play className="size-3 fill-current" />
              {formatDuration(asset.duration_ms)}
            </span>
          )}
        </>
      )}
    </div>
  )
}
