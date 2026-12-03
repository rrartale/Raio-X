package core

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestApprovedTime(t *testing.T) {
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	ft := func(tm time.Time) []byte {
		f := windows.NsecToFiletime(tm.UnixNano())
		b := make([]byte, 8)
		binary.LittleEndian.PutUint32(b[0:4], f.LowDateTime)
		binary.LittleEndian.PutUint32(b[4:8], f.HighDateTime)
		return b
	}
	ok := time.Date(2025, 7, 21, 9, 30, 0, 0, time.UTC)
	if got := approvedTime(ft(ok), now); got != ok.UnixMilli() {
		t.Errorf("data válida = %d, esperado %d", got, ok.UnixMilli())
	}
	for name, b := range map[string][]byte{
		"zeros":         make([]byte, 8),
		"ano 2185":      ft(time.Date(2185, 7, 21, 0, 0, 0, 0, time.UTC)),
		"daqui a 1 ano": ft(now.AddDate(1, 0, 0)),
		"curto":         {1, 2, 3},
	} {
		if got := approvedTime(b, now); got != 0 {
			t.Errorf("%s: deveria ser ignorada, veio %d", name, got)
		}
	}
}

// Cria uma tarefa agendada de verdade (na sua conta, sem administrador) que
// aponta para um programa inexistente, remove pelo Raio-X e recria pelo
// Histórico. A tarefa de teste é apagada no fim, aconteça o que acontecer.
func TestRemoveInvalidStartupTask(t *testing.T) {
	if testing.Short() {
		t.Skip("cria uma tarefa agendada de verdade")
	}
	tmp := t.TempDir()
	name := "RaioX-Teste-Tarefa-" + time.Now().Format("150405")
	missing := filepath.Join(tmp, "nao-existe", "programa.exe")
	ps := func(script string) (string, error) {
		out, err := exec.Command(powershellExe(), "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	create := "$a = New-ScheduledTaskAction -Execute " + psq(missing) + "; " +
		"$tr = New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME; " +
		"$p = New-ScheduledTaskPrincipal -UserId $env:USERNAME -LogonType Interactive -RunLevel Limited; " +
		"Register-ScheduledTask -TaskPath '\\' -TaskName " + psq(name) + " -Action $a -Trigger $tr -Principal $p -Settings (New-ScheduledTaskSettingsSet) -ErrorAction Stop | Out-Null"
	if out, err := ps(create); err != nil {
		t.Skipf("não foi possível criar a tarefa de teste (%v): %s", err, out)
	}
	exists := func() bool {
		out, _ := ps("if (Get-ScheduledTask -TaskPath '\\' -TaskName " + psq(name) + " -ErrorAction SilentlyContinue) { 'sim' } else { 'nao' }")
		return out == "sim"
	}
	t.Cleanup(func() {
		_, _ = ps("Unregister-ScheduledTask -TaskPath '\\' -TaskName " + psq(name) + " -Confirm:$false -ErrorAction SilentlyContinue")
	})

	// a listagem precisa marcar a tarefa como inválida e removível
	var it StartupItem
	for _, x := range ListStartup(t.Context()).Items {
		if x.Source == "task" && x.Name == name {
			it = x
		}
	}
	if it.ID == "" {
		t.Fatal("a tarefa de teste não apareceu na lista")
	}
	if it.FileState != "missing" || !it.CanRemove || it.NeedsAdmin {
		t.Fatalf("tarefa: fileState=%s canRemove=%v needsAdmin=%v", it.FileState, it.CanRemove, it.NeedsAdmin)
	}

	j, err := NewJournal(filepath.Join(tmp, "ops"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := RemoveInvalidStartup([]StartupItem{it}, j, filepath.Join(tmp, "bak"), filepath.Join(tmp, "log"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Removed != 1 || r.Failed != 0 {
		t.Fatalf("resultado: %+v", r)
	}
	if exists() {
		t.Fatal("a tarefa continua existindo")
	}
	ops := j.List()
	if len(ops) != 1 || len(ops[0].Tasks) != 1 || ops[0].TaskPending != 1 {
		t.Fatalf("histórico: %+v", ops)
	}
	bak := ops[0].Tasks[0].Backup
	if b, err := os.ReadFile(bak); err != nil || len(b) < 32 {
		t.Fatalf("cópia .xml: %v (%d bytes)", err, len(b))
	}

	// desfazer recria a tarefa a partir da cópia
	u, err := j.Undo(ops[0].ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if u.Restored != 1 || !exists() {
		t.Fatalf("desfazer: %+v; existe=%v", u, exists())
	}
	if ops = j.List(); ops[0].TaskPending != 0 {
		t.Errorf("depois de desfazer, TaskPending = %d", ops[0].TaskPending)
	}
}
