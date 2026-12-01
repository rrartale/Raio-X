package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// OrgFile é um arquivo diretamente contido na pasta escolhida.
type OrgFile struct {
	Name    string `json:"name"`
	Ext     string `json:"ext"`
	Type    string `json:"type"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
}

// PlanItem é uma linha da prévia.
type PlanItem struct {
	ID           string `json:"id"`
	Action       string `json:"action"` // move | trash
	Source       string `json:"source"`
	Name         string `json:"name"`
	Type         string `json:"type"`
	Size         int64  `json:"size"`
	ModTime      int64  `json:"modTime"`
	DestRel      string `json:"destRel"`
	FinalRel     string `json:"finalRel"`
	DestPath     string `json:"destPath"`
	Category     string `json:"category"`
	Origin       string `json:"origin"` // local | claude | usuário
	Selected     bool   `json:"selected"`
	Conflict     string `json:"conflict"`
	ConflictKind string `json:"conflictKind"` // exists | same-target | invalid | both
	Resolution   string `json:"resolution"`   // "" | rename | skip
	DupGroup     string `json:"dupGroup"`
	KeepPath     string `json:"keepPath"`
	Hash         string `json:"hash"`

	fid FileID
}

// PlanCounts resume a prévia para o botão de confirmação.
type PlanCounts struct {
	Moves      int   `json:"moves"`
	Trash      int   `json:"trash"`
	Unresolved int   `json:"unresolved"`
	MoveBytes  int64 `json:"moveBytes"`
	TrashBytes int64 `json:"trashBytes"`
}

// PlanView é a proposta como enviada à interface.
type PlanView struct {
	ID            string     `json:"id"`
	Folder        string     `json:"folder"`
	Files         []OrgFile  `json:"files"`
	Items         []PlanItem `json:"items"`
	Counts        PlanCounts `json:"counts"`
	DupCandidates int        `json:"dupCandidates"`
	DupChecked    bool       `json:"dupChecked"`
	DupGroups     int        `json:"dupGroups"`
	ClaudeApplied int        `json:"claudeApplied"`
	Created       int64      `json:"created"`
	WorkOK        bool       `json:"workOk"`
	WorkReason    string     `json:"workReason"`
}

// Plan é a proposta de organização de uma pasta (estado no backend).
type Plan struct {
	ID             string
	Folder         string
	Files          []OrgFile
	Items          []PlanItem
	Counts         PlanCounts
	DupCandidates  int
	DupChecked     bool
	DupGroups      int
	ClaudeApplied  int
	Created        int64
	WorkOK         bool
	WorkReason     string
	mu             sync.Mutex
	candidateIdxes [][]int
}

// PlanEdit é uma alteração feita pelo usuário na prévia.
type PlanEdit struct {
	ID         string `json:"id"`
	Selected   bool   `json:"selected"`
	DestRel    string `json:"destRel"`
	Resolution string `json:"resolution"`
}

// ListFolderFiles lista os arquivos diretamente contidos na pasta.
func ListFolderFiles(folder string) ([]OrgFile, error) {
	f, err := os.Open(folder)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return nil, fmt.Errorf("%w: %s", ErrAccessDenied, AccessDeniedMessage(folder))
		}
		return nil, err
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil && errors.Is(err, fs.ErrPermission) {
		return nil, fmt.Errorf("%w: %s", ErrAccessDenied, AccessDeniedMessage(folder))
	}
	var out []OrgFile
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || isLinkLike(info) || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, OrgFile{Name: e.Name(), Ext: strings.ToLower(filepath.Ext(e.Name())), Type: TypeLabel(e.Name()),
			Path: filepath.Join(folder, e.Name()), Size: info.Size(), ModTime: info.ModTime().UnixMilli()})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

var (
	reNota      = regexp.MustCompile(`(?i)(nota[ _-]?fiscal|danfe|\bnfs?-?e\b|\bnf[ _-]\d|\d{44})`)
	reBoleto    = regexp.MustCompile(`(?i)(boleto|fatura|cobran[cç]a|\bdarf\b|\bdas\b|\bgps\b|\bguia\b|segunda[ _-]?via|\b2a[ _-]?via)`)
	reCompr     = regexp.MustCompile(`(?i)(comprovante|recibo|\bpix\b|transfer[eê]ncia|\bted\b)`)
	rePrint     = regexp.MustCompile(`(?i)(screenshot|screen[ _-]?shot|captura[ _-]de[ _-]tela|^print|recorte|snip)`)
	imageExts   = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true, ".webp": true, ".heic": true, ".heif": true, ".tif": true, ".tiff": true}
	rawExts     = map[string]bool{".raw": true, ".cr2": true, ".cr3": true, ".nef": true, ".arw": true, ".dng": true}
	presentExts = map[string]bool{".ppt": true, ".pptx": true, ".odp": true, ".key": true}
)

// LocalCategory sugere uma subpasta só com o nome e a extensão (offline).
func LocalCategory(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	base := strings.TrimSuffix(name, filepath.Ext(name))
	cat := CategoryOf(name)
	switch {
	case reNota.MatchString(base) && (ext == ".pdf" || ext == ".xml" || imageExts[ext] || ext == ".zip"):
		return "Notas fiscais"
	case reBoleto.MatchString(base) && (ext == ".pdf" || imageExts[ext] || ext == ".txt"):
		return "Boletos"
	case reCompr.MatchString(base) && (ext == ".pdf" || imageExts[ext]):
		return "Comprovantes"
	case imageExts[ext] && rePrint.MatchString(base):
		return "Prints"
	case cat == "instalador":
		return "Instaladores"
	case cat == "planilha":
		return "Planilhas"
	case presentExts[ext]:
		return "Apresentações"
	case imageExts[ext] || rawExts[ext]:
		return "Fotos"
	case cat == "video":
		return "Vídeos"
	case cat == "audio":
		return "Áudios"
	case cat == "compactado":
		return "Compactados"
	case cat == "disco":
		return "Imagens de disco"
	case cat == "documento":
		return "Documentos"
	}
	return ""
}

// BuildPlan cria a proposta local de organização.
func BuildPlan(folder string, g *Guard) (*Plan, error) {
	n, err := g.ValidateReadFolder(folder)
	if err != nil {
		return nil, err
	}
	files, err := ListFolderFiles(n)
	if err != nil {
		return nil, err
	}
	p := &Plan{ID: newID(), Folder: n, Files: files, Created: time.Now().UnixMilli()}
	if _, err := g.ValidateWorkFolder(n); err != nil {
		p.WorkReason = err.Error()
	} else {
		p.WorkOK = true
	}
	for _, f := range files {
		it := PlanItem{ID: newID(), Action: "move", Source: f.Path, Name: f.Name, Type: f.Type, Size: f.Size, ModTime: f.ModTime, Origin: "local"}
		if fid, err := fileIdentity(f.Path); err == nil {
			it.fid = fid
		}
		if cat := LocalCategory(f.Name); cat != "" {
			it.Category = cat
			it.DestRel = filepath.Join(cat, f.Name)
			it.Selected = true
		}
		p.Items = append(p.Items, it)
	}
	p.candidateIdxes = duplicateCandidates(files)
	for _, g := range p.candidateIdxes {
		p.DupCandidates += len(g)
	}
	p.Recompute()
	return p, nil
}

// ApplySuggestions aplica sugestões de pastas (nome do arquivo -> pasta).
func (p *Plan) ApplySuggestions(byIndex map[int]string, origin string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	moveIdx := 0
	for i := range p.Items {
		it := &p.Items[i]
		if it.Action != "move" {
			continue
		}
		if folder, ok := byIndex[moveIdx]; ok {
			folder = sanitizeFolderName(folder)
			if folder != "" {
				it.Category = folder
				it.DestRel = filepath.Join(folder, it.Name)
				it.Origin = origin
				it.Selected = true
				it.Resolution = ""
				n++
			}
		}
		moveIdx++
	}
	p.recomputeLocked()
	return n
}

func sanitizeFolderName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimRight(strings.TrimSpace(s), ". ")
	if len([]rune(s)) > 60 {
		s = string([]rune(s)[:60])
	}
	if _, err := ValidateRelative(s); err != nil {
		return ""
	}
	return s
}

// ApplyEdits aplica as alterações do usuário e recalcula conflitos.
func (p *Plan) ApplyEdits(edits []PlanEdit) {
	p.mu.Lock()
	defer p.mu.Unlock()
	byID := map[string]PlanEdit{}
	for _, e := range edits {
		byID[e.ID] = e
	}
	for i := range p.Items {
		it := &p.Items[i]
		e, ok := byID[it.ID]
		if !ok {
			continue
		}
		it.Selected = e.Selected
		if it.Action == "move" {
			d := strings.TrimSpace(e.DestRel)
			if d != it.DestRel {
				it.DestRel = d
				it.Origin = "usuário"
				it.Resolution = ""
				if d != "" {
					it.Category = filepath.Dir(d)
				}
			}
		}
		switch e.Resolution {
		case "", "rename", "skip":
			it.Resolution = e.Resolution
		}
		if it.Resolution == "skip" {
			it.Selected = false
		}
	}
	p.recomputeLocked()
}

// Recompute recalcula destinos finais e conflitos.
func (p *Plan) Recompute() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.recomputeLocked()
}

func (p *Plan) recomputeLocked() {
	claimed := map[string]bool{}
	movingSel := map[string]bool{}
	var c PlanCounts
	for i := range p.Items {
		it := &p.Items[i]
		if it.Action == "move" && it.Selected {
			movingSel[strings.ToLower(it.Source)] = true
		}
	}
	for i := range p.Items {
		it := &p.Items[i]
		it.Conflict, it.ConflictKind, it.FinalRel, it.DestPath = "", "", "", ""
		if !it.Selected {
			continue
		}
		if it.Action == "trash" {
			if movingSel[strings.ToLower(it.Source)] {
				it.Conflict, it.ConflictKind = "Este arquivo também está marcado para ser movido. Escolha mover ou enviar à Lixeira.", "both"
				c.Unresolved++
				continue
			}
			c.Trash++
			c.TrashBytes += it.Size
			continue
		}
		rel, err := ValidateRelative(it.DestRel)
		if err != nil {
			it.Conflict, it.ConflictKind = "Destino inválido: "+err.Error(), "invalid"
			c.Unresolved++
			continue
		}
		target := filepath.Join(p.Folder, rel)
		if samePath(target, it.Source) {
			it.Conflict, it.ConflictKind = "O destino é igual à origem; desmarque o item ou escolha outra pasta.", "invalid"
			c.Unresolved++
			continue
		}
		if err := EnsureInside(p.Folder, target); err != nil {
			it.Conflict, it.ConflictKind = err.Error(), "invalid"
			c.Unresolved++
			continue
		}
		final := target
		existsOnDisk := exists(target)
		taken := claimed[strings.ToLower(target)]
		if existsOnDisk || taken {
			if it.Resolution == "rename" {
				final = uniqueName(target, "", claimed)
			} else if existsOnDisk {
				it.Conflict, it.ConflictKind = "Já existe um arquivo com este nome no destino. Escolha \"Manter ambos (renomear)\" ou \"Não mover\"; o arquivo existente nunca é substituído.", "exists"
				c.Unresolved++
				continue
			} else {
				it.Conflict, it.ConflictKind = "Outro arquivo da prévia vai para o mesmo destino. Escolha \"Manter ambos (renomear)\" ou \"Não mover\".", "same-target"
				c.Unresolved++
				continue
			}
		}
		claimed[strings.ToLower(final)] = true
		it.DestPath = final
		it.FinalRel, _ = filepath.Rel(p.Folder, final)
		c.Moves++
		c.MoveBytes += it.Size
	}
	p.Counts = c
}

// Snapshot devolve uma cópia segura para a interface.
func (p *Plan) Snapshot() PlanView {
	p.mu.Lock()
	defer p.mu.Unlock()
	cp := PlanView{ID: p.ID, Folder: p.Folder, Files: p.Files, Counts: p.Counts, DupCandidates: p.DupCandidates, DupChecked: p.DupChecked,
		DupGroups: p.DupGroups, ClaudeApplied: p.ClaudeApplied, Created: p.Created, WorkOK: p.WorkOK, WorkReason: p.WorkReason}
	cp.Items = append([]PlanItem(nil), p.Items...)
	return cp
}

// MoveItemNames devolve nome e tipo dos arquivos (para sugestões externas).
func (p *Plan) MoveItemNames() []OrgFile {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []OrgFile
	for _, it := range p.Items {
		if it.Action == "move" {
			out = append(out, OrgFile{Name: it.Name, Type: it.Type, Ext: strings.ToLower(filepath.Ext(it.Name))})
		}
	}
	return out
}

var (
	reCopyNum    = regexp.MustCompile(`\s*\(\d+\)$`)
	reCopySuffix = regexp.MustCompile(`(?i)\s*[-_]\s*(c[oó]pia|copy|copia)(\s*\(\d+\))?$`)
	reCopyPrefix = regexp.MustCompile(`(?i)^(c[oó]pia de|copy of)\s+`)
	reCopyWord   = regexp.MustCompile(`(?i)\s+(c[oó]pia|copy)$`)
)

// NormalizeDupName remove marcas típicas de cópia ("(1)", "- Cópia"...).
func NormalizeDupName(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	b := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	for i := 0; i < 4; i++ {
		nb := reCopyNum.ReplaceAllString(b, "")
		nb = reCopySuffix.ReplaceAllString(nb, "")
		nb = reCopyPrefix.ReplaceAllString(nb, "")
		nb = reCopyWord.ReplaceAllString(nb, "")
		nb = strings.TrimSpace(nb)
		if nb == b {
			break
		}
		b = nb
	}
	return b + ext
}

// duplicateCandidates agrupa por tamanho + nome normalizado.
func duplicateCandidates(files []OrgFile) [][]int {
	groups := map[string][]int{}
	for i, f := range files {
		if f.Size == 0 {
			continue
		}
		k := fmt.Sprintf("%d|%s", f.Size, NormalizeDupName(f.Name))
		groups[k] = append(groups[k], i)
	}
	var out [][]int
	for _, g := range groups {
		if len(g) > 1 {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// HashFile calcula o SHA-256 do conteúdo.
func HashFile(ctx context.Context, path string, onBytes func(int64)) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		n, err := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			if onBytes != nil {
				onBytes(int64(n))
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// DupProgress informa o andamento da verificação de duplicados.
type DupProgress struct {
	PlanID    string `json:"planId"`
	File      string `json:"file"`
	Done      int    `json:"done"`
	Total     int    `json:"total"`
	Bytes     int64  `json:"bytes"`
	BytesAll  int64  `json:"bytesAll"`
	Finished  bool   `json:"finished"`
	Cancelled bool   `json:"cancelled"`
}

// VerifyDuplicates calcula hashes somente dos candidatos e adiciona itens de
// envio à Lixeira (desmarcados por padrão) para as cópias confirmadas.
func (p *Plan) VerifyDuplicates(ctx context.Context, progress func(DupProgress)) error {
	p.mu.Lock()
	groups := p.candidateIdxes
	files := p.Files
	p.mu.Unlock()
	total := 0
	var all int64
	for _, g := range groups {
		total += len(g)
		for _, i := range g {
			all += files[i].Size
		}
	}
	pr := DupProgress{PlanID: p.ID, Total: total, BytesAll: all}
	last := time.Now()
	hashes := map[int]string{}
	for _, g := range groups {
		for _, i := range g {
			pr.File = files[i].Name
			h, err := HashFile(ctx, files[i].Path, func(n int64) {
				pr.Bytes += n
				if time.Since(last) > 150*time.Millisecond && progress != nil {
					last = time.Now()
					progress(pr)
				}
			})
			if err != nil {
				if ctx.Err() != nil {
					pr.Cancelled = true
					if progress != nil {
						progress(pr)
					}
					return errors.New("verificação de duplicados cancelada")
				}
				continue
			}
			hashes[i] = h
			pr.Done++
			if progress != nil {
				progress(pr)
			}
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	// remove itens de duplicados de uma verificação anterior
	kept := p.Items[:0]
	for _, it := range p.Items {
		if it.Action != "trash" {
			kept = append(kept, it)
		}
	}
	p.Items = kept
	p.DupGroups = 0
	for _, g := range groups {
		byHash := map[string][]int{}
		for _, i := range g {
			if h, ok := hashes[i]; ok {
				byHash[h] = append(byHash[h], i)
			}
		}
		for h, same := range byHash {
			if len(same) < 2 {
				continue
			}
			p.DupGroups++
			keep := chooseKeeper(files, same)
			gid := newID()
			for _, i := range same {
				if i == keep {
					continue
				}
				f := files[i]
				it := PlanItem{ID: newID(), Action: "trash", Source: f.Path, Name: f.Name, Type: f.Type, Size: f.Size, ModTime: f.ModTime,
					DupGroup: gid, KeepPath: files[keep].Path, Hash: h, Selected: false, Origin: "duplicado"}
				if fid, err := fileIdentity(f.Path); err == nil {
					it.fid = fid
				}
				p.Items = append(p.Items, it)
			}
		}
	}
	p.DupChecked = true
	p.recomputeLocked()
	pr.Finished = true
	if progress != nil {
		progress(pr)
	}
	return nil
}

// chooseKeeper escolhe a cópia preservada: o nome sem marca de cópia; depois
// a mais antiga; depois o nome mais curto.
func chooseKeeper(files []OrgFile, idx []int) int {
	best := idx[0]
	score := func(i int) (int, int64, int) {
		f := files[i]
		clean := 1
		if strings.EqualFold(NormalizeDupName(f.Name), strings.ToLower(f.Name)) {
			clean = 0
		}
		return clean, f.ModTime, len(f.Name)
	}
	for _, i := range idx[1:] {
		a1, a2, a3 := score(i)
		b1, b2, b3 := score(best)
		if a1 < b1 || (a1 == b1 && (a2 < b2 || (a2 == b2 && a3 < b3))) {
			best = i
		}
	}
	return best
}

// ExecOutcome descreve um item executado ou preservado.
type ExecOutcome struct {
	Action string `json:"action"`
	From   string `json:"from"`
	To     string `json:"to"`
	Status string `json:"status"` // done | preserved
	Reason string `json:"reason"`
}

// ExecResult resume a execução do plano.
type ExecResult struct {
	OpID         string        `json:"opId"`
	Moved        int           `json:"moved"`
	Trashed      int           `json:"trashed"`
	MovedBytes   int64         `json:"movedBytes"`
	TrashedBytes int64         `json:"trashedBytes"`
	Preserved    int           `json:"preserved"`
	Items        []ExecOutcome `json:"items"`
}

func checkUnchanged(path string, size, mod int64, fid FileID) string {
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "O arquivo foi removido ou renomeado depois da prévia."
		}
		return "Não foi possível verificar o arquivo: " + err.Error()
	}
	if isLinkLike(fi) || !fi.Mode().IsRegular() {
		return "O item foi substituído por um link ou pasta depois da prévia."
	}
	if !fid.IsZero() {
		if cur, err := fileIdentity(path); err != nil || cur != fid {
			return "O arquivo foi substituído por outro com o mesmo nome depois da prévia."
		}
	}
	if fi.Size() != size || fi.ModTime().UnixMilli() != mod {
		return "O arquivo foi alterado depois da prévia (tamanho ou data diferentes)."
	}
	return ""
}

// Execute executa o plano, revalidando tudo imediatamente antes de cada passo.
// expectedMoves/expectedTrash são as contagens que o usuário confirmou.
func (p *Plan) Execute(ctx context.Context, g *Guard, j *Journal, expectedMoves, expectedTrash int) (ExecResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var res ExecResult
	folder, err := g.ValidateWorkFolder(p.Folder)
	if err != nil {
		return res, err
	}
	p.recomputeLocked()
	if p.Counts.Unresolved > 0 {
		return res, fmt.Errorf("há %d item(ns) com conflito ou destino inválido sem resolução", p.Counts.Unresolved)
	}
	if p.Counts.Moves != expectedMoves || p.Counts.Trash != expectedTrash {
		return res, errors.New("a prévia mudou desde a confirmação; revise e confirme novamente")
	}
	if p.Counts.Moves+p.Counts.Trash == 0 {
		return res, errors.New("nenhum item selecionado")
	}
	desc := fmt.Sprintf("Organização: %d movimentação(ões), %d duplicado(s) à Lixeira", p.Counts.Moves, p.Counts.Trash)
	w, err := j.Begin(OpHeader{Type: "organize", Folder: folder, Description: desc})
	if err != nil {
		return res, fmt.Errorf("não foi possível criar o registro da operação (necessário para desfazer): %v", err)
	}
	defer w.Close()
	res.OpID = w.ID
	movedTo := map[string]string{}
	preserve := func(it *PlanItem, to, reason string) {
		res.Preserved++
		res.Items = append(res.Items, ExecOutcome{Action: it.Action, From: it.Source, To: to, Status: "preserved", Reason: reason})
	}
	for i := range p.Items {
		it := &p.Items[i]
		if !it.Selected || it.Action != "move" || it.DestPath == "" {
			continue
		}
		if ctx.Err() != nil {
			preserve(it, it.DestPath, "Operação interrompida.")
			continue
		}
		if r := checkUnchanged(it.Source, it.Size, it.ModTime, it.fid); r != "" {
			preserve(it, it.DestPath, r)
			continue
		}
		if !IsWithin(folder, it.Source, false) || !samePath(filepath.Dir(it.Source), folder) {
			preserve(it, it.DestPath, "A origem não está na pasta de trabalho.")
			continue
		}
		if err := EnsureInside(folder, it.DestPath); err != nil {
			preserve(it, it.DestPath, err.Error())
			continue
		}
		// cria as subpastas necessárias, registrando as novas
		rel, _ := filepath.Rel(folder, filepath.Dir(it.DestPath))
		cur := folder
		mkErr := ""
		if rel != "." {
			for _, part := range strings.Split(rel, `\`) {
				cur = filepath.Join(cur, part)
				if fi, err := os.Lstat(cur); err == nil {
					if isLinkLike(fi) || !fi.IsDir() {
						mkErr = fmt.Sprintf("\"%s\" existe e não é uma pasta comum.", cur)
						break
					}
					continue
				}
				if err := os.Mkdir(cur, 0o755); err != nil {
					mkErr = "Não foi possível criar a pasta: " + err.Error()
					break
				}
				_ = w.Append(OpEntry{Kind: "mkdir", To: cur})
			}
		}
		if mkErr != "" {
			preserve(it, it.DestPath, mkErr)
			continue
		}
		if exists(it.DestPath) {
			preserve(it, it.DestPath, "O destino passou a existir depois da prévia; nada foi substituído.")
			continue
		}
		if err := moveNoReplace(it.Source, it.DestPath); err != nil {
			preserve(it, it.DestPath, "O Windows não permitiu mover: "+err.Error())
			continue
		}
		if err := w.Append(OpEntry{Kind: "move", From: it.Source, To: it.DestPath, Size: it.Size, ModTime: it.ModTime}); err != nil {
			// sem registro não há como desfazer: devolve o arquivo
			_ = moveNoReplace(it.DestPath, it.Source)
			preserve(it, it.DestPath, "Falha ao registrar a operação; o arquivo foi devolvido: "+err.Error())
			continue
		}
		movedTo[strings.ToLower(it.Source)] = it.DestPath
		res.Moved++
		res.MovedBytes += it.Size
		res.Items = append(res.Items, ExecOutcome{Action: "move", From: it.Source, To: it.DestPath, Status: "done"})
	}
	// Duplicados: confere cada um e manda todos juntos para a Lixeira.
	vols := newRecycleVols()
	type readyTrash struct {
		it   *PlanItem
		keep string
	}
	var ready []readyTrash
	var paths []string
	for i := range p.Items {
		it := &p.Items[i]
		if !it.Selected || it.Action != "trash" {
			continue
		}
		if ctx.Err() != nil {
			preserve(it, "", "Operação interrompida.")
			continue
		}
		if r := checkUnchanged(it.Source, it.Size, it.ModTime, it.fid); r != "" {
			preserve(it, "", r)
			continue
		}
		if !samePath(filepath.Dir(it.Source), folder) {
			preserve(it, "", "A origem não está na pasta de trabalho.")
			continue
		}
		keep := it.KeepPath
		if m, ok := movedTo[strings.ToLower(keep)]; ok {
			keep = m
		}
		kfi, err := os.Lstat(keep)
		if err != nil || kfi.Size() != it.Size || !kfi.Mode().IsRegular() {
			preserve(it, "", "A cópia que seria preservada não foi encontrada intacta; o duplicado foi mantido.")
			continue
		}
		if h, err := HashFile(ctx, it.Source, nil); err != nil || h != it.Hash {
			preserve(it, "", "O conteúdo do arquivo mudou desde a verificação de duplicados.")
			continue
		}
		if h, err := HashFile(ctx, keep, nil); err != nil || h != it.Hash {
			preserve(it, "", "A cópia preservada não tem mais o mesmo conteúdo; o duplicado foi mantido.")
			continue
		}
		if ok, reason := vols.check(it.Source, it.Size); !ok {
			preserve(it, "", reason)
			continue
		}
		ready = append(ready, readyTrash{it, keep})
		paths = append(paths, it.Source)
	}
	for i, err := range recycleBatch(paths) {
		it, keep := ready[i].it, ready[i].keep
		if err != nil {
			preserve(it, "", err.Error())
			continue
		}
		_ = w.Append(OpEntry{Kind: "trash", From: it.Source, Kept: keep, Size: it.Size, ModTime: it.ModTime})
		res.Trashed++
		res.TrashedBytes += it.Size
		res.Items = append(res.Items, ExecOutcome{Action: "trash", From: it.Source, To: keep, Status: "done"})
	}
	return res, nil
}
