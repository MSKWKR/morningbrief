import { formatBriefDate, t } from '../i18n'
import type { BookmarkItem, Lang } from '../types'

interface BookmarksViewProps {
  bookmarks: BookmarkItem[]
  lang: Lang
  onRemove: (articleID: number) => void
}

export function BookmarksView({ bookmarks, lang, onRemove }: BookmarksViewProps) {
  const s = t(lang)

  return (
    <div>
      <header className="edition-header">
        <h1 className="edition-date">{s.navSaved}</h1>
        <span className="topic-count">{s.storiesCount(bookmarks.length)}</span>
      </header>

      {bookmarks.length === 0 ? (
        <div className="empty-state">
          <h2>{s.emptySavedTitle}</h2>
          <p>{s.emptySavedBody}</p>
        </div>
      ) : (
        <ul className="story-list">
          {bookmarks.map((bm) => (
            <li className="story-item" key={bm.article_id}>
              <a
                className="story-link"
                href={bm.url}
                target="_blank"
                rel="noopener noreferrer"
              >
                <h3 className="story-title">{bm.title}</h3>
                {bm.summary && <p className="story-summary">{bm.summary}</p>}
              </a>
              <div className="story-footer">
                <div className="story-meta">
                  <span className="source-name">{bm.source_name}</span>
                  <span>{formatBriefDate(bm.brief_date, lang)}</span>
                </div>
                <div className="story-actions">
                  <button
                    type="button"
                    className="ghost-btn"
                    onClick={() => onRemove(bm.article_id)}
                  >
                    {s.removeSaved}
                  </button>
                </div>
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
