package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf16"
)

const manifestFile = ".luban-manifest.json"

type manifest struct {
	Target string            `json:"target"`
	Files  map[string]string `json:"files"`
	Inputs map[string]string `json:"inputs"`
}
type plan struct {
	before string
	path   string
	data   []byte
	remove bool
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
func validateOutput(dir, name, target string) {
	for _, part := range strings.Split(name, "/") {
		validateName(part)
	}
	if name == "" || strings.EqualFold(name, manifestFile) {
		fail("output", "Reserved name %s", name)
	}
	absolute(filepath.Dir(filepath.Join(dir, name)))
}
func (p *project) textOutput(target string, b []byte) []byte {
	family := "code"
	if target == "json" {
		family = "data"
	}
	ending := strings.ToLower(p.x(family, "lineEnding", ""))
	if ending == "" {
		ending = "lf"
		if runtime.GOOS == "windows" {
			ending = "crlf"
		}
	}
	sep, ok := map[string]string{"lf": "\n", "crlf": "\r\n", "cr": "\r"}[ending]
	if !ok {
		coded("codegen", "error.codegen.unknown_line_ending", "Invalid line ending "+ending)
	}
	s := strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n")
	s = strings.ReplaceAll(s, "\n", sep)
	enc := strings.ToLower(p.x(target, "fileEncoding", ""))
	switch enc {
	case "", "utf-8", "utf8":
		return []byte(s)
	case "utf-16", "utf-16le", "unicode", "utf-16be", "utf-32", "utf-32be":
		var order binary.ByteOrder = binary.LittleEndian
		if strings.HasSuffix(enc, "be") {
			order = binary.BigEndian
		}
		var out bytes.Buffer
		if strings.HasPrefix(enc, "utf-32") {
			check(binary.Write(&out, order, []rune(s)))
		} else {
			check(binary.Write(&out, order, utf16.Encode([]rune(s))))
		}
		return out.Bytes()
	case "ascii", "us-ascii", "iso-8859-1", "latin1":
		max := rune(127)
		if enc == "latin1" || enc == "iso-8859-1" {
			max = 255
		}
		var out []byte
		for _, r := range s {
			if r > max {
				r = '?'
			}
			out = append(out, byte(r))
		}
		return out
	}
	fail("runtime", "Unsupported encoding %s", enc)
	return nil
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
func skip(value, allowed, option string) bool {
	if value == "null" {
		return true
	}
	if value != allowed {
		coded("cli", "error.cli.invalid_xargs", option+"="+value)
	}
	return false
}
func save(path string, data []byte) {
	dir := filepath.Dir(path)
	check(os.MkdirAll(dir, 0755))
	tmp, e := os.CreateTemp(dir, ".luban-*")
	check(e)
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(data)
	closeErr := tmp.Close()
	check(e)
	check(closeErr)
	check(os.Rename(tmp.Name(), path))
}
func (p *project) generate(stats M) {
	dry := p.opt["dryRun"] != nil
	var ops []plan
	changes := []M{}
	var kept []string
	created, updated, deleted, unchanged, reused := 0, 0, 0, 0, 0
	var dirs []string
	selected := map[string]bool{}
	for _, name := range p.opt["outputTable"] {
		if !slices.ContainsFunc(p.tables, func(t *table) bool { return t.name == name }) {
			coded("schema", "error.def.output_table_not_found", "Unknown output table "+name)
		}
		selected[name] = true
	}
	stats["tables"] = len(p.tables)
	var signature string
	for _, target := range slices.Concat(p.opt["codeTarget"], p.opt["dataTarget"]) {
		data := target == "bin" || target == "json"
		if data && skip(p.x("", "dataExporter", "default"), "default", "dataExporter") || skip(p.x(target, "outputSaver", "local"), "local", "outputSaver") {
			continue
		}
		key := "outputCodeDir"
		if data {
			key = "outputDataDir"
		}
		dir := filepath.Clean(p.x(target, key, filepath.Join("Gen", p.target, target)))
		abs := absolute(dir)
		if contains(abs, absolute(p.dir)) || contains(abs, absolute(".")) {
			fail("output", "Unsafe output directory %s", dir)
		}
		for _, other := range dirs {
			if contains(abs, other) || contains(other, abs) {
				fail("output", "Overlapping outputs %s and %s", dir, other)
			}
		}
		dirs = append(dirs, abs)
		path := filepath.Join(dir, manifestFile)
		prev := existing(path)
		var old manifest
		if prev != nil {
			check(json.Unmarshal(prev, &old))
			if old.Target != target || old.Files == nil {
				fail("output", "Invalid manifest %s", path)
			}
		}
		next := manifest{target, map[string]string{}, map[string]string{}}
		files := map[string][]byte{}
		if data {
			ext := strings.TrimSpace(p.extra[target+".fileExt"])
			if ext == "" {
				ext = target
			}
			ext = strings.TrimLeft(ext, ".")
			if ext == "" || strings.ContainsAny(ext, "/\\:") {
				coded("cli", "error.cli.invalid_xargs", "Invalid file extension")
			}
			validateName(ext)
			if ver := p.opt.val("dataVersion", ""); ver != "" {
				files["luban.version"] = []byte(ver)
			}
			if signature == "" {
				signature = hash(encode([]any{"go2", p.describe(), p.extra, p.variants, p.groups}))
			}
			names := map[string]bool{"luban.version": true}
			for _, t := range p.visible() {
				if len(selected) > 0 && !selected[t.name] {
					continue
				}
				name := strings.ReplaceAll(t.out, "\\", "/") + "." + ext
				validateOutput(dir, name, target)
				if names[strings.ToLower(name)] {
					fail("output", "Duplicate output %s", name)
				}
				names[strings.ToLower(name)] = true
				input := signature + hash(encode(t.rows))
				next.Inputs[name] = input
				if old.Inputs[name] == input {
					if b := existing(filepath.Join(dir, name)); b != nil && hash(b) == old.Files[name] {
						files[name] = b
						reused++
						continue
					}
				}
				files[name] = p.data(t, target, t.rows)
				if target == "json" {
					files[name] = p.textOutput(target, files[name])
				}
			}
		} else if target == "schema-json" {
			files["schema.json"] = encode(p.describe())
		} else {
			files = p.code(target)
		}
		if !data {
			for original, b := range files {
				name := original
				if !strings.HasPrefix(target, "cs-") {
					name = strings.ReplaceAll(p.x(target, "outputFile", original), "\\", "/")
				}
				if name != original {
					delete(files, original)
				}
				files[name] = p.textOutput(target, b)
				if name != original {
					break
				}
			}
		}
		clean := len(selected) == 0 && p.boolean("outputSaver."+target, "cleanUpOutputDir", true)
		paths := map[string]bool{}
		for _, name := range slices.Sorted(maps.Keys(files)) {
			validateOutput(dir, name, target)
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
			was := existing(file)
			next.Files[name] = hash(b)
			if was != nil && bytes.Equal(was, b) {
				unchanged++
				continue
			}
			action := "create"
			if was != nil {
				if old.Files[name] != hash(was) {
					fail("output", "Refusing to overwrite edited or unmanaged file %s", file)
				}
				action = "update"
				updated++
			} else {
				created++
			}
			changes = append(changes, M{"action": action, "path": relativePath(file)})
			ops = append(ops, plan{snapshot(was), file, b, false})
		}
		for _, name := range slices.Sorted(maps.Keys(old.Files)) {
			validateOutput(dir, name, target)
			if paths[strings.ToLower(name)] {
				continue
			}
			file := filepath.Join(dir, name)
			was := existing(file)
			if was == nil {
				continue
			}
			if !clean {
				next.Files[name] = old.Files[name]
				if v, ok := old.Inputs[name]; ok {
					next.Inputs[name] = v
				}
				continue
			}
			if hash(was) != old.Files[name] {
				kept = append(kept, file)
				continue
			}
			deleted++
			changes = append(changes, M{"action": "delete", "path": relativePath(file)})
			ops = append(ops, plan{snapshot(was), file, nil, true})
		}
		if b := encode(next); !bytes.Equal(b, prev) {
			ops = append(ops, plan{snapshot(prev), path, b, false})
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
		absolute(filepath.Dir(op.path))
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
