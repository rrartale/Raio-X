package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Tipos fixos: o registro do Windows às vezes associa .js a text/plain.
var assetTypes = map[string]string{
	".js":   "text/javascript; charset=utf-8",
	".mjs":  "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".svg":  "image/svg+xml",
	".json": "application/json",
}

// compressedAssets entrega os arquivos que o build gravou comprimidos
// (arquivo.js.gz): o executável guarda só a versão comprimida, cerca de um
// terço do tamanho, e a descomprime na primeira leitura (fica em memória).
// O resto segue pelo servidor de arquivos padrão do Wails.
func compressedAssets(all fs.FS, dir string) http.Handler {
	fallback := application.AssetFileServerFS(all)
	root, err := fs.Sub(all, dir)
	if err != nil {
		return fallback
	}
	var mu sync.Mutex
	cache := map[string][]byte{}
	load := func(p string) ([]byte, bool) {
		mu.Lock()
		defer mu.Unlock()
		if b, ok := cache[p]; ok {
			return b, true
		}
		f, err := root.Open(p + ".gz")
		if err != nil {
			return nil, false
		}
		defer f.Close()
		zr, err := gzip.NewReader(f)
		if err != nil {
			return nil, false
		}
		b, err := io.ReadAll(zr)
		if err != nil {
			return nil, false
		}
		cache[p] = b
		return b, true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if ct, ok := assetTypes[path.Ext(p)]; ok {
			if b, ok := load(p); ok {
				h := w.Header()
				h.Set("Content-Type", ct)
				h.Set("Content-Length", strconv.Itoa(len(b)))
				h.Set("Cache-Control", "no-cache")
				w.WriteHeader(http.StatusOK)
				if r.Method != http.MethodHead {
					_, _ = io.Copy(w, bytes.NewReader(b))
				}
				return
			}
		}
		fallback.ServeHTTP(w, r)
	})
}
