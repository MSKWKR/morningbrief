import { useState, type FormEvent } from 'react'
import { IS_DEMO } from '../api'
import { t } from '../i18n'
import type { Lang } from '../types'

interface AuthViewProps {
  lang: Lang
  onChangeLang: (l: Lang) => void
  pendingVerifyEmail: string | null
  busy: boolean
  error: string | null
  info: string | null
  onSignIn: (email: string, password: string) => Promise<void>
  onSignUp: (email: string, password: string) => Promise<void>
  onResetPassword: (email: string) => Promise<void>
  onCheckVerified: () => Promise<void>
  onResendVerification: () => Promise<void>
  onSignOut: () => Promise<void>
  onDemoPreset?: (preset: 'demo-en' | 'demo-zh') => void
  onDemoVerifyNow?: () => void
}

export function AuthView({
  lang,
  onChangeLang,
  pendingVerifyEmail,
  busy,
  error,
  info,
  onSignIn,
  onSignUp,
  onResetPassword,
  onCheckVerified,
  onResendVerification,
  onSignOut,
  onDemoPreset,
  onDemoVerifyNow,
}: AuthViewProps) {
  const s = t(lang)
  const [mode, setMode] = useState<'signin' | 'signup'>('signin')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (mode === 'signin') {
      await onSignIn(email, password)
    } else {
      await onSignUp(email, password)
    }
  }

  return (
    <div className="auth-wrap">
      <div className="auth-card">
        <div className="auth-brand">
          <div style={{ display: 'flex', alignItems: 'center', gap: '0.6rem' }}>
            <img src="./icon-192.png" alt="moku" className="wordmark-mark" style={{ width: '2rem', height: '2rem', borderRadius: '0.5rem' }} />
            <h1 className="auth-title">moku</h1>
          </div>
          <button
            type="button"
            className="ghost-btn"
            onClick={() => onChangeLang(lang === 'zh-TW' ? 'en' : 'zh-TW')}
          >
            {lang === 'zh-TW' ? 'English' : '繁體中文'}
          </button>
        </div>
        <p className="auth-sub">{s.tagline}</p>

        {error && <div className="error-msg" role="alert">{error}</div>}
        {info && <div className="info-msg">{info}</div>}

        {pendingVerifyEmail ? (
          <div>
            <h2 style={{ margin: '0 0 0.5rem', fontFamily: 'var(--serif)', fontSize: '1.3rem' }}>
              {s.verifyTitle}
            </h2>
            <p style={{ margin: '0 0 1.1rem', color: 'var(--muted)' }}>
              {s.verifyBody(pendingVerifyEmail)}
            </p>
            {IS_DEMO && onDemoVerifyNow && (
              <div className="demo-box">
                <p className="demo-box-title">{s.demoVerifyHint}</p>
                <button type="button" className="primary-btn" style={{ width: '100%' }} onClick={onDemoVerifyNow}>
                  {s.demoVerifyNow}
                </button>
              </div>
            )}
            <div style={{ display: 'flex', flexDirection: 'column', gap: '0.55rem' }}>
              <button type="button" className="primary-btn" disabled={busy} onClick={() => void onCheckVerified()}>
                {s.verifyCheck}
              </button>
              <button type="button" className="secondary-btn" disabled={busy} onClick={() => void onResendVerification()}>
                {s.verifyResend}
              </button>
              <button type="button" className="link-btn" onClick={() => void onSignOut()}>
                {s.signOut}
              </button>
            </div>
          </div>
        ) : (
          <>
            {IS_DEMO && onDemoPreset && (
              <div className="demo-box">
                <p className="demo-box-title">{s.demoQuickTitle}</p>
                <div className="demo-btn-stack">
                  <button type="button" className="primary-btn" onClick={() => onDemoPreset('demo-zh')}>
                    {s.demoReaderZH}
                  </button>
                  <button type="button" className="secondary-btn" onClick={() => onDemoPreset('demo-en')}>
                    {s.demoReaderEN}
                  </button>
                </div>
              </div>
            )}

            {IS_DEMO && (
              <p style={{ margin: '0 0 0.8rem', fontSize: '0.86rem', color: 'var(--muted)' }}>
                {s.demoOrCustom}
              </p>
            )}

            <form onSubmit={handleSubmit}>
              <div className="field">
                <label htmlFor="auth-email">{s.email}</label>
                <input
                  id="auth-email"
                  type="email"
                  required
                  autoComplete="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                />
              </div>
              <div className="field">
                <label htmlFor="auth-password">{s.password}</label>
                <input
                  id="auth-password"
                  type="password"
                  required
                  minLength={6}
                  autoComplete={mode === 'signin' ? 'current-password' : 'new-password'}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
              </div>
              <button type="submit" className="primary-btn" style={{ width: '100%' }} disabled={busy}>
                {mode === 'signin' ? s.signIn : s.signUp}
              </button>
            </form>

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: '1rem', flexWrap: 'wrap', gap: '0.5rem' }}>
              <button
                type="button"
                className="link-btn"
                onClick={() => setMode(mode === 'signin' ? 'signup' : 'signin')}
              >
                {mode === 'signin' ? s.switchToSignUp : s.switchToSignIn}
              </button>
              {mode === 'signin' && !IS_DEMO && (
                <button
                  type="button"
                  className="link-btn"
                  disabled={!email || busy}
                  onClick={() => void onResetPassword(email)}
                >
                  {s.forgotPassword}
                </button>
              )}
            </div>
          </>
        )}
      </div>
    </div>
  )
}
