import { useCallback, useEffect, useState } from 'react'
import type { Auth, User as FirebaseUser } from 'firebase/auth'
import { api, IS_DEMO } from './api'
import { AuthView } from './components/AuthView'
import { BookmarksView } from './components/BookmarksView'
import { BriefView } from './components/BriefView'
import { SettingsView } from './components/SettingsView'
import { demoBackend } from './demo'
import {
  firebaseReloadUser,
  firebaseResendVerification,
  firebaseResetPassword,
  firebaseSignIn,
  firebaseSignOut,
  firebaseSignUp,
  initFirebaseAuth,
  subscribeAuth,
} from './firebase'
import { t } from './i18n'
import { subscribeBrowserPush, unsubscribeBrowserPush } from './push'
import type {
  AppConfig,
  ArticleItem,
  BookmarkItem,
  BriefResponse,
  Lang,
  SettingsUpdate,
  UserProfile,
} from './types'

type Tab = 'today' | 'saved' | 'settings'

export function App() {
  const [config, setConfig] = useState<AppConfig | null>(null)
  const [fbAuth, setFbAuth] = useState<Auth | null>(null)
  const [fbUser, setFbUser] = useState<FirebaseUser | null>(null)
  const [demoSession, setDemoSession] = useState(() => (IS_DEMO ? demoBackend.getCurrentSession() : null))
  const [authReady, setAuthReady] = useState(IS_DEMO)
  const [authBusy, setAuthBusy] = useState(false)
  const [authError, setAuthError] = useState<string | null>(null)
  const [authInfo, setAuthInfo] = useState<string | null>(null)
  const [uiLang, setUiLang] = useState<Lang>('zh-TW')

  const [profile, setProfile] = useState<UserProfile | null>(null)
  const [tab, setTab] = useState<Tab>('today')
  const [brief, setBrief] = useState<BriefResponse | null>(null)
  const [selectedDate, setSelectedDate] = useState('')
  const [bookmarks, setBookmarks] = useState<BookmarkItem[]>([])
  const [loadingBrief, setLoadingBrief] = useState(false)
  const [briefError, setBriefError] = useState<string | null>(null)
  const [offline, setOffline] = useState(typeof navigator !== 'undefined' ? !navigator.onLine : false)
  const [toast, setToast] = useState<string | null>(null)

  const showToast = useCallback((msg: string) => {
    setToast(msg)
    window.setTimeout(() => setToast((cur) => (cur === msg ? null : cur)), 2400)
  }, [])

  // Online/offline listeners
  useEffect(() => {
    const onOnline = () => setOffline(false)
    const onOffline = () => setOffline(true)
    window.addEventListener('online', onOnline)
    window.addEventListener('offline', onOffline)
    return () => {
      window.removeEventListener('online', onOnline)
      window.removeEventListener('offline', onOffline)
    }
  }, [])

  // Load config & initialize Firebase in prod mode
  useEffect(() => {
    let unsub: (() => void) | undefined
    void api
      .getConfig()
      .then((cfg) => {
        setConfig(cfg)
        if (!IS_DEMO) {
          const auth = initFirebaseAuth(cfg.firebase)
          setFbAuth(auth)
          unsub = subscribeAuth(auth, (u) => {
            setFbUser(u)
            setAuthReady(true)
          })
        }
      })
      .catch((err) => {
        setAuthError(err instanceof Error ? err.message : 'Failed to load server config')
        setAuthReady(true)
      })
    return () => unsub?.()
  }, [])

  const getToken = useCallback(async (): Promise<string> => {
    if (IS_DEMO) return 'demo-token'
    if (!fbUser) throw new Error('Not signed in')
    return fbUser.getIdToken()
  }, [fbUser])

  const isAuthenticatedAndVerified = IS_DEMO
    ? Boolean(demoSession && demoSession.verified)
    : Boolean(fbUser && fbUser.emailVerified)

  const pendingVerifyEmail = IS_DEMO
    ? demoSession && !demoSession.verified
      ? demoSession.email
      : null
    : fbUser && !fbUser.emailVerified
      ? fbUser.email
      : null

  // Apply user's reading theme & text size
  useEffect(() => {
    if (!profile) return
    setUiLang(profile.lang)
    document.documentElement.lang = profile.lang === 'zh-TW' ? 'zh-Hant-TW' : 'en'
    document.documentElement.dataset.size = String(profile.text_size)
    if (profile.theme === 'auto') {
      delete document.documentElement.dataset.theme
    } else {
      document.documentElement.dataset.theme = profile.theme
    }
  }, [profile])

  const loadData = useCallback(
    async (date?: string) => {
      if (!isAuthenticatedAndVerified) return
      setLoadingBrief(true)
      setBriefError(null)
      try {
        const token = await getToken()
        const [me, br, bms] = await Promise.all([
          api.getMe(token),
          api.getBrief(token, date),
          api.listBookmarks(token),
        ])
        setProfile(me)
        setBrief(br)
        setBookmarks(bms)
      } catch (err) {
        const msg = err instanceof Error ? err.message : t(uiLang).errorLoad
        setBriefError(msg)
      } finally {
        setLoadingBrief(false)
      }
    },
    [getToken, isAuthenticatedAndVerified, uiLang],
  )

  useEffect(() => {
    if (isAuthenticatedAndVerified) {
      void loadData(selectedDate || undefined)
    } else {
      setProfile(null)
      setBrief(null)
      setBookmarks([])
    }
  }, [isAuthenticatedAndVerified, selectedDate, loadData])

  // Auth handlers
  const handleSignIn = async (email: string, password: string) => {
    setAuthBusy(true)
    setAuthError(null)
    setAuthInfo(null)
    try {
      if (IS_DEMO) {
        setDemoSession(demoBackend.signIn(email, password))
      } else if (fbAuth) {
        await firebaseSignIn(fbAuth, email, password)
      }
    } catch (err) {
      setAuthError(err instanceof Error ? err.message : 'Sign-in failed')
    } finally {
      setAuthBusy(false)
    }
  }

  const handleSignUp = async (email: string, password: string) => {
    setAuthBusy(true)
    setAuthError(null)
    setAuthInfo(null)
    try {
      if (IS_DEMO) {
        setDemoSession(demoBackend.signUp(email, password, uiLang))
      } else if (fbAuth) {
        await firebaseSignUp(fbAuth, email, password)
      }
    } catch (err) {
      setAuthError(err instanceof Error ? err.message : 'Sign-up failed')
    } finally {
      setAuthBusy(false)
    }
  }

  const handleResetPassword = async (email: string) => {
    if (!fbAuth) return
    setAuthBusy(true)
    setAuthError(null)
    try {
      await firebaseResetPassword(fbAuth, email)
      setAuthInfo(t(uiLang).resetSent)
    } catch (err) {
      setAuthError(err instanceof Error ? err.message : 'Reset failed')
    } finally {
      setAuthBusy(false)
    }
  }

  const handleCheckVerified = async () => {
    setAuthBusy(true)
    setAuthError(null)
    try {
      if (IS_DEMO) {
        setDemoSession(demoBackend.getCurrentSession())
      } else if (fbUser) {
        const reloaded = await firebaseReloadUser(fbUser)
        await reloaded.getIdToken(true)
        setFbUser({ ...reloaded } as FirebaseUser)
        if (!reloaded.emailVerified) {
          setAuthError(uiLang === 'zh-TW' ? '尚未偵測到驗證完成，請點擊信中連結後再試。' : 'Email still unverified. Click the link in your inbox, then try again.')
        }
      }
    } finally {
      setAuthBusy(false)
    }
  }

  const handleResendVerification = async () => {
    if (IS_DEMO) {
      setAuthInfo(t(uiLang).verifyResent)
      return
    }
    if (!fbUser) return
    setAuthBusy(true)
    try {
      await firebaseResendVerification(fbUser)
      setAuthInfo(t(uiLang).verifyResent)
    } catch (err) {
      setAuthError(err instanceof Error ? err.message : 'Could not resend email')
    } finally {
      setAuthBusy(false)
    }
  }

  const handleSignOut = async () => {
    setAuthError(null)
    setAuthInfo(null)
    if (IS_DEMO) {
      demoBackend.signOut()
      setDemoSession(null)
    } else if (fbAuth) {
      await firebaseSignOut(fbAuth)
    }
    setTab('today')
    setSelectedDate('')
  }

  // Reader actions
  const updateArticleLocal = (id: number, patch: Partial<ArticleItem>) => {
    setBrief((prev) =>
      prev
        ? {
            ...prev,
            sections: prev.sections.map((sec) => ({
              ...sec,
              items: sec.items.map((it) => (it.id === id ? { ...it, ...patch } : it)),
            })),
          }
        : prev,
    )
  }

  const handleToggleRead = async (article: ArticleItem) => {
    const next = !article.is_read
    updateArticleLocal(article.id, { is_read: next })
    try {
      const token = await getToken()
      await api.setArticleRead(token, article.id, next)
    } catch {
      updateArticleLocal(article.id, { is_read: !next })
    }
  }

  const handleOpenArticle = (article: ArticleItem) => {
    if (!article.is_read) {
      void handleToggleRead(article)
    }
  }

  const handleToggleBookmark = async (article: ArticleItem) => {
    const next = !article.is_bookmarked
    updateArticleLocal(article.id, { is_bookmarked: next })
    try {
      const token = await getToken()
      await api.toggleBookmark(token, article, next)
      const bms = await api.listBookmarks(token)
      setBookmarks(bms)
    } catch {
      updateArticleLocal(article.id, { is_bookmarked: !next })
    }
  }

  const handleRemoveBookmark = async (articleID: number) => {
    setBookmarks((prev) => prev.filter((b) => b.article_id !== articleID))
    updateArticleLocal(articleID, { is_bookmarked: false })
    try {
      const token = await getToken()
      await api.removeBookmark(token, articleID)
    } catch {
      void loadData(selectedDate || undefined)
    }
  }

  // Settings & push actions
  const handleSaveSettings = async (upd: SettingsUpdate) => {
    const token = await getToken()
    const nextProfile = await api.updateSettings(token, upd)
    setProfile(nextProfile)
    showToast(t(nextProfile.lang).savedToast)
    const nextBrief = await api.getBrief(token, selectedDate || undefined)
    setBrief(nextBrief)
  }

  const handleEnablePush = async () => {
    const token = await getToken()
    if (IS_DEMO) {
      await api.subscribePush(token, { endpoint: 'https://demo.invalid/push' })
    } else {
      if (!config?.vapidPublicKey) throw new Error('Server VAPID key not ready')
      const sub = await subscribeBrowserPush(config.vapidPublicKey)
      await api.subscribePush(token, sub)
    }
    const me = await api.getMe(token)
    setProfile(me)
  }

  const handleDisablePush = async () => {
    const token = await getToken()
    if (IS_DEMO) {
      await api.unsubscribePush(token, 'https://demo.invalid/push')
    } else {
      const endpoint = await unsubscribeBrowserPush()
      if (endpoint) await api.unsubscribePush(token, endpoint)
    }
    const me = await api.getMe(token)
    setProfile(me)
  }

  const handleTestPush = async () => {
    const token = await getToken()
    await api.testPush(token)
    showToast(t(uiLang).pushTestSent)
  }

  const s = t(uiLang)

  if (!authReady) {
    return (
      <div className="auth-wrap">
        <div className="auth-card" style={{ textAlign: 'center' }}>
          <h1 className="auth-title">moku</h1>
        </div>
      </div>
    )
  }

  if (!isAuthenticatedAndVerified) {
    return (
      <>
        {IS_DEMO && <div className="proto-bar">{s.protoBanner}</div>}
        <AuthView
          lang={uiLang}
          onChangeLang={setUiLang}
          pendingVerifyEmail={pendingVerifyEmail}
          busy={authBusy}
          error={authError}
          info={authInfo}
          onSignIn={handleSignIn}
          onSignUp={handleSignUp}
          onResetPassword={handleResetPassword}
          onCheckVerified={handleCheckVerified}
          onResendVerification={handleResendVerification}
          onSignOut={handleSignOut}
          onDemoPreset={
            IS_DEMO
              ? (preset) => {
                  setAuthError(null)
                  setDemoSession(demoBackend.signInPreset(preset))
                }
              : undefined
          }
          onDemoVerifyNow={
            IS_DEMO
              ? () => {
                  setDemoSession(demoBackend.verifyCurrent())
                }
              : undefined
          }
        />
      </>
    )
  }

  return (
    <div className="app-shell">
      {IS_DEMO && <div className="proto-bar">{s.protoBanner}</div>}
      {offline && <div className="offline-bar">{s.offlineNotice}</div>}

      <header className="masthead">
        <div className="masthead-inner">
          <button type="button" className="wordmark" onClick={() => setTab('today')}>
            <img src="./icon-192.png" alt="" className="wordmark-mark" />
            <span>moku</span>
          </button>
          <nav className="masthead-nav" aria-label="Primary">
            <button
              type="button"
              className={`nav-pill${tab === 'today' ? ' active' : ''}`}
              onClick={() => setTab('today')}
            >
              {s.navToday}
            </button>
            <button
              type="button"
              className={`nav-pill${tab === 'saved' ? ' active' : ''}`}
              onClick={() => setTab('saved')}
            >
              {s.navSaved}
            </button>
            <button
              type="button"
              className={`nav-pill${tab === 'settings' ? ' active' : ''}`}
              onClick={() => setTab('settings')}
            >
              {s.navSettings}
            </button>
          </nav>
        </div>
      </header>

      <main className="main-col">
        {tab === 'today' && (
          <BriefView
            brief={brief}
            lang={uiLang}
            loading={loadingBrief}
            error={briefError}
            selectedDate={selectedDate}
            onSelectDate={setSelectedDate}
            onRetry={() => void loadData(selectedDate || undefined)}
            onToggleRead={(a) => void handleToggleRead(a)}
            onOpenArticle={handleOpenArticle}
            onToggleBookmark={(a) => void handleToggleBookmark(a)}
          />
        )}

        {tab === 'saved' && (
          <BookmarksView
            bookmarks={bookmarks}
            lang={uiLang}
            onRemove={(id) => void handleRemoveBookmark(id)}
          />
        )}

        {tab === 'settings' && profile && config && (
          <SettingsView
            key={profile.uid + profile.lang + profile.topics.join(',')}
            profile={profile}
            config={config}
            onSave={handleSaveSettings}
            onEnablePush={handleEnablePush}
            onDisablePush={handleDisablePush}
            onTestPush={handleTestPush}
            onSignOut={handleSignOut}
          />
        )}
      </main>

      <nav className="bottom-nav" aria-label="Mobile navigation">
        <button
          type="button"
          className={`bottom-nav-btn${tab === 'today' ? ' active' : ''}`}
          onClick={() => setTab('today')}
        >
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
            <path d="M4 5h16M4 12h16M4 19h10" strokeLinecap="round" />
          </svg>
          <span>{s.navToday}</span>
        </button>
        <button
          type="button"
          className={`bottom-nav-btn${tab === 'saved' ? ' active' : ''}`}
          onClick={() => setTab('saved')}
        >
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
            <path d="M6 4h12v16l-6-4-6 4V4z" strokeLinejoin="round" />
          </svg>
          <span>{s.navSaved}</span>
        </button>
        <button
          type="button"
          className={`bottom-nav-btn${tab === 'settings' ? ' active' : ''}`}
          onClick={() => setTab('settings')}
        >
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
            <circle cx="12" cy="12" r="3" />
            <path d="M12 2v3M12 19v3M4.2 4.2l2.1 2.1M17.7 17.7l2.1 2.1M2 12h3M19 12h3M4.2 19.8l2.1-2.1M17.7 6.3l2.1-2.1" strokeLinecap="round" />
          </svg>
          <span>{s.navSettings}</span>
        </button>
      </nav>

      {toast && (
        <div className="toast" role="status">
          {toast}
        </div>
      )}
    </div>
  )
}
