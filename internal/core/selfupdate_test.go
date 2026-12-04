package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRelease troca a consulta e o download por versões de teste.
func fakeRelease(t *testing.T, tag, notes string, content []byte) *int {
	t.Helper()
	oldF, oldD := fetchRelease, downloadAsset
	downloads := 0
	fetchRelease = func(context.Context) (ghRelease, string, error) {
		return ghRelease{TagName: tag, Body: notes, Assets: []ghAsset{{Name: UpdateAsset, Size: int64(len(content)), URL: "https://github.com/x"}}}, "web", nil
	}
	downloadAsset = func(_ context.Context, _, _ string, _ ghAsset, dst string) error {
		downloads++
		return os.WriteFile(dst, content, 0o644)
	}
	t.Cleanup(func() { fetchRelease, downloadAsset = oldF, oldD })
	return &downloads
}

func shaHex(b []byte) string {
	s := sha256.Sum256(b)
	return strings.ToUpper(hex.EncodeToString(s[:]))
}

func notesWith(sha string) string {
	return "Novidades\n\n**SHA-256:** `" + sha + "`\n"
}

func TestReleaseSHA256(t *testing.T) {
	sha := strings.Repeat("ab", 32)
	if got := releaseSHA256(notesWith(sha)); got != strings.ToUpper(sha) {
		t.Fatalf("leu %q", got)
	}
	if releaseSHA256("sem hash") != "" || releaseSHA256("SHA-256: 1234") != "" {
		t.Fatal("não podia achar hash")
	}
	setup := strings.Repeat("cd", 32)
	both := "**Instalador** (`RaioXDoDisco-Setup-9.9.9.exe`) SHA-256: `" + setup + "`\n" +
		"**Executável** (`RaioXDoDisco.exe`) SHA-256: `" + sha + "`\n"
	if got := releaseSHA256(both); got != strings.ToUpper(sha) {
		t.Fatalf("pegou o hash do instalador: %q", got)
	}
	if releaseSHA256("Setup SHA-256: `"+setup+"`") != "" {
		t.Fatal("só há o hash do instalador")
	}
}

// O formato das notas descrito no README tem que funcionar também nas versões
// até a 3.0.7, que pegam o primeiro hash do texto.
func TestReleaseNotesFormat(t *testing.T) {
	if p := os.Getenv("RAIOX_NOTAS"); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		m := shaInNotes.FindStringSubmatch(string(b))
		if m == nil {
			t.Fatal("as versões antigas não acham hash nas notas")
		}
		t.Logf("versões antigas leem %s; esta lê %s", strings.ToUpper(m[1]), releaseSHA256(string(b)))
		if strings.ToUpper(m[1]) != releaseSHA256(string(b)) {
			t.Fatal("versões antigas e novas leem hashes diferentes")
		}
		return
	}
	exe, setup := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	notes := "Novidades\n\n`RaioXDoDisco.exe` **SHA-256:** `" + exe + "`\n\n" +
		"`RaioXDoDisco-Setup-9.9.9.exe` (instalador) **SHA-256:** `" + setup + "`\n"
	m := shaInNotes.FindStringSubmatch(notes)
	if m == nil || strings.ToUpper(m[1]) != strings.ToUpper(exe) {
		t.Fatalf("leitura das versões antigas: %v", m)
	}
	if got := releaseSHA256(notes); got != strings.ToUpper(exe) {
		t.Fatalf("leu %q", got)
	}
}

func TestSelfUpdateDownloadAndApply(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "RaioXDoDisco.exe")
	if err := os.WriteFile(exe, []byte("versao velha"), 0o644); err != nil {
		t.Fatal(err)
	}
	novo := []byte("versao nova do executavel")
	fakeRelease(t, "v9.9.9", notesWith(shaHex(novo)), novo)

	u, err := DownloadUpdate(context.Background(), "2.5.3", exe)
	if err != nil {
		t.Fatal(err)
	}
	if u.Version != "9.9.9" || u.SHA256 != shaHex(novo) || filepath.Dir(u.Path) != dir {
		t.Fatalf("%+v", u)
	}
	if b, _ := os.ReadFile(exe); string(b) != "versao velha" {
		t.Fatal("baixar não pode trocar nada")
	}
	if err := ApplyUpdate(u); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(novo) {
		t.Fatal("o executável não foi trocado")
	}
	if b, err := os.ReadFile(u.Backup); err != nil || string(b) != "versao velha" {
		t.Fatalf("a versão anterior tinha que ficar guardada: %v", err)
	}
	if !strings.Contains(filepath.Base(u.Backup), "versão anterior 2.5.3") {
		t.Fatalf("nome da cópia: %s", u.Backup)
	}
	if _, err := os.Stat(u.Path); err == nil {
		t.Fatal("o arquivo baixado devia ter virado o executável")
	}
}

func TestSelfUpdateRejectsBadDownload(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "RaioXDoDisco.exe")
	_ = os.WriteFile(exe, []byte("velha"), 0o644)
	fakeRelease(t, "v9.9.9", notesWith(shaHex([]byte("o publicado"))), []byte("outro conteudo"))
	if _, err := DownloadUpdate(context.Background(), "2.5.3", exe); err == nil || !strings.Contains(err.Error(), "não confere") {
		t.Fatalf("hash diferente tinha que ser recusado: %v", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("só o executável podia ficar na pasta: %v", entries)
	}
	if b, _ := os.ReadFile(exe); string(b) != "velha" {
		t.Fatal("nada podia ser trocado")
	}
}

func TestSelfUpdateRefusals(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "RaioXDoDisco.exe")
	_ = os.WriteFile(exe, []byte("velha"), 0o644)
	novo := []byte("nova")

	n := fakeRelease(t, "v2.5.3", notesWith(shaHex(novo)), novo)
	if _, err := DownloadUpdate(context.Background(), "2.5.3", exe); err == nil {
		t.Fatal("a mesma versão não é atualização")
	}
	fakeRelease(t, "v9.9.9", "notas sem hash", novo)
	if _, err := DownloadUpdate(context.Background(), "2.5.3", exe); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("sem SHA-256 publicado tinha que recusar: %v", err)
	}
	if *n != 0 {
		t.Fatal("não podia baixar nada")
	}
	fakeRelease(t, "v9.9.9", notesWith(shaHex(novo)), novo)
	if _, err := DownloadUpdate(context.Background(), "2.5.3", filepath.Join(dir, "nao-existe.exe")); err == nil {
		t.Fatal("executável inexistente tinha que ser recusado")
	}
}

// Se o arquivo baixado mudar entre a conferência e a troca, nada é trocado.
func TestSelfUpdateApplyRechecksHash(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "RaioXDoDisco.exe")
	_ = os.WriteFile(exe, []byte("velha"), 0o644)
	novo := []byte("nova")
	fakeRelease(t, "v9.9.9", notesWith(shaHex(novo)), novo)
	u, err := DownloadUpdate(context.Background(), "2.5.3", exe)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(u.Path, []byte("adulterado"), 0o644)
	if err := ApplyUpdate(u); err == nil {
		t.Fatal("arquivo alterado tinha que ser recusado")
	}
	if b, _ := os.ReadFile(exe); string(b) != "velha" {
		t.Fatal("o executável não podia mudar")
	}
	if _, err := os.Stat(u.Backup); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("não podia ter criado a cópia")
	}
	if err := ApplyUpdate(UpdateReady{}); err == nil {
		t.Fatal("sem download não há troca")
	}
}
