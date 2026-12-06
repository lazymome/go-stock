package tools

import (
	"os"
	"testing"
	"time"

	"go-stock/backend/db"
	_ "go-stock/internal/testenv"
)

func TestMain(m *testing.M) {
	code := m.Run()
	db.Close(10 * time.Second)
	os.Exit(code)
}
