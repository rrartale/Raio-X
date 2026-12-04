package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// UpdateAsset é o nome do executável publicado em cada versão.
const UpdateAsset = "RaioXDoDisco.exe"

// updateMaxSize limita o download (o executável tem uns 15 MB).
const updateMaxSize = 200 << 20

// UpdateReady é uma versão nova já baixada e conferida, pronta para trocar.
type UpdateReady struct {
	Version string `json:"version"`
	Path    string `json:"path"` // arquivo baixado, ao lado do executável
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
	Exe     string `json:"exe"`    // executável que vai ser trocado
	Backup  string `json:"backup"` // nome que a versão atual vai receber
}

var shaInNotes = regexp.MustCompile("(?i)SHA-?256[^0-9a-f]{0,20}([0-9a-f]{64})")

// releaseSHA256 lê o SHA-256 do executável que as notas da versão publicam.
// As notas também trazem o do instalador (RaioXDoDisco-Setup-x.y.z.exe): a
// linha que fala em Setup ou instalador é pulada. As versões até a 3.0.7 leem
// só o primeiro hash, por isso o do executável vem sempre primeiro nas notas.
func releaseSHA256(notes string) string {
	for _, m := range shaInNotes.FindAllStringSubmatchIndex(notes, -1) {
		line := notes[strings.LastIndexByte(notes[:m[0]], '\n')+1 : m[1]]
		if l := strings.ToLower(line); strings.Contains(l, "setup") || strings.Contains(l, "instalador") {
			continue
		}
		return strings.ToUpper(notes[m[2]:m[3]])
	}
	return ""
}

// Trocados nos testes.
var (
	fetchRelease = func(ctx context.Context) (ghRelease, string, error) {
		r, err := fetchReleaseWeb(ctx)
		if errors.Is(err, errNoAccess) {
			r, err = fetchReleaseGh(ctx)
			return r, "gh", err
		}
		return r, "web", err
	}
	downloadAsset = downloadAssetReal
)

// DownloadUpdate baixa a versão mais nova para a pasta do executável e confere
// o SHA-256 publicado nas notas da versão. Não troca nada: a troca só acontece
// em ApplyUpdate, depois da confirmação do usuário.
func DownloadUpdate(ctx context.Context, current, exe string) (UpdateReady, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	r, src, err := fetchRelease(ctx)
	if err != nil {
		return UpdateReady{}, err
	}
	latest := strings.TrimPrefix(strings.TrimSpace(r.TagName), "v")
	if compareVersions(latest, current) <= 0 {
		return UpdateReady{}, fmt.Errorf("você já está com a versão mais nova (%s)", current)
	}
	want := releaseSHA256(r.Body)
	if want == "" {
		return UpdateReady{}, errors.New("a versão publicada não informa o SHA-256 do executável, então o Raio-X não tem como conferir o download; baixe pela página da versão")
	}
	var asset *ghAsset
	for i := range r.Assets {
		if strings.EqualFold(r.Assets[i].Name, UpdateAsset) {
			asset = &r.Assets[i]
		}
	}
	if asset == nil {
		return UpdateReady{}, fmt.Errorf("a versão %s não tem o arquivo %s", latest, UpdateAsset)
	}
	exe, err = updateTarget(exe)
	if err != nil {
		return UpdateReady{}, err
	}
	dir := filepath.Dir(exe)
	part := filepath.Join(dir, "RaioXDoDisco-"+latest+".baixando")
	dst := filepath.Join(dir, "RaioXDoDisco-"+latest+".novo")
	if err := downloadAsset(ctx, src, r.TagName, *asset, part); err != nil {
		os.Remove(part) // download nosso, incompleto
		return UpdateReady{}, err
	}
	size, sum, err := hashFile(part)
	if err != nil {
		os.Remove(part)
		return UpdateReady{}, err
	}
	if sum != want {
		os.Remove(part) // não é o arquivo publicado: não fica no disco
		return UpdateReady{}, fmt.Errorf("o arquivo baixado não confere com o SHA-256 publicado (esperado %s, veio %s); nada foi trocado", want, sum)
	}
	if err := os.Rename(part, dst); err != nil {
		os.Remove(part)
		return UpdateReady{}, err
	}
	return UpdateReady{Version: latest, Path: dst, Size: size, SHA256: sum, Exe: exe, Backup: backupName(exe, current)}, nil
}

// updateTarget confere o executável que vai ser trocado e se a pasta dele
// aceita gravação (sem administrador).
func updateTarget(exe string) (string, error) {
	if exe == "" {
		return "", errors.New("não foi possível saber onde está o executável do Raio-X")
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	fi, err := os.Lstat(exe)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(exe), ".exe") {
		return "", errors.New("o Raio-X não está rodando de um arquivo .exe comum; baixe a versão nova pela página")
	}
	if err := guardModify(exe); err != nil {
		return "", err
	}
	probe, err := os.CreateTemp(filepath.Dir(exe), ".raiox-teste-*")
	if err != nil {
		return "", fmt.Errorf("a pasta do Raio-X (%s) não aceita gravação sem administrador; baixe a versão nova pela página e troque o arquivo à mão", filepath.Dir(exe))
	}
	probe.Close()
	os.Remove(probe.Name()) // arquivo de teste criado agora
	return exe, nil
}

// backupName é o nome que a versão atual recebe ao ser trocada.
func backupName(exe, current string) string {
	base := strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
	return filepath.Join(filepath.Dir(exe), fmt.Sprintf("%s (versão anterior %s).exe", base, current))
}

// ApplyUpdate troca o executável: a versão atual ganha o nome de cópia
// (nada é apagado) e a nova assume o nome original. O Windows permite
// renomear um executável em uso. Antes, confere de novo o SHA-256 do
// arquivo baixado. Se algo falhar no meio, volta tudo como estava.
func ApplyUpdate(u UpdateReady) error {
	if u.Path == "" || u.Exe == "" || u.Backup == "" || u.SHA256 == "" {
		return errors.New("nenhuma versão nova baixada")
	}
	if !strings.EqualFold(filepath.Dir(u.Path), filepath.Dir(u.Exe)) || !strings.EqualFold(filepath.Dir(u.Backup), filepath.Dir(u.Exe)) {
		return errors.New("caminhos da atualização inválidos")
	}
	if err := guardModify(u.Exe); err != nil {
		return err
	}
	_, sum, err := hashFile(u.Path)
	if err != nil {
		return fmt.Errorf("o arquivo baixado não está mais lá: %v", err)
	}
	if sum != u.SHA256 {
		return errors.New("o arquivo baixado mudou depois da conferência; nada foi trocado")
	}
	if _, err := os.Lstat(u.Backup); err == nil {
		// cópia de uma troca anterior com o mesmo número: vai para a Lixeira
		if err := shellRecycle(u.Backup); err != nil {
			return fmt.Errorf("já existe %s e ele não pôde ir para a Lixeira: %v", filepath.Base(u.Backup), err)
		}
	}
	if err := moveNoReplace(u.Exe, u.Backup); err != nil {
		return fmt.Errorf("não foi possível guardar a versão atual: %v", err)
	}
	if err := moveNoReplace(u.Path, u.Exe); err != nil {
		if back := moveNoReplace(u.Backup, u.Exe); back != nil {
			return fmt.Errorf("a troca falhou (%v) e a versão atual ficou como %s; renomeie-a de volta para %s", err, filepath.Base(u.Backup), filepath.Base(u.Exe))
		}
		return fmt.Errorf("não foi possível colocar a versão nova no lugar: %v; nada mudou", err)
	}
	return nil
}

// StartAfterExit abre o executável novo uns segundos depois, quando este
// processo já fechou (o Raio-X só abre uma vez: aberto antes, ele desistiria).
// Quem espera é o cmd do Windows, então funciona mesmo que a versão nova não
// conheça o WaitFlag; as que conhecem ainda esperam este processo terminar.
func StartAfterExit(exe string) error {
	if strings.ContainsAny(exe, `"%^&|<>`) {
		return errors.New("caminho do executável com caracteres não suportados")
	}
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	}
	line := fmt.Sprintf(`"%s" /d /c "ping -n 3 127.0.0.1 >nul & start "" "%s" %s %d"`, comspec, exe, WaitFlag, os.Getpid())
	cmd := exec.Command(comspec)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line, HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Dir = filepath.Dir(exe)
	return cmd.Start()
}

// WaitFlag é o argumento que faz o Raio-X esperar o anterior fechar.
const WaitFlag = "--esperar-fechar"

// WaitForPrevious trata o WaitFlag: espera (até 30 s) o processo indicado
// terminar. Sem o argumento, não faz nada.
func WaitForPrevious(args []string) {
	for i := 0; i+1 < len(args); i++ {
		if args[i] != WaitFlag {
			continue
		}
		var pid uint32
		if _, err := fmt.Sscan(args[i+1], &pid); err != nil || pid == 0 {
			return
		}
		h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
		if err != nil {
			return // já fechou
		}
		defer windows.CloseHandle(h)
		windows.WaitForSingleObject(h, 30000)
		return
	}
}

func hashFile(p string) (int64, string, error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, strings.ToUpper(hex.EncodeToString(h.Sum(nil))), nil
}

func downloadAssetReal(ctx context.Context, src, tag string, a ghAsset, dst string) error {
	if a.Size > updateMaxSize {
		return errors.New("o arquivo da versão nova é grande demais")
	}
	if src == "gh" {
		gh, err := exec.LookPath("gh")
		if err != nil {
			return errors.New("o programa “gh” do GitHub é necessário para baixar de um repositório privado")
		}
		out, err := hiddenCmd(ctx, gh, "release", "download", tag, "--repo", UpdateRepo, "--pattern", a.Name, "--output", dst, "--clobber").CombinedOutput()
		if err != nil {
			return fmt.Errorf("o programa “gh” não conseguiu baixar a versão nova: %s", strings.TrimSpace(string(out)))
		}
		return nil
	}
	if !strings.HasPrefix(a.URL, "https://github.com/") {
		return errors.New("endereço de download inesperado")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Raio-X-do-Disco")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("não foi possível baixar a versão nova (sem internet?)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("o GitHub respondeu com erro %d ao baixar", resp.StatusCode)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, updateMaxSize+1))
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil && n > updateMaxSize {
		err = errors.New("o arquivo da versão nova é grande demais")
	}
	return err
}
