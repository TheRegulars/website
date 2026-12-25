package main

import (
	"archive/zip"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheRegulars/website/backend/pkg/rcon"
)

func writePk3(t *testing.T, path string, mapNames ...string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	pk3 := zip.NewWriter(file)
	for _, name := range mapNames {
		if _, err := pk3.Create("maps/" + name + ".bsp"); err != nil {
			t.Fatal(err)
		}
	}
	if err := pk3.Close(); err != nil {
		t.Fatal(err)
	}
}

// useTestData makes the handlers serve the given maps, each with a record and two ranked players.
func useTestData(t *testing.T, mapNames ...string) {
	t.Helper()
	dir := t.TempDir()
	writePk3(t, filepath.Join(dir, "maps.pk3"), mapNames...)
	var records strings.Builder
	records.WriteString("8192\n\\/uid2name/secret/+1=\\%5e2renamed\\/uid2name/secret/+2=\\second\n")
	for i, name := range mapNames {
		fmt.Fprintf(&records, "\\%s/captimerecord/time\\%d\\%[1]s/captimerecord/netname\\%%5e1player\n", name, 10+i)
		for place := 1; place <= 2; place++ {
			fmt.Fprintf(&records, "\\%s/ctf100record/time%d\\%d\\%[1]s/ctf100record/crypto_idfp%[2]d\\secret%%2F%%2B%[2]d%%3D\n",
				name, place, (10+i)*100+(place-1)*5)
		}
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
	for _, path := range []string{"/maps", "/records", "/records/ctf"} {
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

func TestRecordsWithInvalidUTF8(t *testing.T) {
	useTestData(t, "dance")
	db := `8192
\/uid2name/secret\%ffsecond\dance/ctf100record/time1\1050\dance/ctf100record/crypto_idfp1\secret
\dance/captimerecord/time\10\dance/captimerecord/netname\fir%ffst
`
	if err := os.WriteFile(getConfig().GameDB[0], []byte(db), 0o644); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/records":     `{"dance":{"name":"fir�st","val":10}}`,
		"/records/ctf": `{"dance":[{"name":"fir�st","val":10},{"name":"�second","val":10.5}]}`,
	} {
		if w := get(t, path); w.Code != http.StatusOK || w.Body.String() != want {
			t.Errorf("%s: got %d %s, want %s", path, w.Code, w.Body, want)
		}
	}
}

// useTestServer makes the handlers use one game server, which sends the given output for each rcon command.
func useTestServer(t *testing.T, outputs map[string]string) {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		buf := make([]byte, rcon.XonMSS)
		for {
			n, addr, err := conn.ReadFrom(buf)
			if err != nil {
				return // closed
			}
			command := strings.TrimPrefix(string(buf[:n]), rcon.QHeader+"rcon password ")
			conn.WriteTo([]byte(rcon.RconResponseHeader+outputs[command]), addr)
		}
	}()
	oldConfig := config.Load()
	t.Cleanup(func() {
		config.Store(oldConfig)
		conn.Close()
	})
	config.Store(&Config{Servers: map[string]rcon.ServerConfig{
		"test": {Server: "127.0.0.1", Port: conn.LocalAddr().(*net.UDPAddr).Port, RconPassword: "password"},
	}})
}

func TestServersWithInvalidUTF8(t *testing.T) {
	useTestServer(t, map[string]string{
		"sv_public\x00status 1": `"sv_public" is "1" ["1"]
host:     Test server
version:  Xonotic build 12:58:11 Oct  6 2019 - (gamename Xonotic)
protocol: 3504 (DP7)
map:      dance
timing:   0.3% CPU, 0.00% lost, offset avg 0.0ms, max 0.1ms, sdev 0.0ms
players:  1 active (24 max)

^2IP                                             %pl ping  time   frags  no   name
^7127.0.0.1:39707                                  0   68  1:30:21      1  #2   status` + "\xff\n",
		"prvm_globalget server worldstatus": "ctf:git:P19:S11:F3:TINVALID:Mmod\xff::caps!!:caps!!:5:0:14:0\n",
		"sv_cmd printstats": ":status:ctf_dance:122\n:labels:player:score!!\n" +
			":player:see-labels:40:118:5:2:scores\xff\n:labels:teamscores:caps!!\n:teamscores:see-labels:1:5\n:end\n",
	})
	status, info, scores := `"name":"status�"`, `"mod_name":"mod�"`, `"name":"scores�"`
	for path, want := range map[string][]string{
		"/servers/test":        {status, info, scores},
		"/servers/test/status": {status},
		"/servers/test/info":   {info},
		"/servers/test/scores": {scores},
	} {
		w := get(t, path)
		if w.Code != http.StatusOK {
			t.Errorf("%s: got %d %s", path, w.Code, w.Body)
			continue
		}
		for _, field := range want {
			if !strings.Contains(w.Body.String(), field) {
				t.Errorf("%s: no %s in %s", path, field, w.Body)
			}
		}
	}
}
