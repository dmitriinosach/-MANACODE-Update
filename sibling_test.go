package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeSiblingToc(t *testing.T, a otherAddon, ver string) {
	t.Helper()
	if err := os.MkdirAll(a.folder, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "## Interface: 30300\r\n## Version: " + ver + "\r\n"
	if err := os.WriteFile(filepath.Join(a.folder, a.name+".toc"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// «Тактика» в полном архиве Raid Helper: своя папка и версия; ставится только поверх старшей, не удаляется.
func TestSiblingTactics(t *testing.T) {
	stubGame(t, false)
	stubUserConfig(t)
	_, dir := layout(t)
	rh := raidHelper(dir)
	tac := packAddon(rh.folder, "Tactics")
	if want := filepath.Join(filepath.Dir(rh.folder), "ManaCode_Tactics"); tac.folder != want || tac.name != "ManaCode_Tactics" {
		t.Fatalf("папка «Тактики»: %s (%s), нужна %s", tac.folder, tac.name, want)
	}

	files := rhFiles("1.17.0")
	files["ManaCode_Tactics/ManaCode_Tactics.toc"] = "## Interface: 30300\r\n## Version: 0.5.0\r\n"
	files["ManaCode_Tactics/core/main.lua"] = "local t = 1\n"
	data := zipOf(t, files)
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if packSizes(zr.File)["Tactics"] == 0 {
		t.Fatal("размер «Тактики» в архиве не посчитан")
	}
	if v := siblingVersions(zr.File)["Tactics"]; v != "0.5.0" {
		t.Fatalf("версия «Тактики» в архиве: %q", v)
	}

	// стоит свежее архива — не трогаем
	writeSiblingToc(t, tac, "0.6.0")
	res, err := applyRH(rh, rhPlan{tag: "v1.17.0", install: []string{"Tactics"}}, data)
	if err != nil {
		t.Fatal(err)
	}
	if got := tac.localVersion(); got != "0.6.0" {
		t.Fatalf("свежую «Тактику» откатили до %s", got)
	}
	if !strings.Contains(res.text(), "не трогаю") {
		t.Fatalf("нет строки «не трогаю»: %q", res.text())
	}
	// стоит та же — тоже не трогаем
	writeSiblingToc(t, tac, "0.5.0")
	if res, _ = applyRH(rh, rhPlan{tag: "v1.17.0", install: []string{"Tactics"}}, data); !strings.Contains(res.text(), "не трогаю") {
		t.Fatalf("ту же версию переставили: %q", res.text())
	}
	// стоит старше — ставим версию из архива
	writeSiblingToc(t, tac, "0.4.0")
	if _, err = applyRH(rh, rhPlan{tag: "v1.17.0", install: []string{"Tactics"}}, data); err != nil {
		t.Fatal(err)
	}
	if got := tac.localVersion(); got != "0.5.0" {
		t.Fatalf("старую «Тактику» не обновили: %s", got)
	}
	if _, err := os.Stat(filepath.Join(tac.folder, "core", "main.lua")); err != nil {
		t.Fatal("файлы «Тактики» не легли")
	}

	// план: снятая галочка не удаляет; стоит та же — не ставим; старше — ставим
	o := otherRelease{addon: rh, local: "1.17.0", tag: "v1.17.0"}
	arch := rhArchive{tag: "v1.17.0", full: releaseAsset{URL: "https://example.invalid/full.zip"},
		packs: map[string]int64{"Tactics": 10}, vers: map[string]string{"Tactics": "0.5.0"}}
	if p := planRH(o, arch, false, map[string]bool{}, true); slices.Contains(p.remove, "Tactics") {
		t.Fatal("снятая галочка удаляет «Тактику»")
	}
	if p := planRH(o, arch, false, map[string]bool{"Tactics": true}, true); slices.Contains(p.install, "Tactics") {
		t.Fatal("план ставит ту же версию «Тактики»")
	}
	writeSiblingToc(t, tac, "0.4.0")
	if p := planRH(o, arch, false, map[string]bool{"Tactics": true}, true); !slices.Contains(p.install, "Tactics") {
		t.Fatal("план не ставит свежую «Тактику» поверх старой")
	}
	if p := pendingPlan(rh, "v1.17.0", "https://example.invalid/"+raidHelperName+"-v1.17.0.zip", map[string]bool{}); slices.Contains(p.remove, "Tactics") {
		t.Fatal("отложенный план удаляет «Тактику»")
	}

	// галочка по умолчанию включена, снятая и поставленная сохраняются
	if !wantedPacks(config{})["Tactics"] {
		t.Fatal("«Тактика» выключена по умолчанию")
	}
	var cfg config
	setPacks(&cfg, map[string]bool{"ICC": true})
	if w := wantedPacks(cfg); w["Tactics"] || !w["ICC"] {
		t.Fatalf("снятая галочка «Тактики» не сохранилась: %v", w)
	}
	setPacks(&cfg, map[string]bool{"Tactics": true, "ICC": true})
	if w := wantedPacks(cfg); !w["Tactics"] || !w["ICC"] {
		t.Fatalf("галочка «Тактики» не сохранилась: %v", w)
	}

	// удаление Raid Helper «Тактику» не уносит
	writeToc(t, rh.folder, "1.17.0")
	plan, err := planAddonRemoval(filepath.Dir(rh.folder), "rh")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range plan.folders {
		if strings.EqualFold(filepath.Base(f), "ManaCode_Tactics") {
			t.Fatal("удаление Raid Helper уносит «Тактику»")
		}
	}
}
