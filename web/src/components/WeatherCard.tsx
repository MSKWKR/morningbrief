import { ChevronDown, Droplet, Shirt, Thermometer, Umbrella } from 'lucide-react'
import { t } from '../i18n'
import type { Lang, WeatherCardData } from '../types'

const conditions: Record<string, string> = {
  晴: 'Sunny', 晴天: 'Sunny', 多雲時晴: 'Partly cloudy', 晴時多雲: 'Mostly sunny',
  多雲: 'Cloudy', 陰天: 'Overcast', 陰: 'Overcast', 多雲時陰: 'Mostly cloudy',
  陰時多雲: 'Mostly cloudy', 多雲短暫雨: 'Scattered showers', 陰短暫雨: 'Showers',
  多雲時陰短暫雨: 'Scattered showers', 陰時多雲短暫雨: 'Scattered showers',
  陰有雨: 'Rain', 陰時多雲有雨: 'Rain', 多雲午後短暫雷陣雨: 'Afternoon thunderstorms',
}

function range(lo: number, hi: number) {
  const a = Math.round(lo)
  const b = Math.round(hi)
  return a === b ? `${a}°` : `${a}–${b}°`
}

export function Sky({ condition = '多雲時晴' }: { condition?: string }) {
  const rain = /雨|rain|shower/i.test(condition)
  const sun = /晴|sun|partly/i.test(condition)
  const clear = /^(晴天?|sunny|clear)$/i.test(condition)
  return (
    <svg className="sky" viewBox="0 0 156 116" fill="none" stroke="#132f49" strokeWidth="4"
      strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {sun && (
        <g transform={clear ? 'translate(78 58)' : 'translate(100 49)'}>
          {Array.from({ length: 12 }, (_, i) => (
            <path key={i} stroke="currentColor" transform={`rotate(${i * 30})`} d="M0 -39v-8" />
          ))}
          <circle r="31" fill="#ffbf32" />
          <path d="M-9 -6v4M9 -6v4M-5 6q5 6 10 0" strokeWidth="3.6" />
        </g>
      )}
      {!clear && (
        <g transform={sun ? 'translate(4 8)' : 'translate(22 -16)'}>
          <path d="M26 96C1 96 0 62 24 59a29 29 0 0 1 56-1c30-5 33 38 7 38Z" fill="white" />
          <path d="M43 67v4m19-4v4m-15 7q5 5 10 0" strokeWidth="3.6" />
        </g>
      )}
      {rain && <path stroke="currentColor" d="M50 89l-4 8m27-4-5 11m29-15-4 8" strokeWidth="5" />}
    </svg>
  )
}

export function WeatherCard({ card, lang }: { card: WeatherCardData; lang: Lang }) {
  const s = t(lang)
  const { summary, advice } = card
  const label = (c: string) => lang === 'en' ? conditions[c] ?? c : c
  const condition = summary.conditions?.[0] ?? ''
  const place = lang === 'en' && card.city === '臺北市' && ['大安區', '內湖區'].includes(card.district)
    ? (card.district === '大安區' ? 'Da’an, Taipei' : 'Neihu, Taipei')
    : card.city + card.district
  return (
    <details className="weather">
      <summary>
        <span className="weather-info">
          <span className="temperature">{range(summary.temp_min, summary.temp_max)}C</span>
          <span className="condition">{label(condition)}
            <span className="rain" aria-label={s.rainProb(summary.rain_chance)}>
              <Droplet size={17} />{summary.rain_chance}%
            </span>
          </span>
          <span className="place">{place} <ChevronDown size={19} /></span>
        </span>
        <Sky condition={condition} />
      </summary>
      <div className="forecast" aria-label={s.forecast}>
        <p>{s.feelsLike(summary.feels_min, summary.feels_max)} · {s.humidity(summary.humidity_avg)}</p>
        {(summary.conditions?.length ?? 0) > 1 && <p>{summary.conditions.map(label).join(' / ')}</p>}
        {summary.periods?.length > 0 && (
          <div className="periods">
            {summary.periods.map(p => (
              <div key={p.name}>
                {s.periodLabel(p.name)}
                <strong>{range(p.temp_min, p.temp_max)}</strong>
                <span className="rain"><Droplet size={16} />{p.rain_chance}%</span>
              </div>
            ))}
          </div>
        )}
        {advice.wear?.length ? <p><Shirt aria-label={s.wearHeading} />{advice.wear.join(' ')}</p> : null}
        {advice.bring?.length ? <p><Umbrella aria-label={s.bringHeading} />{advice.bring.join(' ')}</p> : null}
        {advice.comparison?.length ? <p><Thermometer aria-label={s.comparedHeading} />{advice.comparison.join(' ')}</p> : null}
      </div>
    </details>
  )
}
