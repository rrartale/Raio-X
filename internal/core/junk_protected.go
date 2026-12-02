package core

// Limpeza dos arquivos inúteis protegidos (Arquivos de Programas e
// ProgramData). O Raio-X continua sem administrador: só esta ação pede a
// permissão, pelo aviso do próprio Windows, e roda um script com os caminhos
// fixos. O script confere cada arquivo (mesmo tamanho e data, sem link) antes
// de mandá-lo para a Lixeira.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ticksEpoch é a data 1/1/1970 em ticks do .NET (100 ns desde 1/1/0001).
const ticksEpoch = 621355968000000000

// inProtectedRoot indica um caminho dentro de Arquivos de Programas ou
// ProgramData (fora da pasta do Windows).
func (g *Guard) inProtectedRoot(p string) bool {
	if g.windowsDir != "" && IsWithin(g.windowsDir, p, true) {
		return false
	}
	for _, f := range g.forbiddenSub {
		if f != "" && !samePath(f, g.windowsDir) && IsWithin(f, p, false) {
			return true
		}
	}
	return false
}

// CleanProtected envia à Lixeira, com permissão de administrador, os arquivos
// protegidos escolhidos. Só aceita itens marcados como protegidos na busca.
func (js *JunkScan) CleanProtected(ids []string, j *Journal, logRoot string) (JunkCleanResult, error) {
	var res JunkCleanResult
	if js.running.Load() {
		return res, errors.New("a busca ainda está em andamento")
	}
	js.mu.Lock()
	var items []*JunkItem
	for _, id := range ids {
		if it, ok := js.byID[id]; ok && !it.Sent && it.State == JunkProtected {
			items = append(items, it)
		}
	}
	js.mu.Unlock()
	if len(items) == 0 {
		return res, errors.New("nenhum arquivo protegido selecionado")
	}
	var ready []*JunkItem
	var total int64
	for _, it := range items {
		if reason := js.revalidateProtected(it); reason != "" {
			res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Size: it.Size, Reason: reason})
			continue
		}
		ready = append(ready, it)
		total += it.Size
	}
	if len(ready) > 0 {
		if ok, reason := RecycleCheck(ready[0].Path, total); !ok {
			return res, errors.New(reason)
		}
		bin := RecycleBinStatus(ready[0].Path)
		if bin.Max > 0 && float64(bin.Used+total) > float64(bin.Max)*binMargin {
			return res, fmt.Errorf("a Lixeira está quase cheia (%s de %s); esvazie a Lixeira e tente de novo", FormatBytes(bin.Used), FormatBytes(bin.Max))
		}
		if err := js.cleanByScript(&res, ready, j, logRoot, true); err != nil {
			return res, err
		}
	}
	vol := items[0].Path
	res.Bin = RecycleBinStatus(vol)
	js.mu.Lock()
	js.result.Bin = res.Bin
	js.mu.Unlock()
	return res, nil
}

// revalidateProtected confere, antes de pedir administrador, que o arquivo
// continua igual e dentro de uma pasta protegida conhecida.
func (js *JunkScan) revalidateProtected(it *JunkItem) string {
	if js.guard == nil || !js.guard.inProtectedRoot(it.Path) {
		return "O arquivo não está em Arquivos de Programas nem em ProgramData."
	}
	// pastas críticas (Package Cache, por exemplo) ficam de fora, mesmo com
	// administrador; confere também o caminho real
	if err := js.guard.protection().CheckModify(it.Path); err != nil {
		return err.Error()
	}
	// pastas críticas (Package Cache, por exemplo) ficam de fora, mesmo com
	// administrador; confere também o caminho real
	if err := js.guard.protection().CheckModify(it.Path); err != nil {
		return err.Error()
	}
	if junkKind(filepath.Base(it.Path)) == "" {
		return "O nome do arquivo não é de um tipo de arquivo inútil conhecido."
	}
	fi, err := os.Lstat(it.Path)
	if err != nil {
		if os.IsNotExist(err) {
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
	return ""
}

// cleanByScript grava e roda o script (como administrador, se elevate) e
// confere no disco o que de fato saiu do lugar.
func (js *JunkScan) cleanByScript(res *JunkCleanResult, ready []*JunkItem, j *Journal, logRoot string, elevate bool) error {
	dir := filepath.Join(logRoot, time.Now().Format("20060102-150405")+"-arquivos-inuteis")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("não foi possível criar a pasta do registro da limpeza: %v", err)
	}
	script := filepath.Join(dir, "limpeza.ps1")
	resultFile := filepath.Join(dir, "resultado.json")
	if err := writeScript(script, buildJunkScript(ready, resultFile)); err != nil {
		return err
	}
	if err := runPowerShellFileFor(script, elevate, 3*time.Minute, "a limpeza dos arquivos protegidos"); err != nil {
		return err
	}
	results, err := readScriptResults(resultFile)
	if err != nil {
		return err
	}
	w, err := j.Begin(OpHeader{Type: "cleanup", Folder: filepath.Dir(ready[0].Path), Description: fmt.Sprintf("Arquivos inúteis protegidos: %d arquivo(s)", len(ready))})
	if err != nil {
		return fmt.Errorf("não foi possível criar o registro da operação: %v", err)
	}
	defer w.Close()
	res.OpID = w.ID
	for _, it := range ready {
		r, ok := results[it.ID]
		_, statErr := os.Lstat(it.Path)
		gone := statErr != nil && os.IsNotExist(statErr)
		switch {
		case !ok:
			res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Size: it.Size, Reason: "O arquivo não foi processado."})
			continue
		case !r.OK || !gone:
			msg := strings.TrimSpace(r.Msg)
			if msg == "" {
				msg = "O arquivo continua no lugar depois da limpeza (o programa ou o antivírus pode ter impedido)."
			}
			res.Preserved = append(res.Preserved, TrashOutcome{Path: it.Path, Size: it.Size, Reason: msg})
			continue
		}
		_ = w.Append(OpEntry{Kind: "trash", From: it.Path, Size: it.Size, Note: it.KindLabel})
		res.Sent = append(res.Sent, TrashOutcome{Path: it.Path, Size: it.Size})
		res.SentBytes += it.Size
		js.mu.Lock()
		it.Sent, it.Selectable = true, false
		it.Reason = "Enviado à Lixeira."
		js.mu.Unlock()
	}
	return nil
}

// buildJunkScript gera o script com os caminhos fixos (nada vem da interface)
// e confere cada arquivo antes de mandá-lo para a Lixeira.
func buildJunkScript(items []*JunkItem, resultFile string) string {
	var b strings.Builder
	b.WriteString("# Raio-X do Disco: arquivos inúteis protegidos para a Lixeira\n")
	b.WriteString(psPrelude)
	b.WriteString("$out = " + psq(resultFile) + "\n")
	b.WriteString(`function Send-Junk($id, $path, $size, $ticks) {
  try {
    $f = Get-Item -LiteralPath $path -Force -ErrorAction Stop
  } catch { Add-Res $id $false 'O arquivo não existe mais.' ''; return }
  if ($f.PSIsContainer -or ($f.Attributes -band [IO.FileAttributes]::ReparsePoint)) { Add-Res $id $false 'O arquivo foi trocado por um link ou por uma pasta.' ''; return }
  if ($f.Length -ne $size -or $f.LastWriteTimeUtc.Ticks -ne $ticks) { Add-Res $id $false 'O arquivo mudou depois da busca; foi preservado.' ''; return }
  try {
    Send-RxBin $path
    Add-Res $id $true '' ''
  } catch { Add-Res $id $false $_.Exception.Message '' }
}
`)
	for _, it := range items {
		ticks := it.mod/100 + ticksEpoch
		fmt.Fprintf(&b, "Send-Junk %s %s %d %d\n", psq(it.ID), psq(it.Path), it.Size, ticks)
	}
	b.WriteString("Save-Res $out\n")
	return b.String()
}
