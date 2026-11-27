package core

import (
	"compress/gzip"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// "O que mudou desde a última análise": ao fim de cada análise completa, o
// tamanho das pastas é guardado (só os números, nunca o conteúdo) e comparado
// com a análise anterior da mesma unidade ou pasta.

const (
	snapMinSize   = 1 << 20   // até snapDepth, pastas a partir de 1 MB
	snapDepth     = 3         // níveis guardados por completo
	snapDeepMin   = 100 << 20 // abaixo disso, só pastas grandes
	snapDeepDepth = 6
	snapMax       = 80000
	growthMin     = 50 << 20 // variação mínima para aparecer
	growthTop     = 12
	shrinkTop     = 8
)

type sizeSnapshot struct {
	Root  string           `json:"root"`
	At    int64            `json:"at"`
	Bytes int64            `json:"bytes"`
	Files int64            `json:"files"`
	Dirs  map[string]int64 `json:"dirs"` // caminho relativo → tamanho
}

// GrowthItem é uma pasta que cresceu ou diminuiu.
type GrowthItem struct {
	Path   string `json:"path"`
	Rel    string `json:"rel"`
	Before int64  `json:"before"`
	After  int64  `json:"after"`
	Delta  int64  `json:"delta"`
	// New: a pasta não aparecia na análise anterior; Gone: não aparece mais.
	New  bool `json:"new"`
	Gone bool `json:"gone"`
}

// ScanGrowth compara a análise com a anterior da mesma pasta.
type ScanGrowth struct {
	Root      string       `json:"root"`
	PrevAt    int64        `json:"prevAt"`
	PrevBytes int64        `json:"prevBytes"`
	PrevFiles int64        `json:"prevFiles"`
	Bytes     int64        `json:"bytes"`
	Files     int64        `json:"files"`
	Grew      []GrowthItem `json:"grew"`
	Shrank    []GrowthItem `json:"shrank"`
}

func (s *Scan) sizeSnapshot() sizeSnapshot {
	snap := sizeSnapshot{Root: s.Root, At: s.finished.UnixMilli(), Bytes: s.root.size, Files: s.root.subFiles, Dirs: map[string]int64{}}
	var walk func(n *dirNode, rel string, depth int)
	walk = func(n *dirNode, rel string, depth int) {
		for _, c := range n.children {
			if len(snap.Dirs) >= snapMax {
				return
			}
			if c.size < snapMinSize || (depth > snapDepth && c.size < snapDeepMin) {
				continue // as subpastas são ainda menores
			}
			r := c.name
			if rel != "" {
				r = rel + `\` + c.name
			}
			snap.Dirs[r] = c.size
			if depth < snapDeepDepth {
				walk(c, r, depth+1)
			}
		}
	}
	walk(s.root, "", 1)
	return snap
}

func snapshotFile(dir, root string) string {
	h := sha1.Sum([]byte(strings.ToLower(filepath.Clean(root))))
	return filepath.Join(dir, hex.EncodeToString(h[:8])+".json.gz")
}

func loadSnapshot(p string) (sizeSnapshot, bool) {
	var snap sizeSnapshot
	f, err := os.Open(p)
	if err != nil {
		return snap, false
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return snap, false
	}
	defer zr.Close()
	if json.NewDecoder(zr).Decode(&snap) != nil || snap.Dirs == nil {
		return snap, false
	}
	return snap, true
}

func saveSnapshot(p string, snap sizeSnapshot) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	zw, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	err = json.NewEncoder(zw).Encode(snap)
	if e := zw.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, p)
}

// CompareWithPrevious compara a análise (completa) com a anterior da mesma
// pasta e guarda a atual para a próxima vez. Devolve nil na primeira análise
// e em análises interrompidas (que não são guardadas).
func (s *Scan) CompareWithPrevious(dir string) *ScanGrowth {
	if !s.Done() || s.cancelled.Load() || s.root == nil {
		return nil
	}
	cur := s.sizeSnapshot()
	p := snapshotFile(dir, s.Root)
	prev, ok := loadSnapshot(p)
	_ = saveSnapshot(p, cur)
	if !ok || !strings.EqualFold(filepath.Clean(prev.Root), filepath.Clean(cur.Root)) || prev.At >= cur.At {
		return nil
	}
	return diffSnapshots(prev, cur)
}

func relDepth(rel string) int { return strings.Count(rel, `\`) + 1 }

func diffSnapshots(prev, cur sizeSnapshot) *ScanGrowth {
	g := &ScanGrowth{Root: cur.Root, PrevAt: prev.At, PrevBytes: prev.Bytes, PrevFiles: prev.Files, Bytes: cur.Bytes, Files: cur.Files}
	before := make(map[string]int64, len(prev.Dirs))
	names := map[string]string{}
	for r, v := range prev.Dirs {
		k := strings.ToLower(r)
		before[k] = v
		names[k] = r
	}
	after := make(map[string]int64, len(cur.Dirs))
	for r, v := range cur.Dirs {
		k := strings.ToLower(r)
		after[k] = v
		names[k] = r // o nome atual prevalece
	}
	var cands []GrowthItem
	consider := func(k string) {
		b, inB := before[k]
		a, inA := after[k]
		// nos níveis fundos só as pastas grandes são guardadas: faltar em
		// uma das análises não quer dizer que estava vazia
		if relDepth(k) > snapDepth && (!inA || !inB) {
			return
		}
		d := a - b
		if d < growthMin && d > -growthMin {
			return
		}
		rel := names[k]
		cands = append(cands, GrowthItem{Path: filepath.Join(cur.Root, rel), Rel: rel, Before: b, After: a, Delta: d, New: !inB, Gone: !inA})
	}
	for k := range after {
		consider(k)
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			consider(k)
		}
	}
	// a pasta-mãe sai quando uma subpasta já explica quase toda a variação
	keep := cands[:0]
	for _, c := range cands {
		pre := strings.ToLower(c.Rel) + `\`
		explained := false
		for _, d := range cands {
			if (d.Delta > 0) == (c.Delta > 0) && strings.HasPrefix(strings.ToLower(d.Rel), pre) && abs64(d.Delta)*4 >= abs64(c.Delta)*3 {
				explained = true
				break
			}
		}
		if !explained {
			keep = append(keep, c)
		}
	}
	sort.Slice(keep, func(i, j int) bool { return abs64(keep[i].Delta) > abs64(keep[j].Delta) })
	for _, c := range keep {
		if c.Delta > 0 && len(g.Grew) < growthTop {
			g.Grew = append(g.Grew, c)
		} else if c.Delta < 0 && len(g.Shrank) < shrinkTop {
			g.Shrank = append(g.Shrank, c)
		}
	}
	return g
}

func abs64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
