package advice

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"moku/internal/weather"
)

func TestCompareWording(t *testing.T) {
	today := weather.DaySummary{Date: "2026-11-10", FeelsMax: 20, FeelsMin: 19}
	cases := []struct {
		name string
		prev weather.DaySummary
		want string
	}{
		{"colder, yesterday", weather.DaySummary{Date: "2026-11-09", FeelsMax: 27, FeelsMin: 26},
			"Today feels 7° colder than yesterday (high 20° vs 27°). Wear one more layer than yesterday."},
		{"warmer, older day uses short date", weather.DaySummary{Date: "2026-11-05", FeelsMax: 16, FeelsMin: 15},
			"Today feels 4° warmer than 11/05 (high 20° vs 16°). You can wear one layer less than on 11/05."},
		{"high and low moved differently", weather.DaySummary{Date: "2026-11-09", FeelsMax: 21, FeelsMin: 24},
			"Today feels 5° colder than yesterday (high 20° vs 21°, low 19° vs 24°). Wear one more layer than yesterday."},
		{"about the same", weather.DaySummary{Date: "2026-11-09", FeelsMax: 21, FeelsMin: 20},
			"Today feels about the same as yesterday (high 20° vs 21°). The same outfit works."},
	}
	for _, c := range cases {
		got := compare(today, []weather.DaySummary{c.prev})
		if len(got) == 0 || got[0] != c.want {
			t.Errorf("%s:\n got  %q\n want %q", c.name, got, c.want)
		}
	}
}

func TestBuildLocalizedFallbackToEnglish(t *testing.T) {
	today := weather.DaySummary{
		Date:        "2026-11-10",
		TempMin:     18,
		TempMax:     23,
		FeelsMin:    17,
		FeelsMax:    24,
		RainChance:  60,
		HumidityAvg: 80,
		WindMax:     5,
		Conditions:  []string{"Cloudy"},
		Periods: []weather.Period{
			{Name: "早上 06–12", RainChance: 60},
			{Name: "下午 12–18", RainChance: 20},
		},
	}
	history := []weather.DaySummary{{Date: "2026-11-09", FeelsMax: 28, FeelsMin: 24}}

	base := Build(today, history)
	en := BuildLocalized(today, history, "en")
	unknown := BuildLocalized(today, history, "fr-FR")

	if !reflect.DeepEqual(base, en) {
		t.Errorf("Build != BuildLocalized(en):\nBuild: %+v\nEN:    %+v", base, en)
	}
	if !reflect.DeepEqual(base, unknown) {
		t.Errorf("Build != BuildLocalized(fr-FR):\nBuild:   %+v\nUnknown: %+v", base, unknown)
	}
}

func TestAdviceJSONTags(t *testing.T) {
	a := Advice{
		Headline:   "h",
		Wear:       []string{"w"},
		Bring:      []string{"b"},
		Comparison: []string{"c"},
	}
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"headline", "wear", "bring", "comparison"} {
		if _, ok := m[key]; !ok {
			t.Errorf("missing json key %q in %s", key, raw)
		}
	}
	if len(m) != 4 {
		t.Errorf("unexpected keys in %s", raw)
	}
}

func TestBuildLocalizedZhTW(t *testing.T) {
	t.Run("hot and muggy", func(t *testing.T) {
		today := weather.DaySummary{
			Date:        "2026-07-15",
			TempMin:     27,
			TempMax:     33,
			FeelsMin:    29,
			FeelsMax:    36,
			HumidityAvg: 88,
			RainChance:  10,
			Conditions:  []string{"晴時多雲"},
		}
		got := BuildLocalized(today, nil, "zh-TW")
		if got.Headline != "27–33°C 晴時多雲" {
			t.Errorf("headline = %q", got.Headline)
		}
		wear := strings.Join(got.Wear, "\n")
		if !strings.Contains(wear, "短袖") || !strings.Contains(wear, "透氣") {
			t.Errorf("wear = %q", wear)
		}
		if len(got.Bring) != 0 {
			t.Errorf("expected no bring items, got %v", got.Bring)
		}
		if len(got.Comparison) != 1 || !strings.Contains(got.Comparison[0], "尚無先前紀錄") {
			t.Errorf("comparison = %v", got.Comparison)
		}
	})

	t.Run("cold with scarf and no rain", func(t *testing.T) {
		today := weather.DaySummary{
			Date:       "2026-01-20",
			TempMin:    9,
			TempMax:    12,
			FeelsMin:   8,
			FeelsMax:   10,
			RainChance: 10,
			Conditions: []string{"多雲"},
		}
		got := BuildLocalized(today, nil, "zh-TW")
		wear := strings.Join(got.Wear, "\n")
		if !strings.Contains(wear, "厚大衣") {
			t.Errorf("expected heavy coat in wear, got %q", wear)
		}
		if !strings.Contains(wear, "早晚體感 8°") || !strings.Contains(wear, "圍巾") {
			t.Errorf("expected morning/night scarf advice in wear, got %q", wear)
		}
	})

	t.Run("rain, wind, swing, and colder than yesterday", func(t *testing.T) {
		today := weather.DaySummary{
			Date:       "2026-11-10",
			TempMin:    18,
			TempMax:    23,
			FeelsMin:   16,
			FeelsMax:   24,
			RainChance: 60,
			WindMax:    5,
			Conditions: []string{"多雲短暫雨"},
			Periods: []weather.Period{
				{Name: "早上 06–12", RainChance: 60},
				{Name: "下午 12–18", RainChance: 40},
				{Name: "晚上 18–24", RainChance: 10},
			},
		}
		history := []weather.DaySummary{
			{Date: "2026-11-09", FeelsMax: 28, FeelsMin: 20, RainChance: 10},
		}
		got := BuildLocalized(today, history, "zh-TW")

		wantHeadline := "18–23°C 多雲短暫雨，降雨 60%，比昨天冷"
		if got.Headline != wantHeadline {
			t.Errorf("headline = %q, want %q", got.Headline, wantHeadline)
		}

		wear := strings.Join(got.Wear, "\n")
		if !strings.Contains(wear, "溫差大（8°）") {
			t.Errorf("expected swing advice in wear, got %q", wear)
		}
		if !strings.Contains(wear, "防風外套") {
			t.Errorf("expected wind resistant jacket in wear, got %q", wear)
		}

		bring := strings.Join(got.Bring, "\n")
		if !strings.Contains(bring, "降雨機率 60%（早上、下午）") {
			t.Errorf("expected rainy periods in bring, got %q", bring)
		}
		if !strings.Contains(bring, "水坑") {
			t.Errorf("expected puddle advice in bring, got %q", bring)
		}
		if !strings.Contains(bring, "蒲福風級 5 級") {
			t.Errorf("expected Beaufort wind warning in bring, got %q", bring)
		}

		comp := strings.Join(got.Comparison, "\n")
		if !strings.Contains(comp, "比昨天冷 4°") || !strings.Contains(comp, "高溫 24° 對比 28°") {
			t.Errorf("comparison = %q", comp)
		}
		if !strings.Contains(comp, "比昨天更容易下雨") {
			t.Errorf("expected wetter note in comparison, got %q", comp)
		}
	})

	t.Run("moderate rain compact umbrella", func(t *testing.T) {
		today := weather.DaySummary{
			Date:       "2026-11-10",
			TempMin:    20,
			TempMax:    27,
			FeelsMin:   20,
			FeelsMax:   28,
			RainChance: 40,
			Conditions: []string{"晴時多雲"},
			Periods: []weather.Period{
				{Name: "晚上 18–24", RainChance: 40},
			},
		}
		got := BuildLocalized(today, nil, "zh-TW")

		bring := strings.Join(got.Bring, "\n")
		if !strings.Contains(bring, "摺疊傘") || !strings.Contains(bring, "（晚上）") {
			t.Errorf("bring = %q", bring)
		}
		if strings.Contains(bring, "水坑") {
			t.Errorf("did not expect puddle advice for 40%% rain, got %q", bring)
		}
	})

	t.Run("drier and warmer multi-day comparison", func(t *testing.T) {
		today := weather.DaySummary{
			Date:       "2026-11-10",
			TempMin:    20,
			TempMax:    27,
			FeelsMin:   20,
			FeelsMax:   28,
			RainChance: 20,
			Conditions: []string{"晴時多雲"},
		}
		history := []weather.DaySummary{
			{Date: "2026-11-05", FeelsMax: 22, FeelsMin: 18, RainChance: 60},
			{Date: "2026-11-04", FeelsMax: 23, FeelsMin: 19, RainChance: 20},
			{Date: "2026-11-03", FeelsMax: 21, FeelsMin: 17, RainChance: 20},
		}
		got := BuildLocalized(today, history, "zh-TW")

		comp := strings.Join(got.Comparison, "\n")
		if !strings.Contains(comp, "比11/05暖 6°") || !strings.Contains(comp, "低溫 20° 對比 18°") {
			t.Errorf("expected older-date comparison in %q", comp)
		}
		if !strings.Contains(comp, "比11/05乾燥許多") {
			t.Errorf("expected drier note in %q", comp)
		}
		if !strings.Contains(comp, "比過去 3 天平均體感高溫（22°）暖 6°") {
			t.Errorf("expected 3-day avg comparison in %q", comp)
		}
	})
}
