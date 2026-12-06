package data

import (
	"fmt"
	"go-stock/backend/db"
	"go-stock/backend/models"
	"math"
	"testing"
)

func TestMarketCloudLocalFallbackKeepsMissingMarketCaps(t *testing.T) {
	localModeDB(t)
	if err := db.Dao.AutoMigrate(&models.AllStockInfo{}); err != nil {
		t.Fatal(err)
	}
	rows := []models.AllStockInfo{
		{SECURITYCODE: "600000", INDUSTRY: "银行", DEALAMOUNT: "200000000", CHANGERATE: "2.5"},
		{SECURITYCODE: "600001", INDUSTRY: "银行", DEALAMOUNT: "0", CHANGERATE: "-1"},
	}
	if err := db.Dao.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	snap := NewMarketCloudApi().buildLocalDBFallback("all")
	if snap == nil || !snap.LocalFallback || snap.Scope != "all" || snap.TotalStocks != 2 || len(snap.Sectors) != 1 || snap.CoverageKnown || !snap.Partial || snap.Source == "" {
		t.Fatalf("missing cache metadata or stocks: %+v", snap)
	}
	sector := snap.Sectors[0]
	if sector.TotalMv != 0 || sector.FloatMv != 0 || sector.ChangePct != 0 || sector.Amount != 200000000 {
		t.Fatalf("cache invented market caps or a weighted change: %+v", sector)
	}
	for _, stock := range sector.Children {
		if stock.TotalMv != 0 || stock.FloatMv != 0 {
			t.Fatalf("cache invented market caps: %+v", stock)
		}
		if stock.RawCode == "600001" && stock.Amount != 0 {
			t.Fatalf("missing turnover gained an artificial area: %+v", stock)
		}
	}
	if snap.UpTotal != 1 || snap.DownTotal != 1 {
		t.Fatalf("lost available individual price changes: %+v", snap)
	}
}

func TestNormalizeAShareSymbol(t *testing.T) {
	cases := []struct {
		raw    string
		market int
		want   string
	}{
		{"600519", 1, "600519.SH"},
		{"000001", 0, "000001.SZ"},
		{"300750", -1, "300750.SZ"},
		{"830799", 0, "830799.BJ"},
		{"sh601318", -1, "601318.SH"},
		{"002594.sz", -1, "002594.SZ"},
	}
	for _, tc := range cases {
		if got := NormalizeAShareSymbol(tc.raw, tc.market); got != tc.want {
			t.Fatalf("NormalizeAShareSymbol(%q, %d) = %q, want %q", tc.raw, tc.market, got, tc.want)
		}
	}
}

func TestCumulativeIntradayAndEstimateTurnover(t *testing.T) {
	if share30 := CumulativeIntradayTurnoverShare(30); math.Abs(share30-0.24) > 1e-6 {
		t.Fatalf("expected 30m share 0.24, got %v", share30)
	}
	if share120 := CumulativeIntradayTurnoverShare(120); math.Abs(share120-0.56) > 1e-6 {
		t.Fatalf("expected 120m (half day) share 0.56, got %v", share120)
	}
	if share240 := CumulativeIntradayTurnoverShare(240); math.Abs(share240-1.0) > 1e-6 {
		t.Fatalf("expected 240m share 1.0, got %v", share240)
	}

	est := EstimateFullDayTurnover(4800e8, 30)
	if math.Abs(est-20000e8) > 1e6 {
		t.Fatalf("expected predicted 20000e8, got %v", est)
	}
	estClose := EstimateFullDayTurnover(18500e8, 240)
	if math.Abs(estClose-18500e8) > 1 {
		t.Fatalf("expected close predicted == actual, got %v", estClose)
	}
}

func TestTradingSessionExcludesLunchBreak(t *testing.T) {
	cases := []struct {
		hhmm int
		want bool
	}{
		{929, false}, {930, true}, {1129, true}, {1130, false},
		{1200, false}, {1259, false}, {1300, true}, {1459, true}, {1500, false},
	}
	for _, tc := range cases {
		if got := isTradingSessionHHMM(tc.hhmm); got != tc.want {
			t.Errorf("isTradingSessionHHMM(%04d) = %t, want %t", tc.hhmm, got, tc.want)
		}
	}
}

func TestComputeHistoricalAvgTurnover(t *testing.T) {
	var sh, sz []KLineData
	for i := 1; i <= 10; i++ {
		day := fmt.Sprintf("2026-11-%02d", i)
		sh = append(sh, KLineData{Day: day, Amount: fmt.Sprintf("%f", float64(i)*1000)})
		sz = append(sz, KLineData{Day: day, Amount: fmt.Sprintf("%f", float64(i)*2000)})
	}
	sh = append(sh, KLineData{Day: "2026-11-29", Amount: "9999999"})
	sz = append(sz, KLineData{Day: "2026-11-29", Amount: "9999999"})

	avg5, avg60 := ComputeHistoricalAvgTurnover(sh, sz, "2026-11-29")
	if math.Abs(avg5-24000) > 1e-3 {
		t.Fatalf("expected avg5=24000, got %v", avg5)
	}
	if math.Abs(avg60-16500) > 1e-3 {
		t.Fatalf("expected avg60=16500, got %v", avg60)
	}
}

func TestGroupCloudStocksIntoSectors(t *testing.T) {
	sectors := []MarketCloudSectorItem{
		{Code: "BK0475", Name: "银行", ChangePct: 1.25},
		{Code: "BK0447", Name: "半导体"},
	}
	stocks := []MarketCloudStockItem{
		{Code: "600036.SH", Name: "招商银行", IndustryName: "银行", ChangePct: 2.1, TotalMv: 9000e8, Amount: 50e8},
		{Code: "688981.SH", Name: "中芯国际", IndustryName: "半导体", ChangePct: 5.4, TotalMv: 7000e8, Amount: 120e8},
		{Code: "600519.SH", Name: "贵州茅台", IndustryName: "酿酒行业", ChangePct: -0.8, TotalMv: 19000e8, Amount: 80e8},
	}
	snap := GroupCloudStocksIntoSectors(sectors, stocks)
	if snap.TotalStocks != 3 || snap.UpTotal != 2 || snap.DownTotal != 1 {
		t.Fatalf("unexpected totals: %+v", snap)
	}
	if len(snap.Sectors) != 3 {
		t.Fatalf("expected 3 sectors (including fallback 酿酒行业), got %d", len(snap.Sectors))
	}
	if snap.Sectors[0].Name != "酿酒行业" {
		t.Fatalf("expected largest sector first (酿酒行业), got %s", snap.Sectors[0].Name)
	}
}

func TestApplyMarketCloudCoverage(t *testing.T) {
	full := &MarketCloudSnapshot{}
	applyMarketCloudCoverage(full, 500, 500, 3, 30, 200)
	if !full.CoverageKnown || full.CoveragePct != 100 || full.Limited || full.Partial {
		t.Fatalf("expected complete coverage: %+v", full)
	}
	limited := &MarketCloudSnapshot{}
	applyMarketCloudCoverage(limited, 5300, 2000, 27, 10, 200)
	if !limited.CoverageKnown || math.Abs(limited.CoveragePct-2000.0/5300*100) > 1e-9 || !limited.Limited || limited.Partial {
		t.Fatalf("expected intentional range limit to be distinct from missing pages: %+v", limited)
	}
	unknown := &MarketCloudSnapshot{}
	applyMarketCloudCoverage(unknown, 0, 800, 0, 30, 200)
	if unknown.CoverageKnown || unknown.CoveragePct != 0 {
		t.Fatalf("unknown universe must not be represented as 0%% coverage: %+v", unknown)
	}
	missing := &MarketCloudSnapshot{}
	applyMarketCloudCoverage(missing, 5300, 1799, 27, 10, 200)
	if !missing.Limited || !missing.Partial {
		t.Fatalf("missing rows inside requested pages must be partial: %+v", missing)
	}
}
