package mcp

import (
	"go/build"
	"strings"
	"testing"
)

// The connector can only go through the API, where the rules are, if it knows
// neither the services nor the database.
func TestThePackageKnowsOnlyTheAPI(t *testing.T) {
	for _, system := range []string{"windows", "darwin", "linux"} {
		target := build.Default
		target.GOOS = system
		pkg, err := target.ImportDir(".", 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(pkg.Imports) == 0 {
			t.Fatal("no imports were found")
		}
		for _, path := range pkg.Imports { // without those of the tests
			if strings.HasPrefix(path, "penny/") || strings.HasPrefix(path, "github.com/jackc/") {
				t.Errorf("for %s, the package imports %s", system, path)
			}
		}
	}
}
