import { cn } from '@/lib/utils'

export function Brand({ compact = false, className }: { compact?: boolean; className?: string }) {
  return (
    <div className={cn('flex items-center gap-2.5', className)}>
      <svg className="size-8 shrink-0" viewBox="0 0 32 32" fill="none" aria-hidden="true">
        <rect width="32" height="32" rx="9" fill="var(--primary)" />
        <path d="M9 10.25A1.25 1.25 0 0 1 10.25 9h5.5v6H9v-4.75Z" fill="white" />
        <path d="M17.5 9h4.25A1.25 1.25 0 0 1 23 10.25V15h-5.5V9Z" fill="white" fillOpacity=".55" />
        <path d="M9 17h6v6h-4.75A1.25 1.25 0 0 1 9 21.75V17Z" fill="white" fillOpacity=".55" />
        <path d="M17.5 17H23v4.75A1.25 1.25 0 0 1 21.75 23H17.5v-6Z" fill="white" />
      </svg>
      {!compact && (
        <span className="font-heading text-[1.45rem] font-semibold tracking-[-0.045em]">chitra</span>
      )}
    </div>
  )
}
