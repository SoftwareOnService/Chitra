import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import type { User } from 'oidc-client-ts'
import { Brand } from '@/components/brand'
import { SignInPage } from '@/components/sign-in-page'
import { Spinner } from '@/components/ui/spinner'
import { oidcEnabled, signInWithEmail, signInWithGoogle, signOut, userManager } from '@/lib/auth'

interface AuthState {
  user: User | null
  oidc: boolean
  signOut: () => Promise<void>
}

const AuthContext = createContext<AuthState>({
  user: null,
  oidc: false,
  signOut: async () => {},
})

export function useAuth() {
  return useContext(AuthContext)
}

type Status = 'loading' | 'authenticated' | 'unauthenticated'

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<Status>(oidcEnabled ? 'loading' : 'authenticated')
  const [user, setUser] = useState<User | null>(null)

  useEffect(() => {
    const manager = userManager
    if (!manager) return
    let active = true

    const sync = (next: User | null) => {
      if (!active) return
      setUser(next)
      setStatus(next && !next.expired ? 'authenticated' : 'unauthenticated')
    }

    const onUserLoaded = (next: User) => sync(next)
    const onUserUnloaded = () => sync(null)
    const onTokenExpired = () => sync(null)
    const onSilentRenewError = () => sync(null)
    const onUnauthorized = () => sync(null)

    manager.getUser().then(sync).catch(() => sync(null))
    manager.events.addUserLoaded(onUserLoaded)
    manager.events.addUserUnloaded(onUserUnloaded)
    manager.events.addAccessTokenExpired(onTokenExpired)
    manager.events.addSilentRenewError(onSilentRenewError)
    window.addEventListener('chitra:unauthorized', onUnauthorized)

    return () => {
      active = false
      manager.events.removeUserLoaded(onUserLoaded)
      manager.events.removeUserUnloaded(onUserUnloaded)
      manager.events.removeAccessTokenExpired(onTokenExpired)
      manager.events.removeSilentRenewError(onSilentRenewError)
      window.removeEventListener('chitra:unauthorized', onUnauthorized)
    }
  }, [])

  const value = useMemo<AuthState>(() => ({ user, oidc: oidcEnabled, signOut }), [user])

  if (status === 'loading') {
    return (
      <div className="flex min-h-svh flex-col items-center justify-center gap-4 bg-background">
        <Brand />
        <span className="flex items-center gap-2 text-sm text-muted-foreground">
          <Spinner />
          Checking your session…
        </span>
      </div>
    )
  }

  if (status === 'unauthenticated') {
    return <SignInPage onGoogle={signInWithGoogle} onEmail={signInWithEmail} />
  }

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
