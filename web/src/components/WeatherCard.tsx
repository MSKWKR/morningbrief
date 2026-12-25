import { t } from '../i18n'
import type { Lang, WeatherCardData } from '../types'

interface WeatherCardProps {
  card: WeatherCardData
  lang: Lang
}

function fmtRange(lo: number, hi: number): string {
  const a = Math.round(lo)
  const b = Math.round(hi)
  return a === b ? `${a}°` : `${a}–${b}°`
}

export function WeatherCard({ card, lang }: WeatherCardProps) {
  const s = t(lang)
  const { summary, advice } = card
  const isRainy = summary.rain_chance >= 30

  return (
    <section className={`weather-card${isRainy ? ' rainy' : ''}`} aria-label={`${card.city}${card.district}`}>
      <div className="weather-top">
        <div>
          <p className="weather-place">
            {card.city} {card.district}
          </p>
          <p className="weather-temp">{fmtRange(summary.temp_min, summary.temp_max)}C</p>
          {summary.conditions.length > 0 && (
            <p className="weather-cond">{summary.conditions.slice(0, 2).join(' / ')}</p>
          )}
        </div>
        <div className="weather-metrics">
          <span>{s.feelsLike(summary.feels_min, summary.feels_max)}</span>
          <span className={isRainy ? 'rain-badge' : ''}>{s.rainProb(summary.rain_chance)}</span>
          <span>{s.humidity(summary.humidity_avg)}</span>
        </div>
      </div>

      {summary.periods.length > 0 && (
        <div className="weather-periods">
          {summary.periods.map((p) => (
            <div className="period-cell" key={p.name}>
              <div className="period-name">{s.periodLabel(p.name)}</div>
              <div className="period-val">{fmtRange(p.temp_min, p.temp_max)}</div>
              <div className="period-rain">{p.rain_chance}%</div>
            </div>
          ))}
        </div>
      )}

      <div className="weather-advice">
        {advice.wear.length > 0 && (
          <p className="advice-row">
            <span className="advice-label">{s.wearHeading}</span>
            <span className="advice-text">{advice.wear.join(' ')}</span>
          </p>
        )}
        {advice.bring.length > 0 && (
          <p className="advice-row">
            <span className="advice-label">{s.bringHeading}</span>
            <span className="advice-text">{advice.bring.join(' ')}</span>
          </p>
        )}
        {advice.comparison.length > 0 && (
          <p className="advice-row">
            <span className="advice-label">{s.comparedHeading}</span>
            <span className="advice-text">{advice.comparison.join(' ')}</span>
          </p>
        )}
      </div>
    </section>
  )
}
