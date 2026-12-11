import { useState, type FormEvent } from 'react'
import { ArrowRight, Check, Folder, Image as ImageIcon, Mail, Play } from 'lucide-react'
import { Brand } from '@/components/brand'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Spinner } from '@/components/ui/spinner'

interface SignInPageProps {
  onGoogle: () => Promise<void>
  onEmail: (email?: string) => Promise<void>
  googleEnabled?: boolean
  emailEnabled?: boolean
}

function GoogleMark() {
  return (
    <svg className="size-[18px]" viewBox="0 0 24 24" aria-hidden="true">
      <path fill="#4285F4" d="M23.49 12.27c0-.79-.07-1.54-.19-2.27H12v4.51h6.47a5.53 5.53 0 0 1-2.4 3.58v3h3.86c2.26-2.09 3.56-5.17 3.56-8.82Z" />
      <path fill="#34A853" d="M12 24c3.24 0 5.96-1.08 7.93-2.91l-3.86-3c-1.08.72-2.45 1.16-4.07 1.16-3.13 0-5.78-2.11-6.73-4.96H1.29v3.09A11.99 11.99 0 0 0 12 24Z" />
      <path fill="#FBBC05" d="M5.27 14.29a7.2 7.2 0 0 1 0-4.58V6.62H1.29a12 12 0 0 0 0 10.76l3.98-3.09Z" />
      <path fill="#EA4335" d="M12 4.75c1.77 0 3.35.61 4.6 1.8l3.42-3.42C17.95 1.19 15.24 0 12 0A11.99 11.99 0 0 0 1.29 6.62l3.98 3.09C6.22 6.86 8.87 4.75 12 4.75Z" />
    </svg>
  )
}

export function SignInPage({ onGoogle, onEmail, googleEnabled = true, emailEnabled = true }: SignInPageProps) {
  const [busy, setBusy] = useState<'google' | 'email' | null>(null)
  const [email, setEmail] = useState('')
  const [error, setError] = useState('')

  async function start(provider: 'google' | 'email') {
    setBusy(provider)
    setError('')
    try {
      await (provider === 'google' ? onGoogle() : onEmail(email))
    } catch (reason) {
      setBusy(null)
      setError(reason instanceof Error ? reason.message : 'Could not start the sign-in flow. Try again.')
    }
  }

  function handleEmailSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void start('email')
  }

  return (
    <div className="relative grid min-h-svh overflow-hidden bg-background lg:grid-cols-[1.05fr_1fr]">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 opacity-70"
        style={{
          backgroundImage:
            'radial-gradient(60rem 40rem at -10% -20%, color-mix(in oklch, var(--primary) 16%, transparent), transparent 60%), radial-gradient(40rem 30rem at 110% 120%, color-mix(in oklch, var(--chart-2) 18%, transparent), transparent 60%)',
        }}
      />

      <main className="relative z-10 flex flex-col px-6 py-8 sm:px-10 lg:px-16 lg:py-12">
        <Brand />
        <div className="flex flex-1 items-center py-12">
          <div className="w-full max-w-[27rem]">
            <div className="mb-5 inline-flex items-center gap-2 rounded-full border bg-card/70 px-3 py-1 text-[11px] font-medium tracking-wide text-muted-foreground backdrop-blur">
              <span className="size-1.5 rounded-full bg-primary" />
              ATELIER STUDIO · PRIVATE LIBRARY
            </div>
            <h1 className="font-heading text-[2.6rem] leading-[1.02] font-medium tracking-[-0.05em] text-balance sm:text-[3.1rem]">
              Every original, exactly where it belongs.
            </h1>
            <p className="mt-4 max-w-md text-sm leading-relaxed text-muted-foreground">
              Sign in to review originals, share previews, and keep your studio&apos;s library in sync across the team.
            </p>

            <div className="mt-8 flex flex-col gap-3">
              {googleEnabled && (
                <Button
                  type="button"
                  variant="outline"
                  className="h-11 w-full justify-center gap-3 bg-card text-sm font-medium shadow-sm"
                  disabled={busy !== null}
                  aria-busy={busy === 'google'}
                  onClick={() => void start('google')}
                >
                  {busy === 'google' ? <Spinner /> : <GoogleMark />}
                  Continue with Google
                  {busy !== 'google' && <ArrowRight className="ml-auto size-4 text-muted-foreground" />}
                </Button>
              )}
              {googleEnabled && emailEnabled && (
                <div className="relative my-1 flex items-center">
                  <div className="w-full border-t" />
                  <span className="shrink-0 bg-background px-3 text-[11px] uppercase tracking-wider text-muted-foreground">
                    or with email &amp; password
                  </span>
                  <div className="w-full border-t" />
                </div>
              )}
              {emailEnabled && (
                <form onSubmit={handleEmailSubmit} className="flex flex-col gap-2.5">
                  <div className="flex flex-col gap-1.5">
                    <Label htmlFor="signin-email" className="text-xs font-medium text-muted-foreground">
                      Email or username
                    </Label>
                    <Input
                      id="signin-email"
                      type="text"
                      autoComplete="username"
                      placeholder="name@company.com"
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      disabled={busy !== null}
                      className="h-11 bg-card"
                    />
                  </div>
                  <Button
                    type="submit"
                    className="h-11 w-full justify-center gap-2 text-sm font-medium"
                    disabled={busy !== null}
                    aria-busy={busy === 'email'}
                  >
                    {busy === 'email' ? <Spinner /> : <Mail className="size-4" />}
                    Continue with email &amp; password
                    {busy !== 'email' && <ArrowRight className="ml-auto size-4 opacity-70" />}
                  </Button>
                </form>
              )}
            </div>

            {error && (
              <p role="alert" className="mt-4 rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs leading-relaxed text-destructive">
                {error}
              </p>
            )}

            <div className="mt-10 flex flex-col gap-2.5 border-t pt-5 text-xs text-muted-foreground">
              <p className="flex items-center gap-2">
                <Check className="size-3.5 text-primary" />
                Single sign-on secured by Zitadel and your identity provider.
              </p>
              <p className="flex items-center gap-2">
                <Check className="size-3.5 text-primary" />
                Originals stay private. Previews are shared only with your team.
              </p>
            </div>
          </div>
        </div>
        <p className="text-[11px] text-muted-foreground">
          Need access? Ask your studio administrator to invite your work account.
        </p>
      </main>

      <aside className="relative z-10 hidden p-4 lg:block lg:p-6">
        <div className="relative flex h-full flex-col overflow-hidden rounded-[1.75rem] bg-[oklch(0.235_0.055_267)] p-8 text-white">
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-0 opacity-[0.16]"
            style={{
              backgroundImage:
                'linear-gradient(to right, white 1px, transparent 1px), linear-gradient(to bottom, white 1px, transparent 1px)',
              backgroundSize: '56px 56px',
            }}
          />
          <div
            aria-hidden="true"
            className="pointer-events-none absolute -top-24 -right-16 size-80 rounded-full blur-3xl"
            style={{ background: 'color-mix(in oklch, var(--chart-2) 55%, transparent)' }}
          />

          <div className="relative flex items-center justify-between text-[11px] tracking-[0.18em] text-white/55">
            <span>LIBRARY / 2026</span>
            <span className="flex items-center gap-1.5 rounded-full border border-white/15 px-2.5 py-1">
              <span className="size-1.5 rounded-full bg-emerald-300" />
              SYNCED
            </span>
          </div>

          <div className="relative flex flex-1 items-center justify-center py-8">
            <div className="relative h-[19rem] w-full max-w-[22rem]">
              <div className="absolute top-4 left-0 w-[74%] -rotate-6 rounded-2xl border border-white/15 bg-white/[0.07] p-3 shadow-2xl backdrop-blur">
                <div
                  className="flex aspect-[4/3] items-center justify-center rounded-xl"
                  style={{ background: 'linear-gradient(135deg, oklch(0.78 0.13 195), oklch(0.55 0.17 267))' }}
                >
                  <ImageIcon className="size-8 text-white/85" />
                </div>
                <div className="mt-3 flex items-center justify-between text-xs">
                  <span className="truncate font-medium">hero-campaign.jpg</span>
                  <span className="rounded-full bg-white/15 px-2 py-0.5 text-[10px] tracking-wide">READY</span>
                </div>
              </div>

              <div className="absolute top-24 right-0 w-[68%] rotate-[5deg] rounded-2xl border border-white/15 bg-white/[0.09] p-3 shadow-2xl backdrop-blur">
                <div
                  className="relative flex aspect-video items-center justify-center rounded-xl"
                  style={{ background: 'linear-gradient(135deg, oklch(0.7 0.14 80), oklch(0.55 0.16 25))' }}
                >
                  <span className="flex size-10 items-center justify-center rounded-full bg-white/20 backdrop-blur">
                    <Play className="size-4 fill-white text-white" />
                  </span>
                </div>
                <div className="mt-3 flex items-center justify-between text-xs">
                  <span className="truncate font-medium">launch-film.mp4</span>
                  <span className="rounded-full bg-emerald-300/20 px-2 py-0.5 text-[10px] tracking-wide text-emerald-200">PREVIEW</span>
                </div>
              </div>

              <div className="absolute bottom-2 left-4 flex items-center gap-2.5 rounded-xl border border-white/15 bg-white/10 px-3.5 py-2.5 text-xs shadow-xl backdrop-blur">
                <Folder className="size-4 text-white/70" />
                <span className="font-medium">Campaign / Launch</span>
                <span className="text-white/45">18 assets</span>
              </div>
            </div>
          </div>

          <div className="relative flex items-end justify-between gap-6 border-t border-white/10 pt-5">
            <p className="max-w-[16rem] font-heading text-lg leading-snug tracking-[-0.02em] text-white/90">
              Originals stay private. Previews stay fast.
            </p>
            <span className="text-[10px] tracking-[0.16em] text-white/45">CHITRA</span>
          </div>
        </div>
      </aside>
    </div>
  )
}
