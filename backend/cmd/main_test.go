package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheRegulars/website/backend/pkg/rcon"
)

// useTestData makes the handlers serve the given maps, each with a record.
func useTestData(t *testing.T, mapNames ...string) {
	t.Helper()
	dir := t.TempDir()
	file, err := os.Create(filepath.Join(dir, "maps.pk3"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	pk3 := zip.NewWriter(file)
	var records strings.Builder
	records.WriteString("8192\n")
	for i, name := range mapNames {
		if _, err := pk3.Create("maps/" + name + ".bsp"); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&records, "\\%s/captimerecord/time\\%d\\%[1]s/captimerecord/netname\\%%5e1player\n", name, 10+i)
	}
	if err := pk3.Close(); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(dir, "server.db")
	if err := os.WriteFile(db, []byte(records.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	oldConfig, oldMaps := config.Load(), mapsState
	t.Cleanup(func() {
		config.Store(oldConfig)
		mapsState = oldMaps
	})
	config.Store(&Config{
		Servers: map[string]rcon.ServerConfig{"test": {}},
		GameDB:  []string{db},
		GameDIR: []string{dir},
	})
	mapsState = &MapsState{gameDirs: func() []string { return getConfig().GameDIR }}
}

func TestEtagIsStable(t *testing.T) {
	var names []string
	for i := range 20 {
		names = append(names, fmt.Sprintf("map%d", i))
	}
	useTestData(t, names...)
	for _, path := range []string{"/maps", "/records"} {
		first := get(t, path)
		if got := strings.Count(first.Body.String(), "map"); got != len(names) {
			t.Errorf("%s: got %d maps", path, got)
		}
		for range 10 {
			if got := get(t, path).Header().Get("ETag"); got != first.Header().Get("ETag") {
				t.Errorf("%s: ETag changed from %s to %s", path, first.Header().Get("ETag"), got)
				break
			}
		}
	}
}
