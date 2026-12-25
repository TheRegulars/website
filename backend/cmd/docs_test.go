package main

import (
	"archive/zip"
	"encoding/json/v2"
	gomaps "maps" // maps is a handler
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/TheRegulars/website/backend/pkg/rcon"
	"github.com/xeipuuv/gojsonschema"
)

// apiPaths is separate from apiRoutes on purpose, so a route can't disappear unnoticed.
var apiPaths = []string{
	"/maps",
	"/records",
	"/servers",
	"/servers/{server}",
	"/servers/{server}/info",
	"/servers/{server}/scores",
	"/servers/{server}/status",
}

// undocumentedPaths must work, but not appear in the spec.
var undocumentedPaths = []string{"/exporters", "/healthz", "/metrics"}

type object = map[string]any

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	webService().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func loadSpec(t *testing.T) object {
	t.Helper()
	w := get(t, "/openapi.json")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	var spec object
	if err := json.Unmarshal(w.Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	return spec
}

// validate checks JSON against the schema of the successful response in the spec.
func validate(t *testing.T, spec object, path string, data []byte) []gojsonschema.ResultError {
	t.Helper()
	response := spec["paths"].(object)[path].(object)["get"].(object)["responses"].(object)["200"].(object)
	schema := gomaps.Clone(response["content"].(object)["application/json"].(object)["schema"].(object))
	if ref, ok := schema["$ref"]; ok {
		// draft 7 ignores keywords next to $ref
		schema = object{"allOf": []any{object{"$ref": ref}}}
	}
	schema["components"] = spec["components"]
	res, err := gojsonschema.Validate(gojsonschema.NewGoLoader(schema), gojsonschema.NewBytesLoader(data))
	if err != nil {
		t.Fatal(err)
	}
	return res.Errors()
}

func TestSpecPaths(t *testing.T) {
	paths := slices.Sorted(gomaps.Keys(loadSpec(t)["paths"].(object)))
	if !slices.Equal(paths, apiPaths) {
		t.Errorf("got %q, want %q", paths, apiPaths)
	}
	mux := webService().(*http.ServeMux)
	for _, path := range slices.Concat(apiPaths, undocumentedPaths) {
		url := strings.ReplaceAll(path, "{server}", "test")
		_, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, url, nil))
		if pattern != "GET "+path {
			t.Errorf("%s is handled by %q", url, pattern)
		}
	}
}

func TestDocsPages(t *testing.T) {
	w := get(t, "/")
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/docs" {
		t.Errorf("/: got %d, location %q", w.Code, w.Header().Get("Location"))
	}
	w = get(t, "/docs")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Errorf("/docs: got %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if w = get(t, "/nope"); w.Code != http.StatusNotFound {
		t.Errorf("/nope: got %d", w.Code)
	}
}

func TestSpecHasNoSecrets(t *testing.T) {
	if strings.Contains(get(t, "/openapi.json").Body.String(), "rcon_password") {
		t.Error("spec describes the server configuration")
	}
}

func TestSpecMatchesValues(t *testing.T) {
	spec := loadSpec(t)
	status := &rcon.ServerStatus{Players: []rcon.Player{{Name: "player"}}}
	scores := &rcon.ServerScores{
		TeamScores: map[int][]int64{5: {2, 91}, 14: {1, -57}},
		Players:    []rcon.PlayerScores{{Name: "player", Scores: []float64{40, 707.101013}}, {}},
	}
	for _, tc := range []struct {
		name, path string
		value      any
		valid      bool
	}{
		{"all", "/servers/{server}", ServerAll{status, &rcon.ServerInfo{}, scores}, true},
		{"all without info", "/servers/{server}", ServerAll{status, nil, scores}, false},
		{"all without status", "/servers/{server}", ServerAll{nil, &rcon.ServerInfo{}, scores}, false},
		{"status", "/servers/{server}/status", status, true},
		{"status without players", "/servers/{server}/status", rcon.ServerStatus{}, true},
		{"status without map", "/servers/{server}/status", withoutField(t, status, "map"), false},
		{"info", "/servers/{server}/info", rcon.ServerInfo{}, true},
		{"info with wrong type", "/servers/{server}/info", withField(t, rcon.ServerInfo{}, "server_flags", "3"), false},
		{"scores", "/servers/{server}/scores", scores, true},
		{"empty scores", "/servers/{server}/scores", rcon.ServerScores{}, true},
		{"scores with null players", "/servers/{server}/scores", withField(t, scores, "players", nil), false},
		{"scores with null teams", "/servers/{server}/scores", withField(t, scores, "team_scores", nil), false},
		{"scores without players", "/servers/{server}/scores", withoutField(t, scores, "players"), false},
		{"scores with wrong team", "/servers/{server}/scores",
			withField(t, scores, "team_scores", object{"5": []string{"2"}}), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatal(err)
			}
			if errs := validate(t, spec, tc.path, data); (len(errs) == 0) != tc.valid {
				t.Errorf("%s\nvalid should be %v, got %v", data, tc.valid, errs)
			}
		})
	}
}

func toObject(t *testing.T, value any) object {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var obj object
	if err := json.Unmarshal(data, &obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

func withField(t *testing.T, value any, name string, field any) object {
	obj := toObject(t, value)
	obj[name] = field
	return obj
}

func withoutField(t *testing.T, value any, name string) object {
	obj := toObject(t, value)
	if _, ok := obj[name]; !ok {
		t.Fatalf("no field %q", name)
	}
	delete(obj, name)
	return obj
}

func TestSpecMatchesHandlers(t *testing.T) {
	dir := t.TempDir()
	file, err := os.Create(filepath.Join(dir, "maps.pk3"))
	if err != nil {
		t.Fatal(err)
	}
	pk3 := zip.NewWriter(file)
	if _, err := pk3.Create("maps/dance.bsp"); err != nil {
		t.Fatal(err)
	}
	if err := pk3.Close(); err != nil {
		t.Fatal(err)
	}
	file.Close()
	db := filepath.Join(dir, "server.db")
	content := "8192\n\\dance/captimerecord/time\\12.5\\dance/captimerecord/netname\\%5e1player\n"
	if err := os.WriteFile(db, []byte(content), 0o644); err != nil {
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

	spec := loadSpec(t)
	etag := regexp.MustCompile(`^"[0-9a-f]{32}"$`)
	for _, tc := range []struct {
		path, body, wrong string
		etag              bool
	}{
		{"/servers", `{"servers":["test"]}`, `{"servers":[1]}`, false},
		{"/maps", `["dance"]`, `[1]`, true},
		{"/records", `{"dance":{"name":"^1player","val":12.5}}`, `{"dance":{"name":"^1player"}}`, true},
	} {
		w := get(t, tc.path)
		if w.Code != http.StatusOK || w.Body.String() != tc.body {
			t.Errorf("%s: got %d %s", tc.path, w.Code, w.Body)
		}
		if got := w.Header().Get("ETag"); etag.MatchString(got) != tc.etag {
			t.Errorf("%s: got ETag %q", tc.path, got)
		}
		if errs := validate(t, spec, tc.path, w.Body.Bytes()); len(errs) != 0 {
			t.Errorf("%s doesn't match the spec: %v", tc.path, errs)
		}
		if errs := validate(t, spec, tc.path, []byte(tc.wrong)); len(errs) == 0 {
			t.Errorf("%s: the spec allows %s", tc.path, tc.wrong)
		}
		response := spec["paths"].(object)[tc.path].(object)["get"].(object)["responses"].(object)["200"].(object)
		headers, _ := response["headers"].(object)
		if _, ok := headers["ETag"]; ok != tc.etag {
			t.Errorf("%s: ETag in the spec is %v", tc.path, ok)
		}
	}
}
