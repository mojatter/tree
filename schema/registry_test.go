package schema

import (
	"strings"
	"testing"

	"github.com/mojatter/tree"
)

func TestBuiltinRegistry(t *testing.T) {
	r := BuiltinRegistry()
	wantTypes := []string{"require", "any", "match", "string", "int", "float", "bool", "array", "map", "and", "or", "not", "every"}
	for _, name := range wantTypes {
		if _, ok := r.entries[name]; !ok {
			t.Errorf("BuiltinRegistry missing %q", name)
		}
	}
	if r.MaxReportedErrors != 20 {
		t.Errorf("MaxReportedErrors = %d, want 20", r.MaxReportedErrors)
	}
}

func TestRegistry_Register(t *testing.T) {
	r := NewRegistry()
	r.Register("x", func(_ tree.Node, _ *Registry) (Rule, error) { return Require{}, nil }, "a", "b")
	e, ok := r.entries["x"]
	if !ok {
		t.Fatal("x not registered")
	}
	if len(e.fields) != 2 || e.fields[0] != "a" || e.fields[1] != "b" {
		t.Errorf("fields = %v, want [a b]", e.fields)
	}
}

func TestRegistry_Parse(t *testing.T) {
	testCases := []struct {
		caseName string
		spec     tree.Node
		wantErrs []string // substrings; empty means success
	}{
		{
			caseName: "spec not a map",
			spec:     tree.V("x"),
			wantErrs: []string{"rule spec must be object"},
		},
		{
			caseName: "missing type",
			spec:     tree.Map{"enum": tree.A("a")},
			wantErrs: []string{`rule spec: "type" is required`},
		},
		{
			caseName: "type not string",
			spec:     tree.Map{"type": tree.V(42)},
			wantErrs: []string{`"type" must be string`},
		},
		{
			caseName: "type empty",
			spec:     tree.Map{"type": tree.V("")},
			wantErrs: []string{`"type" must not be empty`},
		},
		{
			caseName: "unknown type",
			spec:     tree.Map{"type": tree.V("uuid")},
			wantErrs: []string{`unknown rule type "uuid"`},
		},
		{
			caseName: "unknown field",
			spec:     tree.Map{"type": tree.V("string"), "foo": tree.V(1)},
			wantErrs: []string{`unknown field "foo"`},
		},
		{
			caseName: "required not bool",
			spec:     tree.Map{"type": tree.V("string"), "required": tree.V("yes")},
			wantErrs: []string{`"required" must be boolean, got string`},
		},
		{
			caseName: "match requires a selector",
			spec:     tree.Map{"type": tree.V("match")},
			wantErrs: []string{"selector"},
		},
		{
			caseName: "match needs a string",
			spec:     tree.Map{"type": tree.V("match"), "selector": tree.V(1)},
			wantErrs: []string{`"selector" must be string`},
		},
		{
			caseName: "valid string",
			spec:     tree.Map{"type": tree.V("string"), "enum": tree.A("a", "b")},
		},
		{
			caseName: "string regex compiled at parse time",
			spec:     tree.Map{"type": tree.V("string"), "regex": tree.V(`^\d+$`)},
		},
		{
			caseName: "string invalid regex fails parse",
			spec:     tree.Map{"type": tree.V("string"), "regex": tree.V(`[`)},
			wantErrs: []string{`invalid regex "["`},
		},
		{
			caseName: "string min len type mismatch",
			spec:     tree.Map{"type": tree.V("string"), "minLen": tree.V("zero")},
			wantErrs: []string{`"minLen" must be integer, got string`},
		},
		{
			caseName: "int min not integer",
			spec:     tree.Map{"type": tree.V("int"), "min": tree.V(1.5)},
			wantErrs: []string{`"min" must be integer`},
		},
		{
			caseName: "float min string",
			spec:     tree.Map{"type": tree.V("float"), "min": tree.V("zero")},
			wantErrs: []string{`"min" must be number, got string`},
		},
		{
			caseName: "exclusive int min not integer",
			spec:     tree.Map{"type": tree.V("int"), "exclusiveMin": tree.V(1.5)},
			wantErrs: []string{`"exclusiveMin" must be integer`},
		},
		{
			caseName: "exclusive float max string",
			spec:     tree.Map{"type": tree.V("float"), "exclusiveMax": tree.V("one")},
			wantErrs: []string{`"exclusiveMax" must be number, got string`},
		},
		{
			caseName: "map keys not array",
			spec:     tree.Map{"type": tree.V("map"), "keys": tree.V("name")},
			wantErrs: []string{`"keys" must be array`},
		},
		{
			caseName: "array minLen type mismatch",
			spec:     tree.Map{"type": tree.V("array"), "minLen": tree.V("one")},
			wantErrs: []string{`"minLen" must be integer, got string`},
		},
		{
			caseName: "array maxLen type mismatch",
			spec:     tree.Map{"type": tree.V("array"), "maxLen": tree.V(true)},
			wantErrs: []string{`"maxLen" must be integer, got boolean`},
		},
		{
			caseName: "map keys element not string",
			spec:     tree.Map{"type": tree.V("map"), "keys": tree.A("a", 1)},
			wantErrs: []string{`"keys"[1] must be string`},
		},
		{
			caseName: "map keyedRules not a map",
			spec:     tree.Map{"type": tree.V("map"), "keyedRules": tree.A("a")},
			wantErrs: []string{`"keyedRules" must be object, got array`},
		},
		{
			caseName: "map keyedRules nested rule error",
			spec: tree.Map{
				"type": tree.V("map"),
				"keyedRules": tree.Map{
					"name": tree.Map{"type": tree.V("bogus")},
				},
			},
			wantErrs: []string{`keyedRules.name: unknown rule type "bogus"`},
		},
		{
			caseName: "and missing of",
			spec:     tree.Map{"type": tree.V("and")},
			wantErrs: []string{`and: "of" is required`},
		},
		{
			caseName: "or of not array",
			spec:     tree.Map{"type": tree.V("or"), "of": tree.V("nope")},
			wantErrs: []string{`or: "of" must be array`},
		},
		{
			caseName: "not missing rule",
			spec:     tree.Map{"type": tree.V("not")},
			wantErrs: []string{`not: "rule" is required`},
		},
		{
			caseName: "not rule nested error",
			spec:     tree.Map{"type": tree.V("not"), "rule": tree.Map{"type": tree.V("unknown")}},
			wantErrs: []string{`not.rule: unknown rule type "unknown"`},
		},
		{
			caseName: "every missing rules",
			spec:     tree.Map{"type": tree.V("every")},
			wantErrs: []string{`every: "rules" is required`},
		},
		{
			caseName: "every nested error",
			spec: tree.Map{
				"type":  tree.V("every"),
				"rules": tree.Map{".x": tree.Map{"type": tree.V("bogus")}},
			},
			wantErrs: []string{`every.rules: .x: unknown rule type "bogus"`},
		},
		{
			caseName: "and of element error",
			spec: tree.Map{
				"type": tree.V("and"),
				"of":   tree.A(tree.Map{"type": tree.V("string")}, tree.Map{"type": tree.V("bogus")}),
			},
			wantErrs: []string{`and.of[1]: unknown rule type "bogus"`},
		},
		{
			caseName: "multiple unknown fields aggregated",
			spec: tree.Map{
				"type":   tree.V("string"),
				"bogus1": tree.V(1),
				"bogus2": tree.V(2),
			},
			wantErrs: []string{`unknown field "bogus1"`, `unknown field "bogus2"`},
		},
		{
			caseName: "nil of element is null",
			spec:     tree.Map{"type": tree.V("and"), "of": tree.Array{nil}},
			wantErrs: []string{"and.of[0]: rule spec must be object, got null"},
		},
		{
			caseName: "nil enum element is null",
			spec:     tree.Map{"type": tree.V("string"), "enum": tree.Array{nil}},
			wantErrs: []string{`"enum"[0] must be string, got null`},
		},
	}
	r := BuiltinRegistry()
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			_, err := r.Parse(tc.spec)
			checkErrs(t, err, tc.wantErrs)
		})
	}
}

func TestRegistry_Parse_ExclusiveBounds(t *testing.T) {
	spec, err := tree.UnmarshalYAML([]byte(`
.days: {type: float, exclusiveMin: 0, exclusiveMax: 1.5}
.count: {type: int, exclusiveMin: -1, exclusiveMax: 2}
`))
	if err != nil {
		t.Fatal(err)
	}
	rules, err := ParseQueryRules(spec)
	if err != nil {
		t.Fatal(err)
	}
	testCases := []struct {
		caseName string
		doc      tree.Map
		wantErrs []string
	}{
		{
			caseName: "inside",
			doc:      tree.Map{"days": tree.V(0.5), "count": tree.V(0)},
		},
		{
			caseName: "lower endpoints",
			doc:      tree.Map{"days": tree.V(0), "count": tree.V(-1)},
			wantErrs: []string{".count: value -1 not greater than exclusiveMin -1", ".days: value 0 not greater than exclusiveMin 0"},
		},
		{
			caseName: "upper endpoints",
			doc:      tree.Map{"days": tree.V(1.5), "count": tree.V(2)},
			wantErrs: []string{".count: value 2 not less than exclusiveMax 2", ".days: value 1.5 not less than exclusiveMax 1.5"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			checkErrs(t, Validate(tc.doc, rules), tc.wantErrs)
		})
	}
}

func TestRegistry_Parse_RequiredWraps(t *testing.T) {
	r := BuiltinRegistry()
	spec := tree.Map{"type": tree.V("string"), "required": tree.V(true)}
	rule, err := r.Parse(spec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Required(String{}) == And{Require{}, String{}}
	if err := rule.Validate(tree.Nil, ".x"); err == nil {
		t.Error("required wrap: want error on Nil")
	}
	if err := rule.Validate(tree.V("hi"), ".x"); err != nil {
		t.Errorf("required wrap: unexpected %v", err)
	}
}

func TestRegistry_Parse_RequiredFalseNotWrapped(t *testing.T) {
	r := BuiltinRegistry()
	spec := tree.Map{"type": tree.V("string"), "required": tree.V(false)}
	rule, err := r.Parse(spec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Not wrapped: Nil must be OK.
	if err := rule.Validate(tree.Nil, ".x"); err != nil {
		t.Errorf("required:false should not wrap; got %v", err)
	}
}

func TestRegistry_Parse_Any(t *testing.T) {
	r := BuiltinRegistry()
	rule, err := r.Parse(tree.Map{"type": tree.V("any")})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := rule.(Any); !ok {
		t.Errorf("got %T; want Any", rule)
	}
	// Any passes for every node, including Nil.
	for _, n := range []tree.Node{tree.Nil, tree.V("x"), tree.V(1), tree.A(), tree.Map{}} {
		if err := rule.Validate(n, ".x"); err != nil {
			t.Errorf("Any on %v: unexpected %v", n, err)
		}
	}
}

func TestRegistry_Parse_Map_KeyedRules(t *testing.T) {
	r := BuiltinRegistry()
	spec := tree.Map{
		"type": tree.V("map"),
		"keys": tree.A("legacy"),
		"keyedRules": tree.Map{
			"name": tree.Map{"type": tree.V("string"), "required": tree.V(true)},
			"age":  tree.Map{"type": tree.V("int"), "min": tree.V(0)},
			"meta": tree.Map{"type": tree.V("any")},
		},
	}
	rule, err := r.Parse(spec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	mr, ok := rule.(Map)
	if !ok {
		t.Fatalf("got %T; want Map", rule)
	}
	if len(mr.Keys) != 1 || mr.Keys[0] != "legacy" {
		t.Errorf("Keys = %v; want [legacy]", mr.Keys)
	}
	for _, k := range []string{"name", "age", "meta"} {
		if _, ok := mr.KeyedRules[k]; !ok {
			t.Errorf("KeyedRules missing %q", k)
		}
	}
	// Round-trip: validate sample data through the parsed rule.
	doc := tree.Map{
		"age":    tree.V(-1),         // < min
		"meta":   tree.V("anything"), // Any passes
		"legacy": tree.V("ok"),       // listed in Keys
		"bogus":  tree.V(1),          // unknown
	}
	err = mr.Validate(doc, ".x")
	if err == nil {
		t.Fatal("want error, got nil")
	}
	for _, w := range []string{
		".x: unknown key \"bogus\"",
		".x.age: value -1 less than min 0",
		".x.name: required",
	} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q missing %q", err.Error(), w)
		}
	}
}

func TestParseQueryRules_Match(t *testing.T) {
	rules, err := ParseQueryRules(tree.Map{
		".range": tree.Map{"type": tree.V("match"), "selector": tree.V(".min <= .max")},
	})
	if err != nil {
		t.Fatal(err)
	}
	checkErrs(t, Validate(tree.Map{}, rules), nil)
	doc := tree.Map{"range": tree.Map{"min": tree.V(4), "max": tree.V(2)}}
	checkErrs(t, Validate(doc, rules), []string{".range: does not match (.min <= .max)"})
}

func TestRegistry_Parse_Require(t *testing.T) {
	r := BuiltinRegistry()
	rule, err := r.Parse(tree.Map{"type": tree.V("require")})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := rule.(Require); !ok {
		t.Errorf("got %T; want Require", rule)
	}
	if err := rule.Validate(tree.Nil, ".x"); err == nil {
		t.Error("Require on Nil: want error")
	}
	if err := rule.Validate(tree.V("x"), ".x"); err != nil {
		t.Errorf("Require on present: unexpected %v", err)
	}
}

func TestRegistry_Parse_Array(t *testing.T) {
	r := BuiltinRegistry()
	rule, err := r.Parse(tree.Map{
		"type":   tree.V("array"),
		"minLen": tree.V(1),
		"maxLen": tree.V(3),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	arr, ok := rule.(Array)
	if !ok {
		t.Fatalf("got %T; want Array", rule)
	}
	if arr.MinLen == nil || *arr.MinLen != 1 {
		t.Errorf("MinLen = %v; want *1", arr.MinLen)
	}
	if arr.MaxLen == nil || *arr.MaxLen != 3 {
		t.Errorf("MaxLen = %v; want *3", arr.MaxLen)
	}
	// Round-trip: validator should enforce the bounds.
	if err := arr.Validate(tree.A(), ".x"); err == nil {
		t.Error("empty array: want MinLen violation")
	}
	if err := arr.Validate(tree.A("a", "b", "c", "d"), ".x"); err == nil {
		t.Error("4-element array: want MaxLen violation")
	}
	if err := arr.Validate(tree.A("a", "b"), ".x"); err != nil {
		t.Errorf("2-element array: unexpected %v", err)
	}
}

func TestParseQueryRules(t *testing.T) {
	testCases := []struct {
		caseName string
		spec     tree.Node
		wantErrs []string
	}{
		{
			caseName: "malformed match selector fails on load",
			spec:     tree.Map{".range": tree.Map{"type": tree.V("match"), "selector": tree.V(".min <=")}},
			wantErrs: []string{".range: invalid selector"},
		},
		{
			caseName: "spec not a map",
			spec:     tree.V("x"),
			wantErrs: []string{"query rules spec must be object"},
		},
		{
			caseName: "nil rule spec is null",
			spec:     tree.Map{".a": nil},
			wantErrs: []string{".a: rule spec must be object, got null"},
		},
		{
			caseName: "valid mixed rules",
			spec: tree.Map{
				".name":   tree.Map{"type": tree.V("string"), "required": tree.V(true)},
				".age":    tree.Map{"type": tree.V("int"), "min": tree.V(0)},
				".tags[]": tree.Map{"type": tree.V("string")},
			},
		},
		{
			caseName: "per-query errors prefixed with query path",
			spec: tree.Map{
				".name": tree.Map{"type": tree.V("string"), "bogus": tree.V(1)},
				".age":  tree.Map{"type": tree.V("missing")},
			},
			wantErrs: []string{
				`.age: unknown rule type "missing"`,
				`.name: unknown field "bogus"`,
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			rules, err := ParseQueryRules(tc.spec)
			if len(tc.wantErrs) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if rules == nil {
					t.Error("rules == nil")
				}
				return
			}
			checkErrs(t, err, tc.wantErrs)
		})
	}
}

func TestParseQueryRules_RoundTrip(t *testing.T) {
	// spec → rules → run Validate → get expected errors.
	spec := tree.Map{
		".name":   tree.Map{"type": tree.V("string"), "required": tree.V(true)},
		".age":    tree.Map{"type": tree.V("int"), "min": tree.V(0), "max": tree.V(150)},
		".tags[]": tree.Map{"type": tree.V("string")},
		".role": tree.Map{
			"type": tree.V("or"),
			"of": tree.A(
				tree.Map{"type": tree.V("string"), "enum": tree.A("admin", "user")},
				tree.Map{"type": tree.V("bool")},
			),
		},
	}
	rules, err := ParseQueryRules(spec)
	if err != nil {
		t.Fatalf("ParseQueryRules: %v", err)
	}

	doc := tree.Map{
		"name": tree.V("alice"),
		"age":  tree.V(-1),          // < min
		"tags": tree.A("a", 2, "b"), // element [1] not string
		"role": tree.V("guest"),     // not in enum, not bool
	}
	err = Validate(doc, rules)
	if err == nil {
		t.Fatal("want error, got nil")
	}
	wants := []string{
		".age: value -1 less than min 0",
		".tags[1]: expected string",
		".role: value \"guest\" not in enum",
	}
	for _, w := range wants {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q missing %q", err.Error(), w)
		}
	}
}

func TestRegistry_Parse_Every(t *testing.T) {
	r := BuiltinRegistry()
	spec := tree.Map{
		"type": tree.V("every"),
		"rules": tree.Map{
			".name": tree.Map{"type": tree.V("string"), "required": tree.V(true)},
		},
	}
	rule, err := r.Parse(spec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	doc := tree.A(
		tree.Map{"name": tree.V("alice")},
		tree.Map{"count": tree.V(1)}, // missing name
	)
	err = rule.Validate(doc, ".tags")
	if err == nil {
		t.Fatal("want error on missing name")
	}
	want := ".tags[1].name: required"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q missing %q", err, want)
	}
}

func TestParseQueryRulesWith_CustomType(t *testing.T) {
	reg := BuiltinRegistry()
	reg.Register("positive", func(_ tree.Node, _ *Registry) (Rule, error) {
		return positiveRule{}, nil
	})
	spec := tree.Map{
		".x": tree.Map{"type": tree.V("positive")},
	}
	rules, err := ParseQueryRulesWith(spec, reg)
	if err != nil {
		t.Fatalf("ParseQueryRulesWith: %v", err)
	}

	if err := Validate(tree.Map{"x": tree.V(5)}, rules); err != nil {
		t.Errorf("positive on 5: unexpected %v", err)
	}
	if err := Validate(tree.Map{"x": tree.V(-1)}, rules); err == nil {
		t.Error("positive on -1: want error")
	}
}

type positiveRule struct{}

func (positiveRule) Validate(n tree.Node, q string) error {
	if n.IsNil() {
		return nil
	}
	if !n.Type().IsNumberValue() {
		return strErr(q + ": expected number")
	}
	if n.Value().Float64() <= 0 {
		return strErr(q + ": must be positive")
	}
	return nil
}

type strErr string

func (e strErr) Error() string { return string(e) }

func TestJoinLimited(t *testing.T) {
	mk := func(n int) []error {
		errs := make([]error, n)
		for i := range errs {
			errs[i] = strErr("e" + string(rune('0'+i)))
		}
		return errs
	}
	testCases := []struct {
		caseName string
		errs     []error
		max      int
		wantIn   []string
		wantNot  []string
	}{
		{caseName: "none", errs: nil, max: 2},
		{caseName: "under cap", errs: mk(2), max: 5, wantIn: []string{"e0", "e1"}, wantNot: []string{"more errors"}},
		{caseName: "equal cap", errs: mk(5), max: 5, wantIn: []string{"e0", "e4"}, wantNot: []string{"more errors"}},
		{caseName: "over cap", errs: mk(7), max: 3, wantIn: []string{"e0", "e1", "e2", "and 4 more errors"}, wantNot: []string{"e3", "e4"}},
		{caseName: "zero cap means unlimited", errs: mk(10), max: 0, wantIn: []string{"e0", "e9"}, wantNot: []string{"more errors"}},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			err := joinLimited(tc.errs, tc.max)
			if len(tc.errs) == 0 {
				if err != nil {
					t.Fatalf("empty: want nil, got %v", err)
				}
				return
			}
			s := err.Error()
			for _, w := range tc.wantIn {
				if !strings.Contains(s, w) {
					t.Errorf("missing %q in %q", w, s)
				}
			}
			for _, w := range tc.wantNot {
				if strings.Contains(s, w) {
					t.Errorf("unexpected %q in %q", w, s)
				}
			}
		})
	}
}

func TestParseQueryRulesWith_ErrorCap(t *testing.T) {
	reg := BuiltinRegistry()
	reg.MaxReportedErrors = 3
	spec := tree.Map{}
	// Build 5 broken rules; errors sort by key so ".e0" .. ".e4".
	for i := range 5 {
		key := "." + string(rune('a'+i))
		spec[key] = tree.Map{"type": tree.V("nope")}
	}
	_, err := ParseQueryRulesWith(spec, reg)
	if err == nil {
		t.Fatal("want error")
	}
	s := err.Error()
	if !strings.Contains(s, "and 2 more errors") {
		t.Errorf("missing cap summary; got %q", s)
	}
}
