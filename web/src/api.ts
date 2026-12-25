import { demoBackend } from './demo'
import type {
  AppConfig,
  ArticleItem,
  BookmarkItem,
  BriefResponse,
  SettingsUpdate,
  UserProfile,
} from './types'

export const IS_DEMO = import.meta.env.MODE === 'demo'

export class ApiError extends Error {
  code: string
  status: number
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

async function req<T>(path: string, token: string | null, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = {
    ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
  }
  const resp = await fetch(path, { ...init, headers })
  const data = await resp.json().catch(() => ({}))
  if (!resp.ok) {
    throw new ApiError(
      resp.status,
      (data as { error?: string }).error || 'error',
      (data as { message?: string }).message || `HTTP ${resp.status}`,
    )
  }
  return data as T
}

export const api = {
  async getConfig(): Promise<AppConfig> {
    if (IS_DEMO) return demoBackend.getConfig()
    return req<AppConfig>('/api/config', null)
  },

  async getMe(token: string): Promise<UserProfile> {
    if (IS_DEMO) return demoBackend.getMe()
    return req<UserProfile>('/api/me', token)
  },

  async updateSettings(token: string, upd: SettingsUpdate): Promise<UserProfile> {
    if (IS_DEMO) return demoBackend.updateSettings(upd)
    return req<UserProfile>('/api/me/settings', token, {
      method: 'PUT',
      body: JSON.stringify(upd),
    })
  },

  async getBrief(token: string, date?: string): Promise<BriefResponse> {
    if (IS_DEMO) return demoBackend.getBrief(date)
    const qs = date ? `?date=${encodeURIComponent(date)}` : ''
    return req<BriefResponse>(`/api/brief${qs}`, token)
  },

  async setArticleRead(token: string, articleID: number, read: boolean): Promise<void> {
    if (IS_DEMO) {
      demoBackend.setRead(articleID, read)
      return
    }
    await req(`/api/articles/${articleID}/read`, token, {
      method: read ? 'POST' : 'DELETE',
    })
  },

  async listBookmarks(token: string): Promise<BookmarkItem[]> {
    if (IS_DEMO) return demoBackend.listBookmarks()
    const res = await req<{ bookmarks: BookmarkItem[] }>('/api/bookmarks', token)
    return res.bookmarks
  },

  async toggleBookmark(token: string, article: ArticleItem, save: boolean): Promise<void> {
    if (IS_DEMO) {
      demoBackend.toggleBookmark(article, save)
      return
    }
    await req(`/api/bookmarks/${article.id}`, token, {
      method: save ? 'POST' : 'DELETE',
    })
  },

  async removeBookmark(token: string, articleID: number): Promise<void> {
    if (IS_DEMO) {
      demoBackend.removeBookmark(articleID)
      return
    }
    await req(`/api/bookmarks/${articleID}`, token, { method: 'DELETE' })
  },

  async subscribePush(token: string, sub: PushSubscriptionJSON): Promise<void> {
    if (IS_DEMO) {
      demoBackend.setPushDevice(true)
      return
    }
    await req('/api/push/subscribe', token, {
      method: 'POST',
      body: JSON.stringify(sub),
    })
  },

  async unsubscribePush(token: string, endpoint: string): Promise<void> {
    if (IS_DEMO) {
      demoBackend.setPushDevice(false)
      return
    }
    await req('/api/push/subscribe', token, {
      method: 'DELETE',
      body: JSON.stringify({ endpoint }),
    })
  },

  async testPush(token: string): Promise<number> {
    if (IS_DEMO) return 1
    const res = await req<{ sent: number }>('/api/push/test', token, { method: 'POST' })
    return res.sent
  },
}
