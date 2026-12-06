package main

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"go-stock/backend/data"
)

func TestQuoteSourceForStockCode(t *testing.T) {
	cases := map[string]string{
		"sh600519": "腾讯行情",
		"hk00700":  "腾讯行情",
		"usAAPL":   "新浪财经",
		"gb_msft":  "新浪财经",
	}
	for code, want := range cases {
		if got := quoteSourceForStockCode(code); got != want {
			t.Errorf("quoteSourceForStockCode(%q) = %q, want %q", code, got, want)
		}
	}
}

func TestMinutePriceLineSourceForStockCode(t *testing.T) {
	cases := map[string]string{
		"sh600519": "腾讯行情",
		"hk00700":  "腾讯行情",
		"usAAPL":   "腾讯行情",
	}
	for code, want := range cases {
		if got := minutePriceLineSourceForCode(code); got != want {
			t.Errorf("minutePriceLineSourceForCode(%q) = %q, want %q", code, got, want)
		}
	}
}

func TestTdxMinuteDataSource(t *testing.T) {
	tests := []struct {
		name       string
		stockCode  string
		historical bool
		want       string
	}{
		{name: "A-share current protocol", stockCode: "sh600519", want: "通达信行情"},
		{name: "HK current MAC", stockCode: "hk00700", want: "通达信 MAC"},
		{name: "US current MAC", stockCode: "usAAPL", want: "通达信 MAC"},
		{name: "GB-prefixed US current MAC", stockCode: "gb_AAPL", want: "通达信 MAC"},
		{name: "HK historical extension", stockCode: "00700.HK", historical: true, want: "通达信扩展行情"},
		{name: "US historical extension", stockCode: "AAPL.US", historical: true, want: "通达信扩展行情"},
		{name: "CSI historical extension", stockCode: "930599.CSI", historical: true, want: "通达信扩展行情"},
		{name: "A-share historical protocol", stockCode: "sh600519", historical: true, want: "通达信行情"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tdxMinuteDataSource(tt.stockCode, tt.historical); got != tt.want {
				t.Fatalf("tdxMinuteDataSource(%q, %t) = %q, want %q", tt.stockCode, tt.historical, got, tt.want)
			}
		})
	}
}

func TestStampKLineSourceResult(t *testing.T) {
	rows := []data.KLineData{{Day: "2026-12-03"}, {Day: "2026-12-04"}}
	result := stampKLineSourceResult(&data.KLineSourceResult{Data: &rows, Source: "eastmoney"})
	if result.LatestBarTime != "2026-12-04" {
		t.Fatalf("LatestBarTime = %q, want latest bar day", result.LatestBarTime)
	}
	payload, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal K-line result: %v", err)
	}
	var contract map[string]any
	if err := json.Unmarshal(payload, &contract); err != nil {
		t.Fatalf("unmarshal K-line result: %v", err)
	}
	if contract["latestBarTime"] != "2026-12-04" {
		t.Fatalf("latestBarTime JSON = %#v", contract["latestBarTime"])
	}
	if _, exists := contract["sourceTime"]; exists {
		t.Fatal("K-line bar date must not be exposed as sourceTime")
	}
	if _, err := time.Parse(time.RFC3339, result.ReceivedAt); err != nil {
		t.Fatalf("ReceivedAt is not RFC3339: %q (%v)", result.ReceivedAt, err)
	}
}

func TestQuoteBatchStatus(t *testing.T) {
	tests := []struct {
		name      string
		requested int
		returned  int
		err       error
		want      string
	}{
		{name: "empty", want: "empty"},
		{name: "unavailable", requested: 2, want: "unavailable"},
		{name: "partial", requested: 2, returned: 1, want: "partial"},
		{name: "ok", requested: 2, returned: 2, want: "ok"},
		{name: "error", requested: 2, err: fmt.Errorf("upstream unavailable"), want: "error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := quoteBatchStatus(tt.requested, tt.returned, tt.err); got != tt.want {
				t.Fatalf("quoteBatchStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}
