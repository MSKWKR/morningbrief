import { t } from '../i18n'
import type { BookmarkItem, Lang } from '../types'
import { Story } from './Story'

interface BookmarksViewProps {
  bookmarks: BookmarkItem[]
  lang: Lang
  onRemove: (articleID: number) => void
}

export function BookmarksView({ bookmarks, lang, onRemove }: BookmarksViewProps) {
  const s = t(lang)
  return (
    <>
      <header className="edition-header">
        <h1>{s.navSaved}</h1>
        <span>{s.storiesCount(bookmarks.length)}</span>
      </header>
      {bookmarks.length === 0 ? (
        <div className="empty-state">
          <h2>{s.emptySavedTitle}</h2>
          <p>{s.emptySavedBody}</p>
        </div>
      ) : (
        <ul className="feed">
          {bookmarks.map(bm => (
            <Story key={bm.article_id} story={bm} lang={lang} onSave={() => onRemove(bm.article_id)} />
          ))}
        </ul>
      )}
    </>
  )
}
