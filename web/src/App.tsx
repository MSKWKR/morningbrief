import { useCallback, useEffect, useState } from 'react'
import type { Auth, User as FirebaseUser } from 'firebase/auth'
import { Bookmark, Moon, Newspaper, Settings, Sun } from 'lucide-react'
import { applyAppearance, settingsFor } from './preferences'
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
  const [uiLang, setUiLang] = useState<Lang>(navigator.language.startsWith('zh') ? 'zh-TW' : 'en')
  const [demoSession, setDemoSession] = useState(() => IS_DEMO ? demoBackend.initialSession(uiLang) : null)
  const [updating, setUpdating] = useState(false)
  const [authReady, setAuthReady] = useState(IS_DEMO)
  const [authBusy, setAuthBusy] = useState(false)
  const [authError, setAuthError] = useState<string | null>(null)
  const [authInfo, setAuthInfo] = useState<string | null>(null)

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

  useEffect(() => {
    document.documentElement.lang = uiLang === 'zh-TW' ? 'zh-Hant-TW' : 'en'
  }, [uiLang])

  useEffect(() => {
    if (profile) setUiLang(profile.lang)
    if (tab !== 'settings' || !profile) applyAppearance(profile ?? { theme: 'auto', text_size: 1 })
  }, [profile, tab])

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
        // Keep the Firebase instance so getIdToken remains available.
        setFbUser(reloaded)
        setAuthInfo(null)
        if (!reloaded.emailVerified) {
          setAuthError(uiLang === 'zh-TW' ? '尚未偵測到驗證完成，請點擊信中連結後再試。' : 'Email still unverified. Click the link in your inbox, then try again.')
        }
      }
    } catch (err) {
      setAuthError(err instanceof Error ? err.message : t(uiLang).errorLoad)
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
    } else {
      // Clear cached API responses so a subsequent user on a shared device never sees stale data.
      if (typeof caches !== 'undefined') {
        await caches.delete('moku-api-cache').catch(() => {})
      }
      // Best-effort unsubscribe Web Push while we still hold a valid auth token.
      if (fbUser) {
        try {
          const endpoint = await unsubscribeBrowserPush()
          if (endpoint) {
            const token = await fbUser.getIdToken()
            await api.unsubscribePush(token, endpoint)
          }
        } catch {
          // Never block sign-out on push cleanup failure.
        }
      }
      if (fbAuth) {
        await firebaseSignOut(fbAuth)
      }
    }
    setProfile(null)
    setBrief(null)
    setBookmarks([])
    setTab('today')
    setSelectedDate('')
    window.scrollTo(0, 0)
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

  const navigate = (next: Tab) => {
    setTab(next)
    setToast(null)
    if (next === 'today') setSelectedDate('')
    window.scrollTo(0, 0)
  }

  const quickChange = async (change: Partial<Pick<SettingsUpdate, 'theme' | 'lang'>>) => {
    if (!profile || updating) return
    setUpdating(true)
    try {
      const token = await getToken()
      setProfile(await api.updateSettings(token, { ...settingsFor(profile), ...change }))
    } catch {
      showToast(t(uiLang).saveError)
    } finally {
      setUpdating(false)
    }
  }

  const s = t(uiLang)
  const tabs = [
    { id: 'today', label: s.navToday, Icon: Newspaper },
    { id: 'saved', label: s.navSaved, Icon: Bookmark },
    { id: 'settings', label: s.navSettings, Icon: Settings },
  ] as const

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
    )
  }

  return (
    <div className="app-shell">
      <header className="masthead">
        <button className="wordmark" onClick={() => navigate('today')}>moku</button>
        {IS_DEMO && <span className="demo-label" title={s.protoBanner}>{s.demo}</span>}
        {tab !== 'settings' && profile && (
          <div className="shortcuts">
            <button disabled={updating} className="moon" aria-label={s.themeDark}
              onClick={() => void quickChange({ theme: 'dark' })}><Moon /></button>
            <button disabled={updating} className="sun" aria-label={s.themeLight}
              onClick={() => void quickChange({ theme: 'light' })}><Sun /></button>
            <button disabled={updating} onClick={() => void quickChange({ lang: uiLang === 'zh-TW' ? 'en' : 'zh-TW' })}>
              {uiLang === 'zh-TW' ? 'English' : '繁體中文'}
            </button>
          </div>
        )}
      </header>
      {offline && <div className="offline-bar">{s.offlineNotice}</div>}

      <main className="main-col">
        {tab === 'today' && (
          <BriefView
            key={brief?.date}
            brief={brief}
            lang={uiLang}
            loading={loadingBrief}
            error={briefError}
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

      <nav className="bottom-nav" aria-label={s.navigation}>
        {tabs.map(({ id, label, Icon }) => (
          <button key={id} aria-current={tab === id ? 'page' : undefined} onClick={() => navigate(id)}>
            <Icon aria-hidden="true" />
            {label}
          </button>
        ))}
      </nav>

      {toast && (
        <div className="toast" role="status">
          {toast}
        </div>
      )}
    </div>
  )
}
