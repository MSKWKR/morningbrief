import { useLayoutEffect, useRef, useState } from 'react'

// Thumb poses from Aaron Iker's Fluid Switch reference (https://codepen.io/aaroniker/pen/LYGLoBE).
const thumbFrames = [
  [18, 9, 18, 13.9706, 13.9706, 18, 9, 18, 4.02944, 18, 0, 13.9706, 0, 9,
    0, 4.02944, 4.02944, 0, 9, 0, 13.9706, 0, 18, 4.02944, 18, 9],
  [36, 9, 36, 15.9706, 13.9706, 18, 9, 18, 4.02944, 18, 0, 13.9706, 0, 9,
    0, 4.02944, 4.02944, 0, 9, 0, 13.9706, 0, 36, 2.02944, 36, 9],
  [35.9954, 9, 35.9954, 13.9706, 31.9659, 18, 26.9954, 18, 22.0248, 18, 23.9954, 12.9706, 23.9954, 9,
    23.9954, 5.02944, 22.0248, 0, 26.9954, 0, 31.9659, 0, 35.9954, 4.02944, 35.9954, 9],
  [36, 9, 36, 13.9706, 31.9706, 18, 27, 18, 22.0294, 18, 18, 13.9706, 18, 9,
    18, 4.02944, 22.0294, 0, 27, 0, 31.9706, 0, 36, 4.02944, 36, 9],
]

function thumbPath(progress: number) {
  const frame = Math.max(0, Math.min(Math.floor(progress * 3), thumbFrames.length - 2))
  const portion = progress * 3 - frame
  const [x, y, ...curves] = thumbFrames[frame].map((start, index) =>
    Math.round((start + (thumbFrames[frame + 1][index] - start) * portion) * 1000) / 1000,
  )
  return `M${x} ${y}C${curves.join(' ')}Z`
}

function switchProgress(time: number) {
  if (time === 1) return 1
  const phase = time * 3
  if (phase < 2) {
    const whole = Math.floor(phase)
    const part = phase - whole
    return (whole + part * part * (3 - 2 * part)) / 3
  }
  const settling = phase - 2
  // Let the trailing edge briefly overshoot before the thumb settles.
  return 1 - Math.exp(-7 * settling) * Math.cos(9 * settling) / 3
}

export function SettingsSwitch({ label, checked, onChange }: {
  label: string
  checked: boolean
  onChange: (checked: boolean) => void
}) {
  const path = useRef<SVGPathElement>(null)
  const position = useRef(checked ? 1 : 0)
  const [initialShape] = useState(() => thumbPath(checked ? 1 : 0))

  useLayoutEffect(() => {
    const thumb = path.current
    const from = position.current
    const to = checked ? 1 : 0
    if (!thumb || from === to) return
    const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)')
    const startTime = performance.now()
    const duration = 420 * Math.abs(to - from)
    let request = 0
    const paint = (time: number) => {
      const timeFraction = reducedMotion?.matches ? 1 : Math.max(0, Math.min((time - startTime) / duration, 1))
      position.current = from + (to - from) * switchProgress(timeFraction)
      thumb.setAttribute('d', thumbPath(position.current))
      if (timeFraction < 1) request = requestAnimationFrame(paint)
    }
    if (reducedMotion?.matches) paint(startTime)
    else request = requestAnimationFrame(paint)
    return () => cancelAnimationFrame(request)
  }, [checked])

  return (
    <label className="toggle-row">
      <span>{label}</span>
      <span className="fluid-switch">
        <input type="checkbox" role="switch" checked={checked} onChange={(event) => onChange(event.target.checked)} />
        <svg viewBox="0 0 36 18" aria-hidden="true">
          <path ref={path} d={initialShape} />
        </svg>
      </span>
    </label>
  )
}
