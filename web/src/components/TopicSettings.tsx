import { closestCenter, DndContext, KeyboardSensor, PointerSensor, useSensor, useSensors } from '@dnd-kit/core'
import { arrayMove, SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable'
import { GripVertical } from 'lucide-react'
import { useLayoutEffect, useRef } from 'react'
import { t } from '../i18n'
import type { AppConfig, Lang } from '../types'

type Topic = AppConfig['topics'][number]

function TopicRow({ topic, lang, checked, toggle }: {
  topic: Topic
  lang: Lang
  checked: boolean
  toggle: () => void
}) {
  const { attributes, listeners, isDragging, setNodeRef, setActivatorNodeRef, transform, transition } =
    useSortable({ id: topic.id, disabled: { draggable: !checked, droppable: !checked } })
  const name = lang === 'zh-TW' ? topic.name_zh : topic.name_en

  return (
    <div
      ref={setNodeRef}
      className="topic-row"
      data-topic={topic.id}
      data-dragging={isDragging || undefined}
      style={{ transform: transform ? `translate3d(${transform.x}px, ${transform.y}px, 0)` : undefined, transition }}
    >
      <label className="topic-check">
        <input type="checkbox" checked={checked} onChange={toggle} />
        <span>
          <span className="topic-row-name">{name}</span>
          <span className="topic-row-desc">{lang === 'zh-TW' ? topic.desc_zh : topic.desc_en}</span>
        </span>
      </label>
      {checked && (
        <button
          ref={setActivatorNodeRef}
          type="button"
          className="ghost-btn topic-grip"
          {...attributes}
          {...listeners}
          aria-label={t(lang).reorderTopic(name)}
        >
          <GripVertical aria-hidden="true" />
        </button>
      )}
    </div>
  )
}

export function TopicSettings({ catalog, lang, selected, onChange }: {
  catalog: Topic[]
  lang: Lang
  selected: string[]
  onChange: (topics: string[]) => void
}) {
  const list = useRef<HTMLDivElement>(null)
  const beforeToggle = useRef<Map<string, number> | null>(null)
  const rowAnimations = useRef(new Map<HTMLElement, Animation>())
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )
  const s = t(lang)
  const ordered = [...selected.flatMap(id => catalog.filter(topic => topic.id === id)),
    ...catalog.filter(topic => !selected.includes(topic.id))]

  const toggle = (id: string) => {
    if (!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches && list.current) {
      const rows = list.current.querySelectorAll<HTMLElement>('[data-topic]')
      beforeToggle.current = new Map(Array.from(rows, row => [row.dataset.topic!, row.getBoundingClientRect().top]))
    }
    onChange(selected.includes(id) ? selected.filter(topic => topic !== id) : [...selected, id])
  }

  useLayoutEffect(() => {
    const positions = beforeToggle.current
    beforeToggle.current = null
    if (!positions || !list.current) return
    for (const row of list.current.querySelectorAll<HTMLElement>('[data-topic]')) {
      rowAnimations.current.get(row)?.cancel()
      const from = positions.get(row.dataset.topic!)
      if (from === undefined) continue
      const offset = from - row.getBoundingClientRect().top
      if (Math.abs(offset) < 1 || !row.animate) continue
      const animation = row.animate(
        [{ transform: `translateY(${offset}px)` }, { transform: 'translateY(0)' }],
        { duration: 240, easing: 'ease-out' },
      )
      rowAnimations.current.set(row, animation)
    }
  }, [selected])

  return (
    <section className="settings-group">
      <h2>{s.secTopics}</h2>
      <p className="topics-note">{s.topicsNote}</p>
      <DndContext
        sensors={sensors}
        collisionDetection={closestCenter}
        accessibility={{ screenReaderInstructions: { draggable: s.reorderInstructions } }}
        onDragStart={() => rowAnimations.current.forEach(animation => animation.cancel())}
        onDragEnd={({ active, over }) => {
          if (over && active.id !== over.id) {
            onChange(arrayMove(selected, selected.indexOf(String(active.id)), selected.indexOf(String(over.id))))
          }
        }}
      >
        <div ref={list}>
          <SortableContext items={selected} strategy={verticalListSortingStrategy}>
            {ordered.map(topic => (
              <TopicRow key={topic.id} topic={topic} lang={lang}
                checked={selected.includes(topic.id)} toggle={() => toggle(topic.id)} />
            ))}
          </SortableContext>
        </div>
      </DndContext>
    </section>
  )
}
