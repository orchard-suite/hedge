package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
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

// A refresh that harvests but cannot save the register, as on a machine
// with no git identity, still builds the index from the register as
// pulled, and drops the harvest so the next pull is not stopped by it.
func TestARefreshThatCannotSaveStillBuildsTheIndex(t *testing.T) {
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	root := t.TempDir()
	seed := filepath.Join(root, "seed")
	if err := register.Init(seed, []string{"work"}); err != nil {
		t.Fatal(err)
	}
	run(seed, "init", "--quiet", "-b", "main")
	run(seed, "add", ".")
	run(seed, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "--quiet", "-m", "seed")
	remote := filepath.Join(root, "remote.git")
	run(root, "clone", "--quiet", "--bare", seed, remote)

	dict := filepath.Join(root, "words")
	if err := os.WriteFile(dict, []byte("web\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(root, "config.yaml")
	body := "register:\n  repo: " + remote + "\nharvest:\n  every: 1h\n  dictionary: " + dict +
		"\n  sources:\n    - name: catalog\n      category: work\n      run: [sh, -c, \"printf 'Globex\\\\n'\"]\n"
	if err := os.WriteFile(conf, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	p := register.Paths{Config: conf, Data: filepath.Join(root, "data"), Index: filepath.Join(root, "index"), State: filepath.Join(root, "state.json")}

	// No identity at all: the commit that saves the harvest fails.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "")
	t.Setenv("GIT_AUTHOR_EMAIL", "")
	t.Setenv("GIT_COMMITTER_NAME", "")
	t.Setenv("GIT_COMMITTER_EMAIL", "")
	t.Setenv("EMAIL", "")

	var stderr strings.Builder
	if code := refresh(context.Background(), nil, io.Discard, &stderr, p); code != 1 {
		t.Fatalf("refresh = %d, want 1 for the harvest it could not save; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "could not save the register") {
		t.Fatalf("stderr does not say the save failed:\n%s", stderr.String())
	}
	if _, err := os.Stat(p.Index); err != nil {
		t.Fatalf("no index after a refresh that could not save: %v", err)
	}
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = filepath.Join(p.Data, "register")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.TrimSpace(string(out))) != 0 {
		t.Fatalf("the dropped harvest left the register dirty:\n%s", out)
	}
}
