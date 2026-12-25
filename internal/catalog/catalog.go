// Package catalog defines the vetted, English-only news topics and sources for moku.
// Every source here is plain-HTTP accessible, non-paywalled, and robots.txt-compliant.
package catalog

import "moku/internal/digest"

// Topic describes a subscribable news category and its vetted English feeds.
type Topic struct {
	ID          string          `json:"id"`
	NameEN      string          `json:"name_en"`
	NameZH      string          `json:"name_zh"`
	DescEN      string          `json:"desc_en"`
	DescZH      string          `json:"desc_zh"`
	SourceNames []string        `json:"sources"`
	Feeds       []digest.Source `json:"-"`
	IncludeHN   bool            `json:"-"` // Hacker News top 24h stories
	IncludeKEV  bool            `json:"-"` // CISA Known Exploited Vulnerabilities
}

const taipeiTimesRSS = "https://www.taipeitimes.com/xml/index.rss"

// Topics returns all vetted topics in default display order.
func Topics() []Topic {
	return []Topic{
		{
			ID:          "taiwan",
			NameEN:      "Taiwan",
			NameZH:      "台灣要聞",
			DescEN:      "Front-page and local Taiwan coverage from Taipei Times.",
			DescZH:      "來自 Taipei Times 的台灣頭版與在地焦點。",
			SourceNames: []string{"Taipei Times"},
			Feeds: []digest.Source{
				{
					Name:        "Taipei Times",
					URL:         taipeiTimesRSS,
					Max:         8,
					URLContains: []string{"/News/front/", "/News/taiwan/"},
				},
			},
		},
		{
			ID:          "world",
			NameEN:      "World",
			NameZH:      "國際新聞",
			DescEN:      "Global headlines from BBC World, The Guardian, and Taipei Times.",
			DescZH:      "BBC、衛報與 Taipei Times 國際要聞。",
			SourceNames: []string{"BBC World", "The Guardian", "Taipei Times"},
			Feeds: []digest.Source{
				{Name: "BBC World", URL: "https://feeds.bbci.co.uk/news/world/rss.xml", Max: 4},
				{Name: "The Guardian", URL: "https://www.theguardian.com/world/rss", Max: 3},
				{Name: "Taipei Times", URL: taipeiTimesRSS, Max: 2, URLContains: []string{"/News/world/"}},
			},
		},
		{
			ID:          "business",
			NameEN:      "Business & Markets",
			NameZH:      "財經市場",
			DescEN:      "Markets, economy, and corporate news from MarketWatch, CNBC, BBC, and Taipei Times.",
			DescZH:      "MarketWatch、CNBC、BBC 與 Taipei Times 財經動態。",
			SourceNames: []string{"MarketWatch", "CNBC Tech", "BBC Business", "Taipei Times"},
			Feeds: []digest.Source{
				{Name: "MarketWatch", URL: "https://feeds.content.dowjones.io/public/rss/mw_topstories", Max: 3},
				{Name: "CNBC Tech", URL: "https://www.cnbc.com/id/19854910/device/rss/rss.html", Max: 2},
				{Name: "BBC Business", URL: "https://feeds.bbci.co.uk/news/business/rss.xml", Max: 2},
				{Name: "Taipei Times", URL: taipeiTimesRSS, Max: 2, URLContains: []string{"/News/biz/"}},
			},
		},
		{
			ID:          "tech",
			NameEN:      "Tech & AI",
			NameZH:      "科技與 AI",
			DescEN:      "Top Hacker News discussions alongside Ars Technica and BBC Technology.",
			DescZH:      "Hacker News 熱門精選、Ars Technica 與 BBC 科技。",
			SourceNames: []string{"Hacker News", "Ars Technica", "BBC Technology"},
			IncludeHN:   true,
			Feeds: []digest.Source{
				{Name: "Ars Technica", URL: "https://feeds.arstechnica.com/arstechnica/index", Max: 3},
				{Name: "BBC Technology", URL: "https://feeds.bbci.co.uk/news/technology/rss.xml", Max: 2},
			},
		},
		{
			ID:          "cyber",
			NameEN:      "Cybersecurity",
			NameZH:      "資安警訊",
			DescEN:      "CISA Known Exploited Vulnerabilities plus The Hacker News and Krebs on Security.",
			DescZH:      "CISA 已知遭利用漏洞清單、The Hacker News 與 Krebs on Security。",
			SourceNames: []string{"CISA KEV", "The Hacker News", "Krebs on Security"},
			IncludeKEV:  true,
			Feeds: []digest.Source{
				{Name: "The Hacker News", URL: "https://feeds.feedburner.com/TheHackersNews", Max: 4},
				{Name: "Krebs on Security", URL: "https://krebsonsecurity.com/feed/", Max: 2},
			},
		},
		{
			ID:          "science",
			NameEN:      "Science & Health",
			NameZH:      "科學與生醫",
			DescEN:      "Biotech, health, and science reporting from STAT, BioPharma Dive, and BBC Science.",
			DescZH:      "STAT、BioPharma Dive 與 BBC 科學健康報導。",
			SourceNames: []string{"STAT", "BioPharma Dive", "BBC Science"},
			Feeds: []digest.Source{
				{Name: "STAT", URL: "https://www.statnews.com/feed/", Max: 3},
				{Name: "BioPharma Dive", URL: "https://www.biopharmadive.com/feeds/news/", Max: 3},
				{Name: "BBC Science", URL: "https://feeds.bbci.co.uk/news/science_and_environment/rss.xml", Max: 3},
			},
		},
		{
			ID:          "sports",
			NameEN:      "Sports",
			NameZH:      "體育",
			DescEN:      "Taiwan and international sports from Taipei Times and BBC Sport.",
			DescZH:      "Taipei Times 與 BBC Sport 國內外體壇消息。",
			SourceNames: []string{"Taipei Times", "BBC Sport"},
			Feeds: []digest.Source{
				{Name: "Taipei Times", URL: taipeiTimesRSS, Max: 4, URLContains: []string{"/News/sport/"}},
				{Name: "BBC Sport", URL: "https://feeds.bbci.co.uk/sport/rss.xml", Max: 4},
			},
		},
		{
			ID:          "culture",
			NameEN:      "Culture & Lifestyle",
			NameZH:      "生活藝文",
			DescEN:      "Features, society, and culture stories from Taipei Times.",
			DescZH:      "Taipei Times 生活、藝文與專題報導。",
			SourceNames: []string{"Taipei Times"},
			Feeds: []digest.Source{
				{Name: "Taipei Times", URL: taipeiTimesRSS, Max: 8, URLContains: []string{"/News/feat/"}},
			},
		},
	}
}

// ByID returns the topic with the given ID, if it exists.
func ByID(id string) (Topic, bool) {
	for _, t := range Topics() {
		if t.ID == id {
			return t, true
		}
	}
	return Topic{}, false
}

// DefaultTopicIDs is the starter set assigned to a brand-new user.
func DefaultTopicIDs() []string {
	return []string{"taiwan", "world", "tech"}
}

// MaxItemsForLength maps user brief_length to the number of stories shown per topic.
func MaxItemsForLength(length string) int {
	switch length {
	case "compact":
		return 3
	case "deep":
		return 8
	default:
		return 5
	}
}
