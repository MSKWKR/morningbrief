// Package advice turns today's summary plus recent history into
// "what to wear" suggestions. Rules use feels-like (體感) temperature,
// since Taiwan's humidity makes the raw number misleading.
package advice

import (
	"fmt"
	"math"
	"strings"
	"time"

	"moku/internal/weather"
)

// shortDate turns "2026-11-05" into "11/05".
func shortDate(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.Format("01/02")
}

// feelsDetail spells out the actual feels-like numbers, e.g. "high 20° vs 27°".
// The low is added only when it moved differently from the high.
func feelsDetail(today, prev weather.DaySummary, zh bool) string {
	if zh {
		d := fmt.Sprintf("高溫 %.0f° 對比 %.0f°", today.FeelsMax, prev.FeelsMax)
		if math.Round(today.FeelsMax-prev.FeelsMax) != math.Round(today.FeelsMin-prev.FeelsMin) {
			d += fmt.Sprintf("，低溫 %.0f° 對比 %.0f°", today.FeelsMin, prev.FeelsMin)
		}
		return d
	}
	d := fmt.Sprintf("high %.0f° vs %.0f°", today.FeelsMax, prev.FeelsMax)
	if math.Round(today.FeelsMax-prev.FeelsMax) != math.Round(today.FeelsMin-prev.FeelsMin) {
		d += fmt.Sprintf(", low %.0f° vs %.0f°", today.FeelsMin, prev.FeelsMin)
	}
	return d
}

func dayBefore(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

type Advice struct {
	Headline   string   `json:"headline"`   // one line for the email subject / top
	Wear       []string `json:"wear"`       // clothing suggestions
	Bring      []string `json:"bring"`      // umbrella, etc.
	Comparison []string `json:"comparison"` // vs yesterday / vs last week
}

// Build expects history newest-first (as returned by store.History).
func Build(today weather.DaySummary, history []weather.DaySummary) Advice {
	return BuildLocalized(today, history, "en")
}

// BuildLocalized builds clothing and preparation advice in the given language.
// Supported languages are "en" and "zh-TW"; unknown values default to "en".
func BuildLocalized(today weather.DaySummary, history []weather.DaySummary, lang string) Advice {
	zh := lang == "zh-TW"
	var a Advice

	// Base layer from the warmest part of the day, outer layer from the coolest.
	a.Wear = append(a.Wear, baseLayer(today.FeelsMax, zh))
	if outer := outerLayer(today.FeelsMin, today.RainChance, zh); outer != "" {
		a.Wear = append(a.Wear, outer)
	}
	if swing := today.FeelsMax - today.FeelsMin; swing >= 7 {
		if zh {
			a.Wear = append(a.Wear, fmt.Sprintf("今日溫差大（%.0f°）：建議洋蔥式穿搭，方便穿脫。", swing))
		} else {
			a.Wear = append(a.Wear, fmt.Sprintf("Big swing today (%.0f°): dress in layers you can take off.", swing))
		}
	}
	if today.HumidityAvg >= 85 && today.FeelsMax >= 26 {
		if zh {
			a.Wear = append(a.Wear, "悶熱潮濕：建議穿著透氣或快乾材質。")
		} else {
			a.Wear = append(a.Wear, "Muggy: pick breathable / quick-dry fabric.")
		}
	}

	switch {
	case today.RainChance >= 60:
		if zh {
			a.Bring = append(a.Bring, fmt.Sprintf("記得帶傘——降雨機率 %d%%%s。", today.RainChance, rainyWhen(today, true)))
			a.Bring = append(a.Bring, "穿防水或不怕踩水坑的鞋子。")
		} else {
			a.Bring = append(a.Bring, fmt.Sprintf("Umbrella — %d%% chance of rain%s.", today.RainChance, rainyWhen(today, false)))
			a.Bring = append(a.Bring, "Shoes that can handle puddles.")
		}
	case today.RainChance >= 30:
		if zh {
			a.Bring = append(a.Bring, fmt.Sprintf("帶把摺疊傘——降雨機率 %d%%%s。", today.RainChance, rainyWhen(today, true)))
		} else {
			a.Bring = append(a.Bring, fmt.Sprintf("Compact umbrella — %d%% chance of rain%s.", today.RainChance, rainyWhen(today, false)))
		}
	}
	if today.WindMax >= 5 {
		if zh {
			a.Bring = append(a.Bring, fmt.Sprintf("風勢較大（蒲福風級 %d 級）：穿防風外套，普通雨傘容易被吹壞。", today.WindMax))
		} else {
			a.Bring = append(a.Bring, fmt.Sprintf("Windy (Beaufort %d): windbreaker; a cheap umbrella may not survive.", today.WindMax))
		}
	}

	a.Comparison = compareLocalized(today, history, zh)
	a.Headline = headline(today, history, zh)
	return a
}

func baseLayer(feelsMax float64, zh bool) string {
	switch {
	case feelsMax >= 31:
		if zh {
			return "炎熱：短袖、輕薄透氣衣物。"
		}
		return "Hot: short sleeves, light breathable clothes."
	case feelsMax >= 27:
		if zh {
			return "偏熱：穿短袖 T 恤就夠了。"
		}
		return "Warm: T-shirt is enough."
	case feelsMax >= 23:
		if zh {
			return "舒適：短袖 T 恤或薄長袖。"
		}
		return "Mild: T-shirt or thin long sleeves."
	case feelsMax >= 19:
		if zh {
			return "微涼：穿長袖。"
		}
		return "Cool: long sleeves."
	case feelsMax >= 15:
		if zh {
			return "偏涼：衛衣或連帽上衣。"
		}
		return "Chilly: sweater or hoodie."
	case feelsMax >= 11:
		if zh {
			return "寒冷：保暖毛衣加外套。"
		}
		return "Cold: warm sweater plus a proper jacket."
	default:
		if zh {
			return "嚴寒：厚大衣，可搭圍巾與手套。"
		}
		return "Very cold: heavy coat, consider scarf and gloves."
	}
}

func outerLayer(feelsMin float64, rainChance int, zh bool) string {
	if zh {
		scarf := ""
		if rainChance < 30 {
			scarf = "並搭圍巾"
		}
		switch {
		case feelsMin < 13:
			return fmt.Sprintf("早晚體感 %.0f°：通勤穿厚外套%s。", feelsMin, scarf)
		case feelsMin < 18:
			return fmt.Sprintf("早晚體感 %.0f°：防風外套%s。", feelsMin, scarf)
		case feelsMin < 22:
			return fmt.Sprintf("早晚體感 %.0f°：西裝外套或薄外套。", feelsMin)
		case feelsMin < 24:
			return fmt.Sprintf("早晚體感 %.0f°：加件襯衫。", feelsMin)
		}
		return ""
	}
	scarf := ""
	if rainChance < 30 {
		scarf = " and a scarf"
	}
	switch {
	case feelsMin < 13:
		return fmt.Sprintf("Morning/night feels like %.0f°: heavy jacket%s for the commute.", feelsMin, scarf)
	case feelsMin < 18:
		return fmt.Sprintf("Morning/night feels like %.0f°: wind resistant jacket%s.", feelsMin, scarf)
	case feelsMin < 22:
		return fmt.Sprintf("Morning/night feels like %.0f°: suit jacket.", feelsMin)
	case feelsMin < 24:
		return fmt.Sprintf("Morning/night feels like %.0f°: shirt.", feelsMin)
	}
	return ""
}

func periodLabel(name string) string {
	if fields := strings.Fields(name); len(fields) > 0 {
		return fields[0]
	}
	return name
}

func rainyWhen(s weather.DaySummary, zh bool) string {
	sep, openParen, closeParen := ", ", " (", ")"
	if zh {
		sep, openParen, closeParen = "、", "（", "）"
	}
	var when string
	for _, p := range s.Periods {
		if p.RainChance >= 30 {
			label := p.Name
			if zh {
				label = periodLabel(p.Name)
			}
			if when != "" {
				when += sep
			}
			when += label
		}
	}
	if when == "" {
		return ""
	}
	return openParen + when + closeParen
}

func compare(today weather.DaySummary, history []weather.DaySummary) []string {
	return compareLocalized(today, history, false)
}

func compareLocalized(today weather.DaySummary, history []weather.DaySummary, zh bool) []string {
	if len(history) == 0 {
		if zh {
			return []string{"尚無先前紀錄——明天起開始提供每日比較。"}
		}
		return []string{"No earlier days stored yet — comparisons start tomorrow."}
	}
	var out []string
	y := history[0]
	isYesterday := y.Date == dayBefore(today.Date)
	label, than := "yesterday", "yesterday"
	if zh {
		label = "昨天"
	}
	if !isYesterday {
		label = shortDate(y.Date)
		than = "on " + label
	}

	dMax := today.FeelsMax - y.FeelsMax
	dMin := today.FeelsMin - y.FeelsMin
	detail := feelsDetail(today, y, zh)
	switch {
	case dMax <= -3 || dMin <= -3:
		diff := -math.Min(dMax, dMin)
		if zh {
			out = append(out, fmt.Sprintf("今天體感比%s冷 %.0f°（%s），建議比%s多穿一件。", label, diff, detail, label))
		} else {
			out = append(out, fmt.Sprintf("Today feels %.0f° colder than %s (%s). Wear one more layer than %s.",
				diff, label, detail, than))
		}
	case dMax >= 3 || dMin >= 3:
		diff := math.Max(dMax, dMin)
		if zh {
			out = append(out, fmt.Sprintf("今天體感比%s暖 %.0f°（%s），可比%s少穿一件。", label, diff, detail, label))
		} else {
			out = append(out, fmt.Sprintf("Today feels %.0f° warmer than %s (%s). You can wear one layer less than %s.",
				diff, label, detail, than))
		}
	default:
		if zh {
			out = append(out, fmt.Sprintf("今天體感與%s差不多（%s），照原本穿搭即可。", label, detail))
		} else {
			out = append(out, fmt.Sprintf("Today feels about the same as %s (%s). The same outfit works.", label, detail))
		}
	}
	if today.RainChance >= 50 && y.RainChance < 30 {
		if zh {
			out = append(out, fmt.Sprintf("比%s更容易下雨。", label))
		} else {
			out = append(out, fmt.Sprintf("Wetter than %s.", label))
		}
	} else if today.RainChance < 30 && y.RainChance >= 50 {
		if zh {
			out = append(out, fmt.Sprintf("比%s乾燥許多。", label))
		} else {
			out = append(out, fmt.Sprintf("Drier than %s.", label))
		}
	}

	if len(history) >= 3 {
		var sum float64
		n := min(len(history), 7)
		for _, h := range history[:n] {
			sum += h.FeelsMax
		}
		weekAvg := sum / float64(n)
		if d := today.FeelsMax - weekAvg; math.Abs(d) >= 2 {
			if zh {
				word := "暖"
				if d < 0 {
					word = "冷"
				}
				out = append(out, fmt.Sprintf("比過去 %d 天平均體感高溫（%.0f°）%s %.0f°。", n, weekAvg, word, math.Abs(d)))
			} else {
				word := "warmer"
				if d < 0 {
					word = "colder"
				}
				out = append(out, fmt.Sprintf("%.0f° %s than the last %d days' average feels-like high (%.0f°).", math.Abs(d), word, n, weekAvg))
			}
		}
	}
	return out
}

func headline(today weather.DaySummary, history []weather.DaySummary, zh bool) string {
	h := weather.TempRange(today.TempMin, today.TempMax) + "°C"
	if len(today.Conditions) > 0 {
		h += " " + today.Conditions[0]
	}
	if today.RainChance >= 30 {
		if zh {
			h += fmt.Sprintf("，降雨 %d%%", today.RainChance)
		} else {
			h += fmt.Sprintf(", rain %d%%", today.RainChance)
		}
	}
	if len(history) > 0 && history[0].Date == dayBefore(today.Date) {
		d := today.FeelsMax - history[0].FeelsMax
		if d <= -3 {
			if zh {
				h += "，比昨天冷"
			} else {
				h += ", colder than yesterday"
			}
		} else if d >= 3 {
			if zh {
				h += "，比昨天暖"
			} else {
				h += ", warmer than yesterday"
			}
		}
	}
	return h
}
