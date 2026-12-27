package web

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-yaml"

	"penny/internal/analytics"
	"penny/internal/links"
	"penny/internal/qrcode"
	"penny/internal/users"
)

// node is an object in the description.
type node = map[string]any

// description reads openapi.yaml, with what each $ref points to in its place.
func description(t *testing.T) node {
	t.Helper()
	var root node
	if err := yaml.Unmarshal(openAPI, &root); err != nil { // also refuses repeated names
		t.Fatal(err)
	}
	var resolve func(value any, depth int) any
	resolve = func(value any, depth int) any {
		if depth > 50 {
			t.Fatal("the references go in circles")
		}
		switch value := value.(type) {
		case []any:
			list := make([]any, len(value))
			for i := range value {
				list[i] = resolve(value[i], depth+1)
			}
			return list
		case node:
			whole := node{}
			if ref, ok := value["$ref"].(string); ok {
				var target any = root
				for _, name := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
					target = object(target)[name]
				}
				if target == nil {
					t.Fatalf("%s does not exist", ref)
				}
				maps.Copy(whole, object(resolve(target, depth+1)))
			}
			for name, part := range value { // what stands beside a $ref wins
				if name != "$ref" {
					whole[name] = resolve(part, depth+1)
				}
			}
			return joined(whole)
		}
		return value
	}
	return object(resolve(root, 0))
}

// joined puts the parts of an allOf together: an object that has the fields of all.
func joined(schema node) node {
	parts, ok := schema["allOf"].([]any)
	if !ok {
		return schema
	}
	whole, properties := maps.Clone(schema), node{}
	delete(whole, "allOf")
	var required []any
	for _, part := range append(parts, schema) {
		part := object(part)
		maps.Copy(properties, at(part, "properties"))
		always, _ := part["required"].([]any)
		required = append(required, always...)
		if part["type"] != nil {
			whole["type"] = part["type"]
		}
	}
	whole["properties"], whole["required"] = properties, required
	return whole
}

// object returns a value as an object, which is empty if it is not one.
func object(value any) node {
	if n, ok := value.(node); ok {
		return n
	}
	return nil
}

// at follows names through objects. What does not exist is empty.
func at(n node, names ...string) node {
	for _, name := range names {
		n = object(n[name])
	}
	return n
}

func names(n node) []string { return slices.Sorted(maps.Keys(n)) }

// operations returns every operation by its method and address.
func operations(t *testing.T) map[string]node {
	t.Helper()
	found := map[string]node{}
	for path, item := range at(description(t), "paths") {
		for method, op := range object(item) {
			whole := maps.Clone(object(op))
			if method == "parameters" { // shared by the operations beside it
				continue
			}
			shared, _ := object(item)["parameters"].([]any)
			own, _ := whole["parameters"].([]any)
			whole["parameters"] = slices.Concat(shared, own)
			found[strings.ToUpper(method)+" "+path] = whole
		}
	}
	return found
}

func TestTheDescriptionIsServed(t *testing.T) {
	s := newSite(t, testBase) // also before the setup
	res := s.get("/api/openapi.yaml")
	wantStatus(t, "without a key", res, 200)
	for name, want := range map[string]string{"Content-Type": "application/yaml", "Cache-Control": "private, no-store"} {
		if got := res.Header.Get(name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
	if body(t, res) != string(openAPI) {
		t.Error("the answer is not the file")
	}
	elsewhere := s.apiRequest(http.MethodGet, "/api/openapi.yaml", "", "")
	elsewhere.Host = "old.example.com"
	wantAPIError(t, "on another host", s.do(elsewhere), 404, "not_found")
	wantAPIError(t, "another method", s.api(http.MethodPost, "/api/openapi.yaml", "", ""), 404, "not_found")
}

func TestTheDescriptionNamesOnlyExamples(t *testing.T) {
	root := description(t)
	if got, _ := root["openapi"].(string); !strings.HasPrefix(got, "3.1.") {
		t.Errorf("OpenAPI %q, want 3.1", got)
	}
	if servers, _ := root["servers"].([]any); len(servers) != 1 || object(servers[0])["url"] != testBase {
		t.Errorf("servers: %v", servers)
	}
	for _, m := range regexp.MustCompile(`https?://([^/\s"'`+"`"+`<>)]*)`).FindAllStringSubmatch(string(openAPI), -1) {
		if host := m[1]; host != "" && host != "example.com" && !strings.HasSuffix(host, ".example.com") {
			t.Errorf("%s is not an example", m[0])
		}
	}
	for _, key := range regexp.MustCompile(`penny_\w+`).FindAllString(string(openAPI), -1) {
		if strings.Trim(key[len("penny_"):], "X") != "" {
			t.Errorf("%s looks like a real key", key)
		}
	}
}

// Whoever adds a route must describe it, and the other way round.
func TestTheDescriptionHasEveryRoute(t *testing.T) {
	var registered []string
	for _, r := range newSite(t, testBase).engine.Routes() {
		if strings.HasPrefix(r.Path, "/api/") {
			registered = append(registered, r.Method+" "+strings.ReplaceAll(r.Path, ":id", "{id}"))
		}
	}
	slices.Sort(registered)
	if described := slices.Sorted(maps.Keys(operations(t))); !slices.Equal(described, registered) {
		t.Errorf("described are\n%q, but the routes are\n%q", described, registered)
	}
}

func TestTheDescriptionHasEveryError(t *testing.T) {
	root := description(t)
	codes, _ := at(root, "components", "schemas", "Error", "properties", "error", "properties", "code")["enum"].([]any)
	listed := map[string]bool{}
	for _, code := range codes {
		listed[fmt.Sprint(code)] = true
	}
	if got, want := slices.Sorted(maps.Keys(listed)), slices.Sorted(maps.Keys(apiErrors)); !slices.Equal(got, want) {
		t.Errorf("the codes are\n%q, want\n%q", got, want)
	}

	used := map[string]bool{}
	for name, op := range operations(t) {
		method, path, _ := strings.Cut(name, " ")
		want := []string{"200", "404"}
		if security, own := op["security"].([]any); own != (path == openAPIPath) || len(security) != 0 {
			t.Errorf("%s: security %v", name, op["security"])
		}
		if path != openAPIPath {
			want = append(want, "400", "401", "422", "429", "500")
		}
		if strings.HasSuffix(path, "/stats") { // figures wait for their turn, but not for long
			want = append(want, "503")
		}
		switch method {
		case http.MethodPost:
			want = append(want[1:], "201", "403", "409", "413")
		case http.MethodPatch:
			want = append(want, "403", "409", "413")
		case http.MethodDelete:
			want = append(want[1:], "204", "403")
		}
		slices.Sort(want)
		if got := names(at(op, "responses")); !slices.Equal(got, want) {
			t.Errorf("%s: the answers are %v, want %v", name, got, want)
		}
		for status, response := range at(op, "responses") {
			if status[0] == '2' {
				continue
			}
			content := at(object(response), "content", "application/json")
			code := fmt.Sprint(at(content, "example", "error")["code"])
			known, ok := apiErrors[code]
			usual := fmt.Sprint(known.status) == status || code == codeInternal && status == "503"
			if !ok || !usual {
				t.Errorf("%s: the example of a %s has the code %s", name, status, code)
			} else if got := at(content, "example", "error")["message"]; got != known.message {
				t.Errorf("%s: the message of %s is %q, want %q", name, code, got, known.message)
			}
			used[code] = true
			header := map[string]string{"401": "WWW-Authenticate", "429": "Retry-After"}[status]
			if header != "" && at(object(response), "headers", header) == nil {
				t.Errorf("%s: a %s lacks the header %s", name, status, header)
			}
			wantSchema(t, name+" "+status, object(content["schema"]), reflect.TypeFor[errorAnswer]())
			wantExample(t, name+" "+status, content["example"], reflect.TypeFor[errorAnswer]())
		}
	}
	for code := range apiErrors {
		if !used[code] {
			t.Errorf("no answer is described that has the code %s", code)
		}
	}
	if security, _ := root["security"].([]any); len(security) != 1 || at(root, "components", "securitySchemes", "key")["scheme"] != "bearer" {
		t.Errorf("security: %v", security)
	}
}

// wantSchema checks that a schema describes what Go writes for a type: all its
// fields, no others, and whether they can be null.
func wantSchema(t *testing.T, what string, schema node, of reflect.Type) {
	t.Helper()
	nullable := of.Kind() == reflect.Pointer
	if nullable {
		of = of.Elem()
	}
	var want string
	switch {
	case of == reflect.TypeFor[time.Time]():
		want = "string"
		if schema["format"] != "date-time" {
			t.Errorf("%s: the format is %v", what, schema["format"])
		}
	case of.Kind() == reflect.String:
		want = "string"
	case of.Kind() == reflect.Bool:
		want = "boolean"
	case of.Kind() == reflect.Int64:
		want = "integer"
	case of.Kind() == reflect.Float64:
		want = "number"
	case of.Kind() == reflect.Slice:
		want = "array"
		wantSchema(t, what+"[]", object(schema["items"]), of.Elem())
	case of.Kind() == reflect.Map:
		want = "object"
		wantSchema(t, what+".*", object(schema["additionalProperties"]), of.Elem())
	case of.Kind() == reflect.Struct:
		want = "object"
		var all, always []string
		for _, field := range reflect.VisibleFields(of) {
			if field.Anonymous { // its fields follow, as in what Go writes
				continue
			}
			name, option, _ := strings.Cut(field.Tag.Get("json"), ",")
			all = append(all, name)
			if option == "" {
				always = append(always, name)
			}
			wantSchema(t, what+"."+name, at(schema, "properties", name), field.Type)
		}
		slices.Sort(all)
		if got := names(at(schema, "properties")); !slices.Equal(got, all) {
			t.Errorf("%s: described are\n%q, but Penny sends\n%q", what, got, all)
		}
		if got := texts(schema["required"]); !slices.Equal(got, slices.Sorted(slices.Values(always))) {
			t.Errorf("%s: always there are %q, want %q", what, got, always)
		}
	default:
		t.Fatalf("%s: nothing describes the type %v", what, of)
	}
	wanted := []string{want}
	if nullable {
		wanted = []string{"null", want}
		slices.Sort(wanted)
	}
	got := texts(schema["type"])
	if one, ok := schema["type"].(string); ok {
		got = []string{one}
	}
	if !slices.Equal(got, wanted) {
		t.Errorf("%s: the type is %v, want %v", what, got, wanted)
	}
}

// texts returns a list of texts in order.
func texts(list any) (sorted []string) {
	values, _ := list.([]any)
	for _, value := range values {
		sorted = append(sorted, fmt.Sprint(value))
	}
	slices.Sort(sorted)
	return sorted
}

func TestTheDescriptionFitsTheAnswers(t *testing.T) {
	ops := operations(t)
	answers := map[string]any{
		"POST /api/v1/links 201": linkAnswer{}, "GET /api/v1/links 200": pageAnswer{},
		"GET /api/v1/links/{id} 200": linkAnswer{}, "PATCH /api/v1/links/{id} 200": linkAnswer{},
		"GET /api/v1/links/{id}/stats 200": figuresAnswer{}, "GET /api/v1/stats 200": overviewAnswer{},
	}
	others := map[string][]string{
		"DELETE /api/v1/links/{id} 204": nil, "GET /api/v1/links/{id}/qr 200": {"image/png", "image/svg+xml"},
		"GET /api/openapi.yaml 200": {"application/yaml"},
	}
	for name, op := range ops {
		for status := range at(op, "responses") {
			what, content := name+" "+status, at(op, "responses", status, "content")
			if status[0] != '2' {
				continue
			}
			of, ok := answers[what]
			if !ok {
				if kinds, known := others[what]; !known || !slices.Equal(names(content), kinds) {
					t.Errorf("%s: the test does not know the answer %q", what, names(content))
				}
				continue
			}
			answer := at(content, "application/json")
			wantSchema(t, what, object(answer["schema"]), reflect.TypeOf(of))

			examples := at(answer, "examples")
			if len(examples) == 0 {
				t.Errorf("%s: no example", what)
			}
			for title := range examples {
				wantExample(t, what+", "+title, at(examples, title)["value"], reflect.TypeOf(of))
			}
		}
	}
}

// wantExample checks that an example is something that Go writes for a type:
// after reading it into the type, writing it gives the same.
func wantExample(t *testing.T, what string, example any, of reflect.Type) {
	t.Helper()
	text, err := json.Marshal(example)
	if err != nil {
		t.Fatal(err)
	}
	into := reflect.New(of).Interface()
	if err := json.Unmarshal(text, into, json.RejectUnknownMembers(true)); err != nil {
		t.Errorf("%s: %v in %s", what, err, text)
		return
	}
	again, err := json.Marshal(into)
	if err != nil {
		t.Fatal(err)
	}
	got, want := jsontext.Value(text), jsontext.Value(again)
	if got.Canonicalize() != nil || want.Canonicalize() != nil || string(got) != string(want) {
		t.Errorf("%s: the example is\n%s, but Penny would send\n%s", what, got, want)
	}
}

// sample returns something that a schema allows.
func sample(t *testing.T, schema node) any {
	t.Helper()
	types := texts(schema["type"])
	if one, ok := schema["type"].(string); ok {
		types = []string{one}
	}
	switch {
	case slices.Contains(types, "array"):
		return []any{sample(t, object(schema["items"]))}
	case slices.Contains(types, "object"):
		whole := node{}
		for name, part := range at(schema, "properties") {
			whole[name] = sample(t, object(part))
		}
		return whole
	case schema["format"] == "date-time":
		return "2099-12-31T18:00:00Z"
	case slices.Contains(types, "string"):
		return "text"
	}
	t.Fatalf("no sample for %v", schema)
	return nil
}

func TestTheDescriptionFitsWhatIsRead(t *testing.T) {
	ops := operations(t)
	schemaOf := func(name string) node {
		return at(ops[name], "requestBody", "content", "application/json", "schema")
	}
	creating, changing := schemaOf("POST /api/v1/links"), schemaOf("PATCH /api/v1/links/{id}")

	// Every described field is read, and every field that can be read is described.
	whole, err := json.Marshal(sample(t, changing))
	if err != nil {
		t.Fatal(err)
	}
	fields := sentFields{problems: users.FieldErrors{}}
	if err := json.Unmarshal(whole, &fields.parts); err != nil {
		t.Fatal(err)
	}
	patch := reflect.ValueOf(fields.patch())
	fields.refuseRest()
	if len(fields.problems) > 0 {
		t.Errorf("a change with every field %s is refused: %v", whole, fields.problems)
	}
	for i := range patch.NumField() {
		// The first is only for forms, and the second is a password of null.
		name := patch.Type().Field(i).Name
		if name != "typedExpiry" && name != "RemovePassword" && patch.Field(i).IsZero() {
			t.Errorf("no described field sets %s", name)
		}
	}

	// A new link has a slug and no status; the rest is the same.
	same := maps.Clone(at(changing, "properties"))
	delete(same, "status")
	same["slug"] = at(creating, "properties", "slug")
	if got := at(creating, "properties"); len(at(got, "slug")) == 0 || !slices.Equal(names(got), names(same)) {
		t.Errorf("a new link has the fields %q, want %q", names(got), names(same))
	}
	if got := texts(creating["required"]); !slices.Equal(got, []string{"destination"}) || changing["required"] != nil {
		t.Errorf("a new link needs %q, and a change %v", got, changing["required"])
	}
	for what, schema := range map[string]node{"a new link": creating, "a change": changing,
		"utm": at(changing, "properties", "utm")} {
		if schema["additionalProperties"] != false {
			t.Errorf("%s: the schema allows unknown fields", what)
		}
	}
}

// readParams returns the query parameters that each function of the API reads: the
// names in its call of readQuery.
func readParams(t *testing.T) map[string][]string {
	t.Helper()
	files, err := filepath.Glob("api*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string][]string{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			in, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(in, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if called, ok := call.Fun.(*ast.SelectorExpr); !ok || called.Sel.Name != "readQuery" {
					return true
				}
				for _, arg := range call.Args[1:] { // after the context
					text, ok := arg.(*ast.BasicLit)
					if !ok {
						t.Fatalf("%s: %s gives readQuery a name that is not a plain text", file, in.Name.Name)
					}
					name, err := strconv.Unquote(text.Value)
					if err != nil {
						t.Fatal(err)
					}
					found[in.Name.Name] = append(found[in.Name.Name], name)
				}
				return true
			})
		}
	}
	return found
}

func TestTheDescriptionHasEveryQueryParameter(t *testing.T) {
	read, ops := readParams(t), operations(t)
	if len(read) == 0 {
		t.Fatal("no call of readQuery names a parameter: was it renamed?")
	}
	for _, r := range newSite(t, testBase).engine.Routes() {
		if !strings.HasPrefix(r.Path, "/api/") {
			continue
		}
		// Gin's name for a method is like penny/internal/web.(*Server).apiGetLink-fm.
		handler := strings.TrimSuffix(r.Handler[strings.LastIndex(r.Handler, ".")+1:], "-fm")
		name := r.Method + " " + strings.ReplaceAll(r.Path, ":id", "{id}")
		var described []string
		list, _ := ops[name]["parameters"].([]any)
		for _, p := range list {
			if p := object(p); p["in"] == "query" {
				described = append(described, fmt.Sprint(p["name"]))
			}
		}
		slices.Sort(described)
		if want := slices.Sorted(slices.Values(read[handler])); !slices.Equal(described, want) {
			t.Errorf("%s: described are the parameters %q, but %s reads %q", name, described, handler, want)
		}
		delete(read, handler)
	}
	if len(read) > 0 {
		t.Errorf("no route leads to the functions that read %v", read)
	}
}

// The examples of requests, all parameters together, work as they are.
func TestTheDescribedRequestsWork(t *testing.T) {
	s, _, key := newAPISite(t)
	created, _ := createdLink(t, "create", s.api(http.MethodPost, linksPath, key, oneLink))
	ops := operations(t)
	for name, want := range map[string]int{
		"POST /api/v1/links": 201, "GET /api/v1/links": 200, "GET /api/v1/links/{id}": 200, "PATCH /api/v1/links/{id}": 200,
		"GET /api/v1/links/{id}/stats": 200, "GET /api/v1/links/{id}/qr": 200, "GET /api/v1/stats": 200,
	} {
		op := ops[name]
		query := url.Values{}
		list, _ := op["parameters"].([]any)
		for _, p := range list {
			p := object(p)
			value := p["example"]
			if value == nil {
				t.Errorf("%s: the parameter %v has no example", name, p["name"])
			}
			if p["in"] == "query" {
				query.Set(fmt.Sprint(p["name"]), fmt.Sprint(value))
			}
		}
		examples := at(op, "requestBody", "content", "application/json", "examples")
		if hasBody := want == 201 || strings.HasPrefix(name, "PATCH"); hasBody != (len(examples) > 0) {
			t.Errorf("%s: %d examples", name, len(examples))
		}
		if examples == nil {
			examples = node{"": nil}
		}
		for title := range examples {
			sent := ""
			if title != "" {
				text, err := json.Marshal(at(examples, title)["value"])
				if err != nil {
					t.Fatal(err)
				}
				sent = string(text)
			}
			method, path, _ := strings.Cut(name, " ")
			path = strings.ReplaceAll(path, "{id}", fmt.Sprint(created.ID)) + "?" + query.Encode()
			if res := s.api(method, path, key, sent); res.StatusCode != want {
				t.Errorf("%s %s %s: status %d: %s", method, path, sent, res.StatusCode, body(t, res))
			}
		}
	}
}

func TestTheDescribedChoices(t *testing.T) {
	s, _, key := newAPISite(t)
	createdLink(t, "create", s.api(http.MethodPost, linksPath, key, oneLink))
	ops := operations(t)
	schemaOf := func(op, name string) node {
		list, _ := ops[op]["parameters"].([]any)
		for _, p := range list {
			if p := object(p); p["name"] == name {
				return object(p["schema"])
			}
		}
		return nil
	}
	// Those that Go has a list of.
	limit := schemaOf("GET /api/v1/links", "limit")
	if got, want := fmt.Sprint(limit["minimum"], limit["maximum"], limit["default"]), fmt.Sprint(1, links.MaxPageSize, links.PageSize); got != want {
		t.Errorf("limit: %s, want %s", got, want)
	}
	if got := schemaOf("GET /api/v1/links/{id}/qr", "size")["enum"]; fmt.Sprint(got) != fmt.Sprint(qrcode.Sizes) {
		t.Errorf("sizes: %v, want %v", got, qrcode.Sizes)
	}
	for _, op := range []string{"GET /api/v1/links/{id}/stats", "GET /api/v1/stats"} {
		if got := schemaOf(op, "range")["default"]; got != analytics.Range30Days {
			t.Errorf("%s: the default range is %v, want %s", op, got, analytics.Range30Days)
		}
	}
	format, _, _ := qrChoice(url.Values{})
	if got := schemaOf("GET /api/v1/links/{id}/qr", "format")["default"]; got != format {
		t.Errorf("format: the default is %v, want %s", got, format)
	}
	// The others are at least accepted.
	for _, choice := range []struct{ op, name, more string }{
		{"GET /api/v1/links", "status", ""}, {"GET /api/v1/links/{id}/stats", "range", "&from=2026-01-01&to=2026-01-02"},
		{"GET /api/v1/links/{id}/qr", "format", ""}, {"GET /api/v1/stats", "range", "&from=2026-01-01&to=2026-01-02"},
	} {
		values, _ := schemaOf(choice.op, choice.name)["enum"].([]any)
		if len(values) < 2 {
			t.Errorf("%s: %s has the choices %v", choice.op, choice.name, values)
		}
		for _, value := range values {
			path := strings.ReplaceAll(strings.TrimPrefix(choice.op, "GET "), "{id}", "1") + "?" + choice.name + "=" + fmt.Sprint(value)
			if value == "custom" {
				path += choice.more
			}
			wantStatus(t, path, s.api(http.MethodGet, path, key, ""), 200)
		}
	}
}
