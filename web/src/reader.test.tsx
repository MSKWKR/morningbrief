import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { BriefView } from './components/BriefView'
import { SettingsView } from './components/SettingsView'
import { demoBackend } from './demo'
import { settingsFor } from './preferences'

describe('reading a morning edition', () => {
  const container = document.createElement('div')
  let root: ReturnType<typeof createRoot>
  beforeEach(() => {
    vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
    const storage = new Map<string, string>()
    vi.stubGlobal('localStorage', {
      getItem: (key: string) => storage.get(key),
      setItem: (key: string, value: string) => storage.set(key, value),
    })
    root = createRoot(container)
  })
  afterEach(() => {
    act(() => root.unmount())
    vi.unstubAllGlobals()
  })

  it('opens a sample only on first visit and respects sign-out and saved preferences', () => {
    demoBackend.initialSession('zh-TW')
    const profile = demoBackend.getMe()
    expect(profile.lang).toBe('zh-TW')
    const settings = settingsFor(profile)
    expect(settings).not.toHaveProperty('uid')
    expect(settings).not.toHaveProperty('push_devices')
    demoBackend.updateSettings({ ...settings, theme: 'dark' })
    expect(demoBackend.initialSession('en')?.uid).toBe(profile.uid)
    expect(demoBackend.getMe().theme).toBe('dark')
    demoBackend.signOut()
    expect(demoBackend.initialSession('en')).toBeNull()
  })

  it('filters the feed and passes the displayed story to save and read actions', () => {
    demoBackend.initialSession('en')
    const brief = demoBackend.getBrief()
    const onRead = vi.fn()
    const onSave = vi.fn()
    // The Go API encodes unused advice slices as null.
    brief.weather[0].advice = { wear: ['Jacket'], bring: null, comparison: null, headline: '' }
    act(() => root.render(
      <BriefView brief={brief} loading={false} lang="en" error={null} onSelectDate={vi.fn()}
        onRetry={vi.fn()} onOpenArticle={vi.fn()} onToggleRead={onRead} onToggleBookmark={onSave} />
    ))
    expect(container.querySelector('.forecast')?.textContent).toContain('Jacket')
    const tabs = container.querySelectorAll<HTMLButtonElement>('.filters button')
    act(() => tabs[2].click())
    const section = brief.sections[1]
    expect(container.querySelectorAll('.story')).toHaveLength(section.items.length)
    expect(container.querySelector('.story h2')?.textContent).toBe(section.items[0].title)
    container.querySelector<HTMLButtonElement>('[aria-label="Save"]')!.click()
    container.querySelector<HTMLButtonElement>('[aria-label="Mark read"]')!.click()
    expect(onRead).toHaveBeenCalledWith(section.items[0])
    expect(onSave).toHaveBeenCalledWith(section.items[0])
    act(() => tabs[0].click())
    expect(container.querySelectorAll('.story')).toHaveLength(brief.sections.flatMap(s => s.items).length)
  })

  it('shows a single notification setup button until a device is enabled, without leaving unsaved changes', async () => {
    demoBackend.initialSession('en')
    const config = demoBackend.getConfig()
    const profile = { ...demoBackend.getMe(), push_enabled: false, push_devices: 0 }

    let subscribed: object | null = null
    vi.stubGlobal('Notification', { requestPermission: vi.fn() })
    vi.stubGlobal('PushManager', function PushManager() {})
    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      value: { ready: Promise.resolve({ pushManager: { getSubscription: vi.fn(() => Promise.resolve(subscribed)) } }) },
    })

    const onEnablePush = vi.fn().mockImplementation(async () => {
      subscribed = { endpoint: 'https://web.push.apple.com/Q123' }
    })
    await act(async () => {
      root.render(
        <SettingsView
          profile={profile}
          config={config}
          onSave={vi.fn()}
          onEnablePush={onEnablePush}
          onDisablePush={vi.fn()}
          onTestPush={vi.fn()}
          onSignOut={vi.fn()}
        />,
      )
    })

    // First-time view: only the single Enable button, no separate daily toggle or time input yet.
    expect(container.querySelector('#push-time')).toBeNull()
    const enableBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Enable morning notifications'),
    )
    expect(enableBtn).toBeTruthy()

    // Re-render with server-updated profile after enabling: reveals time + test button, no save bar.
    await act(async () => {
      enableBtn!.click()
    })
    expect(onEnablePush).toHaveBeenCalledTimes(1)

    await act(async () => {
      root.render(
        <SettingsView
          profile={{ ...profile, push_enabled: true, push_devices: 1 }}
          config={config}
          onSave={vi.fn()}
          onEnablePush={onEnablePush}
          onDisablePush={vi.fn()}
          onTestPush={vi.fn()}
          onSignOut={vi.fn()}
        />,
      )
    })

    expect(container.querySelector('#push-time')).not.toBeNull()
    expect(container.textContent).toContain('Send test notification')
    expect(container.querySelector('.save-bar')).toBeNull()
  })

  it('strips non-http(s) hrefs from stories as defense in depth', () => {
    demoBackend.initialSession('en')
    const brief = demoBackend.getBrief()
    const badBrief = {
      ...brief,
      sections: [
        {
          ...brief.sections[0],
          items: [
            { ...brief.sections[0].items[0], url: 'javascript:alert(1)' },
            { ...brief.sections[0].items[0], id: 9999, url: 'https://example.com/ok' },
          ],
        },
      ],
    }
    act(() =>
      root.render(
        <BriefView
          brief={badBrief}
          loading={false}
          lang="en"
          error={null}
          onSelectDate={vi.fn()}
          onRetry={vi.fn()}
          onOpenArticle={vi.fn()}
          onToggleRead={vi.fn()}
          onToggleBookmark={vi.fn()}
        />,
      ),
    )
    const links = container.querySelectorAll<HTMLAnchorElement>('.story a')
    expect(links).toHaveLength(2)
    expect(links[0].getAttribute('href')).toBeNull()
    expect(links[1].getAttribute('href')).toBe('https://example.com/ok')
  })
})
