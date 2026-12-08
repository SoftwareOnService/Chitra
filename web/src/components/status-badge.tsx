import { Badge } from '@/components/ui/badge'
import { Spinner } from '@/components/ui/spinner'
import type { AssetStatus } from '@/lib/api'
import { statusLabel } from '@/lib/format'

export function StatusBadge({ status }: { status: AssetStatus }) {
  if (status === 'READY') return <Badge variant="secondary">{statusLabel(status)}</Badge>
  if (status === 'FAILED') return <Badge variant="destructive">{statusLabel(status)}</Badge>
  return (
    <Badge variant="outline" className="gap-1.5">
      <Spinner className="size-3" />
      {statusLabel(status)}
    </Badge>
  )
}
