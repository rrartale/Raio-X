package core

// Scripts com administrador: o Raio-X grava o script em %APPDATA%, que o
// próprio usuário (ou um programa dele) consegue alterar. Para que ninguém
// troque o script entre a gravação e o "Sim" no aviso do Windows, a janela de
// administrador primeiro trava o arquivo (ninguém mais grava, renomeia ou
// apaga), confere a impressão digital (SHA-256) que o Raio-X anotou ao gravar
// e só então roda o arquivo, ainda travado. O que é conferido é o que roda.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// exitScriptChanged é o código de saída do carregador quando o script mudou.
const exitScriptChanged = 7531

var (
	scriptHashMu sync.Mutex
	scriptHashes = map[string]string{} // caminho (minúsculo) -> SHA-256 em hexa
)

func scriptKey(path string) string { return strings.ToLower(filepath.Clean(path)) }

// rememberScript anota a impressão digital do conteúdo que foi gravado.
func rememberScript(path string, content []byte) {
	sum := sha256.Sum256(content)
	scriptHashMu.Lock()
	scriptHashes[scriptKey(path)] = strings.ToUpper(hex.EncodeToString(sum[:]))
	scriptHashMu.Unlock()
}

// scriptHash devolve a impressão digital anotada ("" se o script não foi
// gravado por writeScript nesta execução).
func scriptHash(path string) string {
	scriptHashMu.Lock()
	defer scriptHashMu.Unlock()
	return scriptHashes[scriptKey(path)]
}

// elevatedLoader monta o carregador (texto simples, para -Command) que abre o
// script só para leitura e sem deixar ninguém mais gravar, renomear ou apagar
// o arquivo, confere a impressão digital e roda o próprio arquivo enquanto ele
// continua travado. Assim o que foi conferido é o que roda.
//
// Antes o carregador ia codificado (-EncodedCommand) e montava o código na
// memória; o Kaspersky trata esse padrão como ataque e encerrava o Raio-X.
func elevatedLoader(script, hash string) (string, error) {
	if hash == "" {
		return "", errors.New("o script não foi preparado pelo Raio-X; por segurança, nada foi executado")
	}
	return "$ErrorActionPreference = 'Stop'; $p = " + psq(script) + "; " +
		"$f = [IO.File]::Open($p, 'Open', 'Read', 'Read'); " +
		"try { " +
		"$h = [BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash($f)).Replace('-', ''); " +
		"if ($h -ne '" + hash + "') { exit " + strconv.Itoa(exitScriptChanged) + " }; " +
		"$ErrorActionPreference = 'Continue'; & $p " +
		"} finally { $f.Dispose() }", nil
}

// elevatedParams são os parâmetros do PowerShell para rodar o carregador.
func elevatedParams(loader string) string {
	return `-NoProfile -NonInteractive -ExecutionPolicy Bypass -WindowStyle Hidden -Command "` + loader + `"`
}
