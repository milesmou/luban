package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type manifest struct {
	Group  string            `json:"group,omitempty"`
	Target string            `json:"target"`
	Files  map[string]string `json:"files"`
}
type plan struct {
	before     string
	path       string
	data       []byte
	remove     bool
	isManifest bool
}

func manifestPath(absDir string) string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "luban", "manifests", hash([]byte(absDir))+".json")
}

func hash(data []byte) string { return fmt.Sprintf("%X", sha256.Sum256(data)) }
func existing(path string) []byte {
	st, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return nil
	}
	check(e)
	if !st.Mode().IsRegular() {
		fail("output", "Unsafe file %s", path)
	}
	b, e := os.ReadFile(path)
	check(e)
	return b
}
func absolute(path string) string {
	abs, e := filepath.Abs(path)
	check(e)
	for dir := abs; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		st, e := os.Lstat(dir)
		if os.IsNotExist(e) {
			continue
		}
		check(e)
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			fail("output", "Unsafe symlink %s", dir)
		}
	}
	return strings.ToLower(abs)
}
func contains(parent, path string) bool {
	rel, e := filepath.Rel(parent, path)
	return e == nil && (rel == "." || filepath.IsLocal(rel))
}
func validateName(name string) {
	if !filepath.IsLocal(name) || strings.ContainsAny(name, "<>|\"?*") || strings.ContainsAny(name, "/\\:") || strings.HasPrefix(name, ".") || strings.TrimRight(name, ". ") != name {
		fail("output", "Unsafe filename %s", name)
	}
}
func sourceName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".csv", ".xlsx":
		return true
	}
	return false
}
func protectSource(path string) {
	if sourceName(path) {
		panic(M{"category": "output", "code": "error.output.input_conflict", "path": path, "message": "Reserved input file: " + path})
	}
}
func validateOutput(dir, name string) {
	for _, part := range strings.Split(name, "/") {
		validateName(part)
	}
	if name == "" {
		fail("output", "Reserved name %s", name)
	}
	absolute(filepath.Dir(filepath.Join(dir, name)))
}
func normalizeLF(b []byte) []byte {
	s := strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n")
	return []byte(s)
}
func relativePath(file string) string {
	if !filepath.IsAbs(file) {
		return filepath.Clean(file)
	}
	cwd, e := os.Getwd()
	check(e)
	rel, e := filepath.Rel(cwd, file)
	if e != nil {
		return file
	}
	return rel
}
func snapshot(b []byte) string {
	if b == nil {
		return ""
	}
	return hash(b)
}
func save(path string, data []byte) {
	tmp := stage(path, data, 0600)
	defer os.Remove(tmp)
	check(os.Rename(tmp, path))
}
func stage(path string, data []byte, mode os.FileMode) (result string) {
	dir := filepath.Dir(path)
	check(os.MkdirAll(dir, 0755))
	tmp, e := os.CreateTemp(dir, ".luban-*")
	check(e)
	defer func() {
		if result == "" {
			os.Remove(tmp.Name())
		}
	}()
	_, e = tmp.Write(data)
	closeErr := tmp.Close()
	check(e)
	check(closeErr)
	if mode != 0600 {
		check(os.Chmod(tmp.Name(), mode))
	}
	return tmp.Name()
}

func (p *project) generate(stats M) {
	dry := p.opt["dryRun"] != nil
	var ops []plan
	changes := []M{}
	var kept []string
	created, updated, deleted, unchanged, reused := 0, 0, 0, 0, 0
	var dirs []string
	for _, target := range slices.Concat(p.opt["codeTarget"], p.opt["bin"]) {
		data := target == "bin"
		key := "codeDir"
		if data {
			key = "binDir"
		}
		dir := filepath.Clean(p.opt.val(key, filepath.Join(p.opt.val("out", filepath.Join("Gen", p.target)), target)))
		abs := absolute(dir)
		input, cwd := absolute(p.dir), absolute(".")
		if contains(abs, input) || contains(abs, cwd) || input != cwd && contains(input, abs) {
			panic(M{"category": "output", "code": "error.output.unsafe_directory", "path": dir, "message": "Unsafe output directory " + dir})
		}
		for _, other := range dirs {
			if contains(abs, other) || contains(other, abs) {
				fail("output", "Overlapping outputs %s and %s", dir, other)
			}
		}
		dirs = append(dirs, abs)
		path := manifestPath(abs)
		prev := existing(path)
		var old manifest
		if prev != nil {
			if json.Unmarshal(prev, &old) != nil || old.Files == nil {
				old = manifest{}
			}
			if old.Group != "" && old.Group != p.target {
				for _, name := range slices.Sorted(maps.Keys(old.Files)) {
					validateOutput(dir, name)
					if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
						check(err)
						panic(M{"category": "output", "code": "error.output.group_conflict", "path": dir, "target": p.target, "existingTarget": old.Group, "message": "Directory already contains output for " + old.Group})
					}
				}
			}
			if old.Target != target {
				old = manifest{}
			}
		}
		next := manifest{Group: p.target, Target: target, Files: map[string]string{}}

		var files map[string][]byte
		if data {
			files = map[string][]byte{}
			ext := p.opt.val("ext", "bin")

			for _, t := range p.visibleTables {
				name := strings.ReplaceAll(t.out, "\\", "/") + "." + ext
				if _, exists := files[name]; exists {
					fail("output", "Duplicate output %s", name)
				}
				files[name] = p.binData(t)
			}
		} else {
			rawFiles := p.code(target)
			files = make(map[string][]byte, len(rawFiles))
			for original, b := range rawFiles {
				name := strings.ReplaceAll(p.opt.val("file", original), "\\", "/")
				files[name] = normalizeLF(b)
			}
		}
		clean := p.opt["noClean"] == nil
		paths := map[string]bool{}
		for _, name := range slices.Sorted(maps.Keys(files)) {
			validateOutput(dir, name)
			canonical := strings.ToLower(name)
			if paths[canonical] {
				fail("output", "Duplicate file %s", name)
			}
			paths[canonical] = true
			for parent := filepath.ToSlash(filepath.Dir(canonical)); parent != "."; parent = filepath.ToSlash(filepath.Dir(parent)) {
				if paths[parent] {
					fail("output", "Conflicting output %s", name)
				}
			}

			b := files[name]
			file := filepath.Join(dir, name)
			protectSource(file)
			was := existing(file)
			next.Files[name] = hash(b)
			if was != nil && old.Files[name] != hash(was) {
				panic(M{"category": "output", "code": "error.output.ownership_conflict", "path": file, "message": "Refusing to overwrite edited or unmanaged file " + file})
			}
			if was != nil && bytes.Equal(was, b) {
				if data {
					reused++
				}
				unchanged++
				continue
			}
			action := "create"
			if was != nil {
				action = "update"
				updated++
			} else {
				created++
			}
			changes = append(changes, M{"action": action, "path": relativePath(file)})
			ops = append(ops, plan{snapshot(was), file, b, false, false})
		}
		for _, name := range slices.Sorted(maps.Keys(old.Files)) {
			validateOutput(dir, name)
			if paths[strings.ToLower(name)] {
				continue
			}
			file := filepath.Join(dir, name)
			was := existing(file)
			if was == nil {
				continue
			}
			if sourceName(file) {
				kept = append(kept, file)
				continue
			}
			if !clean {
				next.Files[name] = old.Files[name]
				continue
			}
			if hash(was) != old.Files[name] {
				kept = append(kept, file)
				continue
			}
			deleted++
			changes = append(changes, M{"action": "delete", "path": relativePath(file)})
			ops = append(ops, plan{snapshot(was), file, nil, true, false})
		}
		if b := encode(next); !bytes.Equal(b, prev) {
			ops = append(ops, plan{snapshot(prev), path, b, false, true})
		}
	}
	stats["created"] = created
	stats["updated"] = updated
	stats["deleted"] = deleted
	stats["unchanged"] = unchanged
	stats["reused"] = reused
	if len(kept) > 0 {
		stats["keptEdited"] = kept
	}
	if dry {
		stats["dryRun"] = true
		stats["changes"] = changes
		return
	}
	for _, op := range ops {
		if !op.isManifest {
			absolute(filepath.Dir(op.path))
		}
		if snapshot(existing(op.path)) != op.before {
			fail("output", "Output changed during generation %s", op.path)
		}
		if op.remove {
			check(os.Remove(op.path))
		} else {
			save(op.path, op.data)
		}
	}
}
