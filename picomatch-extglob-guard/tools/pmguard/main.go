// pmguard copies this package into a consumer repo, proves the copy has not drifted, and asks
// whether upstream picomatch has fixed the advisory.
//
//	pmguard sync  <repo>
//	pmguard check <repo> [--offline] [--strict-upstream]
//	pmguard upstream-check
//
// Run it from the package root (or any directory below it). Exit codes: 0 ok, 1 drift or
// upstream fix, 2 usage or environment error. upstream-check: 0 unfixed, 10 fixed upstream, 2 unknown.
package main

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	tool  = "picomatch-extglob-guard"
	dest  = "vendor/picomatch-extglob-guard"
	stamp = ".source"
)

var shipped = []string{"index.js", "posix.js", "lib", "package.json", "LICENSE-picomatch"}

type kv struct {
	k string
	v any
}

type fields []kv

func logLine(w io.Writer, level, event string, f fields) {
	all := append(fields{{"level", level}, {"tool", tool}, {"event", event}}, f...)
	fmt.Fprintln(w, orderedJSON(all))
}

func orderedJSON(f fields) string {
	parts := make([]string, 0, len(f))
	for _, p := range f {
		kb, _ := json.Marshal(p.k)
		vb, _ := marshalNoEscape(p.v)
		parts = append(parts, string(kb)+":"+string(vb))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func marshalNoEscape(v any) ([]byte, error) {
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return []byte(strings.TrimSuffix(sb.String(), "\n")), nil
}

func die(event string, f fields) {
	logLine(os.Stderr, "error", event, f)
	os.Exit(2)
}

type entry struct{ path, id string }

func blobID(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

func treeHash(es []entry) string {
	s := append([]entry(nil), es...)
	sort.Slice(s, func(i, j int) bool { return s[i].path < s[j].path })
	h := sha256.New()
	for _, e := range s {
		fmt.Fprintf(h, "%s\t%s\n", e.path, e.id)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func walk(root, sub string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(filepath.Join(root, sub), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out, err
}

func listTree(root string, only []string) ([]entry, error) {
	var rels []string
	if only == nil {
		var err error
		if rels, err = walk(root, "."); err != nil {
			return nil, err
		}
	} else {
		for _, e := range only {
			st, err := os.Stat(filepath.Join(root, e))
			if err != nil {
				return nil, err
			}
			if st.IsDir() {
				sub, err := walk(root, e)
				if err != nil {
					return nil, err
				}
				rels = append(rels, sub...)
			} else {
				rels = append(rels, e)
			}
		}
	}
	var out []entry
	for _, r := range rels {
		if r == stamp {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(r)))
		if err != nil {
			return nil, err
		}
		out = append(out, entry{r, blobID(b)})
	}
	return out, nil
}

func diff(want, got []entry) []string {
	w, g := map[string]string{}, map[string]string{}
	for _, e := range want {
		w[e.path] = e.id
	}
	for _, e := range got {
		g[e.path] = e.id
	}
	var d []string
	for p, id := range w {
		if gid, ok := g[p]; !ok {
			d = append(d, "missing:"+p)
		} else if gid != id {
			d = append(d, "changed:"+p)
		}
	}
	for p := range g {
		if _, ok := w[p]; !ok {
			d = append(d, "extra:"+p)
		}
	}
	sort.Strings(d)
	return d
}

type stampFile struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Tree    string `json:"tree"`
	Files   int    `json:"files"`
}

func readStamp(dir string) (stampFile, error) {
	var s stampFile
	b, err := os.ReadFile(filepath.Join(dir, stamp))
	if err != nil {
		return s, fmt.Errorf("no readable %s: %v", stamp, err)
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("no readable %s: %v", stamp, err)
	}
	if s.Tool != tool || s.Tree == "" {
		return s, fmt.Errorf("%s is not a %s stamp", stamp, tool)
	}
	return s, nil
}

func findRoot() (string, error) {
	d, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		b, err := os.ReadFile(filepath.Join(d, "package.json"))
		if err == nil {
			var p struct{ Name string }
			if json.Unmarshal(b, &p) == nil && p.Name == tool {
				return d, nil
			}
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", fmt.Errorf("no %s package.json at or above the working directory", tool)
		}
		d = parent
	}
}

func syncCmd(root, repo string) {
	d := filepath.Join(repo, filepath.FromSlash(dest))
	if ents, err := os.ReadDir(d); err == nil && len(ents) > 0 {
		if _, err := readStamp(d); err != nil {
			die("sync.refused", fields{{"dest", d}, {"detail", fmt.Sprintf("refusing to overwrite an unstamped directory (%v)", err)}})
		}
	}
	vdir := filepath.Join(repo, "vendor")
	if err := os.MkdirAll(vdir, 0o755); err != nil {
		die("sync.failed", fields{{"detail", err.Error()}})
	}
	tmp, err := os.MkdirTemp(vdir, ".sync-")
	if err != nil {
		die("sync.failed", fields{{"detail", err.Error()}})
	}
	defer os.RemoveAll(tmp)
	entries, err := listTree(root, shipped)
	if err != nil {
		die("sync.failed", fields{{"detail", err.Error()}})
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.path)))
		if err == nil {
			err = os.MkdirAll(filepath.Dir(filepath.Join(tmp, filepath.FromSlash(e.path))), 0o755)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(tmp, filepath.FromSlash(e.path)), b, 0o644)
		}
		if err != nil {
			die("sync.failed", fields{{"detail", err.Error()}})
		}
	}
	pb, err := os.ReadFile(filepath.Join(root, "package.json"))
	var pkg struct{ Version string }
	if err == nil {
		err = json.Unmarshal(pb, &pkg)
	}
	if err != nil {
		die("sync.failed", fields{{"detail", err.Error()}})
	}
	st := stampFile{tool, pkg.Version, treeHash(entries), len(entries)}
	sb, _ := json.MarshalIndent(st, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, stamp), append(sb, '\n'), 0o644); err != nil {
		die("sync.failed", fields{{"detail", err.Error()}})
	}
	if err := os.RemoveAll(d); err != nil {
		die("sync.failed", fields{{"detail", err.Error()}})
	}
	if err := os.Rename(tmp, d); err != nil {
		die("sync.failed", fields{{"detail", err.Error()}})
	}
	if err := os.Chmod(d, 0o755); err != nil {
		die("sync.failed", fields{{"detail", err.Error()}})
	}
	logLine(os.Stderr, "info", "sync.ok", fields{{"dest", dest}, {"version", st.Version}, {"tree", st.Tree}, {"files", st.Files}})
}

func checkCmd(root, repo string, offline, strict bool) []string {
	d := filepath.Join(repo, filepath.FromSlash(dest))
	if _, err := os.Stat(d); err != nil {
		return []string{dest + " is not vendored: run sync"}
	}
	st, err := readStamp(d)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v: re-run sync", dest, err)}
	}
	var problems []string
	got, err := listTree(d, nil)
	if err != nil {
		return []string{fmt.Sprintf("%s: unreadable: %v", dest, err)}
	}
	canonical, err := listTree(root, shipped)
	if err != nil {
		die("check.failed", fields{{"detail", err.Error()}})
	}
	if treeHash(got) != st.Tree {
		problems = append(problems, fmt.Sprintf("%s was edited after sync (%s)", dest, strings.Join(diff(canonical, got), ", ")))
	}
	if ch := treeHash(canonical); ch != st.Tree {
		problems = append(problems, fmt.Sprintf("%s: stamp %s does not match this package's tree %s: re-run sync", dest, st.Tree[:12], ch[:12]))
	}
	if !offline {
		code, out, err := upstreamCheck(filepath.Join(d, "package.json"))
		switch {
		case code == 10:
			problems = append(problems, "upstream has a fix: drop the guard and the override. "+out)
		case code != 0:
			msg := fmt.Sprintf("could not tell whether upstream is fixed (exit %d): %v", code, err)
			if strict {
				problems = append(problems, msg)
			} else {
				logLine(os.Stderr, "warn", "upstream.unknown", fields{{"detail", msg}})
			}
		}
	}
	return problems
}

type upstreamCfg struct {
	Package  string `json:"package"`
	Version  string `json:"version"`
	Advisory string `json:"advisory"`
}

func getJSON(url string, v any) error {
	c := http.Client{Timeout: 20 * time.Second}
	r, err := c.Get(url)
	if err != nil {
		return fmt.Errorf("fetch.failed %s: %v", url, err)
	}
	defer r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode > 299 {
		return fmt.Errorf("fetch.status %s: %d", url, r.StatusCode)
	}
	return json.NewDecoder(r.Body).Decode(v)
}

var numRe = regexp.MustCompile(`\d+|\D+`)

func versionNewer(a, b string) bool {
	pa, pb := numRe.FindAllString(a, -1), numRe.FindAllString(b, -1)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, ea := strconv.Atoi(pa[i])
		nb, eb := strconv.Atoi(pb[i])
		if ea == nil && eb == nil {
			if na != nb {
				return na > nb
			}
		} else if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return len(pa) > len(pb)
}

// upstreamCheck returns exit code 0 unfixed, 10 fixed, 2 unknown, plus the report line.
func upstreamCheck(pkgJSON string) (int, string, error) {
	b, err := os.ReadFile(pkgJSON)
	if err != nil {
		return 2, "", err
	}
	var p struct{ Upstream upstreamCfg }
	if err := json.Unmarshal(b, &p); err != nil || p.Upstream.Package == "" {
		return 2, "", fmt.Errorf("no upstream block in %s: %v", pkgJSON, err)
	}
	up := p.Upstream
	var vuln struct {
		Withdrawn *string `json:"withdrawn"`
		Affected  []struct {
			Ranges []struct {
				Events []struct {
					Fixed string `json:"fixed"`
				} `json:"events"`
			} `json:"ranges"`
		} `json:"affected"`
	}
	if err := getJSON("https://api.osv.dev/v1/vulns/"+up.Advisory, &vuln); err != nil {
		return 2, "", err
	}
	fixed := []string{}
	for _, a := range vuln.Affected {
		for _, r := range a.Ranges {
			for _, e := range r.Events {
				if e.Fixed != "" {
					fixed = append(fixed, e.Fixed)
				}
			}
		}
	}
	var reg struct {
		Versions map[string]json.RawMessage `json:"versions"`
		DistTags map[string]string          `json:"dist-tags"`
	}
	if err := getJSON("https://registry.npmjs.org/"+up.Package, &reg); err != nil {
		return 2, "", err
	}
	newer := []string{}
	for v := range reg.Versions {
		if !strings.Contains(v, "-") && versionNewer(v, up.Version) {
			newer = append(newer, v)
		}
	}
	sort.Slice(newer, func(i, j int) bool { return versionNewer(newer[j], newer[i]) })
	report := map[string]any{"tool": tool, "advisory": up.Advisory, "withdrawn": vuln.Withdrawn, "vendored": up.Version, "fixed_in": fixed, "newer_releases": newer, "latest": reg.DistTags["latest"]}
	code := 0
	switch {
	case len(fixed) > 0:
		report["verdict"] = "FIXED upstream: drop the picomatch override and the vendored copy"
		code = 10
	case len(newer) > 0:
		report["verdict"] = "newer releases exist but the advisory lists no fix: check them, keep the override"
	default:
		report["verdict"] = "still unfixed: keep the override"
	}
	return code, reportJSON(report), nil
}

func reportJSON(f map[string]any) string {
	order := []string{"tool", "advisory", "withdrawn", "vendored", "fixed_in", "newer_releases", "latest", "verdict"}
	out := make(fields, 0, len(order))
	for _, k := range order {
		out = append(out, kv{k, f[k]})
	}
	return orderedJSON(out)
}

func main() {
	args := os.Args[1:]
	usage := fields{{"detail", "pmguard sync|check <repo> [--offline] [--strict-upstream] | pmguard upstream-check"}}
	if len(args) == 0 {
		die("usage", usage)
	}
	root, err := findRoot()
	if err != nil {
		die("root.notfound", fields{{"detail", err.Error()}})
	}
	switch args[0] {
	case "upstream-check":
		code, out, err := upstreamCheck(filepath.Join(root, "package.json"))
		if err != nil {
			logLine(os.Stderr, "error", "upstream.unknown", fields{{"detail", err.Error()}})
			os.Exit(2)
		}
		fmt.Println(out)
		os.Exit(code)
	case "sync", "check":
		if len(args) < 2 {
			die("usage", usage)
		}
		if st, err := os.Stat(args[1]); err != nil || !st.IsDir() {
			die("usage", usage)
		}
		if args[0] == "sync" {
			syncCmd(root, args[1])
			return
		}
		var offline, strict bool
		for _, f := range args[2:] {
			offline = offline || f == "--offline"
			strict = strict || f == "--strict-upstream"
		}
		problems := checkCmd(root, args[1], offline, strict)
		for _, p := range problems {
			logLine(os.Stderr, "error", "check.fail", fields{{"problem", p}})
		}
		if len(problems) > 0 {
			os.Exit(1)
		}
		logLine(os.Stderr, "info", "check.ok", fields{{"repo", args[1]}})
	default:
		die("usage", usage)
	}
}
