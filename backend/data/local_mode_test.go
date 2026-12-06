package data

import (
	"fmt"
	"github.com/go-resty/resty/v2"
	"go-stock/backend/db"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type localQuoteTransport struct{}

func (localQuoteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	fields := make([]string, 90)
	for i := range fields {
		fields[i] = "0"
	}
	fields[0] = "51"
	fields[1] = "TEST"
	fields[2] = "600000"
	fields[3] = "10"
	fields[4] = "9"
	fields[29] = "20261128150000"
	fields[30] = "20261128150000"
	body := `v_sh600000="` + strings.Join(fields, "~") + `";`
	return &http.Response{StatusCode: 200, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}
func localModeDB(t *testing.T) {
	t.Helper()
	previous := db.Dao
	database, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"}, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	db.Dao = database
	t.Cleanup(func() { db.Dao = previous; sqlDB, _ := database.DB(); sqlDB.Close() })
}
func TestLocalModeFollowBeyond63(t *testing.T) {
	localModeDB(t)
	if err := db.Dao.AutoMigrate(&FollowedStock{}, &StockInfo{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 63; i++ {
		if err := db.Dao.Create(&FollowedStock{StockCode: fmt.Sprintf("test-%d", i)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	api := StockDataApi{client: resty.New().SetTransport(localQuoteTransport{})}
	if got := api.Follow("sh600000"); got != "关注成功" {
		t.Fatal(got)
	}
	var count int64
	db.Dao.Model(&FollowedStock{}).Count(&count)
	if count != 64 {
		t.Fatalf("follow count %d", count)
	}
	// Quote caching is asynchronous; wait before restoring the package-global DB.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		var cached int64
		db.Dao.Model(&StockInfo{}).Count(&cached)
		if cached > 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("quote cache did not complete")
}
func TestLocalModeIgnoresLegacyEntitlements(t *testing.T) {
	localModeDB(t)
	if err := db.Dao.AutoMigrate(&Settings{}, &AIConfig{}); err != nil {
		t.Fatal(err)
	}
	cfg := &SettingConfig{Settings: &Settings{CheckUpdate: true, UpdateChannel: "pre", SponsorCode: "expired-or-invalid-code", PromptPlazaApiBase: "https://example.invalid"}}
	if got := UpdateConfig(cfg); got != "保存成功！" {
		t.Fatal(got)
	}
	cfg.CheckUpdate = true
	cfg.SponsorCode = "old-account-code"
	if got := UpdateConfig(cfg); got != "保存成功！" {
		t.Fatal(got)
	}
	var saved Settings
	if err := db.Dao.First(&saved).Error; err != nil {
		t.Fatal(err)
	}
	if saved.CheckUpdate || saved.UpdateChannel != "" || saved.SponsorCode != "" || saved.PromptPlazaApiBase != "" {
		t.Fatal("legacy fields reactivated")
	}
}
