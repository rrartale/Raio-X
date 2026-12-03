package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// "Ver o que ocupa" da Limpeza do sistema: lista o primeiro nível de todas as
// pastas de uma categoria, com o tamanho de cada item e quanto dele está sem
// uso há mais de tempAgeDays (o que a Limpeza de Disco apaga). Somente
// leitura; nada é alterado.

// SysEntry é um item (pasta ou arquivo) dentro das pastas de uma categoria.
type SysEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Root    string `json:"root"` // pasta da categoria onde o item está
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
	Old     int64  `json:"old"`  // sem uso há mais de AgeDays: a Limpeza de Disco apaga
	Kept    int64  `json:"kept"` // sem uso, mas fica (somente leitura etc.)
	Files   int64  `json:"files"`
	LastUse int64  `json:"lastUse"` // Unix ms; o uso mais recente lá dentro
	Denied  bool   `json:"denied"`  // parte não pôde ser lida sem administrador
}

// SysRoot é uma das pastas da categoria.
type SysRoot struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Files   int64  `json:"files"`
	Missing bool   `json:"missing"` // não existe neste PC
	Denied  bool   `json:"denied"`  // não pôde ser lida (toda ou em parte) sem administrador
}

// SysExplore é o conteúdo de uma categoria.
type SysExplore struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	OlderOnly  bool       `json:"olderOnly"` // a Limpeza de Disco só apaga o que está sem uso há mais de AgeDays
	AgeDays    int        `json:"ageDays"`
	Size       int64      `json:"size"`
	Old        int64      `json:"old"`
	Kept       int64      `json:"kept"`
	KeptWhy    string     `json:"keptWhy"` // "somente leitura, ocultos ou do sistema"
	Files      int64      `json:"files"`
	Roots      []SysRoot  `json:"roots"`
	Entries    []SysEntry `json:"entries"` // do maior para o menor
	Hidden     int        `json:"hidden"`  // itens pequenos que ficaram de fora da lista
	HiddenSize int64      `json:"hiddenSize"`
	DurationMs int64      `json:"durationMs"`
}

const maxSysEntries = 300

// ExploreSysCategory mostra o que ocupa espaço numa categoria da Limpeza de Disco.
func ExploreSysCategory(ctx context.Context, id string) (*SysExplore, error) {
	return exploreSysCategory(ctx, defaultSysEnv(), id)
}

func exploreSysCategory(ctx context.Context, env sysEnv, id string) (*SysExplore, error) {
	var def *sysCatDef
	for _, d := range sysCatalog() {
		if d.id == id {
			def = &d
			break
		}
	}
	if def == nil {
		return nil, fmt.Errorf("categoria desconhecida: %s", id)
	}
	if def.dirs == nil {
		return nil, errors.New("só o Windows consegue ver o que há nesta categoria")
	}
	start := time.Now()
	rule := cleanRule{}
	if def.olderOnly {
		rule = env.rule(time.Now())
	}
	x := &SysExplore{ID: def.id, Name: def.name, OlderOnly: def.olderOnly, AgeDays: rule.days, KeptWhy: rule.skipNames()}

	for _, root := range def.dirs(env) {
		r := SysRoot{Path: root}
		fi, err := os.Lstat(root)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			r.Missing = true
		case err != nil:
			r.Denied = true
		case !fi.IsDir():
			// um arquivo solto da categoria (ex.: MEMORY.DMP)
			e := SysEntry{Name: fi.Name(), Path: root, Root: filepath.Dir(root), Size: fi.Size(), Files: 1, LastUse: lastUse(fi).UnixMilli()}
			e.setAge(rule, fi)
			r.Size, r.Files = e.Size, 1
			x.Entries = append(x.Entries, e)
		default:
			items, err := os.ReadDir(root)
			if err != nil {
				r.Denied = true
				break
			}
			for _, it := range items {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if def.match != nil && !def.match(it.Name()) {
					continue
				}
				p := filepath.Join(root, it.Name())
				e := SysEntry{Name: it.Name(), Path: p, Root: root, IsDir: it.IsDir()}
				if it.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
					continue // junções e links: não são espaço desta pasta
				}
				if it.IsDir() {
					t := measureTree(ctx, p, rule)
					e.Size, e.Old, e.Kept, e.Files, e.Denied = t.total, t.old, t.kept, t.files, t.denied
					if !t.newest.IsZero() {
						e.LastUse = t.newest.UnixMilli()
					}
				} else {
					info, err := it.Info()
					if err != nil {
						e.Denied = true
					} else {
						e.Size, e.Files, e.LastUse = info.Size(), 1, lastUse(info).UnixMilli()
						e.setAge(rule, info)
					}
				}
				r.Size += e.Size
				r.Files += e.Files
				r.Denied = r.Denied || e.Denied
				x.Entries = append(x.Entries, e)
			}
		}
		x.Roots = append(x.Roots, r)
	}

	for _, e := range x.Entries {
		x.Size += e.Size
		x.Old += e.Old
		x.Kept += e.Kept
		x.Files += e.Files
	}
	sort.SliceStable(x.Entries, func(i, j int) bool {
		if x.Entries[i].Size != x.Entries[j].Size {
			return x.Entries[i].Size > x.Entries[j].Size
		}
		return strings.ToLower(x.Entries[i].Name) < strings.ToLower(x.Entries[j].Name)
	})
	if len(x.Entries) > maxSysEntries {
		for _, e := range x.Entries[maxSysEntries:] {
			x.Hidden++
			x.HiddenSize += e.Size
		}
		x.Entries = x.Entries[:maxSysEntries]
	}
	x.DurationMs = time.Since(start).Milliseconds()
	return x, nil
}

// setAge classifica um arquivo solto pela regra da Limpeza de Disco.
func (e *SysEntry) setAge(rule cleanRule, fi fs.FileInfo) {
	switch old, kept := rule.classify(fi); {
	case old:
		e.Old = e.Size
	case kept:
		e.Kept = e.Size
	}
}

// isThumbCache aceita só os bancos de miniaturas do Explorador.
func isThumbCache(name string) bool {
	m, _ := filepath.Match("thumbcache_*.db", strings.ToLower(name))
	return m
}
