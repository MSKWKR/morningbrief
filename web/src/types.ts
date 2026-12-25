export type Lang = 'en' | 'zh-TW'
export type Theme = 'auto' | 'light' | 'dark'
export type BriefLength = 'compact' | 'standard' | 'deep'

export interface Place {
  city: string
  district: string
}

export interface CityDistricts {
  city: string
  districts: string[]
}

export interface TopicCatalogItem {
  id: string
  name_en: string
  name_zh: string
  desc_en: string
  desc_zh: string
  sources: string[]
}

export interface FirebaseClientConfig {
  apiKey: string
  authDomain: string
  projectId: string
  appId?: string
  messagingSenderId?: string
}

export interface AppConfig {
  firebase: FirebaseClientConfig
  vapidPublicKey: string
  topics: TopicCatalogItem[]
  cities: CityDistricts[]
}

export interface UserProfile {
  uid: string
  email: string
  display_name: string
  lang: Lang
  text_size: 1 | 2 | 3
  theme: Theme
  brief_length: BriefLength
  weather_enabled: boolean
  weather_places: Place[]
  push_enabled: boolean
  push_time: string
  topics: string[]
  push_devices: number
}

export interface SettingsUpdate {
  display_name: string
  lang: Lang
  text_size: 1 | 2 | 3
  theme: Theme
  brief_length: BriefLength
  weather_enabled: boolean
  weather_places: Place[]
  push_enabled: boolean
  push_time: string
  topics: string[]
}

export interface WeatherPeriod {
  name: string
  temp_min: number
  temp_max: number
  feels_min: number
  feels_max: number
  rain_chance: number
  condition: string
}

export interface WeatherSummary {
  date: string
  place: string
  temp_min: number
  temp_max: number
  feels_min: number
  feels_max: number
  rain_chance: number
  humidity_avg: number
  wind_max_beaufort: number
  conditions: string[]
  periods: WeatherPeriod[]
}

export interface WeatherAdvice {
  headline: string
  wear: string[] | null
  bring: string[] | null
  comparison: string[] | null
}

export interface WeatherCardData {
  city: string
  district: string
  summary: WeatherSummary
  advice: WeatherAdvice
}

export interface ArticleItem {
  id: number
  brief_date: string
  topic_id: string
  source_name: string
  title: string
  url: string
  summary: string
  published_at: string
  is_read: boolean
  is_bookmarked: boolean
  ransomware?: boolean
  cve?: string
}

export interface TopicSection {
  id: string
  name: string
  sources: string[]
  items: ArticleItem[]
}

export interface BriefResponse {
  date: string
  lang: Lang
  weather: WeatherCardData[]
  sections: TopicSection[]
  available_dates: string[]
}

export interface BookmarkItem {
  article_id: number
  saved_at: string
  brief_date: string
  topic_id: string
  source_name: string
  title: string
  url: string
  summary: string
  published_at: string
}
