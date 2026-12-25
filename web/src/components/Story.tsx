import { Bookmark, CircleCheck } from 'lucide-react'
import { formatBriefDate, formatTimeAgo, t } from '../i18n'
import type { ArticleItem, BookmarkItem, Lang } from '../types'

interface StoryProps {
  story: ArticleItem | BookmarkItem
  lang: Lang
  topic?: string
  onSave: () => void
  onRead?: () => void
  onOpen?: () => void
}

function safeExternalHref(raw: string): string | undefined {
  const trimmed = raw.trim()
  return /^https?:\/\//i.test(trimmed) ? trimmed : undefined
}

export function Story({ story, lang, topic, onSave, onRead, onOpen }: StoryProps) {
  const s = t(lang)
  const article = 'id' in story ? story : null
  const saved = article?.is_bookmarked ?? true
  const readLabel = article?.is_read ? s.markUnread : s.markRead
  const saveLabel = saved ? s.removeSaved : s.save
  const time = article ? formatTimeAgo(article.published_at, lang) : formatBriefDate(story.brief_date, lang)
  const href = safeExternalHref(story.url)
  return (
    <li className={article?.is_read ? 'story is-read' : 'story'}>
      <div className="byline">
        <div className="meta">
          {topic && <strong>{topic}</strong>}
          <span>{story.source_name}</span>
          {time && <span>{time}</span>}
          {article?.ransomware && <strong className="warning">{s.ransomwareTag}</strong>}
        </div>
        {onRead && (
          <button aria-label={readLabel} title={readLabel} aria-pressed={article?.is_read} onClick={onRead}>
            <CircleCheck />
          </button>
        )}
        <button aria-label={saveLabel} title={saveLabel} aria-pressed={saved} onClick={onSave}>
          <Bookmark fill={saved ? 'currentColor' : 'none'} />
        </button>
      </div>
      <a href={href} target="_blank" rel="noopener noreferrer" onClick={onOpen}>
        <h2>{story.title}</h2>
        {story.summary && <p>{story.summary}</p>}
      </a>
    </li>
  )
}
