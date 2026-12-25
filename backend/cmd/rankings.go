package main

import (
	"cmp"
	"fmt"
	"log"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxPlaces        = 20
	ctfRankingInfix  = "/ctf100record/"
	uidNamePrefix    = "/uid2name/"
	unregisteredName = "^1Unregistered Player" // the game shows it for players without a saved name
)

// colorCodeRe also matches ^^, which is an escaped caret.
var colorCodeRe = regexp.MustCompile(`\^(?:(\^)|\d|x[0-9a-fA-F]{3})`)

// Rankings maps a map name to its best times, fastest first.
type Rankings = map[string][]RecordItem

// rankedTime is a time of one player on one server.
type rankedTime struct {
	name      string
	plainName string  // without color codes
	uid       string  // private, must not be served; empty for times that aren't in the ranking
	time      int     // hundredths of a second
	exact     float64 // seconds, infinity if unknown
	place     int
}

func compareTimes(a, b rankedTime) int {
	return cmp.Or(cmp.Compare(a.time, b.time), cmp.Compare(a.exact, b.exact))
}

// rankingData collects the entries of a gamedb, which are in no particular order.
type rankingData struct {
	records Records
	places  map[string]map[int]*rankedTime
	names   map[string]string // by uid
}

func updateRankings(key, value string, data *rankingData) {
	if uid, ok := strings.CutPrefix(key, uidNamePrefix); ok {
		data.names[uid] = value
		return
	}
	mapname, field, ok := strings.Cut(key, ctfRankingInfix)
	if !ok {
		updateRecords(key, value, data.records)
		return
	}
	number, isTime := strings.CutPrefix(field, "time")
	if !isTime {
		if number, ok = strings.CutPrefix(field, "crypto_idfp"); !ok {
			return
		}
	}
	place, err := strconv.Atoi(number)
	if err != nil {
		return
	}
	if data.places[mapname] == nil {
		data.places[mapname] = make(map[int]*rankedTime)
	}
	item := data.places[mapname][place]
	if item == nil {
		item = &rankedTime{place: place, exact: math.Inf(1)}
		data.places[mapname][place] = item
	}
	if !isTime {
		item.uid = value
	} else if item.time, err = strconv.Atoi(value); err != nil {
		log.Printf("Can't parse ranked time in gamedb: %v", err)
		item.time = 0
	}
}

// readRankings returns the sorted times of a gamedb by map name.
func readRankings(filePath string) (map[string][]rankedTime, error) {
	data := &rankingData{make(Records), make(map[string]map[int]*rankedTime), make(map[string]string)}
	if err := ReadXonoticDB(filePath, updateRankings, data); err != nil {
		return nil, err
	}
	rankings := make(map[string][]rankedTime)
	for mapname, places := range data.places {
		var list []rankedTime
		for _, item := range places {
			// the game treats a zero time as a free place
			if item.time > 0 && item.uid != "" {
				item.name = data.names[item.uid]
				item.plainName = plainName(item.name)
				list = append(list, *item)
			}
		}
		slices.SortFunc(list, func(a, b rankedTime) int {
			return cmp.Or(compareTimes(a, b), cmp.Compare(a.place, b.place))
		})
		rankings[mapname] = list
	}
	for mapname, record := range data.records {
		rankings[mapname] = addRecord(rankings[mapname], record)
	}
	return rankings, nil
}

// plainName returns the name as it's displayed, without colors.
func plainName(name string) string {
	return strings.TrimSpace(colorCodeRe.ReplaceAllString(name, "$1"))
}

// toHundredths rounds seconds like the game does for ranked times. The gamedb has 6 decimals,
// counting in millionths avoids errors with times like 2.135, which aren't exact in binary.
func toHundredths(seconds float64) int {
	return (int(math.Round(seconds*1e6)) + 5000) / 10000
}

// addRecord adds the capture record of a map to its sorted times. The game saves it separately,
// also for players who can't be ranked: those without an ID or who don't allow tracking their name.
func addRecord(list []rankedTime, record *RecordItem) []rankedTime {
	if math.IsNaN(record.Value) || math.IsInf(record.Value, 0) {
		return list
	}
	item := rankedTime{
		name:      record.Name,
		plainName: plainName(record.Name),
		time:      toHundredths(record.Value),
		exact:     record.Value,
	}
	if item.time <= 0 || (len(list) > 0 && item.time > list[0].time) {
		return list
	}
	if len(list) > 0 && item.time == list[0].time {
		// It's the same capture as the first place. The name tells which one of equal times is faster.
		same := 0
		for i := 0; i < len(list) && list[i].time == item.time; i++ {
			if item.plainName != "" && list[i].plainName == item.plainName {
				same = i
				break
			}
		}
		item = list[same]
		item.exact = record.Value
		list = slices.Delete(list, same, same+1)
	}
	return slices.Insert(list, 0, item)
}

// mergeRankings merges the sorted times of several servers, each player is listed once.
// It changes the outer slice, but not the times.
func mergeRankings(servers [][]rankedTime) []RecordItem {
	var top []RecordItem
	uids := make(map[string]bool)
	names := make(map[string]bool)
	// Names of listed records without an ID. Each hides one slower time with the same name,
	// because it's most likely the same player.
	unranked := make(map[string]bool)

	for len(top) < maxPlaces {
		next := -1
		for i, list := range servers {
			if len(list) > 0 && (next < 0 || compareTimes(list[0], servers[next][0]) < 0) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		item := servers[next][0]
		servers[next] = servers[next][1:]

		if item.uid != "" {
			if uids[item.uid] {
				continue
			}
			uids[item.uid] = true
			if unranked[item.plainName] {
				delete(unranked, item.plainName)
				continue
			}
		} else if item.plainName != "" {
			if names[item.plainName] {
				continue
			}
			unranked[item.plainName] = true
		}
		names[item.plainName] = true
		top = append(top, RecordItem{cmp.Or(item.name, unregisteredName), float64(item.time) / 100})
	}
	return top
}

// RankingsState caches the times of each gamedb until the file changes.
type RankingsState struct {
	read  func(filePath string) (map[string][]rankedTime, error)
	cache sync.Map
}

type gamedbRankings struct {
	modTime time.Time
	size    int64
	maps    map[string][]rankedTime
}

func (s *RankingsState) load(filePath string) (map[string][]rankedTime, error) {
	// the game rewrites the file in place, read it again if that happens during reading
	for range 2 {
		before, err := os.Stat(filePath)
		if err != nil {
			return nil, err
		}
		if value, ok := s.cache.Load(filePath); ok {
			cached := value.(*gamedbRankings)
			if cached.modTime.Equal(before.ModTime()) && cached.size == before.Size() {
				return cached.maps, nil
			}
		}
		rankings, err := s.read(filePath)
		if err != nil {
			return nil, err
		}
		after, err := os.Stat(filePath)
		if err != nil {
			return nil, err
		}
		if after.ModTime().Equal(before.ModTime()) && after.Size() == before.Size() {
			s.cache.Store(filePath, &gamedbRankings{after.ModTime(), after.Size(), rankings})
			return rankings, nil
		}
	}
	return nil, fmt.Errorf("%s keeps changing", filePath)
}

// Top returns the best times on the given maps, merged from all files.
func (s *RankingsState) Top(fileList []string, mapsSet map[string]struct{}) (Rankings, error) {
	servers := make([]map[string][]rankedTime, len(fileList))
	for i, filePath := range fileList {
		var err error
		if servers[i], err = s.load(filePath); err != nil {
			return nil, err
		}
	}
	rankings := make(Rankings)
	for mapname := range mapsSet {
		lists := make([][]rankedTime, len(servers))
		for i, server := range servers {
			lists[i] = server[mapname]
		}
		if top := mergeRankings(lists); len(top) > 0 {
			rankings[mapname] = top
		}
	}
	return rankings, nil
}
