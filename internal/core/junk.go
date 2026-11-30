package core

// Arquivos inúteis: procura, nas pastas de dados dos programas, arquivos que
// eles deixam para trás e recriam sozinhos quando precisam: diários antigos de
// banco de dados (LOG.old), logs antigos (.log.old), temporários esquecidos
// (.tmp com mais de uma semana) e relatórios de falha (.dmp).
//
// A busca só lê. As pastas do usuário (AppData) podem ser limpas; Arquivos de
// Programas e ProgramData aparecem só para conferência, porque mexer nelas
// exige administrador e o Raio-X não usa administrador.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Tipos de arquivo inútil (campo Kind).
const (
	JunkLevelDB = "leveldb" // LOG.old
	JunkOldLog  = "oldlog"  // *.log.old, *.jsonl.old, *.txt.old
	JunkTemp    = "tmp"     // *.tmp antigo
	JunkDump    = "dmp"     // *.dmp
)

// Situação de cada arquivo (campo State).
const (
	JunkOK        = "ok"        // pode ir para a Lixeira
	JunkInUse     = "inuse"     // aberto por um programa
	JunkProtected = "protected" // pasta protegida (Arquivos de Programas, ProgramData)
	JunkDenied    = "denied"    // o Windows não deixa o seu usuário apagar
)

// junkTempAge é a idade mínima de um .tmp para ser considerado esquecido.
const junkTempAge = 7 * 24 * time.Hour

var junkKindLabel = map[string]string{
	JunkLevelDB: "Diário antigo (LOG.old)",
	JunkOldLog:  "Log antigo (.old)",
	JunkTemp:    "Temporário antigo (.tmp)",
	JunkDump:    "Relatório de falha (.dmp)",
}

var junkKindReason = map[string]string{
	JunkLevelDB: "Cópia do diário anterior do banco de dados interno do programa (Chrome, Edge, WhatsApp, Teams e outros apps feitos com navegador). O programa cria outro sempre que abre.",
	JunkOldLog:  "Log anterior que o programa guardou ao começar um novo. Serve só para diagnóstico.",
	JunkTemp:    "Arquivo temporário sem alteração há mais de uma semana. Temporários em uso ficam abertos e não entram na limpeza.",
	JunkDump:    "Cópia da memória de um programa que travou. Só serve para enviar ao suporte do programa.",
}

// JunkRoot é uma pasta onde a busca procura.
type JunkRoot struct {
	Path  string `json:"path"`
	Label string `json:"label"`
}

// JunkItem é um arquivo encontrado.
type JunkItem struct {
	ID         string `json:"id"`
	Path       string `json:"path"`
	Where      string `json:"where"`   // rótulo da pasta-raiz (AppData\Local…)
	Program    string `json:"program"` // pasta do programa, para agrupar
	Kind       string `json:"kind"`
	KindLabel  string `json:"kindLabel"`
	Size       int64  `json:"size"`
	LastMod    int64  `json:"lastMod"`
	State      string `json:"state"`
	Reason     string `json:"reason"`
	Selectable bool   `json:"selectable"`
	Sent       bool   `json:"sent"`

	fid FileID
	mod int64
}

// JunkResult é o resultado da busca.
type JunkResult struct {
	ScanID     string         `json:"scanId"`
	Roots      []JunkRoot     `json:"roots"`
	Items      []JunkItem     `json:"items"`
	Dirs       int64          `json:"dirs"`
	Denied     int64          `json:"denied"`
	Bin        RecycleBinInfo `json:"bin"`
	Partial    bool           `json:"partial"`
	DurationMs int64          `json:"durationMs"`
}

// JunkProgress é o andamento da busca.
type JunkProgress struct {
	ScanID  string `json:"scanId"`
	Current string `json:"current"`
	Dirs    int64  `json:"dirs"`
	Found   int64  `json:"found"`
	Bytes   int64  `json:"bytes"`
	Running bool   `json:"running"`
}

// JunkCleanResult resume o envio à Lixeira.
type JunkCleanResult struct {
	OpID      string         `json:"opId"`
	Sent      []TrashOutcome `json:"sent"`
	Preserved []TrashOutcome `json:"preserved"`
	Pending   []TrashOutcome `json:"pending"`
	SentBytes int64          `json:"sentBytes"`
	Bin       RecycleBinInfo `json:"bin"`
}

// JunkScan é uma busca em andamento ou concluída.
type JunkScan struct {
	ID    string
	guard *Guard
	roots []JunkRoot
	now   time.Time

	cancel  context.CancelFunc
	done    chan struct{}
	started time.Time

	current            atomic.Value
	dirs, found, bytes atomic.Int64
	denied             atomic.Int64
	running, cancelled atomic.Bool
	mu                 sync.Mutex
	items              []*JunkItem
	byID               map[string]*JunkItem
	result             JunkResult
}

// DefaultJunkRoots são as pastas de dados dos programas: as do usuário e as
// do sistema (estas só para conferência).
func DefaultJunkRoots() []JunkRoot {
	var out []JunkRoot
	add := func(id *windows.KNOWNFOLDERID, label string) {
		if p, err := windows.KnownFolderPath(id, 0); err == nil && p != "" {
			out = append(out, JunkRoot{Path: filepath.Clean(p), Label: label})
		}
	}
	add(windows.FOLDERID_LocalAppData, `AppData\Local`)
	add(windows.FOLDERID_RoamingAppData, `AppData\Roaming`)
	add(windows.FOLDERID_LocalAppDataLow, `AppData\LocalLow`)
	add(windows.FOLDERID_ProgramData, "ProgramData")
	add(windows.FOLDERID_ProgramFiles, "Arquivos de Programas")
	add(windows.FOLDERID_ProgramFilesX86, "Arquivos de Programas (x86)")
	return out
}

// NewJunkScan prepara a busca nas pastas indicadas.
func NewJunkScan(g *Guard, roots []JunkRoot) *JunkScan {
	js := &JunkScan{ID: newID(), guard: g, roots: roots, done: make(chan struct{}), byID: map[string]*JunkItem{}}
	js.current.Store("")
	return js
}

// Start inicia a busca em segundo plano.
func (js *JunkScan) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	js.cancel = cancel
	js.started = time.Now()
	if js.now.IsZero() {
		js.now = js.started
	}
	js.running.Store(true)
	go func() {
		defer close(js.done)
		defer cancel()
		js.run(ctx)
		js.running.Store(false)
	}()
}

// Cancel interrompe a busca.
func (js *JunkScan) Cancel() {
	if js.cancel != nil {
		js.cancelled.Store(true)
		js.cancel()
	}
}

// Wait aguarda o término.
func (js *JunkScan) Wait() { <-js.done }

// Progress devolve o andamento.
func (js *JunkScan) Progress() JunkProgress {
	cur, _ := js.current.Load().(string)
	return JunkProgress{ScanID: js.ID, Current: cur, Dirs: js.dirs.Load(), Found: js.found.Load(), Bytes: js.bytes.Load(), Running: js.running.Load()}
}

// Result devolve o resultado com a situação atual de cada item.
func (js *JunkScan) Result() JunkResult {
	js.mu.Lock()
	defer js.mu.Unlock()
	r := js.result
	r.Items = make([]JunkItem, 0, len(js.items))
	for _, it := range js.items {
		r.Items = append(r.Items, *it)
	}
	return r
}

func (js *JunkScan) run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, root := range js.roots {
		wg.Add(1)
		go func(root JunkRoot) {
			defer wg.Done()
			js.walk(ctx, root)
		}(root)
	}
	wg.Wait()
	js.mu.Lock()
	sort.SliceStable(js.items, func(a, b int) bool { return js.items[a].Size > js.items[b].Size })
	js.result = JunkResult{ScanID: js.ID, Roots: js.roots, Dirs: js.dirs.Load(), Denied: js.denied.Load(),
		Partial: ctx.Err() != nil, DurationMs: time.Since(js.started).Milliseconds()}
	vol := `C:\`
	if len(js.roots) > 0 {
		vol = js.roots[0].Path
	}
	js.mu.Unlock()
	bin := RecycleBinStatus(vol)
	js.mu.Lock()
	js.result.Bin = bin
	js.mu.Unlock()
}

// walk percorre uma pasta-raiz sem seguir links nem junctions.
func (js *JunkScan) walk(ctx context.Context, root JunkRoot) {
	_ = filepath.WalkDir(root.Path, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return filepath.SkipAll
		}
		if err != nil {
			if d == nil || d.IsDir() {
				js.denied.Add(1)
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return nil // link, junction ou ponto de montagem: não segue
		}
		if d.IsDir() {
			if p != root.Path && isNested(root.Path, p, js.roots) {
				return filepath.SkipDir // outra raiz da lista (ex.: LocalLow dentro de AppData)
			}
			js.dirs.Add(1)
			js.current.Store(p)
			return nil
		}
		kind := junkKind(d.Name())
		if kind == "" {
			return nil
		}
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		if kind == JunkTemp && js.now.Sub(fi.ModTime()) < junkTempAge {
			return nil
		}
		it := &JunkItem{ID: newID(), Path: p, Where: root.Label, Program: junkProgram(root.Path, p), Kind: kind, KindLabel: junkKindLabel[kind],
			Size: fi.Size(), LastMod: fi.ModTime().UnixMilli(), mod: fi.ModTime().UnixNano()}
		it.fid, _ = fileIdentity(p)
		js.classify(it)
		js.found.Add(1)
		js.bytes.Add(it.Size)
		js.mu.Lock()
		js.items = append(js.items, it)
		js.byID[it.ID] = it
		js.mu.Unlock()
		return nil
	})
}

// isNested indica que dir é outra raiz da lista, mais funda que root.
func isNested(root, dir string, roots []JunkRoot) bool {
	for _, r := range roots {
		if !samePath(r.Path, root) && samePath(r.Path, dir) && IsWithin(root, r.Path, false) {
			return true
		}
	}
	return false
}

// classify decide se o arquivo pode ir para a Lixeira e explica por quê.
func (js *JunkScan) classify(it *JunkItem) {
	it.Selectable, it.State, it.Reason = false, JunkOK, junkKindReason[it.Kind]
	if js.guard != nil {
		if err := js.guard.checkForbidden(it.Path); err != nil {
			it.State = JunkProtected
			it.Reason = "Fica numa pasta protegida do sistema (Arquivos de Programas ou ProgramData). Apagar ali exige administrador, e o Raio-X não usa administrador. O próprio programa costuma substituir este arquivo."
			return
		}
	}
	switch fileBusy(it.Path) {
	case JunkInUse:
		it.State = JunkInUse
		it.Reason = "Está aberto por um programa agora. Feche o programa e busque de novo."
		return
	case JunkDenied:
		it.State = JunkDenied
		it.Reason = "O Windows não deixa o seu usuário apagar este arquivo."
		return
	}
	it.Selectable = true
}

// accessDelete é o direito DELETE do Windows.
const accessDelete = 0x00010000

// fileBusy tenta abrir o arquivo para exclusão sem compartilhar: falha se
// outro programa estiver com ele aberto. Não altera nada.
func fileBusy(path string) string {
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return JunkDenied
	}
	h, err := windows.CreateFile(p, accessDelete|fileReadAttributes, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return JunkInUse
		}
		return JunkDenied
	}
	windows.CloseHandle(h)
	return ""
}

var (
	reJunkOldLog = regexp.MustCompile(`(?i)\.(log|jsonl|txt)\.old$`)
	reJunkTemp   = regexp.MustCompile(`(?i)\.tmp$`)
	reJunkDump   = regexp.MustCompile(`(?i)\.dmp$`)
)

// junkKind classifica o arquivo pelo nome; "" quando não é lixo conhecido.
func junkKind(name string) string {
	switch {
	case strings.EqualFold(name, "LOG.old"):
		return JunkLevelDB
	case reJunkOldLog.MatchString(name):
		return JunkOldLog
	case reJunkDump.MatchString(name):
		return JunkDump
	case reJunkTemp.MatchString(name):
		return JunkTemp
	}
	return ""
}

var reJunkPkgHash = regexp.MustCompile(`_[a-z0-9]{13}$`)
var reJunkPublisher = regexp.MustCompile(`^[0-9A-F]{8}\.`)

// junkProgram deduz o programa dono do arquivo pela pasta onde ele está.
func junkProgram(root, path string) string {
	rel, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil || rel == "." {
		return filepath.Base(root)
	}
	parts := strings.Split(rel, `\`)
	if strings.EqualFold(parts[0], "Packages") && len(parts) > 1 {
		name := reJunkPkgHash.ReplaceAllString(parts[1], "")
		return reJunkPublisher.ReplaceAllString(name, "")
	}
	if strings.EqualFold(parts[0], "Temp") {
		return "Pasta Temp"
	}
	if len(parts) > 1 {
		return parts[0] + `\` + parts[1]
	}
	return parts[0]
}

// ---------- limpeza ----------

// Clean envia à Lixeira os arquivos escolhidos. Cada um é conferido de novo
// logo antes do envio; o que mudou ou passou a estar em uso é preservado.
func (js *JunkScan) Clean(ids []string, j *Journal) (JunkCleanResult, error) {
	var res JunkCleanResult
	if js.running.Load() {
		return res, errors.New("a busca ainda está em andamento")
	}
	js.mu.Lock()
	var items []*JunkItem
	for _, id := range ids {
		if it, ok := js.byID[id]; ok && !it.Sent {
			items = append(items, it)
		}
	}
	js.mu.Unlock()
	if len(items) == 0 {
		return res, errors.New("nenhum arquivo selecionado")
	}
	sort.SliceStable(items, func(a, b int) bool { return items[a].Size < items[b].Size })
	w, err := j.Begin(OpHeader{Type: "cleanup", Folder: filepath.Dir(items[0].Path), Description: fmt.Sprintf("Arquivos inúteis: %d arquivo(s)", len(items))})
	if err != nil {
		return res, fmt.Errorf("não foi possível criar o registro da operação: %v", err)
	}
	defer w.Close()
	res.OpID = w.ID

	// Confere cada arquivo e a Lixeira de cada unidade.
	type volInfo struct {
		ok     bool
		reason string
		bin    RecycleBinInfo
		extra  int64
	}
	vols := map[string]*volInfo{}
	var ready []*JunkItem
	for _, it := range items {
		keep := func(reason string) {
			res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Size: it.Size, Reason: reason})
		}
		if !it.Selectable {
			keep(it.Reason)
			continue
		}
		if reason := js.revalidate(it); reason != "" {
			keep(reason)
			continue
		}
		vk := strings.ToUpper(filepath.VolumeName(it.Path))
		v := vols[vk]
		if v == nil {
			v = &volInfo{}
			v.ok, v.reason = RecycleCheck(it.Path, 0)
			v.bin = RecycleBinStatus(it.Path)
			vols[vk] = v
		}
		if !v.ok {
			keep(v.reason)
			continue
		}
		if v.bin.Max > 0 && float64(v.bin.Used+v.extra+it.Size) > float64(v.bin.Max)*binMargin {
			res.Pending = append(res.Pending, TrashOutcome{Path: it.Path, Size: it.Size, Reason: fmt.Sprintf("Não cabe na Lixeira agora (%s ocupados de %s). Esvazie a Lixeira e repita a limpeza.", FormatBytes(v.bin.Used), FormatBytes(v.bin.Max))})
			continue
		}
		v.extra += it.Size
		ready = append(ready, it)
	}

	// Envia em lotes (bem mais rápido que um por um); o que ficar para trás
	// é tentado sozinho, para dar o motivo certo.
	const batch = 200
	for i := 0; i < len(ready); i += batch {
		end := min(i+batch, len(ready))
		// Confere logo antes do envio: o que sumiu sozinho (o próprio programa
		// apagou) não pode depois ser contado como "enviado à Lixeira".
		var group []*JunkItem
		var paths []string
		for _, it := range ready[i:end] {
			if _, err := os.Lstat(it.Path); errors.Is(err, fs.ErrNotExist) {
				res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Size: it.Size, Reason: "O arquivo sumiu antes do envio (o próprio programa o apagou); não passou pela Lixeira."})
				js.mu.Lock()
				it.Selectable, it.Reason = false, "O arquivo não existe mais."
				js.mu.Unlock()
				continue
			}
			group = append(group, it)
			paths = append(paths, it.Path)
		}
		_ = shellRecycleMany(paths)
		for _, it := range group {
			if _, err := os.Lstat(it.Path); err == nil {
				if err := shellRecycle(it.Path); err != nil {
					res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Size: it.Size, Reason: err.Error()})
					continue
				}
			}
			_ = w.Append(OpEntry{Kind: "trash", From: it.Path, Size: it.Size, Note: it.KindLabel})
			res.Sent = append(res.Sent, TrashOutcome{Path: it.Path, Size: it.Size})
			res.SentBytes += it.Size
			js.mu.Lock()
			it.Sent, it.Selectable = true, false
			it.Reason = "Enviado à Lixeira."
			js.mu.Unlock()
		}
	}
	vol := `C:\`
	if len(items) > 0 {
		vol = items[0].Path
	}
	res.Bin = RecycleBinStatus(vol)
	js.mu.Lock()
	js.result.Bin = res.Bin
	js.mu.Unlock()
	return res, nil
}

// revalidate confere que o arquivo é o mesmo da busca e que ainda pode ir
// para a Lixeira. Devolve o motivo para preservar, ou "".
func (js *JunkScan) revalidate(it *JunkItem) string {
	if js.guard != nil {
		if err := js.guard.checkForbidden(it.Path); err != nil {
			return err.Error()
		}
	}
	fi, err := os.Lstat(it.Path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "O arquivo não existe mais (o próprio programa já o apagou)."
		}
		return "Não foi possível verificar o arquivo: " + err.Error()
	}
	if isLinkLike(fi) || !fi.Mode().IsRegular() {
		return "O arquivo foi trocado por um link ou por uma pasta depois da busca."
	}
	if fid, err := fileIdentity(it.Path); err != nil || (!it.fid.IsZero() && fid != it.fid) {
		return "O arquivo foi substituído por outro depois da busca."
	}
	if fi.ModTime().UnixNano() != it.mod || fi.Size() != it.Size {
		return "O arquivo mudou depois da busca (o programa voltou a usá-lo). Busque de novo."
	}
	switch fileBusy(it.Path) {
	case JunkInUse:
		return "O arquivo passou a estar aberto por um programa."
	case JunkDenied:
		return "O Windows não deixa o seu usuário apagar este arquivo."
	}
	return ""
}

// shellRecycleMany envia vários arquivos à Lixeira numa só chamada do Shell.
// Quem chama confere, arquivo por arquivo, o que saiu do lugar.
func shellRecycleMany(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil {
		defer windows.CoUninitialize()
	}
	var from []uint16
	for _, p := range paths {
		u, err := windows.UTF16FromString(p) // já termina em NUL
		if err != nil {
			return err
		}
		from = append(from, u...)
	}
	from = append(from, 0) // lista terminada por dois NULs
	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI | fofNoConnectedElement | fofWantNukeWarning,
	}
	r, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if op.fAnyOperationsAborted != 0 {
		return errors.New("operação cancelada no aviso do Windows")
	}
	if r != 0 {
		return fmt.Errorf("o Windows recusou o envio à Lixeira (código 0x%X)", r)
	}
	return nil
}
