package main

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type rhPackIndex struct {
	Digest   string            `json:"digest"`
	Sizes    map[string]int64  `json:"sizes"`
	Versions map[string]string `json:"versions"`
}

func rhIndexPath(digest string) string {
	sum, ok := strings.CutPrefix(digest, "sha256:")
	if !ok || len(sum) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(sum); err != nil {
		return ""
	}
	return homePath(filepath.Join("cache", "raidhelper-v1", sum+".json"))
}

func (idx rhPackIndex) valid(digest string) bool {
	if digest == "" || idx.Digest != digest || idx.Sizes == nil || idx.Versions == nil {
		return false
	}
	for _, size := range idx.Sizes {
		if size <= 0 {
			return false
		}
	}
	for _, p := range siblingPacks {
		if idx.Sizes[p.code] > 0 && idx.Versions[p.code] == "" {
			return false
		}
	}
	return true
}

func (a *rhArchive) useIndex(data []byte) bool {
	var idx rhPackIndex
	if json.Unmarshal(data, &idx) != nil || !idx.valid(a.full.Digest) {
		return false
	}
	a.packs, a.vers = idx.Sizes, idx.Versions
	return true
}

func (a *rhArchive) releaseIndex(body string) {
	if _, rest, ok := strings.Cut(body, "<!-- manacode-rh-v1 "); ok {
		if data, _, closed := strings.Cut(rest, " -->"); closed {
			a.useIndex([]byte(data))
		}
	}
}

func (a *rhArchive) cachedIndex() bool {
	path := rhIndexPath(a.full.Digest)
	if path == "" {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && a.useIndex(data)
}

func (a *rhArchive) saveIndex() {
	idx := rhPackIndex{Digest: a.full.Digest, Sizes: a.packs, Versions: a.vers}
	if path := rhIndexPath(a.full.Digest); path != "" && idx.valid(a.full.Digest) {
		if b, err := json.Marshal(idx); err == nil {
			_ = writeFile(path, b)
		}
	}
}
