import { ChevronDown, ChevronUp, X } from 'lucide-react'
import { applyAppearance, settingsFor } from '../preferences'
import { useEffect, useState } from 'react'
import { IS_DEMO } from '../api'
import { t } from '../i18n'
import { hasActiveBrowserPush, isIOS, isPushSupported, isStandalone } from '../push'
import type {
  AppConfig,
  BriefLength,
  Lang,
  Place,
  SettingsUpdate,
  Theme,
  UserProfile,
} from '../types'

interface SettingsViewProps {
  profile: UserProfile
  config: AppConfig
  onSave: (upd: SettingsUpdate) => Promise<void>
  onEnablePush: () => Promise<void>
  onDisablePush: () => Promise<void>
  onTestPush: () => Promise<void>
  onSignOut: () => Promise<void>
}

export function SettingsView({
  profile,
  config,
  onSave,
  onEnablePush,
  onDisablePush,
  onTestPush,
  onSignOut,
}: SettingsViewProps) {
  const [draft, setDraft] = useState(() => settingsFor(profile))
  const [saveError, setSaveError] = useState(false)
  const [saving, setSaving] = useState(false)
  const [pushBusy, setPushBusy] = useState(false)
  const [deviceSubscribed, setDeviceSubscribed] = useState(IS_DEMO && profile.push_devices > 0)
  const [pushNote, setPushNote] = useState<string | null>(null)
  const [pushErr, setPushErr] = useState<string | null>(null)

  useEffect(() => {
    if (IS_DEMO) {
      setDeviceSubscribed(profile.push_devices > 0)
      return
    }
    void hasActiveBrowserPush().then(setDeviceSubscribed)
  }, [profile.push_devices])

  // Keep draft.push_enabled synced when subscribing/unsubscribing a device
  // updates the server-side push_enabled flag immediately.
  useEffect(() => {
    setDraft((d) => (d.push_enabled === profile.push_enabled ? d : { ...d, push_enabled: profile.push_enabled }))
  }, [profile.push_enabled])

  const s = t(draft.lang)

  const dirty = JSON.stringify(draft) !== JSON.stringify(settingsFor(profile))

  useEffect(() => {
    applyAppearance(draft)
    return () => applyAppearance(profile)
  }, [draft, profile])

  const handleSave = async () => {
    setSaving(true)
    setSaveError(false)
    try {
      await onSave(draft)
    } catch {
      setSaveError(true)
    } finally {
      setSaving(false)
    }
  }

  const updatePlace = (index: number, next: Place) => {
    const arr = [...draft.weather_places]
    arr[index] = next
    setDraft({ ...draft, weather_places: arr })
  }

  const addPlace = () => {
    if (draft.weather_places.length >= 4) return
    const firstCity = config.cities[0]
    if (!firstCity) return
    setDraft({
      ...draft,
      weather_places: [...draft.weather_places, { city: firstCity.city, district: firstCity.districts[0] }],
    })
  }

  const removePlace = (index: number) => {
    setDraft({
      ...draft,
      weather_places: draft.weather_places.filter((_, i) => i !== index),
    })
  }

  const toggleTopic = (id: string) => {
    if (draft.topics.includes(id)) {
      setDraft({ ...draft, topics: draft.topics.filter((x) => x !== id) })
    } else {
      setDraft({ ...draft, topics: [...draft.topics, id] })
    }
  }

  const moveTopic = (id: string, dir: -1 | 1) => {
    const idx = draft.topics.indexOf(id)
    const target = idx + dir
    if (idx < 0 || target < 0 || target >= draft.topics.length) return
    const next = [...draft.topics]
    const [moved] = next.splice(idx, 1)
    next.splice(target, 0, moved)
    setDraft({ ...draft, topics: next })
  }

  // Show subscribed topics first in their user-defined order, followed by unsubscribed catalog topics.
  const orderedCatalog = [
    ...draft.topics
      .map((id) => config.topics.find((c) => c.id === id))
      .filter((c): c is NonNullable<typeof c> => Boolean(c)),
    ...config.topics.filter((c) => !draft.topics.includes(c.id)),
  ]

  const needsIOSHomeScreen = !IS_DEMO && isIOS() && !isStandalone()
  const pushSupported = IS_DEMO || isPushSupported()

  const handlePushToggleDevice = async () => {
    setPushBusy(true)
    setPushErr(null)
    setPushNote(null)
    try {
      if (deviceSubscribed) {
        await onDisablePush()
        setDeviceSubscribed(false)
      } else {
        await onEnablePush()
        setDeviceSubscribed(true)
      }
    } catch (err) {
      setPushErr(err instanceof Error ? err.message : 'Push setup failed')
    } finally {
      setPushBusy(false)
    }
  }

  const handleTestPush = async () => {
    setPushBusy(true)
    setPushErr(null)
    setPushNote(null)
    try {
      await onTestPush()
      setPushNote(s.pushTestSent)
    } catch (err) {
      setPushErr(err instanceof Error ? err.message : 'Test push failed')
    } finally {
      setPushBusy(false)
    }
  }

  return (
    <div className="settings" lang={draft.lang}>
      <header className="edition-header">
        <h1 className="edition-date">{s.settingsTitle}</h1>
      </header>

      <section className="settings-group">
        <h2>{s.secLanguage}</h2>
        <div className="seg-group">
          {(['zh-TW', 'en'] as Lang[]).map((l) => (
            <button
              key={l}
              type="button"
              className="seg-btn" aria-pressed={draft.lang === l}
              onClick={() => setDraft({ ...draft, lang: l })}
            >
              {l === 'zh-TW' ? '繁體中文' : 'English'}
            </button>
          ))}
        </div>
      </section>

      <section className="settings-group">
        <h2>{s.secReading}</h2>
        <div className="field">
          <label>{s.textSize}</label>
          <div className="seg-group" style={{ marginBottom: 0 }}>
            {([1, 2, 3] as const).map((sz) => (
              <button
                key={sz}
                type="button"
                className="seg-btn" aria-pressed={draft.text_size === sz}
                onClick={() => setDraft({ ...draft, text_size: sz })}
              >
                {sz === 1 ? s.size1 : sz === 2 ? s.size2 : s.size3}
              </button>
            ))}
          </div>
        </div>

        <div className="field">
          <label>{s.themeLabel}</label>
          <div className="seg-group" style={{ marginBottom: 0 }}>
            {(['auto', 'light', 'dark'] as Theme[]).map((th) => (
              <button
                key={th}
                type="button"
                className="seg-btn" aria-pressed={draft.theme === th}
                onClick={() => setDraft({ ...draft, theme: th })}
              >
                {th === 'auto' ? s.themeAuto : th === 'light' ? s.themeLight : s.themeDark}
              </button>
            ))}
          </div>
        </div>

        <div className="field" style={{ marginBottom: 0 }}>
          <label>{s.lengthLabel}</label>
          <div className="seg-group" style={{ marginBottom: 0 }}>
            {(['compact', 'standard', 'deep'] as BriefLength[]).map((len) => (
              <button
                key={len}
                type="button"
                className="seg-btn" aria-pressed={draft.brief_length === len}
                onClick={() => setDraft({ ...draft, brief_length: len })}
              >
                {len === 'compact' ? s.lengthCompact : len === 'standard' ? s.lengthStandard : s.lengthDeep}
              </button>
            ))}
          </div>
        </div>
      </section>

      <section className="settings-group">
        <h2>{s.secWeather}</h2>
        <label className="toggle-row">
          <span>{s.weatherToggle}</span>
          <input
            type="checkbox"
            checked={draft.weather_enabled}
            onChange={(e) => setDraft({
              ...draft,
              weather_enabled: e.target.checked,
              weather_places: draft.weather_places.length ? draft.weather_places : [{ city: '臺北市', district: '內湖區' }],
            })}
          />
        </label>

        {draft.weather_enabled && (
          <div style={{ marginTop: '0.7rem' }}>
            {draft.weather_places.map((p, idx) => {
              const cityObj = config.cities.find((c) => c.city === p.city) ?? config.cities[0]
              return (
                <div className="place-row" key={`${p.city}-${p.district}-${idx}`}>
                  <select
                    aria-label={s.cityLabel}
                    value={p.city}
                    onChange={(e) => {
                      const nextCity = config.cities.find((c) => c.city === e.target.value)
                      updatePlace(idx, {
                        city: e.target.value,
                        district: nextCity?.districts[0] ?? '',
                      })
                    }}
                  >
                    {config.cities.map((c) => (
                      <option key={c.city} value={c.city}>{c.city}</option>
                    ))}
                  </select>
                  <select
                    aria-label={s.districtLabel}
                    value={p.district}
                    onChange={(e) => updatePlace(idx, { ...p, district: e.target.value })}
                  >
                    {(cityObj?.districts ?? []).map((d) => (
                      <option key={d} value={d}>{d}</option>
                    ))}
                  </select>
                  <button
                    type="button"
                    className="ghost-btn"
                    disabled={draft.weather_places.length <= 1}
                    onClick={() => removePlace(idx)}
                    aria-label={s.removeDistrict}
                  >
                    <X />
                  </button>
                </div>
              )
            })}
            {draft.weather_places.length < 4 && (
              <button type="button" className="secondary-btn" onClick={addPlace}>
                + {s.addDistrict}
              </button>
            )}
          </div>
        )}
      </section>

      <section className="settings-group">
        <h2>{s.secTopics}</h2>
        <p style={{ margin: '0 0 0.75rem', fontSize: '0.86rem', color: 'var(--muted)' }}>
          {s.topicsNote}
        </p>
        {orderedCatalog.map((topic) => {
          const checked = draft.topics.includes(topic.id)
          const idx = draft.topics.indexOf(topic.id)
          return (
            <div className="topic-row" key={topic.id}>
              <label className="topic-check">
                <input
                  type="checkbox"
                  checked={checked}
                  onChange={() => toggleTopic(topic.id)}
                />
                <span>
                  <span className="topic-row-name">
                    {draft.lang === 'zh-TW' ? topic.name_zh : topic.name_en}
                  </span>
                  <span className="topic-row-desc">
                    {draft.lang === 'zh-TW' ? topic.desc_zh : topic.desc_en}
                  </span>
                </span>
              </label>
              {checked && (
                <div className="reorder-btns">
                  <button
                    type="button"
                    className="ghost-btn"
                    disabled={idx <= 0}
                    onClick={() => moveTopic(topic.id, -1)}
                    aria-label={s.moveUp}
                  >
                    <ChevronUp />
                  </button>
                  <button
                    type="button"
                    className="ghost-btn"
                    disabled={idx >= draft.topics.length - 1}
                    onClick={() => moveTopic(topic.id, 1)}
                    aria-label={s.moveDown}
                  >
                    <ChevronDown />
                  </button>
                </div>
              )}
            </div>
          )
        })}
      </section>

      <section className="settings-group">
        <h2>{s.secNotifications}</h2>

        {needsIOSHomeScreen && <div className="info-msg">{s.pushIOSGuide}</div>}
        {!pushSupported && !needsIOSHomeScreen && <div className="info-msg">{s.pushUnsupported}</div>}
        {pushErr && <div className="error-msg">{pushErr}</div>}
        {pushNote && <div className="info-msg">{pushNote}</div>}

        {pushSupported && !needsIOSHomeScreen && !deviceSubscribed && profile.push_devices === 0 && (
          <>
            <p style={{ margin: '0 0 0.75rem', fontSize: '0.88rem', color: 'var(--muted)' }}>
              {s.pushIntro}
            </p>
            <button
              type="button"
              className="primary-btn"
              disabled={pushBusy}
              onClick={() => void handlePushToggleDevice()}
            >
              {s.pushEnablePrimary}
            </button>
          </>
        )}

        {pushSupported && !needsIOSHomeScreen && (deviceSubscribed || profile.push_devices > 0) && (
          <>
            <label className="toggle-row">
              <span>{s.pushToggle}</span>
              <input
                type="checkbox"
                checked={draft.push_enabled}
                onChange={(e) => setDraft({ ...draft, push_enabled: e.target.checked })}
              />
            </label>

            {draft.push_enabled ? (
              <div className="field" style={{ marginTop: '0.6rem' }}>
                <label htmlFor="push-time">{s.pushTime}</label>
                <input
                  id="push-time"
                  type="time"
                  value={draft.push_time}
                  onChange={(e) => setDraft({ ...draft, push_time: e.target.value })}
                />
              </div>
            ) : (
              <p style={{ margin: '0.5rem 0 0.75rem', fontSize: '0.86rem', color: 'var(--muted)' }}>
                {s.pushPausedNote}
              </p>
            )}

            <p style={{ margin: '0 0 0.65rem', fontSize: '0.86rem', color: 'var(--muted)' }}>
              {deviceSubscribed
                ? s.pushEnabledOnDevice(Math.max(1, profile.push_devices))
                : s.pushOtherDevices(profile.push_devices)}
            </p>

            <div style={{ display: 'flex', flexWrap: 'wrap', gap: '0.55rem', alignItems: 'center' }}>
              {deviceSubscribed ? (
                <>
                  <button
                    type="button"
                    className="secondary-btn"
                    disabled={pushBusy}
                    onClick={() => void handleTestPush()}
                  >
                    {s.pushTest}
                  </button>
                  <button
                    type="button"
                    className="secondary-btn"
                    disabled={pushBusy}
                    onClick={() => void handlePushToggleDevice()}
                  >
                    {s.pushDisableDevice}
                  </button>
                </>
              ) : (
                <button
                  type="button"
                  className="primary-btn"
                  disabled={pushBusy}
                  onClick={() => void handlePushToggleDevice()}
                >
                  {s.pushEnableDevice}
                </button>
              )}
            </div>
          </>
        )}
      </section>

      <section className="settings-group">
        <h2>{s.secAccount}</h2>
        <div className="field">
          <label htmlFor="display-name">{s.displayName}</label>
          <input
            id="display-name"
            type="text"
            maxLength={40}
            value={draft.display_name}
            onChange={(e) => setDraft({ ...draft, display_name: e.target.value })}
          />
        </div>
        <p style={{ margin: '0 0 0.9rem', fontSize: '0.88rem', color: 'var(--muted)' }}>
          {profile.email}
        </p>
        <button type="button" className="danger-btn" onClick={() => void onSignOut()}>
          {s.signOut}
        </button>
      </section>

      {dirty && (
        <div className="save-bar">
          <span role={saveError ? 'alert' : undefined}>
            {saveError ? s.saveError : draft.lang === 'zh-TW' ? '您有未儲存的變更' : 'Unsaved changes'}
          </span>
          <button type="button" className="primary-btn" disabled={saving} onClick={() => void handleSave()}>
            {saving ? s.saving : s.saveSettings}
          </button>
        </div>
      )}
    </div>
  )
}
