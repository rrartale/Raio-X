package main

import (
	"bytes"
	"compress/gzip"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestCompressedAssets(t *testing.T) {
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write([]byte("console.log('oi')"))
	zw.Close()
	fsys := fstest.MapFS{
		"frontend/dist/index.html":       {Data: []byte("<html></html>")},
		"frontend/dist/assets/app.js.gz": {Data: gz.Bytes()},
		"frontend/dist/assets/plain.css": {Data: []byte("body{}")},
	}
	h := compressedAssets(fsys, "frontend/dist")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/assets/app.js", nil))
	if rec.Code != 200 || rec.Body.String() != "console.log('oi')" || rec.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("js comprimido: %d %q %q", rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("Content-Encoding") != "" {
		t.Error("não deve mandar Content-Encoding")
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/assets/../../assets/app.js", nil))
	if rec.Body.String() != "console.log('oi')" {
		t.Error("caminho com .. deveria ser normalizado")
	}
}
