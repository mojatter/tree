package tree

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"sync"
)

// V is a short alias for [ToValue]. It is intended to keep
// composite-literal construction of [Map] / [Array] concise:
//
//	tree.Map{"Name": tree.V("Alice"), "Age": tree.V(30)}
//
// It panics on an unsupported type, like ToValue; use [MarshalViaJSON] for a value whose type is not known in advance.
func V(v any) Node {
	return ToValue(v)
}

// IntPtr, Int64Ptr, and Float64Ptr return a pointer to v. They are
// convenience helpers for constructing pointer-valued struct fields
// (e.g. ArrayRangeQuery.From, schema rule bounds) inline.

// IntPtr returns a pointer to v.
func IntPtr(v int) *int { return &v }

// Int64Ptr returns a pointer to v.
func Int64Ptr(v int64) *int64 { return &v }

// Float64Ptr returns a pointer to v.
func Float64Ptr(v float64) *float64 { return &v }

// A is a short alias for [ToArrayValues]. It pairs with [V] for concise
// construction of arrays:
//
//	tree.A("Crimson", "Red", "Ruby")
func A(vs ...any) Array {
	return ToArrayValues(vs...)
}

// ToValue converts v, a node, a json.Number or a value whose kind is string, bool, an integer or a float, to a node.
// It panics on any other type or an invalid json.Number; use [MarshalViaJSON] for a value whose type is not known in advance.
func ToValue(v any) Node {
	switch tv := v.(type) {
	case nil:
		return Nil
	case Node:
		return tv
	case json.Number:
		f, err := tv.Float64()
		if err != nil || !json.Valid([]byte(tv)) {
			panic(fmt.Errorf("invalid number %q", string(tv)))
		}
		return NumberValue(f)
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.String:
		return StringValue(rv.String())
	case reflect.Bool:
		return BoolValue(rv.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return NumberValue(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return NumberValue(rv.Uint())
	case reflect.Float32, reflect.Float64:
		return NumberValue(rv.Float())
	}
	panic(fmt.Errorf("unsupported type %T", v))
}

// ToArrayValues calls ToValue for each provided vs and returns them as an Array.
func ToArrayValues(vs ...any) Array {
	a := make(Array, len(vs))
	for i, v := range vs {
		a[i] = ToValue(v)
	}
	return a
}

// ToNodeValues calls ToValue for each provided vs and returns them as []Node.
func ToNodeValues(vs ...any) []Node {
	ns := make([]Node, len(vs))
	for i, v := range vs {
		ns[i] = ToValue(v)
	}
	return ns
}

// orNil returns n, or Nil when n is a Go nil node, which consumers treat as null.
func orNil(n Node) Node {
	if isGoNil(n) {
		return Nil
	}
	return n
}

// errIndex reports that step cannot index n, with a key quoted, an index as a number and a query as written.
func errIndex(n Node, step any) error {
	return fmt.Errorf("cannot index %s with %s", orNil(n).Type(), formatStep(step))
}

// errAppend reports that n, which is not an array or null, cannot be appended to.
func errAppend(n Node) error {
	return fmt.Errorf("cannot append to %s", orNil(n).Type())
}

// errIterate reports that [] or a select cannot iterate over n, which is not a container or null.
func errIterate(n Node) error {
	return fmt.Errorf("cannot iterate over %s", orNil(n).Type())
}

// formatStep renders a key quoted and a query as the query prints them, and anything else with %v.
func formatStep(step any) string {
	switch s := step.(type) {
	case string:
		return quoteString(s)
	case Query:
		return s.String()
	}
	return fmt.Sprint(step)
}

// unwrapAny returns the node an Any or *Any wraps, so an EditorNode inside is edited in place, with a Go nil as Nil.
func unwrapAny(n Node) Node {
	for {
		switch w := n.(type) {
		case Any:
			n = w.Node
		case *Any:
			if w == nil {
				return Nil
			}
			n = w.Node
		default:
			return orNil(n)
		}
	}
}

// isGoNil reports whether n is a nil interface, a nil pointer node such as (*Array)(nil), or an Any or *Any wrapping one.
func isGoNil(n Node) bool {
	switch tn := n.(type) {
	case nil:
		return true
	case Map, Array, StringValue, NumberValue, BoolValue, NilValue:
		return false
	case Any:
		return isGoNil(tn.Node)
	case *Any:
		return tn == nil || isGoNil(tn.Node)
	case *Array:
		return tn == nil
	case *Map:
		return tn == nil
	}
	v := reflect.ValueOf(n)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// orNilAll returns ns, or a copy of it with Nil for each Go nil node when it has one.
func orNilAll(ns []Node) []Node {
	for i, n := range ns {
		if isGoNil(n) {
			c := slices.Clone(ns)
			for j := i; j < len(c); j++ {
				c[j] = orNil(c[j])
			}
			return c
		}
	}
	return ns
}

// isNull reports whether n is Nil or a Go nil node.
func isNull(n Node) bool {
	return isGoNil(n) || n.Type().IsNilValue()
}

// ToNode converts v to a node: a []any, map[string]any or map[any]any element by element, and anything else with [ToValue].
// A map[any]any key becomes its text: a string, bool, integer or float kind by its value, nil or a null node as "null"; any other key type, or two keys with the same text, panics.
// It panics where ToValue does, e.g. on a []string or time.Time inside v; use [MarshalViaJSON] for a value whose type is not known in advance.
func ToNode(v any) Node {
	if v == nil {
		return Nil
	}
	switch tv := v.(type) {
	case Node:
		return tv
	case []any:
		a := make(Array, len(tv))
		for i, vv := range tv {
			a[i] = ToNode(vv)
		}
		return a
	case map[string]any:
		m := Map{}
		for k := range tv {
			m[k] = ToNode(tv[k])
		}
		return m
	case map[any]any:
		m := Map{}
		for k, vv := range tv {
			sk := mapKey(k)
			if _, ok := m[sk]; ok {
				panic(fmt.Errorf("duplicate key %q", sk))
			}
			m[sk] = ToNode(vv)
		}
		return m
	}
	return ToValue(v)
}

// mapKey returns the text of a map[any]any key, "null" for nil or a null node, panicking on a type with no text.
func mapKey(k any) string {
	if n, ok := k.(Node); ok {
		if n = unwrapAny(n); isNull(n) {
			return "null"
		}
		k = n
	}
	if k == nil {
		return "null"
	}
	rv := reflect.ValueOf(k)
	switch rv.Kind() {
	case reflect.String:
		return rv.String()
	case reflect.Bool:
		return strconv.FormatBool(rv.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(rv.Uint(), 10)
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(rv.Float(), 'f', -1, 64)
	}
	panic(fmt.Errorf("unsupported key type %T", k))
}

// ToAny converts a Node back to a native Go any value.
// This is the reverse operation of ToNode.
func ToAny(n Node) any {
	if isGoNil(n) {
		return nil
	}
	t := n.Type()
	switch t {
	case TypeArray:
		a := n.Array()
		x := make([]any, len(a))
		for i, v := range a {
			x[i] = ToAny(v)
		}
		return x
	case TypeMap:
		m := n.Map()
		x := make(map[string]any, len(m))
		for k, v := range m {
			x[k] = ToAny(v)
		}
		return x
	case TypeNilValue:
		return nil
	case TypeStringValue:
		return n.Value().String()
	case TypeBoolValue:
		return n.Value().Bool()
	case TypeNumberValue:
		return n.Value().Float64()
	}
	panic(fmt.Errorf("unknown type %v", t))
}

// SkipWalk is used as a return value from WalkFunc to indicate that
// the node and its children in the call are to be skipped.
// It is not returned as an error by any function.
//
// Like [io/fs.SkipDir] and [io/fs.SkipAll], this is a sentinel control
// value rather than a failure, so it intentionally does not use the
// "Err" prefix recommended by ST1012.
var SkipWalk = errors.New("skip") //nolint:staticcheck // ST1012: sentinel value, see godoc

// WalkFunc is the type of the function called by Walk to visit each node.
//
// The keys argument is the path from Walk's root to n: int for array indexes, string for map keys.
// Each call gets its own keys slice; fn may keep or append to it, but must not modify its elements while Walk runs,
// as descendants' keys are copied from it.
type WalkFunc func(n Node, keys []any) error

// Walk walks the tree rooted at n, calling fn for n and every node under it.
// A Go nil root or child is visited as Nil.
func Walk(n Node, fn WalkFunc) error {
	return walk(orNil(n), []any{}, fn)
}

// walk calls fn for n with lastKeys, then walks each child with a fresh copy of lastKeys plus the child's key, or nil keys if lastKeys is nil.
func walk(n Node, lastKeys []any, fn WalkFunc) error {
	if err := fn(n, lastKeys); err != nil {
		if err == SkipWalk {
			return nil
		}
		return err
	}

	u := unwrapAny(n)
	switch p := u.(type) { // unwrapAny leaves a non-nil *Array or *Map as is
	case *Array:
		u = *p
	case *Map:
		u = *p
	}
	// The Array and Map cases visit a Go nil as Nil and keys in order, as Array.Each and Map.Each do.
	switch x := u.(type) {
	case Array:
		for i, v := range x {
			if err := walk(orNil(v), childKeys(lastKeys, i), fn); err != nil {
				return err
			}
		}
		return nil
	case Map:
		for _, k := range x.Keys() {
			if err := walk(orNil(x[k]), childKeys(lastKeys, k), fn); err != nil {
				return err
			}
		}
		return nil
	case StringValue, NumberValue, BoolValue, NilValue:
		return nil
	}
	return u.Each(func(key any, v Node) error {
		if key == nil { // a custom node may yield itself with a nil key
			return nil
		}
		return walk(orNil(v), childKeys(lastKeys, key), fn)
	})
}

// childKeys returns a new slice of lastKeys followed by key, with len == cap, or nil if lastKeys is nil.
func childKeys(lastKeys []any, key any) []any {
	if lastKeys == nil {
		return nil
	}
	keys := make([]any, len(lastKeys)+1)
	copy(keys, lastKeys)
	keys[len(lastKeys)] = key
	return keys
}

var regexpPool = sync.Pool{
	New: func() any {
		return map[string]*regexp.Regexp{}
	},
}

// pooledRegexp retrieves a compiled regexp from the pool or creates a new one.
// Uses sync.Pool for efficient regexp reuse to avoid recompilation.
func pooledRegexp(expr string) (*regexp.Regexp, error) {
	cache := regexpPool.Get().(map[string]*regexp.Regexp)
	defer regexpPool.Put(cache)

	if re, ok := cache[expr]; ok {
		return re, nil
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, err
	}
	cache[expr] = re
	return re, nil
}

// regexpMatchString matches a string against a regular expression pattern.
// Uses pooled regexp compilation for better performance.
func regexpMatchString(expr, value string) (bool, error) {
	re, err := pooledRegexp(expr)
	if err != nil {
		return false, err
	}
	return re.MatchString(value), nil
}

// Clone clones the node shallowly; a Go nil node is returned as Nil.
func Clone(n Node) Node {
	return clone(n, false)
}

// CloneDeep recursively clones the node and all descendants; a Go nil node is returned as Nil.
func CloneDeep(n Node) Node {
	return clone(n, true)
}

// clone creates a copy of the node with optional deep cloning.
// If deep is true, recursively clones all child nodes.
func clone(n Node, deep bool) Node {
	if isGoNil(n) {
		return Nil
	}
	switch n.Type() {
	case TypeArray:
		a := n.Array()
		aa := make(Array, len(a))
		for i := 0; i < len(a); i++ {
			if deep {
				aa[i] = clone(a[i], true)
			} else {
				aa[i] = a[i]
			}
		}
		return aa
	case TypeMap:
		m := n.Map()
		mm := make(Map, len(m))
		for k, v := range m {
			if deep {
				mm[k] = clone(v, true)
			} else {
				mm[k] = v
			}
		}
		return mm
	}
	return n
}
