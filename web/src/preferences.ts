import type { SettingsUpdate, UserProfile } from './types'

// Only send editable fields. The server rejects unknown keys.
export function settingsFor(profile: UserProfile): SettingsUpdate {
  const { display_name, lang, text_size, theme, brief_length, weather_enabled,
    weather_places, push_enabled, push_time, topics } = profile
  return { display_name, lang, text_size, theme, brief_length, weather_enabled,
    weather_places, push_enabled, push_time, topics }
}

export function applyAppearance({ theme, text_size }: Pick<SettingsUpdate, 'theme' | 'text_size'>) {
  const root = document.documentElement
  root.dataset.size = String(text_size)
  root.dataset.theme = theme
}
