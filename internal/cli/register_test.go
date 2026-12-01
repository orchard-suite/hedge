package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchard-suite/hedge/internal/register"
)

// harvestWith makes a register and a config whose one work source prints
// Globex and Hooli, with the public sources given.
func harvestWith(t *testing.T, public ...register.Source) (string, error) {
	t.Helper()
	dir := t.TempDir()
	if err := register.Init(dir, []string{"work"}); err != nil {
		t.Fatal(err)
	}
	dict := filepath.Join(t.TempDir(), "words")
	if err := os.WriteFile(dict, []byte("web\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var c register.Config
	c.Harvest.Dictionary = dict
	c.Harvest.Sources = []register.Source{{Name: "catalog", Category: "work", Run: []string{"sh", "-c", "printf 'Globex\\nHooli\\n'"}}}
	c.Harvest.Public = public
	_, err := harvest(context.Background(), &c, dir, io.Discard)
	return dir, err
}

func TestAHarvestNeverAddsANameAPublicSourcePrints(t *testing.T) {
	dir, err := harvestWith(t, register.Source{Name: "suite", Run: []string{"sh", "-c", "echo hooli"}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, register.GeneratedDir, "catalog.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); !strings.Contains(got, "Globex") || strings.Contains(got, "Hooli") {
		t.Errorf("harvested terms = %s, want Globex and not the public Hooli", got)
	}
}

func TestAHarvestWithAPublicSourceDownAddsNothing(t *testing.T) {
	dir, err := harvestWith(t, register.Source{Name: "suite", Run: []string{"sh", "-c", "exit 3"}})
	if !errors.Is(err, errPublicDown) {
		t.Fatalf("err = %v, want errPublicDown", err)
	}
	if _, err := os.Stat(filepath.Join(dir, register.GeneratedDir, "catalog.yaml")); !os.IsNotExist(err) {
		t.Errorf("a source was harvested while a public source was down: %v", err)
	}
}
