import { formatBriefDate, formatTimeAgo, t } from '../i18n'
import type { ArticleItem, BriefResponse, Lang } from '../types'
import { WeatherCard } from './WeatherCard'

interface BriefViewProps {
  brief: BriefResponse | null
  lang: Lang
  loading: boolean
  error: string | null
  selectedDate: string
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
  selectedDate,
  onSelectDate,
  onRetry,
  onToggleRead,
  onOpenArticle,
  onToggleBookmark,
}: BriefViewProps) {
  const s = t(lang)

  if (loading && !brief) {
    return (
      <div className="empty-state">
        <p>{lang === 'zh-TW' ? '正在展開今日早報…' : 'Loading your morning edition…'}</p>
      </div>
    )
  }

  if (error && !brief) {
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

  const activeDate = selectedDate || brief.date
  const dateOptions = brief.available_dates.includes(activeDate)
    ? brief.available_dates
    : [activeDate, ...brief.available_dates]

  const hasContent =
    brief.weather.length > 0 || brief.sections.some((sec) => sec.items.length > 0)

  return (
    <div>
      <header className="edition-header">
        <h1 className="edition-date">{formatBriefDate(brief.date, lang)}</h1>
        {dateOptions.length > 1 && (
          <select
            aria-label={s.archiveLabel}
            className="date-select"
            value={brief.date}
            onChange={(e) => onSelectDate(e.target.value)}
          >
            {dateOptions.map((d, idx) => (
              <option key={d} value={d}>
                {idx === 0 ? `${d} (${s.todayLabel})` : d}
              </option>
            ))}
          </select>
        )}
      </header>

      {brief.weather.length > 0 && (
        <div className="weather-stack">
          {brief.weather.map((w) => (
            <WeatherCard key={`${w.city}-${w.district}`} card={w} lang={lang} />
          ))}
        </div>
      )}

      {!hasContent ? (
        <div className="empty-state">
          <h2>{s.emptyBriefTitle}</h2>
          <p>{s.emptyBriefBody}</p>
        </div>
      ) : (
        brief.sections.map((sec) => (
          <section className="topic-section" key={sec.id}>
            <div className="topic-head">
              <h2 className="topic-title">{sec.name}</h2>
              <span className="topic-count">{s.storiesCount(sec.items.length)}</span>
            </div>

            {sec.items.length === 0 ? (
              <p className="topic-empty">{s.emptyTopic}</p>
            ) : (
              <ul className="story-list">
                {sec.items.map((item) => (
                  <li className={`story-item${item.is_read ? ' is-read' : ''}`} key={item.id}>
                    <a
                      className="story-link"
                      href={item.url}
                      target="_blank"
                      rel="noopener noreferrer"
                      onClick={() => onOpenArticle(item)}
                    >
                      <h3 className="story-title">{item.title}</h3>
                      {item.summary && <p className="story-summary">{item.summary}</p>}
                    </a>
                    <div className="story-footer">
                      <div className="story-meta">
                        <span className="source-name">{item.source_name}</span>
                        {item.ransomware && <span className="tag-danger">{s.ransomwareTag}</span>}
                        {item.published_at && <span>{formatTimeAgo(item.published_at, lang)}</span>}
                      </div>
                      <div className="story-actions">
                        <button
                          type="button"
                          className={`ghost-btn${item.is_bookmarked ? ' active' : ''}`}
                          onClick={() => onToggleBookmark(item)}
                        >
                          {item.is_bookmarked ? s.saved : s.save}
                        </button>
                        <button
                          type="button"
                          className="ghost-btn"
                          onClick={() => onToggleRead(item)}
                        >
                          {item.is_read ? s.markUnread : s.markRead}
                        </button>
                      </div>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </section>
        ))
      )}
    </div>
  )
}
