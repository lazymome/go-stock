package data

import (
	"encoding/json"
	"fmt"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"sort"
	"strings"
	"sync"
	"time"
)

// MarketCloudStockItem 大盘云图单只个股轻量快照
type MarketCloudStockItem struct {
	Code         string  `json:"code"`         // 标准代码，如 600519.SH / 000001.SZ / 830799.BJ
	RawCode      string  `json:"rawCode"`      // 6位纯数字代码
	Name         string  `json:"name"`         // 股票简称
	IndustryCode string  `json:"industryCode"` // 所属行业BK代码
	IndustryName string  `json:"industryName"` // 所属行业名称
	Price        float64 `json:"price"`        // 最新价
	ChangePct    float64 `json:"changePct"`    // 今日涨跌幅(%)
	Speed5m      float64 `json:"speed5m"`      // 5分钟涨速(%)
	Amount       float64 `json:"amount"`       // 成交额(元)
	TotalMv      float64 `json:"totalMv"`      // 总市值(元)
	FloatMv      float64 `json:"floatMv"`      // 流通市值(元)
	MainInflow   float64 `json:"mainInflow"`   // 主力净流入(元)
	TurnoverRate float64 `json:"turnoverRate"` // 换手率(%)
}

// MarketCloudSectorItem 大盘云图行业/板块节点
type MarketCloudSectorItem struct {
	Code         string                 `json:"code"`         // 板块代码 BKxxxx
	Name         string                 `json:"name"`         // 板块名称
	ChangePct    float64                `json:"changePct"`    // 板块涨跌幅(%)
	Amount       float64                `json:"amount"`       // 板块成交额(元)
	TotalMv      float64                `json:"totalMv"`      // 板块总市值(元)
	FloatMv      float64                `json:"floatMv"`      // 板块流通市值(元)
	MainInflow   float64                `json:"mainInflow"`   // 主力净流入(元)
	UpCount      int                    `json:"upCount"`      // 上涨家数
	DownCount    int                    `json:"downCount"`    // 下跌家数
	LeaderCode   string                 `json:"leaderCode"`   // 领涨股标准代码
	LeaderName   string                 `json:"leaderName"`   // 领涨股名称
	LeaderChange float64                `json:"leaderChange"` // 领涨股涨幅(%)
	StockCount   int                    `json:"stockCount"`   // 已挂载成分股数
	Children     []MarketCloudStockItem `json:"children"`     // 板块下属个股
}

// MarketCloudSnapshot 大盘云图完整响应
type MarketCloudSnapshot struct {
	LocalFallback bool                    `json:"localFallback"` // 本地缓存缺少市值、资金流及涨速，不能作为有效零值使用
	Source        string                  `json:"source"`
	Scope         string                  `json:"scope"`
	UpdatedAt     string                  `json:"updatedAt"`
	TotalStocks   int                     `json:"totalStocks"`
	ProviderTotal int                     `json:"providerTotal"` // 数据源报告的该范围证券数；本地回退时未知
	CoveragePct   float64                 `json:"coveragePct"`
	CoverageKnown bool                    `json:"coverageKnown"`
	Limited       bool                    `json:"limited"` // 有意限制范围（如核心市值前2000）
	Partial       bool                    `json:"partial"` // 请求失败或展示数据少于数据源报告数量
	Stale         bool                    `json:"stale"`   // 请求失败后返回的上次成功快照
	UpTotal       int                     `json:"upTotal"`
	DownTotal     int                     `json:"downTotal"`
	FlatTotal     int                     `json:"flatTotal"`
	Sectors       []MarketCloudSectorItem `json:"sectors"`
}

type marketCloudCacheEntry struct {
	snapshot  *MarketCloudSnapshot
	expiresAt time.Time
}

var (
	marketCloudCacheMu sync.RWMutex
	marketCloudCache   = make(map[string]marketCloudCacheEntry)
)

// MarketCloudApi 原生大盘云图聚合 API
type MarketCloudApi struct{}

func NewMarketCloudApi() *MarketCloudApi {
	return &MarketCloudApi{}
}

// NormalizeAShareSymbol 将东财市场码 + 6位代码归一化为标准后缀代码（600519.SH）
func NormalizeAShareSymbol(rawCode string, market int) string {
	code := strings.TrimSpace(rawCode)
	if code == "" {
		return ""
	}
	upper := strings.ToUpper(code)
	if strings.HasSuffix(upper, ".SH") || strings.HasSuffix(upper, ".SZ") || strings.HasSuffix(upper, ".BJ") {
		return upper
	}
	lower := strings.ToLower(code)
	if strings.HasPrefix(lower, "sh") && len(code) > 2 {
		return strings.ToUpper(code[2:]) + ".SH"
	}
	if strings.HasPrefix(lower, "sz") && len(code) > 2 {
		return strings.ToUpper(code[2:]) + ".SZ"
	}
	if strings.HasPrefix(lower, "bj") && len(code) > 2 {
		return strings.ToUpper(code[2:]) + ".BJ"
	}
	if market == 1 {
		return upper + ".SH"
	}
	if market == 0 {
		if strings.HasPrefix(upper, "8") || strings.HasPrefix(upper, "92") || strings.HasPrefix(upper, "43") {
			return upper + ".BJ"
		}
		return upper + ".SZ"
	}
	switch {
	case strings.HasPrefix(upper, "6") || strings.HasPrefix(upper, "900"):
		return upper + ".SH"
	case strings.HasPrefix(upper, "8") || strings.HasPrefix(upper, "92") || strings.HasPrefix(upper, "43"):
		return upper + ".BJ"
	default:
		return upper + ".SZ"
	}
}

type emCloudListResp struct {
	Data struct {
		Total int              `json:"total"`
		Diff  []emCloudRawItem `json:"diff"`
	} `json:"data"`
}

type emCloudRawItem struct {
	F12  string `json:"f12"`  // 代码
	F13  int    `json:"f13"`  // 市场 (1=沪, 0=深/京, 90=板块)
	F14  string `json:"f14"`  // 名称
	F2   any    `json:"f2"`   // 最新价
	F3   any    `json:"f3"`   // 涨跌幅
	F6   any    `json:"f6"`   // 成交额
	F8   any    `json:"f8"`   // 换手率
	F20  any    `json:"f20"`  // 总市值
	F21  any    `json:"f21"`  // 流通市值
	F22  any    `json:"f22"`  // 5分钟涨速
	F62  any    `json:"f62"`  // 主力净流入
	F100 string `json:"f100"` // 所属行业名称
	F104 any    `json:"f104"` // 板块上涨家数
	F105 any    `json:"f105"` // 板块下跌家数
	F128 string `json:"f128"` // 领涨股名称
	F136 any    `json:"f136"` // 领涨股涨跌幅
	F140 string `json:"f140"` // 领涨股代码
	F141 int    `json:"f141"` // 领涨股市场
}

func fetchEMCloudList(fs, fields, fid string, page, pageSize int) (*emCloudListResp, error) {
	var lastErr error
	for _, host := range bkConstituentsHosts {
		url := fmt.Sprintf(
			"%s/api/qt/clist/get?pn=%d&pz=%d&po=1&np=1&fltt=2&invt=2&fid=%s&fs=%s&fields=%s&_=%d",
			host, page, pageSize, fid, fs, fields, time.Now().UnixMilli(),
		)
		resp, err := SharedHTTPClient.SetTimeout(12*time.Second).R().
			SetHeader("Referer", "https://quote.eastmoney.com/stockhotmap/").
			SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36").
			Get(url)
		if err != nil {
			lastErr = err
			continue
		}
		var out emCloudListResp
		if err := json.Unmarshal(resp.Body(), &out); err != nil {
			lastErr = err
			continue
		}
		if len(out.Data.Diff) == 0 && out.Data.Total == 0 {
			continue
		}
		return &out, nil
	}
	return nil, lastErr
}

func isAShareActiveWindow(now time.Time) bool {
	wd := now.Weekday()
	if wd == time.Saturday || wd == time.Sunday {
		return false
	}
	hm := now.Hour()*100 + now.Minute()
	return (hm >= 915 && hm <= 1135) || (hm >= 1255 && hm <= 1505)
}

// GroupCloudStocksIntoSectors 将个股列表归并进板块树并补算聚合指标
func GroupCloudStocksIntoSectors(sectors []MarketCloudSectorItem, stocks []MarketCloudStockItem) *MarketCloudSnapshot {
	sectorIdxByName := make(map[string]int, len(sectors))
	sectorIdxByCode := make(map[string]int, len(sectors))
	outSectors := make([]MarketCloudSectorItem, len(sectors))
	for i, s := range sectors {
		s.Children = make([]MarketCloudStockItem, 0, 24)
		outSectors[i] = s
		if s.Name != "" {
			sectorIdxByName[s.Name] = i
		}
		if s.Code != "" {
			sectorIdxByCode[strings.ToUpper(s.Code)] = i
		}
	}

	fallbackBuckets := make(map[string]*MarketCloudSectorItem)
	var upTotal, downTotal, flatTotal int

	for _, st := range stocks {
		if st.ChangePct > 0.0001 {
			upTotal++
		} else if st.ChangePct < -0.0001 {
			downTotal++
		} else {
			flatTotal++
		}

		idx, ok := -1, false
		if st.IndustryCode != "" {
			idx, ok = sectorIdxByCode[strings.ToUpper(st.IndustryCode)]
		}
		if !ok && st.IndustryName != "" {
			idx, ok = sectorIdxByName[st.IndustryName]
		}
		if ok && idx >= 0 {
			st.IndustryCode = outSectors[idx].Code
			st.IndustryName = outSectors[idx].Name
			outSectors[idx].Children = append(outSectors[idx].Children, st)
			continue
		}

		indName := strings.TrimSpace(st.IndustryName)
		if indName == "" || indName == "-" {
			indName = "其他板块"
		}
		bucket, exists := fallbackBuckets[indName]
		if !exists {
			bucket = &MarketCloudSectorItem{
				Code:     "IND_" + indName,
				Name:     indName,
				Children: make([]MarketCloudStockItem, 0, 16),
			}
			fallbackBuckets[indName] = bucket
		}
		bucket.Children = append(bucket.Children, st)
	}

	for _, b := range fallbackBuckets {
		outSectors = append(outSectors, *b)
	}

	filtered := make([]MarketCloudSectorItem, 0, len(outSectors))
	for i := range outSectors {
		sec := &outSectors[i]
		sort.Slice(sec.Children, func(a, b int) bool {
			if sec.Children[a].TotalMv != sec.Children[b].TotalMv {
				return sec.Children[a].TotalMv > sec.Children[b].TotalMv
			}
			return sec.Children[a].Amount > sec.Children[b].Amount
		})
		sec.StockCount = len(sec.Children)

		// 若板块自身汇总市值或涨跌统计缺失，则由成分股聚合兜底
		if sec.StockCount > 0 {
			var sumMv, sumFloatMv, sumAmt, sumInflow, weightedChange float64
			var upCnt, downCnt int
			bestLeaderIdx := 0
			for idx, c := range sec.Children {
				sumMv += c.TotalMv
				sumFloatMv += c.FloatMv
				sumAmt += c.Amount
				sumInflow += c.MainInflow
				if c.TotalMv > 0 {
					weightedChange += c.ChangePct * c.TotalMv
				}
				if c.ChangePct > 0.0001 {
					upCnt++
				} else if c.ChangePct < -0.0001 {
					downCnt++
				}
				if c.ChangePct > sec.Children[bestLeaderIdx].ChangePct {
					bestLeaderIdx = idx
				}
			}
			if sec.TotalMv <= 0 {
				sec.TotalMv = sumMv
			}
			if sec.FloatMv <= 0 {
				sec.FloatMv = sumFloatMv
			}
			if sec.Amount <= 0 {
				sec.Amount = sumAmt
			}
			if sec.MainInflow == 0 {
				sec.MainInflow = sumInflow
			}
			if sec.ChangePct == 0 && sumMv > 0 {
				sec.ChangePct = weightedChange / sumMv
			}
			if sec.UpCount == 0 && sec.DownCount == 0 {
				sec.UpCount = upCnt
				sec.DownCount = downCnt
			}
			if sec.LeaderName == "" {
				sec.LeaderCode = sec.Children[bestLeaderIdx].Code
				sec.LeaderName = sec.Children[bestLeaderIdx].Name
				sec.LeaderChange = sec.Children[bestLeaderIdx].ChangePct
			}
		}

		if sec.TotalMv > 0 || sec.Amount > 0 || sec.StockCount > 0 {
			filtered = append(filtered, *sec)
		}
	}

	sort.Slice(filtered, func(a, b int) bool {
		if filtered[a].TotalMv != filtered[b].TotalMv {
			return filtered[a].TotalMv > filtered[b].TotalMv
		}
		return filtered[a].Amount > filtered[b].Amount
	})

	return &MarketCloudSnapshot{
		UpdatedAt:   time.Now().Format("2006-01-02 15:04:05"),
		TotalStocks: len(stocks),
		UpTotal:     upTotal,
		DownTotal:   downTotal,
		FlatTotal:   flatTotal,
		Sectors:     filtered,
	}
}

func applyMarketCloudCoverage(snapshot *MarketCloudSnapshot, providerTotal, fetchedStocks, providerPages, maxPages, pageSize int) {
	if snapshot == nil {
		return
	}
	snapshot.ProviderTotal = providerTotal
	snapshot.CoverageKnown = providerTotal > 0
	if providerTotal > 0 {
		snapshot.CoveragePct = float64(fetchedStocks) * 100 / float64(providerTotal)
	}
	snapshot.Limited = providerPages > maxPages
	expectedFetched := providerTotal
	if cap := maxPages * pageSize; expectedFetched > cap {
		expectedFetched = cap
	}
	snapshot.Partial = fetchedStocks < expectedFetched
}

// GetMarketCloudSnapshot 获取大盘云图快照
// scope: "all" (全部行业 + 核心市值前2000个股) | "full" (尽量拉取全量A股，最多6000只) | "BKxxxx" (单板块成分股)
func (m *MarketCloudApi) GetMarketCloudSnapshot(scope string) *MarketCloudSnapshot {
	normScope := strings.TrimSpace(scope)
	if normScope == "" {
		normScope = "all"
	}
	cacheKey := strings.ToUpper(normScope)
	now := time.Now()

	marketCloudCacheMu.RLock()
	cached, hasCached := marketCloudCache[cacheKey]
	marketCloudCacheMu.RUnlock()
	if hasCached && now.Before(cached.expiresAt) && cached.snapshot != nil {
		return cached.snapshot
	}

	var snapshot *MarketCloudSnapshot
	if strings.HasPrefix(cacheKey, "BK") {
		snapshot = m.fetchSingleBoardSnapshot(cacheKey)
	} else {
		maxPages := 10 // 10 * 200 = 2000 只核心市值股票，首屏极速且覆盖全A核心权重
		if strings.EqualFold(normScope, "full") {
			maxPages = 30
		}
		snapshot = m.fetchFullMarketCloud(normScope, maxPages)
	}

	if snapshot == nil || len(snapshot.Sectors) == 0 || snapshot.Partial {
		if hasCached && cached.snapshot != nil {
			stale := *cached.snapshot
			stale.Stale = true
			return &stale
		}
		if snapshot != nil && len(snapshot.Sectors) > 0 {
			return snapshot
		}
		fallback := m.buildLocalDBFallback(normScope)
		if fallback != nil {
			return fallback
		}
		return &MarketCloudSnapshot{
			Scope:     normScope,
			UpdatedAt: now.Format("2006-01-02 15:04:05"),
			Partial:   true,
			Sectors:   []MarketCloudSectorItem{},
		}
	}

	ttl := 180 * time.Second
	if isAShareActiveWindow(now) {
		ttl = 15 * time.Second
	}
	marketCloudCacheMu.Lock()
	marketCloudCache[cacheKey] = marketCloudCacheEntry{
		snapshot:  snapshot,
		expiresAt: now.Add(ttl),
	}
	marketCloudCacheMu.Unlock()
	return snapshot
}

func (m *MarketCloudApi) fetchSingleBoardSnapshot(bkCode string) *MarketCloudSnapshot {
	constituents := NewBKConstituentsApi().GetBKConstituentStocks(bkCode)
	if len(constituents) == 0 {
		return nil
	}
	stocks := make([]MarketCloudStockItem, 0, len(constituents))
	for _, c := range constituents {
		stocks = append(stocks, MarketCloudStockItem{
			Code:         NormalizeAShareSymbol(c.Code, -1),
			RawCode:      c.Code,
			Name:         c.Name,
			IndustryCode: bkCode,
			IndustryName: bkCode,
			Price:        c.Price,
			ChangePct:    c.ChangePercent,
			Amount:       c.DealAmount,
			TotalMv:      c.TotalMarketCap,
			FloatMv:      c.FlowMarketCap,
			MainInflow:   c.MainNetInflow,
			TurnoverRate: c.TurnoverRate,
		})
	}
	snap := GroupCloudStocksIntoSectors([]MarketCloudSectorItem{{Code: bkCode, Name: bkCode}}, stocks)
	snap.Scope = bkCode
	return snap
}

func (m *MarketCloudApi) fetchFullMarketCloud(scope string, maxPages int) *MarketCloudSnapshot {
	// 1. 拉取东财全行业板块列表 (m:90+t:2+f:!50)
	sectorFields := "f12,f14,f3,f6,f20,f21,f62,f104,f105,f128,f136,f140,f141"
	sectorResp, err := fetchEMCloudList("m:90+t:2+f:!50", sectorFields, "f20", 1, 120)
	var sectors []MarketCloudSectorItem
	if err != nil {
		logger.SugaredLogger.Warnf("GetMarketCloudSnapshot sector list warning: %v", err)
	} else if sectorResp != nil {
		sectors = make([]MarketCloudSectorItem, 0, len(sectorResp.Data.Diff))
		for _, it := range sectorResp.Data.Diff {
			if strings.TrimSpace(it.F12) == "" || strings.TrimSpace(it.F14) == "" {
				continue
			}
			sectors = append(sectors, MarketCloudSectorItem{
				Code:         it.F12,
				Name:         it.F14,
				ChangePct:    toFloatOrZero(it.F3),
				Amount:       toFloatOrZero(it.F6),
				TotalMv:      toFloatOrZero(it.F20),
				FloatMv:      toFloatOrZero(it.F21),
				MainInflow:   toFloatOrZero(it.F62),
				UpCount:      int(toFloatOrZero(it.F104)),
				DownCount:    int(toFloatOrZero(it.F105)),
				LeaderCode:   NormalizeAShareSymbol(it.F140, it.F141),
				LeaderName:   it.F128,
				LeaderChange: toFloatOrZero(it.F136),
			})
		}
	}

	// 2. 拉取沪深京 A 股核心市值个股列表，按总市值降序并发分页
	stockFs := "m:0+t:6,m:0+t:80,m:1+t:2,m:1+t:23,m:0+t:81+s:2048"
	stockFields := "f12,f13,f14,f2,f3,f6,f8,f20,f21,f22,f62,f100"
	const pageSize = 200

	firstResp, err := fetchEMCloudList(stockFs, stockFields, "f20", 1, pageSize)
	if err != nil || firstResp == nil {
		if len(sectors) > 0 {
			snap := GroupCloudStocksIntoSectors(sectors, nil)
			snap.Scope = scope
			snap.Source = "东方财富公开行情"
			snap.Partial = true
			return snap
		}
		return nil
	}

	total := firstResp.Data.Total
	neededPages := (total + pageSize - 1) / pageSize
	providerPages := neededPages
	if neededPages > maxPages {
		neededPages = maxPages
	}
	if neededPages < 1 {
		neededPages = 1
	}

	pageItems := make([][]emCloudRawItem, neededPages)
	pageLoaded := make([]bool, neededPages)
	pageItems[0] = firstResp.Data.Diff
	pageLoaded[0] = true

	if neededPages > 1 {
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for p := 2; p <= neededPages; p++ {
			pageNo := p
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				r, pErr := fetchEMCloudList(stockFs, stockFields, "f20", pageNo, pageSize)
				if pErr == nil && r != nil {
					pageItems[pageNo-1] = r.Data.Diff
					pageLoaded[pageNo-1] = true
				}
			}()
		}
		wg.Wait()
	}

	seen := make(map[string]struct{}, neededPages*pageSize)
	stocks := make([]MarketCloudStockItem, 0, neededPages*pageSize)
	for _, diff := range pageItems {
		for _, raw := range diff {
			if raw.F12 == "" || raw.F14 == "" {
				continue
			}
			stdCode := NormalizeAShareSymbol(raw.F12, raw.F13)
			if _, dup := seen[stdCode]; dup {
				continue
			}
			seen[stdCode] = struct{}{}
			totalMv := toFloatOrZero(raw.F20)
			amt := toFloatOrZero(raw.F6)
			if totalMv <= 0 && amt <= 0 {
				continue
			}
			stocks = append(stocks, MarketCloudStockItem{
				Code:         stdCode,
				RawCode:      raw.F12,
				Name:         raw.F14,
				IndustryName: strings.TrimSpace(raw.F100),
				Price:        toFloatOrZero(raw.F2),
				ChangePct:    toFloatOrZero(raw.F3),
				Speed5m:      toFloatOrZero(raw.F22),
				Amount:       amt,
				TotalMv:      totalMv,
				FloatMv:      toFloatOrZero(raw.F21),
				MainInflow:   toFloatOrZero(raw.F62),
				TurnoverRate: toFloatOrZero(raw.F8),
			})
		}
	}

	snap := GroupCloudStocksIntoSectors(sectors, stocks)
	snap.Scope = scope
	snap.Source = "东方财富公开行情"
	applyMarketCloudCoverage(snap, total, len(stocks), providerPages, maxPages, pageSize)
	for _, loaded := range pageLoaded {
		if !loaded {
			snap.Partial = true
		}
	}
	return snap
}

// buildLocalDBFallback 当外部网络不可达时从本地缓存表构建基础云图，确保离线不白屏
func (m *MarketCloudApi) buildLocalDBFallback(scope string) *MarketCloudSnapshot {
	if db.Dao == nil {
		return nil
	}
	var rows []models.AllStockInfo
	if err := db.Dao.Model(&models.AllStockInfo{}).Order("dealamount desc").Limit(800).Find(&rows).Error; err != nil || len(rows) == 0 {
		return nil
	}
	stocks := make([]MarketCloudStockItem, 0, len(rows))
	for _, r := range rows {
		stdCode := NormalizeAShareSymbol(r.SECURITYCODE, -1)
		if r.SECUCODE != "" {
			stdCode = strings.ToUpper(strings.TrimSpace(r.SECUCODE))
		}
		// 本地缓存不含市值，保持缺失；前端根据 LocalFallback 使用成交额面积。
		stocks = append(stocks, MarketCloudStockItem{
			Code:         stdCode,
			RawCode:      r.SECURITYCODE,
			Name:         r.SECURITYNAMEABBR,
			IndustryName: r.INDUSTRY,
			Price:        toFloatOrZero(r.NEWPRICE),
			ChangePct:    toFloatOrZero(r.CHANGERATE),
			Amount:       toFloatOrZero(r.DEALAMOUNT),
			TurnoverRate: toFloatOrZero(r.TURNOVERRATE),
		})
	}
	snap := GroupCloudStocksIntoSectors(nil, stocks)
	snap.Scope = scope
	snap.LocalFallback = true
	snap.Source = "本地行情缓存（最多800只）"
	snap.Partial = true
	return snap
}
