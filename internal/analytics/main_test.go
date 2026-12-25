package analytics

import (
	"os"
	"testing"

	"penny/internal/db/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }
