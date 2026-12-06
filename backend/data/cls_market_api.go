package data

import (
	"encoding/json"
	"fmt"
	"go-stock/backend/logger"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ClsMarketApi 财联社市场数据接口
type ClsMarketApi struct{}

func NewClsMarketApi() *ClsMarketApi {
	return &ClsMarketApi{}
}

// IndexTlineItem 指数分时数据点
type IndexTlineItem struct {
	Date            int     `json:"date"`             // 日期 YYYYMMDD
	Minute          int     `json:"minute"`           // 时间 HHMM
	LastPx          float64 `json:"last_px"`          // 最新价
	Change          float64 `json:"change"`           // 涨跌幅
	ChangeColor     int     `json:"change_color"`     // 0=跌 1=涨
	Amp             float64 `json:"amp"`              // 振幅
	PreclosePx      float64 `json:"preclose_px"`      // 昨收
	OpenPx          float64 `json:"open_px"`          // 开盘
	ChangePx        float64 `json:"change_px"`        // 涨跌点数
	BusinessAmount  int64   `json:"business_amount"`  // 成交量(股)
	BusinessBalance float64 `json:"business_balance"` // 成交额(元)
}

// IndexTlineResult 指数分时数据返回
type IndexTlineResult struct {
	Date             string           `json:"date"`             // 日期 YYYY-MM-DD
	TotalBalance     float64          `json:"totalBalance"`     // 两市成交额(元)
	PrevBalance      float64          `json:"prevBalance"`      // 上一交易日成交额(元)
	BalanceChange    float64          `json:"balanceChange"`    // 成交额变化(元, 正=放量 负=缩量)
	BalanceChangePct float64          `json:"balanceChangePct"` // 成交额变化百分比(%)
	Items            []IndexTlineItem `json:"items"`            // 分时数据
}

// SectorAnchor 板块异动事件
type SectorAnchor struct {
	SymbolCode string `json:"symbol_code"` // 板块代码
	SymbolName string `json:"symbol_name"` // 板块名称
	ArticleID  int    `json:"article_id"`  // 文章ID
	CTime      string `json:"c_time"`      // 异动时间
	Float      string `json:"float"`       // up=涨, down=跌
}

// MarketEmotion 市场情绪数据
type MarketEmotion struct {
	MarketDegree      string `json:"market_degree"`          // 市场热度 0-100
	ShszBalance       string `json:"shsz_balance"`           // 两市成交额
	ShszBalanceChange string `json:"shsz_balance_change_px"` // 成交额变化
	UpRatio           string `json:"up_ratio"`               // 上涨比例
	UpRatioNum        string `json:"up_ratio_num"`           // 上涨家数
	Performance       string `json:"performance"`            // 表现(涨幅)
	UpOpenRatio       string `json:"up_open_ratio"`          // 开板率
	ProfitRatio       string `json:"profit_ratio"`           // 获利率
	UpDownDis         struct {
		SuspendNum int `json:"suspend_num"` // 停牌
		UpNum      int `json:"up_num"`      // 涨停
		DownNum    int `json:"down_num"`    // 跌停
		RiseNum    int `json:"rise_num"`    // 上涨
		FallNum    int `json:"fall_num"`    // 下跌
		FlatNum    int `json:"flat_num"`    // 平
	} `json:"up_down_dis"`
	LimitUpBoard struct {
		Row1 []string `json:"row1"` // ["一板","二板","三板","高度板"]
		Row2 []string `json:"row2"` // 数量
		Row3 []string `json:"row3"` // 连板率
	} `json:"limit_up_board"`
}

// GetMarketEmotion 获取市场情绪数据
func (a *ClsMarketApi) GetMarketEmotion() (*MarketEmotion, error) {
	url := "https://x-quote.cls.cn/v2/quote/a/stock/emotion?app=CailianpressWeb&os=web&sv=8.7.9"
	body, err := a.httpGet(url)
	if err != nil {
		logger.SugaredLogger.Errorf("获取市场情绪数据失败: %v", err)
		return nil, err
	}
	var resp struct {
		Code int           `json:"code"`
		Msg  string        `json:"msg"`
		Data MarketEmotion `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		logger.SugaredLogger.Errorf("解析市场情绪数据失败: %v", err)
		return nil, err
	}
	return &resp.Data, nil
}

// IndexQuoteItem 指数行情
type IndexQuoteItem struct {
	SecuCode   string  `json:"secu_code"` // 指数代码
	SecuName   string  `json:"secu_name"` // 指数名称
	LastPx     float64 `json:"last_px"`   // 最新价格
	Change     float64 `json:"change"`    // 涨跌幅(小数, 如0.0152=1.52%)
	ChangePx   float64 `json:"change_px"` // 涨跌点数
	Source     string  `json:"source"`
	ReceivedAt string  `json:"receivedAt"`
}

// GetIndexQuotes 获取A股主要指数行情（来源于财联社首页API）
func (a *ClsMarketApi) GetIndexQuotes() ([]IndexQuoteItem, error) {
	url := "https://x-quote.cls.cn/quote/index/home?app=CailianpressWeb&os=web&sv=8.7.9"
	body, err := a.httpGet(url)
	if err != nil {
		logger.SugaredLogger.Errorf("获取指数行情失败: %v", err)
		return nil, err
	}
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			IndexQuote []IndexQuoteItem `json:"index_quote"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		logger.SugaredLogger.Errorf("解析指数行情失败: %v", err)
		return nil, err
	}
	return resp.Data.IndexQuote, nil
}

// GetIndexTline 获取指数分时数据
// date 格式: "2026-07-22" 或 "20260722"
func (a *ClsMarketApi) GetIndexTline(date string) (*IndexTlineResult, error) {
	dateStr := strings.ReplaceAll(date, "-", "")
	if len(dateStr) != 8 {
		dateStr = time.Now().Format("20060102")
	}

	// 尝试获取指定日期数据，若为空(非交易日)则回溯最近7天
	data, usedDateStr := a.fetchTlineDataWithFallback(dateStr)

	result := &IndexTlineResult{
		Date:  fmt.Sprintf("%s-%s-%s", usedDateStr[:4], usedDateStr[4:6], usedDateStr[6:8]),
		Items: data,
	}
	for _, item := range data {
		result.TotalBalance += item.BusinessBalance
	}

	// 回溯查找上一交易日成交额
	if result.TotalBalance > 0 {
		parsedDate, pErr := time.Parse("20060102", usedDateStr)
		if pErr == nil {
			for i := 1; i <= 7; i++ {
				prevDate := parsedDate.AddDate(0, 0, -i)
				prevDateStr := prevDate.Format("20060102")
				prevBalance, ok := a.fetchTotalBalance(prevDateStr)
				if ok && prevBalance > 0 {
					result.PrevBalance = prevBalance
					result.BalanceChange = result.TotalBalance - prevBalance
					if prevBalance > 0 {
						result.BalanceChangePct = result.BalanceChange / prevBalance * 100
					}
					break
				}
			}
		}
	}

	return result, nil
}

// fetchTlineDataWithFallback 获取 tline 数据，若指定日期为空则回溯最近交易日
func (a *ClsMarketApi) fetchTlineDataWithFallback(dateStr string) ([]IndexTlineItem, string) {
	// 先尝试指定日期
	data := a.fetchTlineData(dateStr)
	if len(data) > 0 {
		return data, dateStr
	}
	// 回溯最近7天
	parsedDate, err := time.Parse("20060102", dateStr)
	if err != nil {
		return nil, dateStr
	}
	for i := 1; i <= 7; i++ {
		prevDate := parsedDate.AddDate(0, 0, -i)
		prevDateStr := prevDate.Format("20060102")
		prevData := a.fetchTlineData(prevDateStr)
		if len(prevData) > 0 {
			return prevData, prevDateStr
		}
	}
	return nil, dateStr
}

// fetchTlineData 获取指定日期的 tline 数据
func (a *ClsMarketApi) fetchTlineData(dateStr string) []IndexTlineItem {
	url := fmt.Sprintf(
		"https://x-quote.cls.cn/quote/index/tline?app=CailianpressWeb&date=%s&os=web&sv=8.7.9",
		dateStr,
	)
	body, err := a.httpGet(url)
	if err != nil {
		return nil
	}
	var resp struct {
		Code int              `json:"code"`
		Data []IndexTlineItem `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil
	}
	return resp.Data
}

// fetchTotalBalance 获取指定日期的总成交额
func (a *ClsMarketApi) fetchTotalBalance(dateStr string) (float64, bool) {
	data := a.fetchTlineData(dateStr)
	if len(data) == 0 {
		return 0, false
	}
	var total float64
	for _, item := range data {
		total += item.BusinessBalance
	}
	return total, total > 0
}

// GetSectorAnchors 获取板块异动时间点
// date 格式: "2026-07-22" 或 "20260722"
func (a *ClsMarketApi) GetSectorAnchors(date string) ([]SectorAnchor, error) {
	dateStr := strings.ReplaceAll(date, "-", "")
	if len(dateStr) != 8 {
		dateStr = time.Now().Format("20060102")
	}

	// 尝试指定日期，若为空(非交易日)则回溯最近7天
	data := a.fetchSectorAnchors(dateStr)
	if len(data) > 0 {
		return data, nil
	}
	parsedDate, pErr := time.Parse("20060102", dateStr)
	if pErr == nil {
		for i := 1; i <= 7; i++ {
			prevDate := parsedDate.AddDate(0, 0, -i)
			prevDateStr := prevDate.Format("20060102")
			prevData := a.fetchSectorAnchors(prevDateStr)
			if len(prevData) > 0 {
				return prevData, nil
			}
		}
	}
	return nil, nil
}

// fetchSectorAnchors 获取指定日期的板块异动数据
func (a *ClsMarketApi) fetchSectorAnchors(dateStr string) []SectorAnchor {
	dateFormatted := fmt.Sprintf("%s-%s-%s", dateStr[:4], dateStr[4:6], dateStr[6:8])
	url := fmt.Sprintf(
		"https://www.cls.cn/v3/transaction/anchor?app=CailianpressWeb&cdate=%s&os=web&sv=8.7.9",
		dateFormatted,
	)
	body, err := a.httpGet(url)
	if err != nil {
		return nil
	}
	var resp struct {
		Errno int            `json:"errno"`
		Msg   string         `json:"msg"`
		Data  []SectorAnchor `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil
	}
	return resp.Data
}

func (a *ClsMarketApi) httpGet(url string) ([]byte, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", getRandomUA())
	req.Header.Set("Referer", "https://www.cls.cn/finance")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	return io.ReadAll(resp.Body)
}

// MarketTurnoverStats 大盘量能诊断统计（实时成交额、较上日、全天预测、5日/60日均额）
type MarketTurnoverStats struct {
	Date             string  `json:"date"`             // 交易日期 YYYY-MM-DD
	TotalBalance     float64 `json:"totalBalance"`     // 今日实时两市成交额(元)
	PrevBalance      float64 `json:"prevBalance"`      // 上一交易日全天/同刻成交额(元)
	BalanceChange    float64 `json:"balanceChange"`    // 较上一日增减(元)
	BalanceChangePct float64 `json:"balanceChangePct"` // 较上一日增减百分比(%)
	PredictedBalance float64 `json:"predictedBalance"` // 预测全天成交额(元)
	Avg5dBalance     float64 `json:"avg5dBalance"`     // 近5个已完成交易日均额(元)
	Avg60dBalance    float64 `json:"avg60dBalance"`    // 近60个已完成交易日均额(元)
	ElapsedMinutes   int     `json:"elapsedMinutes"`   // 今日已交易分钟数(0..240)
	IsTradingSession bool    `json:"isTradingSession"` // 当前是否处于盘中动态预测态
}

type histTurnoverAvgCache struct {
	dateKey   string
	avg5d     float64
	avg60d    float64
	expiresAt time.Time
}

var (
	turnoverAvgMu    sync.RWMutex
	turnoverAvgCache histTurnoverAvgCache
)

// CumulativeIntradayTurnoverShare 返回 A 股已开盘 elapsedMinutes (1..240) 对应的历史平均累计成交额占比 (0..1]
// 采用经典的 A 股 U 型分时量比曲线（早盘冲高、午盘回落、尾盘抢筹），避免开盘初期简单除以分钟数导致严重高估。
func CumulativeIntradayTurnoverShare(elapsedMinutes int) float64 {
	if elapsedMinutes <= 0 {
		return 0
	}
	if elapsedMinutes >= 240 {
		return 1.0
	}
	// 分段区间定义: [截止分钟, 区间长度, 该区间占全天成交额权重]
	// 0-30m(9:30-10:00): 24% | 30-60m(10:00-10:30): 14% | 60-120m(10:30-11:30): 18%
	// 120-180m(13:00-14:00): 18% | 180-210m(14:00-14:30): 11% | 210-240m(14:30-15:00): 15%
	segments := []struct {
		endMin int
		span   int
		weight float64
	}{
		{30, 30, 0.24},
		{60, 30, 0.14},
		{120, 60, 0.18},
		{180, 60, 0.18},
		{210, 30, 0.11},
		{240, 30, 0.15},
	}
	acc := 0.0
	prevEnd := 0
	for _, seg := range segments {
		if elapsedMinutes >= seg.endMin {
			acc += seg.weight
			prevEnd = seg.endMin
			continue
		}
		inSeg := elapsedMinutes - prevEnd
		if inSeg > 0 {
			acc += seg.weight * (float64(inSeg) / float64(seg.span))
		}
		break
	}
	if acc < 0.015 {
		return 0.015
	}
	if acc > 1.0 {
		return 1.0
	}
	return acc
}

// EstimateFullDayTurnover 根据当前累计成交额与已交易分钟数推算全天成交额
func EstimateFullDayTurnover(currentBalance float64, elapsedMinutes int) float64 {
	if currentBalance <= 0 {
		return 0
	}
	if elapsedMinutes <= 0 || elapsedMinutes >= 240 {
		return currentBalance
	}
	share := CumulativeIntradayTurnoverShare(elapsedMinutes)
	if share <= 0 {
		return currentBalance
	}
	return currentBalance / share
}

// ComputeHistoricalAvgTurnover 根据上证与深证日K序列按日期对齐求和，计算 5日 与 60日 均额（剔除 excludeDate 未收盘当日）
func ComputeHistoricalAvgTurnover(shRows, szRows []KLineData, excludeDate string) (avg5d float64, avg60d float64) {
	daySum := make(map[string]float64, len(shRows)+len(szRows))
	dayHit := make(map[string]int, len(shRows)+len(szRows))
	addRows := func(rows []KLineData) {
		for _, r := range rows {
			d := strings.TrimSpace(r.Day)
			if len(d) >= 10 {
				d = strings.ReplaceAll(d[:10], "/", "-")
			}
			if d == "" || (excludeDate != "" && d == excludeDate) {
				continue
			}
			amt := toFloatOrZero(r.Amount)
			if amt <= 0 {
				continue
			}
			daySum[d] += amt
			dayHit[d]++
		}
	}
	addRows(shRows)
	addRows(szRows)

	dates := make([]string, 0, len(daySum))
	for d, cnt := range dayHit {
		// 优先取沪深两市均具备数据的交易日；若仅单边有值则仅在无双边数据时兜底
		if cnt >= 2 && daySum[d] > 0 {
			dates = append(dates, d)
		}
	}
	if len(dates) == 0 {
		for d, val := range daySum {
			if val > 0 {
				dates = append(dates, d)
			}
		}
	}
	if len(dates) == 0 {
		return 0, 0
	}
	// 升序后从最近交易日向前取均值
	for i := 0; i < len(dates)-1; i++ {
		for j := i + 1; j < len(dates); j++ {
			if dates[i] < dates[j] {
				dates[i], dates[j] = dates[j], dates[i]
			}
		}
	}
	calcMean := func(limit int) float64 {
		n := len(dates)
		if n > limit {
			n = limit
		}
		if n == 0 {
			return 0
		}
		var total float64
		for i := 0; i < n; i++ {
			total += daySum[dates[i]]
		}
		return total / float64(n)
	}
	return calcMean(5), calcMean(60)
}

func elapsedMinutesFromHHMM(hhmm int) int {
	h := hhmm / 100
	m := hhmm % 100
	totalMin := h*60 + m
	openMorning := 9*60 + 30
	closeMorning := 11*60 + 30
	openAfternoon := 13 * 60
	closeAfternoon := 15 * 60

	if totalMin <= openMorning {
		return 1
	}
	if totalMin <= closeMorning {
		return totalMin - openMorning
	}
	if totalMin < openAfternoon {
		return 120
	}
	if totalMin <= closeAfternoon {
		return 120 + (totalMin - openAfternoon)
	}
	return 240
}

// isTradingSessionHHMM reports whether a market timestamp is inside either
// continuous A-share trading session. The lunch break is not an active session.
func isTradingSessionHHMM(hhmm int) bool {
	h := hhmm / 100
	m := hhmm % 100
	totalMin := h*60 + m
	return totalMin >= 9*60+30 && totalMin < 11*60+30 ||
		totalMin >= 13*60 && totalMin < 15*60
}

func (a *ClsMarketApi) getCachedHistoricalTurnoverAvgs(excludeDate string) (float64, float64) {
	now := time.Now()
	turnoverAvgMu.RLock()
	if turnoverAvgCache.dateKey == excludeDate && now.Before(turnoverAvgCache.expiresAt) && turnoverAvgCache.avg5d > 0 {
		a5, a60 := turnoverAvgCache.avg5d, turnoverAvgCache.avg60d
		turnoverAvgMu.RUnlock()
		return a5, a60
	}
	turnoverAvgMu.RUnlock()

	cfg := GetSettingConfig()
	kApi := NewEastMoneyKLineApi(cfg)
	var shRows, szRows []KLineData
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if p := kApi.GetDayKLine("000001.SH", 70); p != nil {
			shRows = *p
		}
	}()
	go func() {
		defer wg.Done()
		if p := kApi.GetDayKLine("399001.SZ", 70); p != nil {
			szRows = *p
		}
	}()
	wg.Wait()

	avg5, avg60 := ComputeHistoricalAvgTurnover(shRows, szRows, excludeDate)
	if avg5 > 0 {
		turnoverAvgMu.Lock()
		turnoverAvgCache = histTurnoverAvgCache{
			dateKey:   excludeDate,
			avg5d:     avg5,
			avg60d:    avg60,
			expiresAt: now.Add(10 * time.Minute),
		}
		turnoverAvgMu.Unlock()
	}
	return avg5, avg60
}

// GetMarketTurnoverStats 汇总获取今日实时两市成交额、同刻较上日增减、预测全天成交额及 5日/60日均额
func (a *ClsMarketApi) GetMarketTurnoverStats() (*MarketTurnoverStats, error) {
	tline, err := a.GetIndexTline("")
	if err != nil || tline == nil {
		return nil, err
	}
	elapsed := len(tline.Items)
	if elapsed > 0 {
		lastMin := tline.Items[len(tline.Items)-1].Minute
		byClock := elapsedMinutesFromHHMM(lastMin)
		if byClock > elapsed {
			elapsed = byClock
		}
	}
	if elapsed > 240 {
		elapsed = 240
	}

	isSession := elapsed > 0 && elapsed < 240
	if len(tline.Items) > 0 {
		isSession = isTradingSessionHHMM(tline.Items[len(tline.Items)-1].Minute) && elapsed < 240
	}
	// 若盘中未收盘，回溯上一交易日“同一分钟进度”的成交额做同口径对比，避免拿半天成交额对比昨天全天导致失真
	samePeriodPrev := tline.PrevBalance
	if isSession && tline.Date != "" {
		if parsedDate, pErr := time.Parse("2006-01-02", tline.Date); pErr == nil {
			for i := 1; i <= 7; i++ {
				prevDateStr := parsedDate.AddDate(0, 0, -i).Format("20060102")
				prevItems := a.fetchTlineData(prevDateStr)
				if len(prevItems) > 0 {
					limit := len(tline.Items)
					if limit > len(prevItems) {
						limit = len(prevItems)
					}
					var sum float64
					for k := 0; k < limit; k++ {
						sum += prevItems[k].BusinessBalance
					}
					if sum > 0 {
						samePeriodPrev = sum
					}
					break
				}
			}
		}
	}

	change := tline.TotalBalance - samePeriodPrev
	changePct := 0.0
	if samePeriodPrev > 0 {
		changePct = change / samePeriodPrev * 100
	}
	predicted := EstimateFullDayTurnover(tline.TotalBalance, elapsed)

	excludeDate := ""
	if isSession {
		excludeDate = tline.Date
	}
	avg5d, avg60d := a.getCachedHistoricalTurnoverAvgs(excludeDate)

	return &MarketTurnoverStats{
		Date:             tline.Date,
		TotalBalance:     tline.TotalBalance,
		PrevBalance:      samePeriodPrev,
		BalanceChange:    change,
		BalanceChangePct: changePct,
		PredictedBalance: predicted,
		Avg5dBalance:     avg5d,
		Avg60dBalance:    avg60d,
		ElapsedMinutes:   elapsed,
		IsTradingSession: isSession,
	}, nil
}
