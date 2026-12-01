package core

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2.4.0", "2.4.0", 0},
		{"v2.4.1", "2.4.0", 1},
		{"2.3.5", "2.4.0", -1},
		{"2.10.0", "2.9.9", 1},
		{"3", "2.99.99", 1},
		{"2.4", "2.4.0", 0},
		{"2.5.0-beta", "2.4.0", 1},
		{"", "2.4.0", -1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestReleaseInfo(t *testing.T) {
	r := ghRelease{TagName: "v2.5.0", Name: "Raio-X 2.5.0", HTMLURL: "https://x", Body: " notas \n", PublishedAt: time.UnixMilli(1000)}
	got := releaseInfo("2.4.0", r, "gh")
	if !got.Newer || got.Latest != "2.5.0" || got.Notes != "notas" || got.Published != 1000 || got.Source != "gh" {
		t.Fatalf("%+v", got)
	}
	if releaseInfo("2.5.0", r, "web").Newer {
		t.Fatal("a mesma versão não é mais nova")
	}
}

// Consulta de verdade (rede); só roda com RAIOX_NET_TEST=1.
func TestCheckUpdateLive(t *testing.T) {
	if os.Getenv("RAIOX_NET_TEST") != "1" {
		t.Skip("defina RAIOX_NET_TEST=1 para consultar o GitHub")
	}
	info, err := CheckUpdate(context.Background(), "2.4.0")
	t.Logf("%+v err=%v", info, err)
	if err != nil {
		t.Fatal(err)
	}
}
