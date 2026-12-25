package main

import (
	"fmt"
	gomaps "maps" // maps is a handler
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// gamedb has the entries of a test database.
type gamedb map[string]string

func (db gamedb) record(mapname, name, seconds string) gamedb {
	db[mapname+"/captimerecord/netname"] = name
	db[mapname+"/captimerecord/time"] = seconds
	return db
}

func (db gamedb) rank(mapname string, place int, uid, name, hundredths string) gamedb {
	db[fmt.Sprintf("%s/ctf100record/time%d", mapname, place)] = hundredths
	db[fmt.Sprintf("%s/ctf100record/crypto_idfp%d", mapname, place)] = uid
	db["/uid2name/"+uid] = name
	return db
}

// write saves the entries in random order.
func (db gamedb) write(t *testing.T, path string) {
	t.Helper()
	keys := slices.Collect(gomaps.Keys(db))
	rand.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
	content := "8192\n"
	for _, key := range keys {
		// escape everything, the game does it for all special characters
		content += "\\" + key + "\\"
		for _, b := range []byte(db[key]) {
			content += fmt.Sprintf("%%%02X", b)
		}
		content += "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func rankingsOf(t *testing.T, mapNames []string, dbs ...gamedb) Rankings {
	t.Helper()
	var files []string
	for i, db := range dbs {
		files = append(files, filepath.Join(t.TempDir(), fmt.Sprintf("server%d.db", i)))
		db.write(t, files[i])
	}
	set := make(map[string]struct{})
	for _, name := range mapNames {
		set[name] = struct{}{}
	}
	rankings, err := (&RankingsState{read: readRankings}).Top(files, set)
	if err != nil {
		t.Fatal(err)
	}
	return rankings
}

func TestRankings(t *testing.T) {
	for _, tc := range []struct {
		name string
		dbs  []gamedb
		want []RecordItem
	}{
		{"merge changes places", []gamedb{
			gamedb{}.rank("m", 1, "a", "A", "200").rank("m", 2, "b", "B", "400"),
			gamedb{}.rank("m", 1, "c", "C", "300").rank("m", 2, "d", "D", "500"),
		}, []RecordItem{{"A", 2}, {"C", 3}, {"B", 4}, {"D", 5}}},
		{"best time of a player, name from that server", []gamedb{
			gamedb{}.rank("m", 1, "a", "Old name", "300").rank("m", 2, "b", "B", "301"),
			gamedb{}.rank("m", 1, "a", "New name", "250"),
		}, []RecordItem{{"New name", 2.5}, {"B", 3.01}}},
		{"unsorted places with duplicates", []gamedb{
			gamedb{}.rank("m", 1, "a", "A", "300").rank("m", 2, "b", "B", "125").rank("m", 3, "b", "B", "125").
				rank("m", 4, "a", "A", "400"),
		}, []RecordItem{{"B", 1.25}, {"A", 3}}},
		{"equal times keep the order of files and places", []gamedb{
			gamedb{}.rank("m", 1, "a", "A", "200").rank("m", 2, "b", "B", "200"),
			gamedb{}.rank("m", 1, "c", "C", "200").rank("m", 2, "d", "D", "200"),
		}, []RecordItem{{"A", 2}, {"B", 2}, {"C", 2}, {"D", 2}}},

		{"only a record", []gamedb{gamedb{}.record("m", "^1A", "2.125000")}, []RecordItem{{"^1A", 2.13}}},
		{"record is the first place", []gamedb{
			gamedb{}.record("m", "Former name", "2.004999").rank("m", 1, "a", "A", "200"),
		}, []RecordItem{{"A", 2}}},
		{"half a hundredth is rounded up", []gamedb{
			gamedb{}.record("m", "Former name", "2.125000").rank("m", 1, "a", "A", "213"),
		}, []RecordItem{{"A", 2.13}}},
		{"half that is not exact in binary is rounded up", []gamedb{
			gamedb{}.record("m", "Former name", "2.135000").rank("m", 1, "a", "A", "214"),
		}, []RecordItem{{"A", 2.14}}},
		{"less than half is rounded down", []gamedb{
			gamedb{}.record("m", "R", "2.124900").rank("m", 1, "a", "A", "213"),
		}, []RecordItem{{"R", 2.12}, {"A", 2.13}}},
		{"slower record is ignored", []gamedb{
			gamedb{}.record("m", "R", "2.500000").rank("m", 1, "a", "A", "213"),
		}, []RecordItem{{"A", 2.13}}},
		{"record of the second of two equal places", []gamedb{
			gamedb{}.record("m", "^3B", "2.001000").rank("m", 1, "a", "A", "200").rank("m", 2, "b", "^1B", "200"),
			gamedb{}.record("m", "C", "2.002000").rank("m", 1, "c", "C", "200"),
		}, []RecordItem{{"^1B", 2}, {"C", 2}, {"A", 2}}},
		{"record matches two equal places", []gamedb{
			gamedb{}.record("m", "Alex", "2.001000").rank("m", 1, "x", "X", "200").
				rank("m", 2, "a", "^1Alex", "200").rank("m", 3, "b", "^2Alex", "200"),
		}, []RecordItem{{"^1Alex", 2}, {"X", 2}, {"^2Alex", 2}}},
		{"nameless record of equal places", []gamedb{
			gamedb{}.record("m", "^1", "2.001000").rank("m", 1, "a", "A", "200").rank("m", 2, "b", "", "200"),
		}, []RecordItem{{"A", 2}, {unregisteredName, 2}}},
		{"exact time decides between servers", []gamedb{
			gamedb{}.record("m", "A", "2.004990").rank("m", 1, "a", "A", "200"),
			gamedb{}.record("m", "B", "2.004950").rank("m", 1, "b", "B", "201"),
		}, []RecordItem{{"B", 2}, {"A", 2}}},

		{"record hides one player with its name", []gamedb{
			gamedb{}.record("m", "Alex", "2.000000").rank("m", 1, "a", "^1Alex", "210").rank("m", 2, "b", "^2Alex", "220"),
		}, []RecordItem{{"Alex", 2}, {"^2Alex", 2.2}}},
		{"hidden player stays hidden under another name", []gamedb{
			gamedb{}.record("m", "Alex", "2.000000").rank("m", 1, "a", "Alex", "210"),
			gamedb{}.rank("m", 1, "a", "Renamed", "220").rank("m", 2, "b", "B", "230"),
		}, []RecordItem{{"Alex", 2}, {"B", 2.3}}},
		{"record is slower than a player with its name", []gamedb{
			gamedb{}.record("m", "Alex", "2.000000"),
			gamedb{}.rank("m", 1, "a", "^xF80Alex", "190"),
		}, []RecordItem{{"^xF80Alex", 1.9}}},
		{"same record name on two servers", []gamedb{
			gamedb{}.record("m", "Alex", "2.100000"),
			gamedb{}.record("m", "^1Alex", "2.000000"),
		}, []RecordItem{{"^1Alex", 2}}},
		{"empty names never match", []gamedb{
			gamedb{}.record("m", "", "2.000000").rank("m", 1, "a", "", "210").rank("m", 2, "b", "", "220"),
			gamedb{}.record("m", "^1", "2.050000").rank("m", 1, "c", "^2", "230"),
		}, []RecordItem{{unregisteredName, 2}, {"^1", 2.05}, {unregisteredName, 2.1}, {unregisteredName, 2.2}, {"^2", 2.3}}},
		{"escaped carets are not color codes", []gamedb{
			gamedb{}.record("m", "^^1Alex", "2.000000").rank("m", 1, "b", "^^2Alex", "210").rank("m", 2, "a", "^3^^1Alex", "220"),
		}, []RecordItem{{"^^1Alex", 2}, {"^^2Alex", 2.1}}},
		{"special characters in the ID and the name", []gamedb{
			gamedb{}.rank("m", 1, "/a+b/c=", `^1+\%/ ★`, "210"),
		}, []RecordItem{{`^1+\%/ ★`, 2.1}}},

		{"bad times", []gamedb{
			gamedb{}.record("m", "R", "NaN").rank("m", 1, "z", "Z", "0").rank("m", 2, "n", "N", "-5").
				rank("m", 3, "w", "W", "abc").rank("m", 4, "f", "F", "1.5").rank("m", 5, "", "E", "100").
				rank("m", 6, "a", "A", "300"),
			gamedb{}.record("m", "R", "-1"),
			gamedb{}.record("m", "R", "+Inf"),
			gamedb{}.record("m", "R", "0.000000"),
			gamedb{}.record("m", "R", "abc"),
			gamedb{"m/captimerecord/netname": "R", "m/ctf100record/speed/speed": "1", "m/ctf100record/time": "2"},
		}, []RecordItem{{"A", 3}}},
		{"no valid times", []gamedb{gamedb{}.record("m", "R", "NaN").rank("m", 1, "z", "Z", "0")}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// other entries must not affect the map, and it must not affect them
			tc.dbs = append(tc.dbs, gamedb{}.rank("other", 1, "o", "O", "100").rank("removed", 1, "o", "O", "100"))
			// the entries are in random order every time
			for range 10 {
				got := rankingsOf(t, []string{"m", "other", "unplayed"}, tc.dbs...)
				if !slices.Equal(got["m"], tc.want) {
					t.Fatalf("got %v, want %v", got["m"], tc.want)
				}
				want := []string{"m", "other"}
				if tc.want == nil {
					want = []string{"other"}
				}
				if names := slices.Sorted(gomaps.Keys(got)); !slices.Equal(names, want) {
					t.Fatalf("got maps %q, want %q", names, want)
				}
			}
		})
	}
}

func TestRankingsLimit(t *testing.T) {
	// 5 of the first 20 times are of players who are faster on the other server,
	// places 20 and 21 of the result have equal times
	first, second := gamedb{}, gamedb{}
	var want []RecordItem
	for i := 1; i <= 5; i++ {
		first.rank("m", i, fmt.Sprint("p", i), "Slow", fmt.Sprint(200+i))
		second.rank("m", i, fmt.Sprint("p", i), fmt.Sprint("P", i), fmt.Sprint(100+i))
		want = append(want, RecordItem{fmt.Sprint("P", i), float64(100+i) / 100})
	}
	for i := 6; i <= 30; i++ {
		hundredths := 200 + i
		if i > 20 {
			hundredths--
		}
		first.rank("m", i, fmt.Sprint("p", i), fmt.Sprint("P", i), fmt.Sprint(hundredths))
		if i <= 20 {
			want = append(want, RecordItem{fmt.Sprint("P", i), float64(hundredths) / 100})
		}
	}
	for range 10 {
		if got := rankingsOf(t, []string{"m"}, first, second)["m"]; !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestRankingsCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.db")
	mapsSet := map[string]struct{}{"m": {}}
	reads := 0
	rewrites := 0 // how many times to change the file while it's being read
	state := &RankingsState{read: func(filePath string) (map[string][]rankedTime, error) {
		reads++
		rankings, err := readRankings(filePath)
		if rewrites > 0 {
			rewrites--
			gamedb{}.rank("m", 1, "a", "Rewritten"+strings.Repeat("!", reads), "100").write(t, path)
		}
		return rankings, err
	}}
	check := func(name string, wantReads int) {
		t.Helper()
		reads = 0
		for range 3 {
			got, err := state.Top([]string{path}, mapsSet)
			if err != nil {
				t.Fatal(err)
			}
			if len(got["m"]) != 1 || got["m"][0].Name != name {
				t.Errorf("got %v, want %s", got, name)
			}
		}
		if reads != wantReads {
			t.Errorf("%s: %d reads, want %d", name, reads, wantReads)
		}
	}

	gamedb{}.rank("m", 1, "a", "First", "200").write(t, path)
	check("First", 1)
	gamedb{}.rank("m", 1, "a", "Another size", "200").write(t, path)
	check("Another size", 1)
	// same size, only the modification time tells that it's different
	gamedb{}.rank("m", 1, "a", "Another time", "200").write(t, path)
	if err := os.Chtimes(path, time.Time{}, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	check("Another time", 1)

	gamedb{}.rank("m", 1, "a", "Outdated", "200").write(t, path)
	rewrites = 1
	check("Rewritten!", 2)

	gamedb{}.rank("m", 1, "a", "Outdated", "200").write(t, path)
	rewrites = 2
	if got, err := state.Top([]string{path}, mapsSet); err == nil {
		t.Errorf("got %v from a file that keeps changing", got)
	}
}

func TestCtfRecordsUsesConfigSnapshot(t *testing.T) {
	useTestData(t, "dance")
	// as if the config was reloaded after the handler took it
	mapsState.gameDirs = func() []string { return nil }
	if got := get(t, "/records/ctf").Body.String(); !strings.Contains(got, "dance") {
		t.Errorf("got %s", got)
	}
}

func TestCtfRecordsNewMap(t *testing.T) {
	useTestData(t, "dance")
	gamedb{}.rank("dance", 1, "a", "A", "200").rank("added", 1, "a", "A", "300").write(t, getConfig().GameDB[0])
	if got := get(t, "/records/ctf").Body.String(); got != `{"dance":[{"name":"A","val":2}]}` {
		t.Errorf("got %s", got)
	}
	writePk3(t, filepath.Join(getConfig().GameDIR[0], "added.pk3"), "added")
	want := `{"added":[{"name":"A","val":3}],"dance":[{"name":"A","val":2}]}`
	if got := get(t, "/records/ctf").Body.String(); got != want {
		t.Errorf("got %s", got)
	}
}

func TestCtfRecordsError(t *testing.T) {
	useTestData(t, "dance")
	path := getConfig().GameDB[0]
	getConfig().GameDB = append(getConfig().GameDB, path+".missing")
	w := get(t, "/records/ctf")
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), filepath.Dir(path)) {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

func TestCtfRecordsParallel(t *testing.T) {
	useTestData(t, "map1", "map2", "map3")
	want := get(t, "/records/ctf").Body.String()
	rankingsState.cache.Clear()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if got := get(t, "/records/ctf").Body.String(); got != want {
				t.Errorf("got %s, want %s", got, want)
			}
		})
	}
	wg.Wait()
}
