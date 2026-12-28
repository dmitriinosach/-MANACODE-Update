package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRHIndexUpdates(t *testing.T) {
	stubUserConfig(t)
	stubGame(t, false)
	_, dir := layout(t)
	rh := raidHelper(dir)
	name := zipName("v1.2.0")
	data := rhZip(t, "1.2.0", "ICC", "Lead", "Tactics")
	rel := relWith("v1.2.0", false, name, liteName("v1.2.0"))
	rel.Assets[0].Digest = fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	rel.Body = "Notes\r\n<!-- manacode-rh-v1 {\"digest\":\"" + rel.Assets[0].Digest + "\",\"sizes\":{\"ICC\":123,\"Lead\":55,\"Tactics\":202},\"versions\":{\"Tactics\":\"1.2.0\"}} -->\r\n"
	srv, hits := releaseServerHits(t, []ghRelease{rel}, map[string][]byte{name: data, liteName("v1.2.0"): rhZip(t, "1.2.0")})
	rh.repo = srv.URL + "/releases"
	o := checkOther(rh, false)
	arch, ok := o.archive(true)
	arch.probe()
	if !ok || arch.packs["ICC"] != 123 || arch.vers["Tactics"] != "1.2.0" {
		t.Fatal(arch)
	}
	if p := planRH(o, arch, true, map[string]bool{}, true); !liteURL(p.zip) {
		t.Fatal("expected Lite", p)
	}
	if hits.ranged(name)+hits.get(name) != 0 {
		t.Fatal("preview requested a ZIP")
	}
	writeToc(t, rh.folder, "1.1.0")
	var st autoConfig
	if !checkRH(dir, rh, false, &st) || len(st.Pending) != 1 || !strings.HasSuffix(st.Pending[0].Zip, name) {
		t.Fatal(st.Pending)
	}
	if hits.ranged(name)+hits.get(name) != 0 {
		t.Fatal("queued update requested a ZIP")
	}
	installPending(filepath.Dir(rh.folder), &st, &counter{})
	for _, code := range []string{"ICC", "Lead", "Tactics"} {
		if packAddon(rh.folder, code).localVersion() != "1.2.0" {
			t.Fatal("missing", code)
		}
	}
	for i := 0; i < 6; i++ {
		if !checkRH(dir, rh, false, &st) || len(st.Pending) != 0 {
			t.Fatal("unexpected update", st.Pending)
		}
	}
	if hits.ranged(name) != 0 || hits.get(name) != 1 {
		t.Fatalf("Full GET=%d Range=%d", hits.get(name), hits.ranged(name))
	}
}

func TestRHIndexFallback(t *testing.T) {
	hits, rh := packEnv(t)
	o := checkOther(rh, false)
	a, _ := o.archive(true)
	name := a.full.Name
	a.full.Digest = "sha256:" + strings.Repeat("1", 64)
	for _, body := range []string{"<!-- manacode-rh-v1 { -->", "<!-- manacode-rh-v1 {\"digest\":\"wrong\",\"sizes\":{},\"versions\":{}} -->"} {
		a.releaseIndex(body)
		if a.packs != nil {
			t.Fatal("accepted invalid index")
		}
	}
	b := a
	a.probe()
	n := hits.ranged(name)
	b.probe()
	if n == 0 || hits.ranged(name) != n || b.packs["ICC"] == 0 {
		t.Fatal("failed to reuse cached index")
	}
	b.packs = nil
	b.full.Digest = "sha256:" + strings.Repeat("2", 64)
	b.probe()
	if hits.ranged(name) <= n || b.packs["ICC"] == 0 {
		t.Fatal("stale cache after asset replacement")
	}
	if rhIndexPath("sha256:"+strings.Repeat("../", 21)+"1") != "" {
		t.Fatal("invalid cache path")
	}
}

func TestRHReleaseIndexFromZip(t *testing.T) {
	path := os.Getenv("RH_INDEX_ZIP")
	if path == "" {
		t.Skip("set RH_INDEX_ZIP and RH_INDEX_BODY to check a built archive")
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a := archiveOf(ghRelease{Body: os.Getenv("RH_INDEX_BODY"), Assets: []releaseAsset{{Name: filepath.Base(path), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data))}}})
	if !reflect.DeepEqual(a.packs, packSizes(z.File)) || !reflect.DeepEqual(a.vers, siblingVersions(z.File)) {
		t.Fatalf("index does not match ZIP: %v %v", a.packs, a.vers)
	}
	stubUserConfig(t)
	stubGame(t, false)
	_, dir := layout(t)
	rh := raidHelper(dir)
	const version = "1.23.0"
	name := filepath.Base(path)
	rel := relWith("v"+version, false, name)
	rel.Body = os.Getenv("RH_INDEX_BODY")
	rel.Assets[0].Digest = a.full.Digest
	srv, hits := releaseServerHits(t, []ghRelease{rel}, map[string][]byte{name: data})
	rh.repo = srv.URL + "/releases"
	writeToc(t, rh.folder, "1.22.0")
	var st autoConfig
	if !checkRH(dir, rh, false, &st) || len(st.Pending) != 1 {
		t.Fatal("update not queued", st.Pending)
	}
	installPending(filepath.Dir(rh.folder), &st, &counter{})
	if rh.localVersion() != version {
		t.Fatal("main addon not updated")
	}
	for _, p := range rhPacks() {
		want := version
		if p.sibling {
			want = a.vers[p.code]
		}
		if got := packAddon(rh.folder, p.code).localVersion(); got != want {
			t.Fatalf("%s version=%q, want %q", p.code, got, want)
		}
	}
	for i := 0; i < 6; i++ {
		if !checkRH(dir, rh, false, &st) || len(st.Pending) != 0 {
			t.Fatal("unexpected update", st.Pending)
		}
	}
	t.Logf("real ZIP, installation + 6 rechecks: Full GET=%d Range=%d", hits.get(name), hits.ranged(name))
	if hits.ranged(name) != 0 || hits.get(name) != 1 {
		t.Fatal("unexpected ZIP access")
	}
}
