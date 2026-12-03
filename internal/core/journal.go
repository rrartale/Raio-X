package core

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Journal registra cada operação concluída em arquivos JSON Lines (um por
// operação), gravados e sincronizados após cada passo. Assim o "Desfazer"
// funciona mesmo depois de fechar e reabrir o aplicativo.
type Journal struct {
	dir    string
	mu     sync.Mutex
	onFail func(opID string, err error)
}

// OpHeader descreve uma operação.
type OpHeader struct {
	ID          string `json:"id"`
	Type        string `json:"type"` // organize | cleanup
	Folder      string `json:"folder"`
	Created     int64  `json:"created"`
	Description string `json:"description"`
}

// OpEntry é um passo concluído.
type OpEntry struct {
	Seq     int    `json:"seq"`
	Kind    string `json:"kind"` // move | trash | mkdir | undo
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	Kept    string `json:"kept,omitempty"`
	Size    int64  `json:"size,omitempty"`
	ModTime int64  `json:"modTime,omitempty"`
	Ref     int    `json:"ref,omitempty"`
	Result  string `json:"result,omitempty"`
	Note    string `json:"note,omitempty"`
	At      int64  `json:"at"`
}

type journalLine struct {
	Header *OpHeader `json:"header,omitempty"`
	Entry  *OpEntry  `json:"entry,omitempty"`
}

// NewJournal abre (ou cria) a pasta de registros.
func NewJournal(dir string) (*Journal, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Journal{dir: dir}, nil
}

// Dir devolve a pasta dos registros.
func (j *Journal) Dir() string { return j.dir }

// OnWriteError define quem é avisado quando um passo já feito não pôde ser
// gravado (disco cheio, pasta bloqueada). Quem faz a ação segue em frente:
// o item já foi para a Lixeira ou mudou de lugar; só o "Desfazer" pelo
// aplicativo fica sem ele. O aviso sai uma vez por operação.
func (j *Journal) OnWriteError(fn func(opID string, err error)) {
	j.mu.Lock()
	j.onFail = fn
	j.mu.Unlock()
}

// OpWriter grava os passos de uma operação em andamento.
type OpWriter struct {
	j      *Journal
	ID     string
	f      *os.File
	seq    int
	failed bool
}

// Begin inicia o registro de uma operação.
func (j *Journal) Begin(h OpHeader) (*OpWriter, error) {
	if h.ID == "" {
		h.ID = time.Now().Format("20060102-150405") + "-" + newID()[:6]
	}
	h.Created = time.Now().UnixMilli()
	f, err := os.OpenFile(filepath.Join(j.dir, h.ID+".jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	w := &OpWriter{j: j, ID: h.ID, f: f}
	if err := w.write(journalLine{Header: &h}); err != nil {
		f.Close()
		return nil, err
	}
	return w, nil
}

func (w *OpWriter) write(l journalLine) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if _, err := w.f.Write(b); err != nil {
		return err
	}
	return w.f.Sync()
}

// Append registra um passo concluído.
func (w *OpWriter) Append(e OpEntry) error {
	w.seq++
	e.Seq = w.seq
	e.At = time.Now().UnixMilli()
	err := w.write(journalLine{Entry: &e})
	if err != nil && !w.failed {
		w.failed = true
		w.j.mu.Lock()
		fn := w.j.onFail
		w.j.mu.Unlock()
		if fn != nil {
			fn(w.ID, err)
		}
	}
	return err
}

// Close encerra o registro.
func (w *OpWriter) Close() error { return w.f.Close() }

// Load lê uma operação.
func (j *Journal) Load(id string) (OpHeader, []OpEntry, error) {
	if strings.ContainsAny(id, `\/:.`) || id == "" {
		return OpHeader{}, nil, errors.New("identificador de operação inválido")
	}
	f, err := os.Open(filepath.Join(j.dir, id+".jsonl"))
	if err != nil {
		return OpHeader{}, nil, err
	}
	defer f.Close()
	var h OpHeader
	var entries []OpEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var l journalLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			continue // linha truncada por queda de energia: ignorada
		}
		if l.Header != nil {
			h = *l.Header
		}
		if l.Entry != nil {
			entries = append(entries, *l.Entry)
		}
	}
	if h.ID == "" {
		return h, nil, errors.New("registro sem cabeçalho")
	}
	return h, entries, nil
}

// reopen abre uma operação existente para acrescentar passos (desfazer).
func (j *Journal) reopen(id string, entries []OpEntry) (*OpWriter, error) {
	f, err := os.OpenFile(filepath.Join(j.dir, id+".jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	max := 0
	for _, e := range entries {
		if e.Seq > max {
			max = e.Seq
		}
	}
	return &OpWriter{j: j, ID: id, f: f, seq: max}, nil
}

// TrashedItem é um item enviado à Lixeira, com instruções de restauração.
type TrashedItem struct {
	Path string `json:"path"`
	Kept string `json:"kept"`
	Size int64  `json:"size"`
	At   int64  `json:"at"`
}

// MoveRecord é uma movimentação registrada.
type MoveRecord struct {
	Seq    int    `json:"seq"`
	From   string `json:"from"`
	To     string `json:"to"`
	Size   int64  `json:"size"`
	Undone bool   `json:"undone"`
	Note   string `json:"note"`
}

// RegRecord é uma chave do registro apagada (com cópia .reg).
type RegRecord struct {
	Seq    int    `json:"seq"`
	Key    string `json:"key"`
	Backup string `json:"backup"`
	Undone bool   `json:"undone"`
	Note   string `json:"note"`
}

// OpSummary resume uma operação para o histórico.
type OpSummary struct {
	OpHeader
	Moves        []MoveRecord  `json:"moves"`
	Trashed      []TrashedItem `json:"trashed"`
	RegKeys      []RegRecord   `json:"regKeys"`
	MovesPending int           `json:"movesPending"`
	MovesUndone  int           `json:"movesUndone"`
	RegPending   int           `json:"regPending"`
	TrashedBytes int64         `json:"trashedBytes"`
	Tasks        []RegRecord   `json:"tasks"` // tarefas agendadas apagadas (cópia .xml)
	TaskPending  int           `json:"taskPending"`
}

func summarize(h OpHeader, entries []OpEntry) OpSummary {
	s := OpSummary{OpHeader: h}
	undone := map[int]string{}
	for _, e := range entries {
		if e.Kind == "undo" {
			undone[e.Ref] = e.Note
		}
	}
	for _, e := range entries {
		switch e.Kind {
		case "move":
			note, ok := undone[e.Seq]
			s.Moves = append(s.Moves, MoveRecord{Seq: e.Seq, From: e.From, To: e.To, Size: e.Size, Undone: ok, Note: note})
			if ok {
				s.MovesUndone++
			} else {
				s.MovesPending++
			}
		case "trash":
			s.Trashed = append(s.Trashed, TrashedItem{Path: e.From, Kept: e.Kept, Size: e.Size, At: e.At})
			s.TrashedBytes += e.Size
		case "regdelete":
			note, ok := undone[e.Seq]
			key := e.From
			if e.Kept != "" {
				key += ` › ` + e.Kept // valor dentro da chave (inicialização)
			}
			s.RegKeys = append(s.RegKeys, RegRecord{Seq: e.Seq, Key: key, Backup: e.To, Undone: ok, Note: note})
			if !ok {
				s.RegPending++
			}
		case "taskdelete":
			note, ok := undone[e.Seq]
			s.Tasks = append(s.Tasks, RegRecord{Seq: e.Seq, Key: e.From + e.Kept, Backup: e.To, Undone: ok, Note: note})
			if !ok {
				s.TaskPending++
			}
		}
	}
	return s
}

// List devolve as operações, da mais recente para a mais antiga.
func (j *Journal) List() []OpSummary {
	matches, _ := filepath.Glob(filepath.Join(j.dir, "*.jsonl"))
	var out []OpSummary
	for _, m := range matches {
		id := strings.TrimSuffix(filepath.Base(m), ".jsonl")
		h, entries, err := j.Load(id)
		if err != nil {
			continue
		}
		s := summarize(h, entries)
		if len(s.Moves) == 0 && len(s.Trashed) == 0 && len(s.RegKeys) == 0 && len(s.Tasks) == 0 {
			continue
		}
		out = append(out, s)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Created > out[b].Created })
	return out
}

// UndoOutcome descreve o resultado de devolver um arquivo.
type UndoOutcome struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Status string `json:"status"` // restored | conflict | skipped
	Note   string `json:"note"`
}

// UndoResult resume um desfazer.
type UndoResult struct {
	Restored  int           `json:"restored"`
	Conflicts int           `json:"conflicts"`
	Skipped   int           `json:"skipped"`
	Items     []UndoOutcome `json:"items"`
	Trashed   []TrashedItem `json:"trashed"`
}

// Undo devolve os arquivos movidos aos caminhos originais. Se o caminho
// original estiver ocupado, o arquivo volta com outro nome ao lado dele e os
// dois são preservados.
func (j *Journal) Undo(id string, g *Guard) (UndoResult, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	h, entries, err := j.Load(id)
	if err != nil {
		return UndoResult{}, err
	}
	if h.Type == "leftovers" {
		return j.undoLeftovers(id, h, entries)
	}
	if h.Type == "orphan" {
		return j.undoOrphan(id, h, entries)
	}
	if h.Type == "startup" {
		return j.undoStartup(id, h, entries)
	}
	if h.Type != "organize" {
		return UndoResult{}, errors.New("esta operação não tem movimentações para desfazer; restaure os itens pela Lixeira")
	}
	folder, err := g.ValidateWorkFolder(h.Folder)
	if err != nil {
		return UndoResult{}, fmt.Errorf("não é possível desfazer: %v", err)
	}
	sum := summarize(h, entries)
	res := UndoResult{Trashed: sum.Trashed}
	w, err := j.reopen(id, entries)
	if err != nil {
		return res, err
	}
	defer w.Close()
	undone := map[int]bool{}
	for _, e := range entries {
		if e.Kind == "undo" {
			undone[e.Ref] = true
		}
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Kind != "move" || undone[e.Seq] {
			continue
		}
		out := UndoOutcome{From: e.To, To: e.From}
		skip := func(note string) {
			out.Status, out.Note = "skipped", note
			res.Skipped++
			res.Items = append(res.Items, out)
		}
		if err := EnsureInside(folder, e.To); err != nil {
			skip(err.Error())
			continue
		}
		if err := EnsureInside(folder, e.From); err != nil {
			skip(err.Error())
			continue
		}
		fi, err := os.Lstat(e.To)
		if err != nil {
			skip("O arquivo não está mais no destino (foi movido, renomeado ou apagado depois da organização).")
			continue
		}
		if isLinkLike(fi) || !fi.Mode().IsRegular() || fi.Size() != e.Size || fi.ModTime().UnixMilli() != e.ModTime {
			skip("O arquivo no destino foi alterado depois da organização; ele foi preservado onde está.")
			continue
		}
		target := e.From
		if _, err := os.Lstat(target); err == nil {
			target = uniqueName(e.From, " (restaurado)", nil)
			out.Status = "conflict"
			out.Note = fmt.Sprintf("O caminho original já estava ocupado por outro arquivo. Os dois foram preservados: o arquivo devolvido se chama \"%s\".", filepath.Base(target))
		}
		if err := moveNoReplace(e.To, target); err != nil {
			skip("Não foi possível devolver: " + err.Error())
			continue
		}
		out.To = target
		if out.Status == "conflict" {
			res.Conflicts++
		} else {
			out.Status = "restored"
			res.Restored++
		}
		_ = w.Append(OpEntry{Kind: "undo", Ref: e.Seq, From: e.To, To: target, Note: out.Note})
		res.Items = append(res.Items, out)
	}
	// Remove as pastas criadas pela organização, se ficaram vazias.
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Kind == "mkdir" && IsWithin(folder, e.To, false) {
			_ = os.Remove(e.To) // só remove se estiver vazia
		}
	}
	return res, nil
}

// undoLeftovers reimporta as chaves do registro apagadas; as pastas enviadas
// à Lixeira são restauradas pela própria Lixeira (instruções na interface).
func (j *Journal) undoLeftovers(id string, h OpHeader, entries []OpEntry) (UndoResult, error) {
	sum := summarize(h, entries)
	res := UndoResult{Trashed: sum.Trashed}
	w, err := j.reopen(id, entries)
	if err != nil {
		return res, err
	}
	defer w.Close()
	for _, r := range sum.RegKeys {
		if r.Undone {
			continue
		}
		out := UndoOutcome{From: r.Backup, To: r.Key}
		if err := restoreUserKey(r.Key, r.Backup); err != nil {
			out.Status, out.Note = "skipped", err.Error()
			res.Skipped++
		} else {
			out.Status = "restored"
			res.Restored++
			_ = w.Append(OpEntry{Kind: "undo", Ref: r.Seq, From: r.Backup, To: r.Key, Note: "Chave reimportada da cópia de segurança."})
		}
		res.Items = append(res.Items, out)
	}
	return res, nil
}

// uniqueName gera "nome (restaurado).ext", "nome (restaurado 2).ext"... ou
// "nome (2).ext" quando suffix é vazio, evitando caminhos existentes e os já
// reservados em taken (chaves em minúsculas).
func uniqueName(path, suffix string, taken map[string]bool) string {
	dir := filepath.Dir(path)
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(filepath.Base(path), ext)
	free := func(p string) bool {
		if taken != nil && taken[strings.ToLower(p)] {
			return false
		}
		_, err := os.Lstat(p)
		return errors.Is(err, os.ErrNotExist)
	}
	for i := 1; i < 10000; i++ {
		var name string
		if suffix == "" {
			name = fmt.Sprintf("%s (%d)%s", base, i+1, ext)
		} else if i == 1 {
			name = base + suffix + ext
		} else {
			name = fmt.Sprintf("%s%s%s", base, strings.TrimSuffix(suffix, ")")+fmt.Sprintf(" %d)", i), ext)
		}
		p := filepath.Join(dir, name)
		if free(p) {
			return p
		}
	}
	return filepath.Join(dir, base+" "+newID()+ext)
}
