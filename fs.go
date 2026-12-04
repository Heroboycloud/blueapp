package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type entry struct {
	name  string // display name (relative path in find mode)
	path  string
	isDir bool
	size  int64
}

var errLimit = errors.New("limit reached")

func absDir(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return "."
	}
	if st, err := os.Stat(a); err != nil || !st.IsDir() {
		wd, _ := os.Getwd()
		if wd == "" {
			return "."
		}
		return wd
	}
	return a
}

func sortEntries(es []entry) {
	sort.Slice(es, func(i, j int) bool {
		if es[i].isDir != es[j].isDir {
			return es[i].isDir
		}
		return strings.ToLower(es[i].name) < strings.ToLower(es[j].name)
	})
}

func listDir(dir string, hidden bool, re *regexp.Regexp) ([]entry, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]entry, 0, len(des))
	for _, de := range des {
		n := de.Name()
		if !hidden && strings.HasPrefix(n, ".") {
			continue
		}
		if re != nil && !re.MatchString(n) {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		full := filepath.Join(dir, n)
		isDir := de.IsDir()
		if de.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(full); err == nil {
				isDir = st.IsDir()
			}
		}
		out = append(out, entry{name: n, path: full, isDir: isDir, size: info.Size()})
	}
	sortEntries(out)
	return out, nil
}

func findFiles(root string, re *regexp.Regexp, hidden bool) ([]entry, error) {
	const limit = 5000
	var out []entry
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p == root {
			return nil
		}
		name := d.Name()
		if !hidden && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if re.MatchString(name) {
			info, e := d.Info()
			if e != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			out = append(out, entry{name: rel, path: p, isDir: d.IsDir(), size: info.Size()})
			if len(out) >= limit {
				return errLimit
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, errLimit) {
		return out, err
	}
	sortEntries(out)
	return out, nil
}

func uniquePath(p string) string {
	if _, err := os.Lstat(p); err != nil {
		return p
	}
	dir, base := filepath.Split(p)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; ; i++ {
		c := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Lstat(c); err != nil {
			return c
		}
	}
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func copyPath(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(src, dst, info.Mode())
	}
	if rel, err := filepath.Rel(src, dst); err == nil && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("cannot copy a folder into itself")
	}
	if err := os.MkdirAll(dst, info.Mode().Perm()|0o700); err != nil {
		return err
	}
	des, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, de := range des {
		if err := copyPath(filepath.Join(src, de.Name()), filepath.Join(dst, de.Name())); err != nil {
			return err
		}
	}
	return nil
}

func movePath(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyPath(src, dst); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

type rop struct{ from, to string }

// buildRenames computes safe renames; clashes and invalid names are skipped.
func buildRenames(paths []string, f func(name string, isDir bool) string) ([]rop, int) {
	var ops []rop
	skipped := 0
	taken := map[string]bool{}
	for _, p := range paths {
		st, err := os.Lstat(p)
		if err != nil {
			skipped++
			continue
		}
		name := filepath.Base(p)
		nn := f(name, st.IsDir())
		if nn == name {
			continue
		}
		if nn == "" || strings.ContainsAny(nn, `/\`) {
			skipped++
			continue
		}
		to := filepath.Join(filepath.Dir(p), nn)
		if taken[to] {
			skipped++
			continue
		}
		if _, err := os.Lstat(to); err == nil {
			skipped++
			continue
		}
		taken[to] = true
		ops = append(ops, rop{p, to})
	}
	return ops, skipped
}

func humanSize(n int64) string {
	units := []string{"B", "K", "M", "G", "T"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}
