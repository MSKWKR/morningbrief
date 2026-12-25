import { beforeEach, describe, expect, it } from 'vitest'
import { demoBackend } from './demo'

function installMemoryStorage() {
  const map = new Map<string, string>()
  const storage: Storage = {
    get length() {
      return map.size
    },
    clear: () => map.clear(),
    getItem: (k: string) => map.get(k) ?? null,
    key: (i: number) => Array.from(map.keys())[i] ?? null,
    removeItem: (k: string) => {
      map.delete(k)
    },
    setItem: (k: string, v: string) => {
      map.set(k, String(v))
    },
  }
  Object.defineProperty(globalThis, 'localStorage', { value: storage, configurable: true })
}

describe('demoBackend multi-user isolation', () => {
  beforeEach(() => {
    installMemoryStorage()
  })

  it('keeps user preferences, topics, and bookmarks isolated per account', () => {
    demoBackend.signInPreset('demo-zh')
    const zhMe = demoBackend.getMe()
    expect(zhMe.lang).toBe('zh-TW')
    expect(zhMe.weather_places[0].district).toBe('內湖區')

    const zhBrief = demoBackend.getBrief()
    expect(zhBrief.sections.length).toBeGreaterThan(0)
    const firstStory = zhBrief.sections[0].items[0]
    demoBackend.toggleBookmark(firstStory, true)
    expect(demoBackend.listBookmarks()).toHaveLength(1)

    // Switch to English demo user: must have separate bookmarks, language, and district.
    demoBackend.signInPreset('demo-en')
    const enMe = demoBackend.getMe()
    expect(enMe.lang).toBe('en')
    expect(enMe.weather_places[0].district).toBe('大安區')
    expect(demoBackend.listBookmarks()).toHaveLength(0)

    // Update EN user's brief length to compact (3 stories max per topic)
    demoBackend.updateSettings({
      ...enMe,
      brief_length: 'compact',
      topics: ['cyber', 'tech'],
    })
    const enBrief = demoBackend.getBrief()
    expect(enBrief.sections.map((s) => s.id)).toEqual(['cyber', 'tech'])
    for (const sec of enBrief.sections) {
      expect(sec.items.length).toBeLessThanOrEqual(3)
    }

    // Switch back to zh-TW user: bookmark and topics remain intact
    demoBackend.signInPreset('demo-zh')
    expect(demoBackend.listBookmarks()).toHaveLength(1)
    expect(demoBackend.getMe().lang).toBe('zh-TW')
  })

  it('supports local sign-up and simulated email verification', () => {
    const sess = demoBackend.signUp('newuser@example.com', 'secret123', 'zh-TW')
    expect(sess.verified).toBe(false)
    const verified = demoBackend.verifyCurrent()
    expect(verified?.verified).toBe(true)
    expect(demoBackend.getMe().email).toBe('newuser@example.com')
  })
})
