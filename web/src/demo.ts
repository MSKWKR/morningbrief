import type {
  AppConfig,
  ArticleItem,
  BookmarkItem,
  BriefResponse,
  CityDistricts,
  Lang,
  Place,
  SettingsUpdate,
  TopicCatalogItem,
  TopicSection,
  UserProfile,
  WeatherCardData,
} from './types'

export const DEMO_TOPICS: TopicCatalogItem[] = [
  {
    id: 'taiwan',
    name_en: 'Taiwan',
    name_zh: '台灣要聞',
    desc_en: 'Front-page and local Taiwan coverage from Taipei Times.',
    desc_zh: '來自 Taipei Times 的台灣頭版與在地焦點。',
    sources: ['Taipei Times'],
  },
  {
    id: 'world',
    name_en: 'World',
    name_zh: '國際新聞',
    desc_en: 'Global headlines from BBC World, The Guardian, and Taipei Times.',
    desc_zh: 'BBC、衛報與 Taipei Times 國際要聞。',
    sources: ['BBC World', 'The Guardian', 'Taipei Times'],
  },
  {
    id: 'business',
    name_en: 'Business & Markets',
    name_zh: '財經市場',
    desc_en: 'Markets, economy, and corporate news from MarketWatch, CNBC, BBC, and Taipei Times.',
    desc_zh: 'MarketWatch、CNBC、BBC 與 Taipei Times 財經動態。',
    sources: ['MarketWatch', 'CNBC Tech', 'BBC Business', 'Taipei Times'],
  },
  {
    id: 'tech',
    name_en: 'Tech & AI',
    name_zh: '科技與 AI',
    desc_en: 'Top Hacker News discussions alongside Ars Technica and BBC Technology.',
    desc_zh: 'Hacker News 熱門精選、Ars Technica 與 BBC 科技。',
    sources: ['Hacker News', 'Ars Technica', 'BBC Technology'],
  },
  {
    id: 'cyber',
    name_en: 'Cybersecurity',
    name_zh: '資安警訊',
    desc_en: 'CISA Known Exploited Vulnerabilities plus The Hacker News and Krebs on Security.',
    desc_zh: 'CISA 已知遭利用漏洞清單、The Hacker News 與 Krebs on Security。',
    sources: ['CISA KEV', 'The Hacker News', 'Krebs on Security'],
  },
  {
    id: 'science',
    name_en: 'Science & Health',
    name_zh: '科學與生醫',
    desc_en: 'Biotech, health, and science reporting from STAT, BioPharma Dive, and BBC Science.',
    desc_zh: 'STAT、BioPharma Dive 與 BBC 科學健康報導。',
    sources: ['STAT', 'BioPharma Dive', 'BBC Science'],
  },
  {
    id: 'sports',
    name_en: 'Sports',
    name_zh: '體育',
    desc_en: 'Taiwan and international sports from Taipei Times and BBC Sport.',
    desc_zh: 'Taipei Times 與 BBC Sport 國內外體壇消息。',
    sources: ['Taipei Times', 'BBC Sport'],
  },
  {
    id: 'culture',
    name_en: 'Culture & Lifestyle',
    name_zh: '生活藝文',
    desc_en: 'Features, society, and culture stories from Taipei Times.',
    desc_zh: 'Taipei Times 生活、藝文與專題報導。',
    sources: ['Taipei Times'],
  },
]

export const DEMO_CITIES: CityDistricts[] = [
  { city: '臺北市', districts: ['內湖區', '大安區', '信義區', '中山區', '中正區', '松山區', '士林區', '北投區', '文山區', '萬華區', '大同區', '南港區'] },
  { city: '新北市', districts: ['板橋區', '新店區', '中和區', '永和區', '淡水區', '汐止區', '三重區', '新莊區', '林口區'] },
  { city: '桃園市', districts: ['桃園區', '中壢區', '龜山區', '八德區', '蘆竹區'] },
  { city: '新竹市', districts: ['東區', '北區', '香山區'] },
  { city: '新竹縣', districts: ['竹北市', '竹東鎮', '新豐鄉'] },
  { city: '臺中市', districts: ['西屯區', '北區', '南屯區', '西區', '豐原區'] },
  { city: '臺南市', districts: ['東區', '中西區', '安平區', '永康區', '善化區'] },
  { city: '高雄市', districts: ['鼓山區', '左營區', '苓雅區', '三民區', '前鎮區'] },
  { city: '基隆市', districts: ['仁愛區', '中正區', '信義區'] },
  { city: '宜蘭縣', districts: ['宜蘭市', '羅東鎮', '礁溪鄉'] },
  { city: '花蓮縣', districts: ['花蓮市', '吉安鄉', '壽豐鄉'] },
]

interface SampleStory {
  id: number
  topic: string
  source: string
  url: string
  hoursAgo: number
  cve?: string
  ransomware?: boolean
  en: { title: string; summary: string }
  zh: { title: string; summary: string }
}

const SAMPLE_STORIES: SampleStory[] = [
  {
    id: 101,
    topic: 'taiwan',
    source: 'Taipei Times',
    url: 'https://www.taipeitimes.com/News/front/',
    hoursAgo: 2,
    en: {
      title: 'Taiwan grid operators expand battery storage ahead of summer peak',
      summary: 'Taipower added 420 MW of grid-scale lithium storage across northern substations this quarter to smooth evening demand swings. Officials say total reserve capacity is scheduled to pass 1.5 GW by late next year.',
    },
    zh: {
      title: '台電加速擴建儲能設備，因應夏季用電尖峰',
      summary: '台電本季在北部變電所新增 420 兆瓦電網級鋰電池儲能系統，以平抑傍晚用電波動。官方預計明年底前總備轉儲能容量將突破 1.5 吉瓦。',
    },
  },
  {
    id: 102,
    topic: 'taiwan',
    source: 'Taipei Times',
    url: 'https://www.taipeitimes.com/News/taiwan/',
    hoursAgo: 4,
    en: {
      title: 'Taipei Metro tests quieter regenerative braking on Wenhu Line',
      summary: 'A six-month trial on twelve Wenhu Line trainsets cut station braking noise by 4 decibels while feeding 11% of traction power back into the line. Fleet-wide retrofits will begin in spring if reliability targets hold.',
    },
    zh: {
      title: '台北捷運文湖線測試新型靜音煞車回充系統',
      summary: '文湖線 12 列電聯車為期六個月的測試使進站煞車噪音降低 4 分貝，同時回收 11% 牽引電力。若可靠度達標，預計明年春季全面改裝。',
    },
  },
  {
    id: 103,
    topic: 'taiwan',
    source: 'Taipei Times',
    url: 'https://www.taipeitimes.com/News/taiwan/',
    hoursAgo: 6,
    en: {
      title: 'High-speed rail adds weekday morning commuter express between Hsinchu and Taipei',
      summary: 'Taiwan High Speed Rail will run two extra northbound morning trains starting next month after weekday occupancy from Hsinchu exceeded 92% for three consecutive months.',
    },
    zh: {
      title: '高鐵下月起增開平日晨間新竹北上通勤直達車',
      summary: '因新竹站平日早班載客率連續三個月突破 92%，台灣高鐵宣布下月起加開兩班北上晨間列車以疏運通勤人潮。',
    },
  },
  {
    id: 201,
    topic: 'world',
    source: 'BBC World',
    url: 'https://www.bbc.com/news/world',
    hoursAgo: 3,
    en: {
      title: 'Japan and ASEAN agree on joint subsea cable repair reserve',
      summary: 'Eleven Pacific maritime ministries signed a standby pact to share repair vessels and spare optical repeaters when undersea internet cables are damaged by earthquakes or anchors.',
    },
    zh: {
      title: '日本與東協簽署海纜聯合搶修備援協議',
      summary: '十一個太平洋國家海事部門簽署合作協議，將在海底電纜遭地震或船錨損毀時共享維修船與備用光學中繼器，縮短修復時間。',
    },
  },
  {
    id: 202,
    topic: 'world',
    source: 'The Guardian',
    url: 'https://www.theguardian.com/world',
    hoursAgo: 5,
    en: {
      title: 'European rail night-train bookings reach highest level in a decade',
      summary: 'Cross-border sleeper services linking Vienna, Zurich, Paris, and Milan carried 4.8 million passengers over the past twelve months, prompting operators to order 24 new double-deck carriages.',
    },
    zh: {
      title: '歐洲跨國臥鋪夜車訂票量創十年新高',
      summary: '串聯維也納、蘇黎世、巴黎與米蘭的跨國夜車過去一年載客量達 480 萬人次，營運商已宣布增購 24 節新型雙層臥鋪車廂。',
    },
  },
  {
    id: 203,
    topic: 'world',
    source: 'Taipei Times',
    url: 'https://www.taipeitimes.com/News/world/',
    hoursAgo: 8,
    en: {
      title: 'Global shipping insurers adjust Red Sea transit surcharges downward',
      summary: 'London underwriters trimmed war-risk hull premiums by 15 basis points after six weeks without commercial vessel incidents along the southern corridor.',
    },
    zh: {
      title: '紅海航道趨穩，國際航運保險調降附加費率',
      summary: '在南部航道連續六週未發生商船遇襲事件後，倫敦保險商將紅海戰爭險船體保費調降 15 個基點。',
    },
  },
  {
    id: 301,
    topic: 'business',
    source: 'MarketWatch',
    url: 'https://www.marketwatch.com/',
    hoursAgo: 2,
    en: {
      title: 'US Treasury yields steady as core inflation prints in line with forecasts',
      summary: 'The 10-year Treasury yield held near 4.18% after monthly core PCE rose 0.2%, keeping market expectations centered on a measured pace of central bank adjustments.',
    },
    zh: {
      title: '美國核心通膨符合預期，十年期美債殖利率持穩',
      summary: '美國月度核心 PCE 物價指數上升 0.2% 符合市場預期，十年期公債殖利率維持在 4.18% 附近，市場對央行審慎步調看法不變。',
    },
  },
  {
    id: 302,
    topic: 'business',
    source: 'CNBC Tech',
    url: 'https://www.cnbc.com/technology/',
    hoursAgo: 5,
    en: {
      title: 'Advanced packaging suppliers expand capacity across Taiwan and Kyushu',
      summary: 'Semiconductor substrate and CoWoS equipment makers reported a 28% year-on-year jump in backlog, with new cleanroom lines slated to ramp in the second half of the year.',
    },
    zh: {
      title: '先進封裝供應鏈於台灣與九州同步擴產',
      summary: '半導體載板與 CoWoS 設備商公布在手訂單年增 28%，新建無塵室產線預計於下半年陸續放量。',
    },
  },
  {
    id: 303,
    topic: 'business',
    source: 'BBC Business',
    url: 'https://www.bbc.com/news/business',
    hoursAgo: 7,
    en: {
      title: 'Global solar module prices stabilize after two years of steep declines',
      summary: 'Polysilicon producers trimmed utilization to 65% this quarter, lifting spot panel quotes by 4% and easing margin pressure on tier-one manufacturers.',
    },
    zh: {
      title: '全球太陽能模組價格連跌兩年後回穩',
      summary: '多晶矽廠本季將產能利用率調降至 65%，帶動現貨模組報價回升 4%，紓緩一線製造商毛利壓力。',
    },
  },
  {
    id: 401,
    topic: 'tech',
    source: 'Hacker News',
    url: 'https://news.ycombinator.com/',
    hoursAgo: 2,
    en: {
      title: 'SQLite WAL mode internals: why a single file handles thousands of concurrent readers',
      summary: 'An engineering walkthrough benchmarks write-ahead logging on NVMe drives, showing sub-millisecond read latency under 2,000 concurrent readers when write transactions are batched cleanly.',
    },
    zh: {
      title: '深入解析 SQLite WAL 模式：單一檔案如何支撐數千併發讀取',
      summary: '這篇工程實測分析 NVMe 上的預寫式日誌效能，顯示只要妥善批次化寫入交易，在兩千個併發讀取下仍可維持低於一毫秒的延遲。',
    },
  },
  {
    id: 402,
    topic: 'tech',
    source: 'Ars Technica',
    url: 'https://arstechnica.com/',
    hoursAgo: 4,
    en: {
      title: 'Web Push on mobile PWAs closes the gap with native apps for personal utilities',
      summary: 'With iOS Home Screen Web Push and standard VAPID encryption now mature, self-hosted tools can send lock-screen alerts without App Store accounts or third-party relays.',
    },
    zh: {
      title: '行動端 PWA 網頁推播趨於成熟，自架工具體驗逼近原生 App',
      summary: '隨著 iOS 主畫面 PWA 推播與標準 VAPID 加密機制穩定，自架個人工具無須上架商店或依賴第三方服務即可發送鎖定畫面通知。',
    },
  },
  {
    id: 403,
    topic: 'tech',
    source: 'BBC Technology',
    url: 'https://www.bbc.com/news/technology',
    hoursAgo: 6,
    en: {
      title: 'Open-weight small language models cut on-device summarization latency in half',
      summary: 'New 4-bit quantization kernels allow compact models to summarize 2,000-word documents locally on laptop NPUs in under two seconds with minimal quality loss.',
    },
    zh: {
      title: '開源小型語言模型透過量化技術將本地摘要延遲減半',
      summary: '新版 4 位元量化運算核心讓精簡模型在筆電 NPU 上兩秒內完成兩千字文件摘要，且品質幾乎無損。',
    },
  },
  {
    id: 501,
    topic: 'cyber',
    source: 'CISA KEV',
    url: 'https://nvd.nist.gov/vuln/detail/CVE-2026-21409',
    hoursAgo: 1,
    cve: 'CVE-2026-21409',
    ransomware: true,
    en: {
      title: 'CVE-2026-21409: EdgeVPN Appliance — Pre-auth path traversal actively exploited',
      summary: 'CISA added a pre-authentication path traversal flaw in EdgeVPN appliances with confirmed ransomware campaign abuse; federal agencies must patch within 14 days.',
    },
    zh: {
      title: 'CVE-2026-21409：EdgeVPN 設備驗證前路徑遍歷漏洞遭勒索軟體利用',
      summary: 'CISA 將 EdgeVPN 設備的驗證前路徑遍歷漏洞列入已知遭利用清單，並確認涉及勒索軟體攻擊，要求於 14 天內完成修補。',
    },
  },
  {
    id: 502,
    topic: 'cyber',
    source: 'The Hacker News',
    url: 'https://thehackernews.com/',
    hoursAgo: 4,
    en: {
      title: 'Researchers uncover supply-chain typosquatting campaign targeting CI build runners',
      summary: 'Twelve lookalike packages attempted to exfiltrate environment tokens during container builds before registries removed them within six hours of disclosure.',
    },
    zh: {
      title: '研究人員揭露針對 CI 建置環境的套件仿冒供應鏈攻擊',
      summary: '十二個名稱近似的惡意套件試圖在容器建置階段竊取環境金鑰，通報後六小時內已遭套件庫下架。',
    },
  },
  {
    id: 503,
    topic: 'cyber',
    source: 'Krebs on Security',
    url: 'https://krebsonsecurity.com/',
    hoursAgo: 7,
    en: {
      title: 'Residential proxy networks increasingly bundle silent SDKs into free TV apps',
      summary: 'An investigation traced millions of home IP addresses routed through commercial proxy brokers back to third-party monetization libraries inside low-cost streaming boxes.',
    },
    zh: {
      title: '住宅代理網路透過免費電視盒 App 夾帶隱藏 SDK 擴張節點',
      summary: '調查追蹤數百萬筆經由商業代理商轉發的家用 IP，發現源頭為平價串流電視盒內建的第三方變現函式庫。',
    },
  },
  {
    id: 601,
    topic: 'science',
    source: 'STAT',
    url: 'https://www.statnews.com/',
    hoursAgo: 3,
    en: {
      title: 'Phase 3 trial shows oral GLP-1 candidate matches weekly injection on weight loss',
      summary: 'In a 68-week study of 1,400 adults, the once-daily pill achieved 15.4% average weight reduction with a similar gastrointestinal tolerability profile to injectable peers.',
    },
    zh: {
      title: '第三期臨床試驗顯示口服 GLP-1 新藥減重成效媲美週針劑',
      summary: '一項涵蓋 1,400 名成人、為期 68 週的試驗指出，每日口服一次的新藥平均減重達 15.4%，腸胃耐受性與針劑相近。',
    },
  },
  {
    id: 602,
    topic: 'science',
    source: 'BioPharma Dive',
    url: 'https://www.biopharmadive.com/',
    hoursAgo: 6,
    en: {
      title: 'FDA clears rapid bedside blood test for early sepsis risk stratification',
      summary: 'The point-of-care assay returns a validated severity score in 12 minutes from a finger-prick sample, helping emergency teams prioritize antibiotic protocols.',
    },
    zh: {
      title: '美國 FDA 核准床邊快速敗血症風險分級血液檢測',
      summary: '該即時檢驗裝置僅需指尖採血並於 12 分鐘內提供嚴重度評分，協助急診團隊及早啟動抗生素療程。',
    },
  },
  {
    id: 701,
    topic: 'sports',
    source: 'Taipei Times',
    url: 'https://www.taipeitimes.com/News/sport/',
    hoursAgo: 3,
    en: {
      title: 'Taiwan badminton pair advances to year-end tour finals in straight games',
      summary: 'The Taiwanese doubles duo dispatched their fourth-seeded opponents 21-16, 21-14 in 38 minutes, dropping only one game across the entire group stage.',
    },
    zh: {
      title: '台灣羽球雙打組合直落二晉級年終總決賽',
      summary: '台灣雙打搭檔僅花 38 分鐘便以 21 比 16、21 比 14 擊敗第四種子對手，小組賽全程僅失一局。',
    },
  },
  {
    id: 702,
    topic: 'sports',
    source: 'BBC Sport',
    url: 'https://www.bbc.com/sport',
    hoursAgo: 6,
    en: {
      title: 'Formula 1 confirms updated 2027 power-unit energy recovery testing calendar',
      summary: 'Teams will run two three-day pre-season sessions in Bahrain and Barcelona to validate revised active-aero deployment rules.',
    },
    zh: {
      title: 'F1 公布 2027 賽季動力單元能量回收季前測試時程',
      summary: '各車隊將於巴林與巴塞隆納進行兩場各三天的季前測試，驗證新版主動式空力系統運作規範。',
    },
  },
  {
    id: 801,
    topic: 'culture',
    source: 'Taipei Times',
    url: 'https://www.taipeitimes.com/News/feat/',
    hoursAgo: 5,
    en: {
      title: 'Restored 1930s wooden tea house reopens in Dadaocheng as quiet reading room',
      summary: 'Craftsmen spent 18 months repairing cypress beams using traditional mortise joints; visitors can reserve two-hour morning tea slots overlooking the courtyard.',
    },
    zh: {
      title: '大稻埕 1930 年代木造茶屋修復重啟，化身靜謐晨讀空間',
      summary: '匠師歷時 18 個月以傳統榫卯工法修復檜木樑柱，現開放民眾預約清晨兩小時茶席與中庭閱讀時段。',
    },
  },
]

const STORAGE_KEY = 'moku_demo_state_v1'

interface DemoUserRecord {
  profile: UserProfile
  password: string
  verified: boolean
  reads: Record<number, boolean>
  bookmarks: BookmarkItem[]
}

interface DemoState {
  currentUID: string | null
  users: Record<string, DemoUserRecord>
}

function defaultDemoState(): DemoState {
  return {
    currentUID: null,
    users: {
      'demo-zh': {
        password: 'demo',
        verified: true,
        profile: {
          uid: 'demo-zh',
          email: 'family@moku.demo',
          display_name: '晨間讀者',
          lang: 'zh-TW',
          text_size: 1,
          theme: 'auto',
          brief_length: 'standard',
          weather_enabled: true,
          weather_places: [{ city: '臺北市', district: '內湖區' }],
          push_enabled: true,
          push_time: '07:00',
          topics: ['taiwan', 'world', 'business', 'tech', 'culture'],
          push_devices: 1,
        },
        reads: {},
        bookmarks: [],
      },
      'demo-en': {
        password: 'demo',
        verified: true,
        profile: {
          uid: 'demo-en',
          email: 'alex@moku.demo',
          display_name: 'Alex',
          lang: 'en',
          text_size: 1,
          theme: 'auto',
          brief_length: 'standard',
          weather_enabled: true,
          weather_places: [{ city: '臺北市', district: '大安區' }],
          push_enabled: true,
          push_time: '07:00',
          topics: ['taiwan', 'world', 'tech', 'business', 'cyber'],
          push_devices: 1,
        },
        reads: {},
        bookmarks: [],
      },
    },
  }
}

// Storage can be unavailable in private browsing or an embedded preview.
let temporaryState: DemoState | null = null

function readState(): DemoState | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (raw) return JSON.parse(raw) as DemoState
  } catch {
    // ignore storage errors
  }
  return temporaryState
}

function loadState(): DemoState {
  return readState() ?? defaultDemoState()
}

function saveState(s: DemoState) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(s))
  } catch {
    temporaryState = s
  }
}

function taipeiDates(): string[] {
  const now = new Date()
  const out: string[] = []
  for (let i = 0; i < 3; i++) {
    const d = new Date(now.getTime() - i * 86400000)
    const fmt = new Intl.DateTimeFormat('en-CA', {
      timeZone: 'Asia/Taipei',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    }).format(d)
    out.push(fmt)
  }
  return out
}

function sampleWeatherCard(place: Place, date: string, dayOffset: number, lang: Lang): WeatherCardData {
  const hash = (place.city + place.district).split('').reduce((a, c) => a + c.charCodeAt(0), 0)
  const shift = (hash % 3) - 1 + dayOffset
  const lo = 17 + shift
  const hi = 23 + shift
  const rain = dayOffset === 0 ? 40 : dayOffset === 1 ? 70 : 10
  const cond = rain >= 60 ? '多雲短暫雨' : rain >= 30 ? '多雲時晴' : '晴時多雲'

  return {
    city: place.city,
    district: place.district,
    summary: {
      date,
      place: place.city + place.district,
      temp_min: lo,
      temp_max: hi,
      feels_min: lo - 1,
      feels_max: hi,
      rain_chance: rain,
      humidity_avg: 74,
      wind_max_beaufort: 3,
      conditions: [cond],
      periods: [
        { name: '早上 06–12', temp_min: lo, temp_max: lo + 3, feels_min: lo - 1, feels_max: lo + 2, rain_chance: rain >= 40 ? 40 : 10, condition: cond },
        { name: '下午 12–18', temp_min: hi - 2, temp_max: hi, feels_min: hi - 2, feels_max: hi, rain_chance: rain, condition: cond },
        { name: '晚上 18–24', temp_min: lo + 1, temp_max: lo + 3, feels_min: lo, feels_max: lo + 2, rain_chance: Math.max(10, rain - 20), condition: '多雲' },
      ],
    },
    advice:
      lang === 'zh-TW'
        ? {
            headline: `${lo}–${hi}°C ${cond}，降雨 ${rain}%`,
            wear: [
              '溫和：短袖或薄長袖。',
              `早晚體感 ${lo - 1}°：搭件防風薄外套。`,
            ],
            bring: rain >= 30 ? [`摺疊傘 — 降雨機率 ${rain}%（下午）。`] : [],
            comparison: [
              dayOffset === 0
                ? `體感比昨天冷 3°（高溫 ${hi}° 對 ${hi + 3}°）。建議比昨天多穿一件。`
                : `體感與前日相近（高溫 ${hi}°）。穿法相同即可。`,
            ],
          }
        : {
            headline: `${lo}–${hi}°C ${cond}, rain ${rain}%`,
            wear: [
              'Mild: T-shirt or thin long sleeves.',
              `Morning/night feels like ${lo - 1}°: wind resistant jacket.`,
            ],
            bring: rain >= 30 ? [`Compact umbrella — ${rain}% chance of rain (Afternoon).`] : [],
            comparison: [
              dayOffset === 0
                ? `Today feels 3° colder than yesterday (high ${hi}° vs ${hi + 3}°). Wear one more layer.`
                : `Feels about the same as the day before (high ${hi}°). The same outfit works.`,
            ],
          },
  }
}

export const demoBackend = {
  getConfig(): AppConfig {
    return {
      firebase: { apiKey: '', authDomain: '', projectId: '' },
      vapidPublicKey: '',
      topics: DEMO_TOPICS,
      cities: DEMO_CITIES,
    }
  },

  // Open the sample paper on first visit only. Respect sign-out on later visits.
  initialSession(lang: Lang) {
    if (!readState()) {
      return this.signInPreset(lang === 'en' ? 'demo-en' : 'demo-zh')
    }
    return this.getCurrentSession()
  },

  getCurrentSession(): { uid: string; email: string; verified: boolean } | null {
    const s = loadState()
    if (!s.currentUID || !s.users[s.currentUID]) return null
    const rec = s.users[s.currentUID]
    return { uid: rec.profile.uid, email: rec.profile.email, verified: rec.verified }
  },

  signInPreset(uid: 'demo-en' | 'demo-zh') {
    const s = loadState()
    if (!s.users[uid]) {
      const def = defaultDemoState()
      s.users[uid] = def.users[uid]
    }
    s.currentUID = uid
    saveState(s)
    return { uid, email: s.users[uid].profile.email, verified: true }
  },

  signIn(email: string, password: string) {
    const s = loadState()
    const clean = email.trim().toLowerCase()
    const match = Object.values(s.users).find((u) => u.profile.email.toLowerCase() === clean)
    if (!match || match.password !== password) {
      throw new Error('Invalid email or password (in prototype, create a new account or pick a preset).')
    }
    s.currentUID = match.profile.uid
    saveState(s)
    return { uid: match.profile.uid, email: match.profile.email, verified: match.verified }
  },

  signUp(email: string, password: string, lang: Lang) {
    const s = loadState()
    const clean = email.trim().toLowerCase()
    if (!clean.includes('@') || password.length < 6) {
      throw new Error('Enter a valid email and a password of at least 6 characters.')
    }
    if (Object.values(s.users).some((u) => u.profile.email.toLowerCase() === clean)) {
      throw new Error('An account with this email already exists in this browser.')
    }
    const uid = 'demo-' + Date.now()
    const name = clean.split('@')[0]
    s.users[uid] = {
      password,
      verified: false,
      profile: {
        uid,
        email: clean,
        display_name: name,
        lang,
        text_size: 1,
        theme: 'auto',
        brief_length: 'standard',
        weather_enabled: true,
        weather_places: [{ city: '臺北市', district: '內湖區' }],
        push_enabled: false,
        push_time: '07:00',
        topics: ['taiwan', 'world', 'tech'],
        push_devices: 0,
      },
      reads: {},
      bookmarks: [],
    }
    s.currentUID = uid
    saveState(s)
    return { uid, email: clean, verified: false }
  },

  verifyCurrent() {
    const s = loadState()
    if (!s.currentUID || !s.users[s.currentUID]) return null
    s.users[s.currentUID].verified = true
    saveState(s)
    const rec = s.users[s.currentUID]
    return { uid: rec.profile.uid, email: rec.profile.email, verified: true }
  },

  signOut() {
    const s = loadState()
    s.currentUID = null
    saveState(s)
  },

  getMe(): UserProfile {
    const s = loadState()
    if (!s.currentUID || !s.users[s.currentUID]) throw new Error('Not signed in')
    return { ...s.users[s.currentUID].profile }
  },

  updateSettings(upd: SettingsUpdate): UserProfile {
    const s = loadState()
    if (!s.currentUID || !s.users[s.currentUID]) throw new Error('Not signed in')
    const cur = s.users[s.currentUID].profile
    s.users[s.currentUID].profile = {
      ...cur,
      ...upd,
    }
    saveState(s)
    return { ...s.users[s.currentUID].profile }
  },

  getBrief(dateParam?: string): BriefResponse {
    const s = loadState()
    if (!s.currentUID || !s.users[s.currentUID]) throw new Error('Not signed in')
    const rec = s.users[s.currentUID]
    const u = rec.profile
    const dates = taipeiDates()
    const date = dateParam && dates.includes(dateParam) ? dateParam : dates[0]
    const dayOffset = Math.max(0, dates.indexOf(date))

    const weather: WeatherCardData[] = u.weather_enabled
      ? u.weather_places.map((p) => sampleWeatherCard(p, date, dayOffset, u.lang))
      : []

    const perTopic = u.brief_length === 'compact' ? 3 : u.brief_length === 'deep' ? 8 : 5
    const savedSet = new Set(rec.bookmarks.map((b) => b.article_id))

    const sections: TopicSection[] = u.topics
      .map((tid) => DEMO_TOPICS.find((t) => t.id === tid))
      .filter((t): t is TopicCatalogItem => Boolean(t))
      .map((topic) => {
        const items: ArticleItem[] = SAMPLE_STORIES.filter((st) => st.topic === topic.id)
          .slice(0, perTopic)
          .map((st) => {
            const artID = st.id + dayOffset * 1000
            const loc = u.lang === 'zh-TW' ? st.zh : st.en
            return {
              id: artID,
              brief_date: date,
              topic_id: topic.id,
              source_name: st.source,
              title: loc.title,
              url: st.url,
              summary: loc.summary,
              published_at: new Date(Date.now() - (st.hoursAgo + dayOffset * 24) * 3600000).toISOString(),
              is_read: Boolean(rec.reads[artID]),
              is_bookmarked: savedSet.has(artID),
              cve: st.cve,
              ransomware: st.ransomware,
            }
          })
        return {
          id: topic.id,
          name: u.lang === 'zh-TW' ? topic.name_zh : topic.name_en,
          sources: topic.sources,
          items,
        }
      })

    return {
      date,
      lang: u.lang,
      weather,
      sections,
      available_dates: dates,
    }
  },

  setRead(articleID: number, read: boolean) {
    const s = loadState()
    if (!s.currentUID || !s.users[s.currentUID]) return
    if (read) s.users[s.currentUID].reads[articleID] = true
    else delete s.users[s.currentUID].reads[articleID]
    saveState(s)
  },

  listBookmarks(): BookmarkItem[] {
    const s = loadState()
    if (!s.currentUID || !s.users[s.currentUID]) return []
    return [...s.users[s.currentUID].bookmarks]
  },

  toggleBookmark(article: ArticleItem, save: boolean) {
    const s = loadState()
    if (!s.currentUID || !s.users[s.currentUID]) return
    const rec = s.users[s.currentUID]
    rec.bookmarks = rec.bookmarks.filter((b) => b.article_id !== article.id)
    if (save) {
      rec.bookmarks.unshift({
        article_id: article.id,
        saved_at: new Date().toISOString(),
        brief_date: article.brief_date,
        topic_id: article.topic_id,
        source_name: article.source_name,
        title: article.title,
        url: article.url,
        summary: article.summary,
        published_at: article.published_at,
      })
    }
    saveState(s)
  },

  removeBookmark(articleID: number) {
    const s = loadState()
    if (!s.currentUID || !s.users[s.currentUID]) return
    s.users[s.currentUID].bookmarks = s.users[s.currentUID].bookmarks.filter((b) => b.article_id !== articleID)
    saveState(s)
  },

  setPushDevice(enabled: boolean) {
    const s = loadState()
    if (!s.currentUID || !s.users[s.currentUID]) return
    s.users[s.currentUID].profile.push_devices = enabled ? 1 : 0
    s.users[s.currentUID].profile.push_enabled = enabled
    saveState(s)
  },
}
