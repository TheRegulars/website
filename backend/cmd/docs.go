package main

import (
	_ "embed"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/TheRegulars/website/backend/pkg/rcon"
	"github.com/swaggest/jsonschema-go"
	"github.com/swaggest/openapi-go"
	"github.com/swaggest/openapi-go/openapi31"
)

//go:embed docs.html
var docsPage string

// route is a documented API endpoint.
type route struct {
	path        string
	handler     http.HandlerFunc
	tag         string
	summary     string
	description string
	params      any   // struct with `path` and `query` tags
	response    any   // value of the type returned as JSON
	headers     any   // struct with `header` tags
	errorCodes  []int // errors are plain text
	deprecated  bool
}

type serverParams struct {
	Server string `path:"server" description:"Server name from /servers" example:"pub.regulars.win"`
}

type etagHeaders struct {
	ETag string `header:"ETag" description:"Quoted hash of the response body"`
}

// apiRoutes lists the endpoints shown in Swagger UI. Both the router and the OpenAPI spec are built from it.
func apiRoutes() []route {
	return []route{
		{
			path: "/servers", handler: servers, tag: "servers",
			summary:  "Names of the game servers",
			response: ServerList{},
		},
		{
			path: "/servers/{server}", handler: serverAll, tag: "servers",
			summary: "Status, info and scores of a server",
			params:  serverParams{}, response: ServerAll{}, errorCodes: []int{404, 500},
		},
		{
			path: "/servers/{server}/status", handler: server, tag: "servers",
			summary: "Server status and connected players",
			params:  serverParams{}, response: rcon.ServerStatus{}, errorCodes: []int{404, 500},
		},
		{
			path: "/servers/{server}/info", handler: info, tag: "servers",
			summary: "Game type, version and mod of a server",
			params:  serverParams{}, response: rcon.ServerInfo{}, errorCodes: []int{404, 500},
		},
		{
			path: "/servers/{server}/scores", handler: scores, tag: "servers",
			summary: "Player and team scores of the current match",
			params:  serverParams{}, response: rcon.ServerScores{}, errorCodes: []int{404, 500},
		},
		{
			path: "/maps", handler: maps, tag: "maps",
			summary:  "Names of the available maps",
			response: []string{}, headers: etagHeaders{}, errorCodes: []int{500},
		},
		{
			path: "/records", handler: records, tag: "maps", deprecated: true,
			summary: "Fastest flag captures by map name",
			description: "Use `/records/ctf` instead. " +
				"`val` is the capture time in seconds. " +
				"Player names can contain Xonotic color codes, such as `^1` or `^xF80`.",
			response: Records{}, headers: etagHeaders{}, errorCodes: []int{500},
		},
		{
			path: "/records/ctf", handler: ctfRecords, tag: "maps",
			summary: "Top 20 flag capture times by map name",
			description: "Merged from all servers, a player is listed once per map. " +
				"Each map has 1 to 20 times, the fastest is first. Maps without times are left out. " +
				"`val` is the capture time in seconds, rounded to hundredths. " +
				"Player names can contain Xonotic color codes, such as `^1` or `^xF80`.",
			response: Rankings{}, headers: etagHeaders{}, errorCodes: []int{500},
		},
	}
}

// buildSpec returns the OpenAPI spec of the routes as JSON.
func buildSpec(routes []route) ([]byte, error) {
	reflector := openapi31.NewReflector()
	reflector.Spec.Info.
		WithTitle("The Regulars API").
		WithVersion("1.0").
		WithDescription("Game servers, maps and capture records of The Regulars, a Xonotic community.")
	// order of the groups on the page
	reflector.Spec.WithTags(openapi31.Tag{Name: "servers"}, openapi31.Tag{Name: "maps"})
	reflector.DefaultOptions = append(reflector.DefaultOptions,
		jsonschema.StripDefinitionNamePrefix("Rcon"),
		jsonschema.InterceptProp(markRequired),
		jsonschema.InterceptNullability(dropNull),
	)
	for _, r := range routes {
		op, err := reflector.NewOperationContext(http.MethodGet, r.path)
		if err != nil {
			return nil, err
		}
		op.SetTags(r.tag)
		op.SetSummary(r.summary)
		if r.description != "" {
			op.SetDescription(r.description)
		}
		if r.deprecated {
			op.SetIsDeprecated(true)
		}
		if r.params != nil {
			op.AddReqStructure(r.params)
		}
		op.AddRespStructure(r.response, openapi.WithHTTPStatus(http.StatusOK))
		if r.headers != nil {
			op.AddRespStructure(r.headers, openapi.WithHTTPStatus(http.StatusOK))
		}
		for _, code := range r.errorCodes {
			op.AddRespStructure(nil, openapi.WithHTTPStatus(code), openapi.WithContentType("text/plain"))
		}
		if err := reflector.AddOperation(op); err != nil {
			return nil, fmt.Errorf("%s: %w", r.path, err)
		}
		// Swagger UI fills in the example of the parameter, but not the one in its schema
		for _, p := range op.(openapi31.OperationExposer).Operation().Parameters {
			if examples, ok := p.Parameter.Schema["examples"].([]any); ok {
				p.Parameter.WithExample(examples[0])
			}
		}
	}
	return reflector.Spec.MarshalJSON()
}

// markRequired marks JSON fields that are always present as required.
func markRequired(params jsonschema.InterceptPropParams) error {
	tag, ok := params.Field.Tag.Lookup("json")
	if ok && params.Processed && !strings.Contains(tag, ",omit") {
		params.ParentSchema.Required = append(params.ParentSchema.Required, params.Name)
	}
	return nil
}

// dropNull removes null from slices and maps, encoding/json/v2 writes nil ones as [] and {}.
func dropNull(params jsonschema.InterceptNullabilityParams) {
	if kind := params.Type.Kind(); kind == reflect.Slice || kind == reflect.Map {
		params.Schema.RemoveType(jsonschema.Null)
	}
}

// registerDocs serves Swagger UI and the spec it displays.
func registerDocs(mux *http.ServeMux, routes []route) {
	spec, err := buildSpec(routes)
	if err != nil {
		// the spec depends only on the code, this means some mistake in it
		panic(err)
	}
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(spec)
	})
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, docsPage)
	})
	mux.Handle("GET /{$}", http.RedirectHandler("/docs", http.StatusFound))
}
