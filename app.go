package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"raiox/internal/core"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// App é o serviço do Wails v3 com os métodos chamados pela interface
// (frontend/bindings/raiox/app).
type App struct {
	ctx     context.Context
	guard   *core.Guard
	journal *core.Journal
	config  *core.ConfigStore

	mu         sync.Mutex
	scans      map[string]*core.Scan
	activeScan *core.Scan
	growth     map[string]*core.ScanGrowth
	watching   sync.Map // desinstaladores abertos sendo acompanhados
	projScan   *core.ProjectScan
	repoAudit  *core.RepoAudit
	junkScan   *core.JunkScan
	emptyScan  *core.EmptyScan
	emptyStop  context.CancelFunc
	dupScan    *core.DupScan
	dupStop    context.CancelFunc
	plans      map[string]*core.Plan
	dupCancel  context.CancelFunc
	aiCancel   context.CancelFunc
	sizeCancel context.CancelFunc
	appLocs    map[string]string
	appsCache  map[string]core.InstalledApp
	icons      map[string]string
	uninst     *core.UninstallLog
	leftScan   *core.LeftoverScan
	msiAudit   *core.MsiAudit
	dataDir    string
	initErr    string
	sysBusy    bool
	startup    map[string]core.StartupItem
	stIcons    map[string]string
	update     *core.UpdateReady // versão nova baixada e conferida
}

// NewApp cria o aplicativo.
func NewApp() *App {
	return &App{scans: map[string]*core.Scan{}, plans: map[string]*core.Plan{}}
}

// ServiceStartup é chamado pelo Wails v3 ao iniciar o aplicativo.
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.ctx = ctx
	a.guard = core.NewGuard()
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "RaioXDoDisco")
	a.dataDir = dir
	a.guard.ProtectAppData(dir) // histórico, cópias do registro e configurações
	a.uninst = core.NewUninstallLog(filepath.Join(dir, "desinstalacoes.json"))
	a.config = core.NewConfigStore(filepath.Join(dir, "config.json"))
	j, err := core.NewJournal(filepath.Join(dir, "operacoes"))
	if err != nil {
		a.initErr = "Não foi possível criar a pasta de registros (" + err.Error() + "). Operações de mover e Lixeira ficam bloqueadas."
	}
	a.journal = j
	if j != nil {
		// a ação já foi feita; a interface avisa que ela não ficou no Histórico
		j.OnWriteError(func(_ string, err error) { emit("journal:error", err.Error()) })
	}
	return nil
}

// emit envia um evento para a interface.
func emit(name string, data any) {
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data)
	}
}

// AppInfo informa dados gerais para a interface.
type AppInfo struct {
	Version    string `json:"version"`
	JournalDir string `json:"journalDir"`
	InitError  string `json:"initError"`
}

// GetAppInfo devolve informações gerais.
func (a *App) GetAppInfo() AppInfo {
	info := AppInfo{Version: version, InitError: a.initErr}
	if a.journal != nil {
		info.JournalDir = a.journal.Dir()
	}
	return info
}

// CheckUpdate consulta no GitHub se há uma versão mais nova (só leitura).
func (a *App) CheckUpdate() (core.UpdateInfo, error) {
	return core.CheckUpdate(a.ctx, version)
}

// DownloadUpdate baixa a versão nova para a pasta do Raio-X e confere o
// SHA-256 publicado. Não troca nada: isso é InstallUpdate, depois da
// confirmação.
func (a *App) DownloadUpdate() (core.UpdateReady, error) {
	exe, err := os.Executable()
	if err != nil {
		return core.UpdateReady{}, err
	}
	u, err := core.DownloadUpdate(a.ctx, version, exe)
	if err != nil {
		return u, err
	}
	a.mu.Lock()
	a.update = &u
	a.mu.Unlock()
	return u, nil
}

// InstallUpdate troca o executável pela versão já baixada e conferida,
// abre a versão nova e fecha esta. A versão atual fica guardada ao lado,
// com outro nome.
func (a *App) InstallUpdate() error {
	a.mu.Lock()
	u := a.update
	busy := a.sysBusy || (a.activeScan != nil && !a.activeScan.Done())
	a.mu.Unlock()
	if u == nil {
		return errors.New("baixe a versão nova antes de instalar")
	}
	if busy {
		return errors.New("há uma análise ou limpeza em andamento; espere terminar para trocar de versão")
	}
	if err := core.ApplyUpdate(*u); err != nil {
		return err
	}
	a.mu.Lock()
	a.update = nil
	a.mu.Unlock()
	if err := core.StartAfterExit(u.Exe); err != nil {
		return errors.New("a versão nova foi instalada, mas não abriu sozinha: feche o Raio-X e abra de novo (" + err.Error() + ")")
	}
	go func() {
		time.Sleep(400 * time.Millisecond) // deixa a resposta chegar à tela
		if app := application.Get(); app != nil {
			app.Quit()
		}
	}()
	return nil
}

// AboutInfo reúne tudo o que a tela Sobre mostra.
type AboutInfo struct {
	Version    string          `json:"version"`
	Build      core.BuildInfo  `json:"build"`
	System     core.SystemInfo `json:"system"`
	DataDir    string          `json:"dataDir"`
	JournalDir string          `json:"journalDir"`
	BackupDir  string          `json:"backupDir"`
	SystemDir  string          `json:"systemDir"`
	Operations int             `json:"operations"`
	Text       string          `json:"text"`
}

// GetAboutInfo lê versão, build e dados do computador (somente leitura).
func (a *App) GetAboutInfo() AboutInfo {
	b, s := core.ReadBuildInfo(), core.ReadSystemInfo()
	if gitCommit != "" {
		b.Commit, b.Modified = gitCommit, gitDirty == "true"
		if t, err := time.Parse(time.RFC3339, gitCommitTime); err == nil {
			b.CommitTime = t.UnixMilli()
		}
	}
	info := AboutInfo{Version: version, Build: b, System: s, DataDir: a.dataDir,
		BackupDir: filepath.Join(a.dataDir, "registro"), SystemDir: filepath.Join(a.dataDir, "sistema"),
		Text: core.AboutText(version, b, s)}
	if a.journal != nil {
		info.JournalDir = a.journal.Dir()
		info.Operations = len(a.journal.List())
	}
	return info
}

// OpenURL abre um endereço da web no navegador padrão (só https).
func (a *App) OpenURL(url string) error {
	if !strings.HasPrefix(url, "https://") {
		return errors.New("endereço inválido")
	}
	return core.OpenURI(url)
}

// GetDrives lista as unidades.
func (a *App) GetDrives() ([]core.Drive, error) { return core.ListDrives() }

// PickFolder abre o seletor de pastas do Windows.
func (a *App) PickFolder(title string) (string, error) {
	if title == "" {
		title = "Escolha uma pasta"
	}
	return application.Get().Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).SetTitle(title).PromptForSingleSelection()
}

// CheckWorkFolder informa se a pasta pode receber modificações.
type CheckResult struct {
	Path   string `json:"path"`
	OK     bool   `json:"ok"`
	Reason string `json:"reason"`
}

// CheckWorkFolder valida uma pasta de trabalho.
func (a *App) CheckWorkFolder(path string) CheckResult {
	n, err := a.guard.ValidateWorkFolder(path)
	if err != nil {
		return CheckResult{Path: path, Reason: err.Error()}
	}
	return CheckResult{Path: n, OK: true}
}

// ---------- Análise de espaço ----------

// StartScan inicia a análise (somente leitura) de uma unidade ou pasta.
func (a *App) StartScan(path string) (string, error) {
	n, err := a.guard.ValidateReadFolder(path)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	if a.activeScan != nil && !a.activeScan.Done() {
		a.mu.Unlock()
		return "", errors.New("já existe uma análise em andamento")
	}
	s := core.NewScan(n)
	a.scans = map[string]*core.Scan{s.ID: s} // mantém só a última análise na memória
	a.activeScan = s
	a.mu.Unlock()
	s.Start(context.Background())
	go func() {
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		done := waitChan(s.Wait) // uma vez só: dentro do laço criaria uma espera nova a cada volta
		for {
			select {
			case <-t.C:
				emit("scan:progress", s.Progress())
			case <-done:
				emit("scan:progress", s.Progress())
				if a.dataDir != "" {
					g := s.CompareWithPrevious(filepath.Join(a.dataDir, "analises"))
					a.mu.Lock()
					a.growth = map[string]*core.ScanGrowth{s.ID: g}
					a.mu.Unlock()
				}
				sum := s.Summary()
				emit("scan:done", sum)
				// Depois de avisar a tela: guarda a análise completa para a
				// próxima abertura. Se a gravação falhar, a análise guardada
				// antes continua valendo.
				if a.dataDir != "" && !sum.Cancelled {
					_ = s.SaveLast(filepath.Join(a.dataDir, "analises"))
				}
				return
			}
		}
	}()
	return s.ID, nil
}

// OpenLastScan devolve a última análise completa, para a tela abrir na hora:
// a que ainda está na memória ou, se não houver, a guardada em disco na última
// vez. Nulo quando não há nenhuma ou quando há uma análise em andamento. Não
// lê o disco analisado: os números são os do momento daquela análise.
func (a *App) OpenLastScan() *core.ScanSummary {
	a.mu.Lock()
	cur := a.activeScan
	dir := a.dataDir
	a.mu.Unlock()
	if cur != nil {
		if !cur.Done() {
			return nil
		}
		if sum := cur.Summary(); !sum.Cancelled {
			return &sum
		}
	}
	if dir == "" {
		return nil
	}
	s, err := core.LoadLastScan(filepath.Join(dir, "analises"))
	if err != nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.activeScan != cur { // uma análise nova começou enquanto o arquivo era lido
		return nil
	}
	a.scans = map[string]*core.Scan{s.ID: s}
	a.activeScan = s
	a.growth = nil
	sum := s.Summary()
	return &sum
}

func waitChan(wait func()) <-chan struct{} {
	ch := make(chan struct{})
	go func() { wait(); close(ch) }()
	return ch
}

// CancelScan interrompe a análise em andamento.
func (a *App) CancelScan() {
	a.mu.Lock()
	s := a.activeScan
	a.mu.Unlock()
	if s != nil {
		s.Cancel()
	}
}

func (a *App) scan(id string) (*core.Scan, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.scans[id]
	if !ok {
		return nil, errors.New("análise não encontrada; faça uma nova análise")
	}
	return s, nil
}

// GetScanSummary devolve o resumo da análise.
func (a *App) GetScanSummary(id string) (core.ScanSummary, error) {
	s, err := a.scan(id)
	if err != nil {
		return core.ScanSummary{}, err
	}
	return s.Summary(), nil
}

// GetScanGrowth compara a análise com a anterior da mesma pasta: as pastas
// que mais cresceram e diminuíram. Nulo na primeira análise ou se ela foi
// interrompida.
func (a *App) GetScanGrowth(id string) *core.ScanGrowth {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.growth[id]
}

// GetLevel devolve o conteúdo de uma pasta analisada.
func (a *App) GetLevel(id, path string) (core.Level, error) {
	s, err := a.scan(id)
	if err != nil {
		return core.Level{}, err
	}
	return s.Level(path)
}

// GetTreemap devolve a pasta exibida em forma de árvore, para o mapa visual.
func (a *App) GetTreemap(id, path string) (core.TreeNode, error) {
	s, err := a.scan(id)
	if err != nil {
		return core.TreeNode{}, err
	}
	return s.Treemap(path)
}

// GetTopFiles devolve os maiores arquivos dentro da pasta exibida.
func (a *App) GetTopFiles(id, path string) ([]core.FileEntry, error) {
	s, err := a.scan(id)
	if err != nil {
		return nil, err
	}
	return s.TopFiles(path), nil
}

// ---------- Explorador ----------

// RevealInExplorer abre o Explorador com o item selecionado.
func (a *App) RevealInExplorer(path string) error { return core.RevealInExplorer(path) }

// OpenFolder abre a pasta no Explorador.
func (a *App) OpenFolder(path string) error { return core.OpenFolder(path) }

// OpenRecycleBin abre a Lixeira.
func (a *App) OpenRecycleBin() error { return core.OpenRecycleBin() }

// CopyText copia texto para a área de transferência.
func (a *App) CopyText(text string) error {
	if !application.Get().Clipboard.SetText(text) {
		return errors.New("não foi possível copiar para a área de transferência")
	}
	return nil
}

// ---------- Programas instalados ----------

// ListInstalledApps lista programas (registro) e apps da Microsoft Store.
func (a *App) ListInstalledApps() core.AppsResult {
	res := core.ListInstalledApps(context.Background())
	a.cacheApps(res.Apps)
	return res
}

func (a *App) cacheApps(apps []core.InstalledApp) {
	locs := map[string]string{}
	cache := map[string]core.InstalledApp{}
	for _, it := range apps {
		cache[it.ID] = it
		if it.Location != "" {
			locs[it.ID] = it.Location
		}
	}
	a.mu.Lock()
	a.appLocs = locs
	a.appsCache = cache
	a.mu.Unlock()
}

// freshApps relê a lista de programas (usada antes de buscar e de remover
// sobras, para não confiar em uma lista antiga).
func (a *App) freshApps() ([]core.InstalledApp, error) {
	res := core.ListInstalledApps(context.Background())
	if res.StoreError != "" {
		return nil, errors.New(res.StoreError + " Sem a lista completa, a busca de sobras não é segura.")
	}
	a.cacheApps(res.Apps)
	return res.Apps, nil
}

// ListUninstalled devolve as desinstalações recentes (para buscar sobras).
func (a *App) ListUninstalled() []core.UninstallRecord {
	recs := a.uninst.List()
	a.mu.Lock()
	cache := a.appsCache
	a.mu.Unlock()
	for i := range recs {
		if still, known := recs[i].StillRegistered(); known {
			recs[i].StillInstalled = still
		} else if cache != nil {
			_, recs[i].StillInstalled = cache[recs[i].AppID]
		}
	}
	return recs
}

// ForgetUninstall tira uma desinstalação da lista.
func (a *App) ForgetUninstall(id string) error { return a.uninst.Remove(id) }

// ScanLeftovers procura sobras de uma desinstalação (somente leitura).
func (a *App) ScanLeftovers(recordID string) (core.LeftoverView, error) {
	rec, ok := a.uninst.Get(recordID)
	if !ok {
		return core.LeftoverView{}, errors.New("desinstalação não encontrada")
	}
	apps, err := a.freshApps()
	if err != nil {
		return core.LeftoverView{}, err
	}
	s := core.ScanLeftovers(context.Background(), a.guard, rec, apps)
	a.mu.Lock()
	a.leftScan = s
	a.mu.Unlock()
	return s.Snapshot(), nil
}

// SearchLeftoversFor procura sobras de um programa que já não está na lista
// (removido antes do Raio-X), pelo nome e/ou pela pasta. Somente leitura; a
// busca fica na lista de desinstalações para ser refeita depois.
func (a *App) SearchLeftoversFor(name, folder string) (core.LeftoverView, error) {
	apps, err := a.freshApps()
	if err != nil {
		return core.LeftoverView{}, err
	}
	rec, err := a.guard.ManualRecord(name, folder, apps)
	if err != nil {
		return core.LeftoverView{}, err
	}
	if err := a.uninst.AddRecord(rec); err != nil {
		return core.LeftoverView{}, errors.New("não foi possível guardar a busca: " + err.Error())
	}
	s := core.ScanLeftovers(context.Background(), a.guard, rec, apps)
	a.mu.Lock()
	a.leftScan = s
	a.mu.Unlock()
	return s.Snapshot(), nil
}

// RemoveLeftovers envia as sobras escolhidas à Lixeira e apaga as chaves do
// registro do usuário (com cópia .reg para o desfazer).
func (a *App) RemoveLeftovers(scanID string, ids []string) (core.LeftoverResult, error) {
	if a.journal == nil {
		return core.LeftoverResult{}, errors.New(a.initErr)
	}
	a.mu.Lock()
	s := a.leftScan
	a.mu.Unlock()
	if s == nil || s.ID != scanID {
		return core.LeftoverResult{}, errors.New("a busca de sobras mudou; faça a busca de novo")
	}
	apps, err := a.freshApps()
	if err != nil {
		return core.LeftoverResult{}, err
	}
	return s.Remove(ids, apps, a.journal, filepath.Join(a.dataDir, "registro"))
}

// GetAppIcons devolve os ícones (data URL PNG) dos programas indicados, da
// última lista. Programas sem ícone ficam com "". Somente leitura, com cache.
func (a *App) GetAppIcons(ids []string) map[string]string {
	out := make(map[string]string, len(ids))
	for _, id := range ids {
		a.mu.Lock()
		app, ok := a.appsCache[id]
		icon, cached := a.icons[id]
		a.mu.Unlock()
		if !ok {
			continue
		}
		if !cached {
			icon = core.AppIcon(app)
			a.mu.Lock()
			if a.icons == nil {
				a.icons = map[string]string{}
			}
			a.icons[id] = icon
			a.mu.Unlock()
		}
		out[id] = icon
	}
	return out
}

// PlanOrphanCleanup monta a prévia da limpeza de um programa que só tem o
// registro (pasta e desinstalador apagados). Somente leitura.
func (a *App) PlanOrphanCleanup(id string) (*core.OrphanPlan, error) {
	res := core.ListInstalledApps(context.Background())
	a.cacheApps(res.Apps)
	return core.PlanOrphanCleanup(a.guard, id, res.Apps)
}

// CleanOrphan executa a limpeza confirmada (itemIDs da prévia). Faz cópia
// .reg antes de apagar e pede administrador só se algum item exigir.
func (a *App) CleanOrphan(id string, itemIDs []string) (core.OrphanResult, error) {
	if a.journal == nil {
		return core.OrphanResult{}, errors.New(a.initErr)
	}
	res := core.ListInstalledApps(context.Background())
	out, err := core.ExecuteOrphanCleanup(a.guard, id, itemIDs, res.Apps, a.journal, filepath.Join(a.dataDir, "registro"))
	if err == nil {
		a.cacheApps(core.ListInstalledApps(context.Background()).Apps)
	}
	return out, err
}

// ---------- limpeza do sistema ----------

// ScanSystemCleanup mede as categorias da Limpeza de Disco e os grandes
// consumidores (WSL, Docker, hibernação). Somente leitura.
func (a *App) ScanSystemCleanup() *core.SysScan {
	return core.ScanSystemCleanup(a.ctx)
}

// ExploreSysCategory lista o que ocupa espaço numa categoria da Limpeza de
// Disco, em todas as pastas dela. Somente leitura.
func (a *App) ExploreSysCategory(id string) (*core.SysExplore, error) {
	return core.ExploreSysCategory(a.ctx, id)
}

// sysLock impede duas operações do sistema ao mesmo tempo.
func (a *App) sysLock() (func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sysBusy {
		return nil, errors.New("já há uma limpeza do sistema em andamento")
	}
	a.sysBusy = true
	return func() { a.mu.Lock(); a.sysBusy = false; a.mu.Unlock() }, nil
}

// restoreSpaceFile guarda a última medição dos pontos de restauração.
func (a *App) restoreSpaceFile() string {
	return filepath.Join(a.dataDir, "pontos-de-restauracao.json")
}

// GetRestoreSpace devolve a última medição do espaço dos pontos de
// restauração (nil se nunca mediu). Não pede administrador.
func (a *App) GetRestoreSpace() *core.RestoreSpace {
	return core.LoadRestoreSpace(a.restoreSpaceFile())
}

// MeasureRestoreSpace mede o espaço dos pontos de restauração. O Windows só
// informa isso a administradores, então pede a permissão (só leitura).
func (a *App) MeasureRestoreSpace() (core.RestoreSpace, error) {
	unlock, err := a.sysLock()
	if err != nil {
		return core.RestoreSpace{}, err
	}
	defer unlock()
	return core.MeasureRestoreSpace(filepath.Join(a.dataDir, "sistema"), a.restoreSpaceFile())
}

// RunSystemCleanup entrega as categorias escolhidas à Limpeza de Disco do
// Windows (e ao DISM, se escolhido). Pede administrador só para isso.
func (a *App) RunSystemCleanup(ids []string) (core.SysResult, error) {
	unlock, err := a.sysLock()
	if err != nil {
		return core.SysResult{}, err
	}
	defer unlock()
	return core.RunSystemCleanup(ids, filepath.Join(a.dataDir, "sistema"))
}

// CompactDisks compacta os discos virtuais do WSL/Docker escolhidos.
func (a *App) CompactDisks(ids []string) (core.SysResult, error) {
	unlock, err := a.sysLock()
	if err != nil {
		return core.SysResult{}, err
	}
	defer unlock()
	return core.CompactDisks(a.ctx, ids, filepath.Join(a.dataDir, "sistema"))
}

// DockerPrune roda "docker system prune" (nunca apaga volumes).
func (a *App) DockerPrune(all bool) (string, error) {
	unlock, err := a.sysLock()
	if err != nil {
		return "", err
	}
	defer unlock()
	return core.DockerPrune(a.ctx, all)
}

// SetHibernation liga, reduz ou desliga a hibernação (off | reduced | full).
func (a *App) SetHibernation(mode string) error {
	unlock, err := a.sysLock()
	if err != nil {
		return err
	}
	defer unlock()
	return core.SetHibernation(mode)
}

// MeasureAppSizes mede as pastas de instalação dos programas indicados (da
// última lista). Somente leitura; pode ser cancelada.
func (a *App) MeasureAppSizes(ids []string) []core.AppSize {
	a.mu.Lock()
	items := map[string]string{}
	for _, id := range ids {
		if p, ok := a.appLocs[id]; ok {
			items[id] = p
		}
	}
	if a.sizeCancel != nil {
		a.sizeCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.sizeCancel = cancel
	a.mu.Unlock()
	defer cancel()
	return core.MeasureAppFolders(ctx, a.guard, items)
}

// CancelAppSizes interrompe a medição.
func (a *App) CancelAppSizes() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sizeCancel != nil {
		a.sizeCancel()
	}
}

// UninstallApp abre o desinstalador oficial do programa (ou as Configurações
// do Windows, para apps da Store). Devolve "uninstaller" ou "settings".
func (a *App) UninstallApp(id string) (string, error) {
	a.mu.Lock()
	app, ok := a.appsCache[id]
	a.mu.Unlock()
	if !ok {
		return "", errors.New("o programa não está na lista atual; atualize a lista")
	}
	// guarda o que se sabe do programa antes que o desinstalador o apague
	before := a.uninst.List()
	_, hadRec := a.uninst.ByApp(id)
	rec, err := a.uninst.Add(app)
	if err != nil {
		return "", errors.New("não foi possível registrar a desinstalação: " + err.Error())
	}
	how, u, err := core.UninstallApp(id)
	switch {
	case errors.Is(err, core.ErrNotRegistered):
		// já saiu do registro (desinstalado antes ou por fora): procura as
		// sobras agora, sem perder um registro anterior do mesmo programa
		if hadRec {
			_ = a.uninst.Reset(before)
			rec, _ = a.uninst.ByApp(id)
		}
		go a.autoLeftovers(rec)
		return "gone", nil
	case err != nil:
		_ = a.uninst.Reset(before)
		return how, err
	}
	if how == "uninstaller" {
		a.watchUninstall(rec, u)
	}
	return how, nil
}

// UninstalledEvent avisa a interface que um programa foi desinstalado, já com
// a busca de sobras feita (ou o motivo de ela não ter sido feita).
type UninstalledEvent struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	RecordID string             `json:"recordId"`
	View     *core.LeftoverView `json:"view"`
	Error    string             `json:"error"`
}

// watchUninstall acompanha o desinstalador aberto. Quando o programa sai do
// registro e o desinstalador fecha, procura as sobras na hora e avisa a
// interface ("apps:uninstalled").
func (a *App) watchUninstall(rec core.UninstallRecord, u *core.Uninstaller) {
	if _, busy := a.watching.LoadOrStore(rec.AppID, true); busy {
		u.Close()
		return
	}
	go func() {
		defer a.watching.Delete(rec.AppID)
		defer u.Close()
		deadline := time.Now().Add(time.Hour)
		for time.Now().Before(deadline) {
			time.Sleep(2 * time.Second)
			if still, known := rec.StillRegistered(); !known || still {
				continue
			}
			// o registro sai antes dos arquivos: espera o desinstalador
			// fechar (até 10 minutos) para não procurar com ele trabalhando
			for i := 0; i < 300 && u.Running(); i++ {
				time.Sleep(2 * time.Second)
			}
			time.Sleep(2 * time.Second)
			a.autoLeftovers(rec)
			return
		}
	}()
}

// autoLeftovers procura as sobras logo depois da desinstalação (somente
// leitura) e entrega o resultado à interface.
func (a *App) autoLeftovers(rec core.UninstallRecord) {
	ev := UninstalledEvent{ID: rec.AppID, Name: rec.Name, RecordID: rec.ID}
	if apps, err := a.freshApps(); err != nil {
		ev.Error = err.Error()
	} else {
		s := core.ScanLeftovers(context.Background(), a.guard, rec, apps)
		a.mu.Lock()
		a.leftScan = s
		a.mu.Unlock()
		v := s.Snapshot()
		ev.View = &v
	}
	emit("apps:uninstalled", ev)
}

// ModifyApp abre o instalador do programa em Modificar/Reparar.
func (a *App) ModifyApp(id string) error { return core.ModifyApp(id) }

// OpenAppRegistryKey abre o Editor do Registro na chave do programa.
func (a *App) OpenAppRegistryKey(id string) error {
	p, err := core.AppRegistryKey(id)
	if err != nil {
		return err
	}
	return core.OpenRegistryKey(p)
}

// OpenRegistryKey abre o Editor do Registro em uma chave (só abre; não altera).
func (a *App) OpenRegistryKey(path string) error { return core.OpenRegistryKey(path) }

// OpenAppsSettings abre Configurações > Aplicativos instalados.
func (a *App) OpenAppsSettings() error { return core.OpenAppsSettings() }

// StoreAppAction desinstala, redefine ou encerra um app da Store
// (uninstall | reset | terminate), sem administrador. O pacote e a pasta vêm
// da última lista lida do Windows.
func (a *App) StoreAppAction(id, action string) (core.StoreActionResult, error) {
	a.mu.Lock()
	app, ok := a.appsCache[id]
	a.mu.Unlock()
	if !ok || app.Kind != "store" || !strings.HasPrefix(id, "appx|") {
		return core.StoreActionResult{}, errors.New("o app não está na lista atual; atualize a lista")
	}
	if app.System && action != "terminate" {
		return core.StoreActionResult{}, errors.New("componente do Windows; não é alterado por aqui")
	}
	var before []core.UninstallRecord
	var rec core.UninstallRecord
	if action == "uninstall" {
		before = a.uninst.List()
		r, err := a.uninst.Add(app)
		if err != nil {
			return core.StoreActionResult{}, errors.New("não foi possível registrar a desinstalação: " + err.Error())
		}
		rec = r
	}
	res, err := core.StoreAppAction(app.Source, app.Location, action)
	if action == "uninstall" {
		if err != nil || !res.OK {
			_ = a.uninst.Reset(before)
		} else {
			go a.autoLeftovers(rec) // procura as sobras na hora
		}
	}
	return res, err
}

// GetRestoreStatus informa se a Proteção do Sistema está ligada.
func (a *App) GetRestoreStatus() core.RestoreStatus { return core.GetRestoreStatus() }

// GetWindowsHealth lê, para o Check-up, reinicialização pendente, saúde dos
// discos, antivírus e atualizações do Windows (somente leitura).
func (a *App) GetWindowsHealth() core.WinHealth { return core.ReadWinHealth(a.ctx) }

// CreateRestorePoint pede ao Windows um ponto de restauração (com o aviso do
// administrador). Se já houver um das últimas 24 horas, o Windows não cria outro.
func (a *App) CreateRestorePoint(description string) (core.RestorePointResult, error) {
	unlock, err := a.sysLock()
	if err != nil {
		return core.RestorePointResult{}, err
	}
	defer unlock()
	return core.CreateRestorePoint(description, filepath.Join(a.dataDir, "sistema"))
}

// SaveTextFile pergunta onde salvar e grava o texto (exportações). Devolve o
// caminho escolhido, ou "" se o usuário cancelar. Só grava .csv, .html, .txt
// ou .json.
func (a *App) SaveTextFile(title, filename, content string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	filters := map[string][2]string{".csv": {"Planilha CSV (*.csv)", "*.csv"}, ".html": {"Página HTML (*.html)", "*.html"}, ".txt": {"Texto (*.txt)", "*.txt"}, ".json": {"Arquivo JSON (*.json)", "*.json"}}
	f, ok := filters[ext]
	if !ok || strings.ContainsAny(filename, `\/:*?"<>|`) {
		return "", errors.New("tipo de arquivo não permitido")
	}
	dlg := application.Get().Dialog.SaveFile().SetMessage(title).SetFilename(filename).AddFilter(f[0], f[1]).CanCreateDirectories(true)
	if home, err := os.UserHomeDir(); err == nil {
		dlg.SetDirectory(filepath.Join(home, "Documents"))
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(path), ext) {
		path += ext
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", errors.New("não foi possível salvar: " + err.Error())
	}
	return path, nil
}

// ---------- Inicialização ----------

// ListStartup lista o que abre com o Windows (somente leitura).
func (a *App) ListStartup() core.StartupResult {
	r := core.ListStartup(a.ctx)
	m := make(map[string]core.StartupItem, len(r.Items))
	for _, it := range r.Items {
		m[it.ID] = it
	}
	a.mu.Lock()
	a.startup = m
	a.mu.Unlock()
	return r
}

func (a *App) startupItem(id string) (core.StartupItem, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	it, ok := a.startup[id]
	if !ok {
		return it, errors.New("a entrada não está na lista atual; atualize a lista")
	}
	return it, nil
}

// SetStartupEnabled ativa ou desativa uma entrada (reversível).
func (a *App) SetStartupEnabled(id string, enable bool) error {
	it, err := a.startupItem(id)
	if err != nil {
		return err
	}
	if !it.CanToggle {
		return errors.New("esta entrada não pode ser alterada por aqui")
	}
	return core.SetStartupEnabled(it, enable, filepath.Join(a.dataDir, "sistema"))
}

// RemoveInvalidStartup remove entradas que apontam para arquivos inexistentes
// (cópia .reg antes; atalhos para a Lixeira).
func (a *App) RemoveInvalidStartup(ids []string) (core.StartupRemoveResult, error) {
	var items []core.StartupItem
	for _, id := range ids {
		it, err := a.startupItem(id)
		if err != nil {
			return core.StartupRemoveResult{}, err
		}
		if !it.CanRemove {
			return core.StartupRemoveResult{}, errors.New("“" + it.Name + "” não é uma entrada inválida; só entradas que apontam para arquivos apagados podem ser removidas")
		}
		items = append(items, it)
	}
	return core.RemoveInvalidStartup(items, a.journal, filepath.Join(a.dataDir, "registro"), filepath.Join(a.dataDir, "sistema"))
}

// GetStartupIcons devolve os ícones (data URL) das entradas indicadas.
func (a *App) GetStartupIcons(ids []string) map[string]string {
	out := make(map[string]string, len(ids))
	for _, id := range ids {
		a.mu.Lock()
		it, ok := a.startup[id]
		icon, cached := a.stIcons[strings.ToLower(it.Path)]
		a.mu.Unlock()
		if !ok {
			continue
		}
		if !cached {
			icon = core.StartupIcon(it)
			a.mu.Lock()
			if a.stIcons == nil {
				a.stIcons = map[string]string{}
			}
			a.stIcons[strings.ToLower(it.Path)] = icon
			a.mu.Unlock()
		}
		out[id] = icon
	}
	return out
}

// ---------- Ferramentas do Windows ----------

// ListWindowsTools lista as ferramentas do Windows que o Raio-X sabe abrir.
func (a *App) ListWindowsTools() []core.WindowsTool { return core.ListWindowsTools() }

// RunWindowsTool abre uma ferramenta da lista fixa.
func (a *App) RunWindowsTool(id string) error { return core.RunWindowsTool(id) }

// RepairWindowsUpdate abre o reparo do Windows Update numa janela de
// administrador (o Windows pede a permissão). Não espera terminar.
func (a *App) RepairWindowsUpdate() (core.WURepairStatus, error) {
	return core.StartWindowsUpdateRepair(filepath.Join(a.dataDir, "sistema"))
}

// GetWindowsUpdateRepair devolve o andamento do último reparo (nil se nunca rodou).
func (a *App) GetWindowsUpdateRepair() (*core.WURepairStatus, error) {
	return core.WindowsUpdateRepairStatus(filepath.Join(a.dataDir, "sistema"))
}

// ListWUOldCaches lista as pastas antigas do cache que os reparos guardaram.
func (a *App) ListWUOldCaches() []core.WUOldCache { return core.ListWUOldCaches() }

// DeleteWUOldCaches apaga de vez as pastas antigas escolhidas (pede administrador).
func (a *App) DeleteWUOldCaches(paths []string) (core.WUOldCacheResult, error) {
	unlock, err := a.sysLock()
	if err != nil {
		return core.WUOldCacheResult{}, err
	}
	defer unlock()
	return core.DeleteWUOldCaches(paths, filepath.Join(a.dataDir, "sistema"))
}

// OpenWindowsUpdateSettings abre o Windows Update, o histórico dele ou a
// Recuperação ("Corrigir problemas usando o Windows Update").
func (a *App) OpenWindowsUpdateSettings(page string) error { return core.OpenWindowsUpdateSettings(page) }

// ---------- Pastas críticas e Auditoria do Windows Installer ----------

// GetProtectedDirs lista as pastas críticas do Windows, em que o Raio-X nunca
// apaga nem move nada (internal/core/protect.go).
func (a *App) GetProtectedDirs() []core.CriticalDir { return core.SystemProtection().Dirs() }

// StartMsiAudit começa a auditoria do cache do Windows Installer. Somente
// leitura: nada é apagado, movido ou alterado. O andamento chega pelo evento
// msi:progress e o fim pelo msi:done (com o ID da auditoria).
func (a *App) StartMsiAudit() (core.MsiProgress, error) {
	a.mu.Lock()
	if a.msiAudit != nil && a.msiAudit.Progress().Running {
		a.mu.Unlock()
		return core.MsiProgress{}, errors.New("já existe uma análise em andamento")
	}
	m := core.NewSystemMsiAudit()
	a.msiAudit = m
	a.mu.Unlock()
	m.Start(context.Background())
	go func() {
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		done := waitChan(m.Wait)
		for {
			select {
			case <-t.C:
				emit("msi:progress", m.Progress())
			case <-done:
				emit("msi:progress", m.Progress())
				emit("msi:done", m.ID)
				return
			}
		}
	}()
	return m.Progress(), nil
}

// CancelMsiAudit interrompe a auditoria em andamento.
func (a *App) CancelMsiAudit() {
	a.mu.Lock()
	m := a.msiAudit
	a.mu.Unlock()
	if m != nil {
		m.Cancel()
	}
}

func (a *App) msiResult(scanID string) (core.MsiAuditResult, error) {
	a.mu.Lock()
	m := a.msiAudit
	a.mu.Unlock()
	if m == nil || m.ID != scanID {
		return core.MsiAuditResult{}, errors.New("a análise mudou; analise de novo")
	}
	if m.Progress().Running {
		return core.MsiAuditResult{}, errors.New("a análise ainda está em andamento")
	}
	return m.Result(), nil
}

// GetMsiAuditResult devolve o resultado da auditoria.
func (a *App) GetMsiAuditResult(scanID string) (core.MsiAuditResult, error) {
	return a.msiResult(scanID)
}

// ExportMsiAudit gera o relatório da auditoria ("csv" ou "json"), pergunta
// onde salvar e devolve o caminho escolhido ("" se o usuário cancelar).
func (a *App) ExportMsiAudit(scanID, format string) (string, error) {
	r, err := a.msiResult(scanID)
	if err != nil {
		return "", err
	}
	name := "auditoria-windows-installer-" + time.Now().Format("2006-01-02")
	switch format {
	case "csv":
		return a.SaveTextFile("Salvar o relatório (CSV)", name+".csv", core.MsiReportCSV(r))
	case "json":
		doc, err := core.MsiReportJSON(r, version)
		if err != nil {
			return "", errors.New("não foi possível gerar o relatório: " + err.Error())
		}
		return a.SaveTextFile("Salvar o relatório (JSON)", name+".json", doc)
	}
	return "", errors.New("formato de relatório desconhecido")
}

// ---------- Projetos ----------

// GetArtifactKinds lista os nomes de pasta que a limpeza de projetos procura.
func (a *App) GetArtifactKinds() []core.ArtifactKind { return core.ArtifactKinds }

// StartProjectScan procura pastas recriáveis com os nomes escolhidos.
func (a *App) StartProjectScan(path string, names []string) (string, error) {
	n, err := a.guard.ValidateReadFolder(path)
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", errors.New("escolha pelo menos um tipo de pasta para procurar")
	}
	a.mu.Lock()
	if a.projScan != nil && a.projScan.Progress().Running {
		a.mu.Unlock()
		return "", errors.New("já existe uma busca em andamento")
	}
	ps := core.NewProjectScan(n, a.guard, names...)
	a.projScan = ps
	a.mu.Unlock()
	ps.Start(context.Background())
	go func() {
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		done := waitChan(ps.Wait)
		for {
			select {
			case <-t.C:
				emit("proj:progress", ps.Progress())
			case <-done:
				emit("proj:progress", ps.Progress())
				emit("proj:done", ps.Result())
				return
			}
		}
	}()
	return ps.ID, nil
}

// CancelProjectScan interrompe a busca.
func (a *App) CancelProjectScan() {
	a.mu.Lock()
	ps := a.projScan
	a.mu.Unlock()
	if ps != nil {
		ps.Cancel()
	}
}

// RestrictProjects limita a limpeza a uma subpasta permitida da pasta
// analisada (caminho vazio volta à pasta analisada), sem refazer a busca.
func (a *App) RestrictProjects(scanID, path string) (core.ProjectResult, error) {
	a.mu.Lock()
	ps := a.projScan
	a.mu.Unlock()
	if ps == nil || ps.ID != scanID {
		return core.ProjectResult{}, errors.New("a análise de projetos mudou; refaça a análise")
	}
	return ps.Restrict(path)
}

// CleanArtifacts envia as pastas selecionadas à Lixeira.
func (a *App) CleanArtifacts(scanID string, ids []string) (core.CleanResult, error) {
	if a.journal == nil {
		return core.CleanResult{}, errors.New(a.initErr)
	}
	a.mu.Lock()
	ps := a.projScan
	a.mu.Unlock()
	if ps == nil || ps.ID != scanID {
		return core.CleanResult{}, errors.New("a análise de projetos mudou; refaça a análise")
	}
	return ps.Clean(ids, a.journal)
}

// ---------- Sobras de repositório ----------

// StartRepoAudit analisa um repositório Git: worktrees, pastas ignoradas,
// clones temporários e sobras na pasta Temp.
func (a *App) StartRepoAudit(path string) (string, error) {
	n, err := a.guard.ValidateReadFolder(path)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	if a.repoAudit != nil && a.repoAudit.Progress().Running {
		a.mu.Unlock()
		return "", errors.New("já existe uma análise de repositório em andamento")
	}
	ra := core.NewRepoAudit(n, a.guard)
	a.repoAudit = ra
	a.mu.Unlock()
	ra.Start(context.Background())
	go func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		done := waitChan(ra.Wait)
		for {
			select {
			case <-t.C:
				emit("repo:progress", ra.Progress())
			case <-done:
				emit("repo:progress", ra.Progress())
				emit("repo:done", ra.Result())
				return
			}
		}
	}()
	return ra.ID, nil
}

// CancelRepoAudit interrompe a análise de repositório.
func (a *App) CancelRepoAudit() {
	a.mu.Lock()
	ra := a.repoAudit
	a.mu.Unlock()
	if ra != nil {
		ra.Cancel()
	}
}

// CleanRepoItems envia à Lixeira os itens escolhidos, revalidando cada um e
// respeitando a capacidade da Lixeira.
func (a *App) CleanRepoItems(scanID string, ids []string) (core.RepoCleanResult, error) {
	if a.journal == nil {
		return core.RepoCleanResult{}, errors.New(a.initErr)
	}
	a.mu.Lock()
	ra := a.repoAudit
	a.mu.Unlock()
	if ra == nil || ra.ID != scanID {
		return core.RepoCleanResult{}, errors.New("a análise de repositório mudou; refaça a análise")
	}
	return ra.Clean(context.Background(), ids, a.journal)
}

// ---------- Arquivos inúteis ----------

// StartJunkScan procura logs antigos, temporários esquecidos e relatórios de
// falha nas pastas de dados dos programas. Somente leitura. O andamento chega
// pelo evento junk:progress e o fim pelo junk:done (com o ID da busca).
func (a *App) StartJunkScan() (core.JunkProgress, error) {
	a.mu.Lock()
	if a.junkScan != nil && a.junkScan.Progress().Running {
		a.mu.Unlock()
		return core.JunkProgress{}, errors.New("já existe uma busca em andamento")
	}
	js := core.NewJunkScan(a.guard, core.DefaultJunkRoots())
	a.junkScan = js
	a.mu.Unlock()
	js.Start(context.Background())
	go func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		done := waitChan(js.Wait)
		for {
			select {
			case <-t.C:
				emit("junk:progress", js.Progress())
			case <-done:
				emit("junk:progress", js.Progress())
				emit("junk:done", js.ID)
				return
			}
		}
	}()
	return js.Progress(), nil
}

// CancelJunkScan interrompe a busca de arquivos inúteis.
func (a *App) CancelJunkScan() {
	a.mu.Lock()
	js := a.junkScan
	a.mu.Unlock()
	if js != nil {
		js.Cancel()
	}
}

// GetJunkResult devolve o resultado da busca de arquivos inúteis.
func (a *App) GetJunkResult(scanID string) (core.JunkResult, error) {
	a.mu.Lock()
	js := a.junkScan
	a.mu.Unlock()
	if js == nil || js.ID != scanID {
		return core.JunkResult{}, errors.New("a busca mudou; busque de novo")
	}
	return js.Result(), nil
}

// CleanJunkFiles envia à Lixeira os arquivos escolhidos, conferindo cada um
// de novo antes do envio.
func (a *App) CleanJunkFiles(scanID string, ids []string) (core.JunkCleanResult, error) {
	if a.journal == nil {
		return core.JunkCleanResult{}, errors.New(a.initErr)
	}
	a.mu.Lock()
	js := a.junkScan
	a.mu.Unlock()
	if js == nil || js.ID != scanID {
		return core.JunkCleanResult{}, errors.New("a busca mudou; busque de novo")
	}
	return js.Clean(ids, a.journal)
}

// FindEmptyFolders procura pastas vazias dentro de uma pasta de trabalho
// (somente leitura). O andamento chega pelo evento "empty:progress".
func (a *App) FindEmptyFolders(path string) (core.EmptyScanResult, error) {
	n, err := a.guard.ValidateWorkFolder(path)
	if err != nil {
		return core.EmptyScanResult{}, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.emptyStop != nil {
		a.mu.Unlock()
		cancel()
		return core.EmptyScanResult{}, errors.New("já existe uma busca de pastas vazias em andamento")
	}
	a.emptyStop = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.emptyStop = nil
		a.mu.Unlock()
	}()
	es, err := core.FindEmptyDirs(ctx, a.guard, n, func(dirs int) { emit("empty:progress", dirs) })
	if err != nil {
		return core.EmptyScanResult{}, err
	}
	a.mu.Lock()
	a.emptyScan = es
	a.mu.Unlock()
	return es.Result(), nil
}

// CancelEmptyFolders interrompe a busca de pastas vazias.
func (a *App) CancelEmptyFolders() {
	a.mu.Lock()
	stop := a.emptyStop
	a.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// TrashEmptyFolders manda as pastas vazias escolhidas para a Lixeira,
// conferindo cada uma de novo (continua vazia, mesma pasta, sem link).
func (a *App) TrashEmptyFolders(scanID string, ids []string) (core.EmptyCleanResult, error) {
	if a.journal == nil {
		return core.EmptyCleanResult{}, errors.New(a.initErr)
	}
	a.mu.Lock()
	es := a.emptyScan
	a.mu.Unlock()
	if es == nil || es.ID != scanID {
		return core.EmptyCleanResult{}, errors.New("a busca mudou; procure de novo")
	}
	return es.Clean(ids, a.journal)
}

// FindDuplicateFiles procura arquivos repetidos (mesmo conteúdo) dentro de
// uma pasta ou unidade, ignorando os menores que minSize (somente leitura).
// O andamento chega pelo evento "dupfind:progress".
func (a *App) FindDuplicateFiles(path string, minSize int64) (core.DupScanResult, error) {
	n, err := a.guard.ValidateReadFolder(path)
	if err != nil {
		return core.DupScanResult{}, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.dupStop != nil {
		a.mu.Unlock()
		cancel()
		return core.DupScanResult{}, errors.New("já existe uma busca de arquivos repetidos em andamento")
	}
	a.dupStop = cancel
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.dupStop = nil
		a.mu.Unlock()
	}()
	var last time.Time
	ds, err := core.FindDuplicates(ctx, a.guard, n, minSize, func(p core.DupFindProgress) {
		if time.Since(last) >= 150*time.Millisecond {
			last = time.Now()
			emit("dupfind:progress", p)
		}
	})
	if err != nil {
		return core.DupScanResult{}, err
	}
	a.mu.Lock()
	a.dupScan = ds
	a.mu.Unlock()
	return ds.Result(), nil
}

// CancelDuplicateFiles interrompe a busca de arquivos repetidos.
func (a *App) CancelDuplicateFiles() {
	a.mu.Lock()
	stop := a.dupStop
	a.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// TrashDuplicateFiles manda as cópias escolhidas para a Lixeira, conferindo
// cada uma de novo e garantindo que uma cópia de cada conteúdo fique.
func (a *App) TrashDuplicateFiles(scanID string, ids []string) (core.DupCleanResult, error) {
	if a.journal == nil {
		return core.DupCleanResult{}, errors.New(a.initErr)
	}
	a.mu.Lock()
	ds := a.dupScan
	a.mu.Unlock()
	if ds == nil || ds.ID != scanID {
		return core.DupCleanResult{}, errors.New("a busca mudou; procure de novo")
	}
	return ds.Clean(context.Background(), ids, a.journal)
}

// CleanProtectedJunk envia à Lixeira os arquivos inúteis de Arquivos de
// Programas e ProgramData. Só esta ação pede administrador (aviso do Windows).
func (a *App) CleanProtectedJunk(scanID string, ids []string) (core.JunkCleanResult, error) {
	if a.journal == nil {
		return core.JunkCleanResult{}, errors.New(a.initErr)
	}
	a.mu.Lock()
	js := a.junkScan
	a.mu.Unlock()
	if js == nil || js.ID != scanID {
		return core.JunkCleanResult{}, errors.New("a busca mudou; busque de novo")
	}
	unlock, err := a.sysLock()
	if err != nil {
		return core.JunkCleanResult{}, err
	}
	defer unlock()
	return js.CleanProtected(ids, a.journal, filepath.Join(a.dataDir, "sistema"))
}

// GetRecycleBinStatus informa o uso e o limite da Lixeira da unidade de path.
func (a *App) GetRecycleBinStatus(path string) core.RecycleBinInfo {
	return core.RecycleBinStatus(path)
}

// ---------- Organização ----------

// BuildPlan lista a pasta e gera a proposta local.
func (a *App) BuildPlan(path string) (core.PlanView, error) {
	p, err := core.BuildPlan(path, a.guard)
	if err != nil {
		return core.PlanView{}, err
	}
	a.mu.Lock()
	a.plans = map[string]*core.Plan{p.ID: p}
	a.mu.Unlock()
	return p.Snapshot(), nil
}

func (a *App) plan(id string) (*core.Plan, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.plans[id]
	if !ok {
		return nil, errors.New("proposta não encontrada; gere a proposta novamente")
	}
	return p, nil
}

// UpdatePlan aplica edições da prévia e recalcula conflitos.
func (a *App) UpdatePlan(id string, edits []core.PlanEdit) (core.PlanView, error) {
	p, err := a.plan(id)
	if err != nil {
		return core.PlanView{}, err
	}
	p.ApplyEdits(edits)
	return p.Snapshot(), nil
}

// VerifyDuplicates calcula hashes dos candidatos a duplicados.
func (a *App) VerifyDuplicates(id string, edits []core.PlanEdit) (core.PlanView, error) {
	p, err := a.plan(id)
	if err != nil {
		return core.PlanView{}, err
	}
	p.ApplyEdits(edits)
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.dupCancel = cancel
	a.mu.Unlock()
	defer cancel()
	err = p.VerifyDuplicates(ctx, func(pr core.DupProgress) { emit("dup:progress", pr) })
	return p.Snapshot(), err
}

// CancelDuplicates interrompe a verificação de duplicados.
func (a *App) CancelDuplicates() {
	a.mu.Lock()
	c := a.dupCancel
	a.mu.Unlock()
	if c != nil {
		c()
	}
}

// ExecutePlan executa a proposta confirmada.
func (a *App) ExecutePlan(id string, edits []core.PlanEdit, expectedMoves, expectedTrash int) (core.ExecResult, error) {
	if a.journal == nil {
		return core.ExecResult{}, errors.New(a.initErr)
	}
	p, err := a.plan(id)
	if err != nil {
		return core.ExecResult{}, err
	}
	p.ApplyEdits(edits)
	res, err := p.Execute(context.Background(), a.guard, a.journal, expectedMoves, expectedTrash)
	if err == nil {
		a.mu.Lock()
		delete(a.plans, id) // a proposta executada não pode ser reaproveitada
		a.mu.Unlock()
	}
	return res, err
}

// ---------- Histórico ----------

// ListOperations devolve o histórico.
func (a *App) ListOperations() []core.OpSummary {
	if a.journal == nil {
		return nil
	}
	return a.journal.List()
}

// UndoOperation devolve os arquivos movidos.
func (a *App) UndoOperation(id string) (core.UndoResult, error) {
	if a.journal == nil {
		return core.UndoResult{}, errors.New(a.initErr)
	}
	return a.journal.Undo(id, a.guard)
}

// RemoveOperation tira uma operação do Histórico, uma de cada vez. Só o
// registro sai, e vai para a Lixeira do Windows; os arquivos da operação e as
// cópias de segurança não são tocados.
func (a *App) RemoveOperation(id string) error {
	if a.journal == nil {
		return errors.New(a.initErr)
	}
	return a.journal.Remove(id)
}

// ---------- Claude ----------

// GetClaudeStatus informa se a integração está configurada.
func (a *App) GetClaudeStatus() core.ClaudeStatus { return a.config.ClaudeStatus() }

// SaveClaudeSettings grava a chave (protegida pela DPAPI) e o modelo.
func (a *App) SaveClaudeSettings(key, model string) (core.ClaudeStatus, error) {
	if err := a.config.SaveClaude(key, model); err != nil {
		return core.ClaudeStatus{}, err
	}
	return a.config.ClaudeStatus(), nil
}

// RemoveClaudeKey apaga a chave salva.
func (a *App) RemoveClaudeKey() (core.ClaudeStatus, error) {
	if err := a.config.ClearClaude(); err != nil {
		return core.ClaudeStatus{}, err
	}
	return a.config.ClaudeStatus(), nil
}

// SuggestWithClaude pede sugestões ao Claude. Exige autorização explícita
// (authorized=true) dada na janela que mostra o que será enviado.
func (a *App) SuggestWithClaude(id string, edits []core.PlanEdit, authorized bool) (core.PlanView, error) {
	p, err := a.plan(id)
	if err != nil {
		return core.PlanView{}, err
	}
	if !authorized {
		return p.Snapshot(), errors.New("é preciso autorizar o envio dos nomes e tipos dos arquivos")
	}
	p.ApplyEdits(edits)
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.aiCancel = cancel
	a.mu.Unlock()
	defer cancel()
	names := p.MoveItemNames()
	sug, err := a.config.SuggestWithClaude(ctx, names, func(pr core.ClaudeProgress) {
		pr.PlanID = id
		emit("claude:progress", pr)
	})
	if err != nil {
		return p.Snapshot(), err
	}
	n := p.ApplySuggestions(sug, "claude")
	v := p.Snapshot()
	v.ClaudeApplied = n
	return v, nil
}

// CancelClaude interrompe o pedido de sugestões.
func (a *App) CancelClaude() {
	a.mu.Lock()
	c := a.aiCancel
	a.mu.Unlock()
	if c != nil {
		c()
	}
}
