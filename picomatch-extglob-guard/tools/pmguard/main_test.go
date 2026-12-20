package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var bin string

func TestMain(m *testing.M) {
	d, err := os.MkdirTemp("", "pmguard-bin-")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(d, "pmguard")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(d)
	os.Exit(code)
}

func run(t *testing.T, verb, repo string, flags ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(bin, append([]string{verb, repo}, flags...)...)
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, string(out)
}

func vendored(repo string) string { return filepath.Join(repo, "vendor", "picomatch-extglob-guard") }

func synced(t *testing.T) string {
	repo := t.TempDir()
	if code, out := run(t, "sync", repo); code != 0 {
		t.Fatalf("sync exit %d: %s", code, out)
	}
	return repo
}

func TestSyncThenCheckPasses(t *testing.T) {
	repo := synced(t)
	if code, out := run(t, "check", repo, "--offline"); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestEditExtraMissingEachFail(t *testing.T) {
	mutations := map[string]func(d string) error{
		"changed byte": func(d string) error {
			f, err := os.OpenFile(filepath.Join(d, "lib", "utils.js"), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = f.WriteString(" ")
			return err
		},
		"extra file":   func(d string) error { return os.WriteFile(filepath.Join(d, "lib", "extra.js"), nil, 0o644) },
		"missing file": func(d string) error { return os.Remove(filepath.Join(d, "posix.js")) },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			repo := synced(t)
			if err := mutate(vendored(repo)); err != nil {
				t.Fatal(err)
			}
			code, out := run(t, "check", repo, "--offline")
			if code != 1 || !strings.Contains(out, "edited after sync") {
				t.Fatalf("want exit 1 and 'edited after sync', got %d: %s", code, out)
			}
		})
	}
}

func TestForgedStampFails(t *testing.T) {
	repo := synced(t)
	d := vendored(repo)
	f, err := os.OpenFile(filepath.Join(d, "lib", "utils.js"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(" ")
	f.Close()
	forged := `{"tool":"picomatch-extglob-guard","version":"x","tree":"` + strings.Repeat("0", 64) + `","files":9}`
	if err := os.WriteFile(filepath.Join(d, ".source"), []byte(forged), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, "check", repo, "--offline"); code != 1 {
		t.Fatalf("want exit 1, got %d: %s", code, out)
	}
}

func TestSyncRefusesUnstampedDirectory(t *testing.T) {
	repo := t.TempDir()
	d := vendored(repo)
	os.MkdirAll(d, 0o755)
	hand := filepath.Join(d, "hand-copy.js")
	os.WriteFile(hand, []byte("x"), 0o644)
	if code, out := run(t, "sync", repo); code != 2 {
		t.Fatalf("want exit 2, got %d: %s", code, out)
	}
	if _, err := os.Stat(hand); err != nil {
		t.Fatal("sync deleted the unstamped file")
	}
}

func TestCheckFailsWhenNothingVendored(t *testing.T) {
	if code, out := run(t, "check", t.TempDir(), "--offline"); code != 1 {
		t.Fatalf("want exit 1, got %d: %s", code, out)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{{"bogus", "."}, {"sync", "/nonexistent-dir-xyz"}} {
		if code, out := run(t, args[0], args[1]); code != 2 || !strings.Contains(out, `"event":"usage"`) {
			t.Fatalf("%v: want exit 2 usage, got %d: %s", args, code, out)
		}
	}
}
