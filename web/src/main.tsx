import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import { AuthProvider } from '@/components/auth-provider'
import { setAccessTokenProvider } from '@/lib/api'
import { getAccessToken, userManager } from '@/lib/auth'
import { CALLBACK_PATH, SILENT_CALLBACK_PATH } from '@/lib/auth-config'

async function bootstrap() {
  if (userManager) {
    setAccessTokenProvider(getAccessToken)

    if (window.location.pathname === CALLBACK_PATH) {
      try {
        await userManager.signinRedirectCallback()
        window.history.replaceState({}, '', '/')
      } catch (error) {
        console.error('OIDC sign-in callback failed', error)
        window.history.replaceState({}, '', '/')
      }
    } else if (window.location.pathname === SILENT_CALLBACK_PATH) {
      await userManager.signinSilentCallback()
      return
    }
  }

  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <AuthProvider>
        <App />
      </AuthProvider>
    </StrictMode>,
  )
}

void bootstrap()
