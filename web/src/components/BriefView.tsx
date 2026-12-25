import { useState } from 'react'
import { ChevronDown } from 'lucide-react'
import { Story } from './Story'
import { formatBriefDate, t } from '../i18n'
import type { ArticleItem, BriefResponse, Lang } from '../types'
import { WeatherCard } from './WeatherCard'

interface BriefViewProps {
  brief: BriefResponse | null
  lang: Lang
  loading: boolean
  error: string | null
  onSelectDate: (date: string) => void
  onRetry: () => void
  onToggleRead: (article: ArticleItem) => void
  onOpenArticle: (article: ArticleItem) => void
  onToggleBookmark: (article: ArticleItem) => void
}

export function BriefView({
  brief,
  lang,
  loading,
  error,
  onSelectDate,
  onRetry,
  onToggleRead,
  onOpenArticle,
  onToggleBookmark,
}: BriefViewProps) {
  const s = t(lang)
  const [filter, setFilter] = useState('')

  if (loading && !brief) {
    return (
      <div className="empty-state">
        <p>{lang === 'zh-TW' ? '正在展開今日早報…' : 'Loading your morning edition…'}</p>
      </div>
    )
  }

  if (error) {
    return (
      <div className="empty-state">
        <p>{error}</p>
        <button type="button" className="primary-btn" onClick={onRetry}>
          {s.retry}
        </button>
      </div>
    )
  }

  if (!brief) return null

  const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Taipei' }).format(new Date())
  const dates = [...new Set([today, brief.date, ...brief.available_dates])]
  const active = brief.sections.find(section => section.id === filter)
  const sections = active ? [active] : brief.sections
  const hasStories = brief.sections.some(section => section.items.length > 0)

  return (
    <>
      <header className="edition-header">
        <h1 className="date">
          {formatBriefDate(brief.date, lang)}
          {dates.length > 1 && (
            <>
              <ChevronDown />
              <select aria-label={s.archiveLabel} value={brief.date} disabled={loading}
                onChange={e => onSelectDate(e.target.value === today ? '' : e.target.value)}>
                {dates.map(d => (
                  <option key={d} value={d}>{d === today ? s.todayLabel : formatBriefDate(d, lang)}</option>
                ))}
              </select>
            </>
          )}
        </h1>
        {brief.weather.map(w => (
          <WeatherCard key={w.city + w.district} card={w} lang={lang} />
        ))}
      </header>
      {brief.sections.length > 1 && hasStories && (
        <div className="filters" role="group" aria-label={s.secTopics}>
          <button aria-pressed={!active} onClick={() => setFilter('')}>{s.all}</button>
          {brief.sections.map(sec => (
            <button key={sec.id} aria-pressed={active?.id === sec.id} onClick={() => setFilter(sec.id)}>
              {sec.name}
            </button>
          ))}
        </div>
      )}
      {!hasStories ? (
        <div className="empty-state">
          <h2>{s.emptyBriefTitle}</h2>
          <p>{s.emptyBriefBody}</p>
        </div>
      ) : (
        <ul className="feed">
          {sections.map(sec => sec.items.length ? sec.items.map(item => (
            <Story key={item.id} story={item} lang={lang} topic={sec.name}
              onSave={() => onToggleBookmark(item)} onRead={() => onToggleRead(item)}
              onOpen={() => onOpenArticle(item)} />
          )) : (
            <li key={sec.id} className="empty-state"><h2>{sec.name}</h2><p>{s.emptyTopic}</p></li>
          ))}
        </ul>
      )}
    </>
  )
}
