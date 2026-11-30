package core

// Scripts com administrador: o Raio-X grava o script em %APPDATA%, que o
// próprio usuário (ou um programa dele) consegue alterar. Para que ninguém
// troque o script entre a gravação e o "Sim" no aviso do Windows, a janela de
// administrador não roda o arquivo direto: ela lê os bytes, confere a
// impressão digital (SHA-256) que o Raio-X anotou ao gravar e roda exatamente
// esses bytes, da memória. O que é conferido é o que roda.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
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

// elevatedLoader monta o carregador (para -EncodedCommand) que confere o
// script e o roda da memória.
func elevatedLoader(script, hash string) (string, error) {
	if hash == "" {
		return "", errors.New("o script não foi preparado pelo Raio-X; por segurança, nada foi executado")
	}
	src := "$ErrorActionPreference = 'Stop'\n" +
		"$b = [IO.File]::ReadAllBytes(" + psq(script) + ")\n" +
		"$h = [BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash($b)).Replace('-', '')\n" +
		"if ($h -ne '" + hash + "') { exit " + strconv.Itoa(exitScriptChanged) + " }\n" +
		"$t = [Text.Encoding]::UTF8.GetString($b).TrimStart([char]0xFEFF)\n" +
		"$ErrorActionPreference = 'Continue'\n" +
		"& ([scriptblock]::Create($t))\n"
	u := utf16.Encode([]rune(src))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		b[2*i], b[2*i+1] = byte(c), byte(c>>8)
	}
	return base64.StdEncoding.EncodeToString(b), nil
}
