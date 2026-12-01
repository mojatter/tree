package tree

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"testing"
)

// valueEditorNode is a value-typed EditorNode without reference identity.
type valueEditorNode struct{ EditorNode }

// pointerEditorNode is a custom EditorNode used through a pointer.
type pointerEditorNode struct{ EditorNode }

// setFailingEditorNode is an EditorNode whose Set always fails.
type setFailingEditorNode struct{ EditorNode }

func (setFailingEditorNode) Set(any, Node) error { return errors.New("set failed") }

// deleteFailingEditorNode is an EditorNode whose Delete always fails.
type deleteFailingEditorNode struct{ EditorNode }

func (deleteFailingEditorNode) Delete(any) error { return errors.New("delete failed") }

// mapHidingEditorNode is an EditorNode whose Map returns nil, like a struct-backed node.
type mapHidingEditorNode struct{ EditorNode }

func (mapHidingEditorNode) Map() Map { return nil }

// mapCopyingEditorNode is an EditorNode whose Map returns a copy, so writes into it are lost.
type mapCopyingEditorNode struct{ EditorNode }

func (n mapCopyingEditorNode) Map() Map { return maps.Clone(n.EditorNode.Map()) }

// freshArrayNode is a custom array node, not an EditorNode, whose Array returns a new slice on each call.
type freshArrayNode []Node

func (n freshArrayNode) IsNil() bool                               { return false }
func (n freshArrayNode) Type() Type                                { return TypeArray }
func (n freshArrayNode) Array() Array                              { return append(Array{}, n...) }
func (n freshArrayNode) Map() Map                                  { return nil }
func (n freshArrayNode) Value() Value                              { return nil }
func (n freshArrayNode) Has(keys ...any) bool                      { return n.Array().Has(keys...) }
func (n freshArrayNode) Get(keys ...any) Node                      { return n.Array().Get(keys...) }
func (n freshArrayNode) Each(cb func(key any, n Node) error) error { return n.Array().Each(cb) }
func (n freshArrayNode) Find(expr string) ([]Node, error)          { return Find(n, expr) }

// plainNode is a custom node that is not an EditorNode.
type plainNode struct{ Node }

// nilScalarNode is a custom string node that reports IsNil.
type nilScalarNode struct{ StringValue }

func (nilScalarNode) IsNil() bool { return true }

// leafEditorNode is a custom EditorNode holding a scalar or null, which rejects every edit.
type leafEditorNode struct{ Node }

func (leafEditorNode) Set(any, Node) error { return errors.New("leaf set") }
func (leafEditorNode) Delete(any) error    { return errors.New("leaf delete") }

// countingEditorNode is an EditorNode that counts its Get calls.
type countingEditorNode struct {
	EditorNode
	gets *int
}

func (n countingEditorNode) Get(keys ...any) Node {
	*n.gets++
	return n.EditorNode.Get(keys...)
}

func TestEdit(t *testing.T) {
	testCases := []struct {
		caseName string
		n        Node
		expr     string
		want     Node
		errstr   string
	}{
		// --- Set operations on Map ---
		{
			caseName: "set empty map on map key",
			n:        Map{},
			expr:     `.store = {}`,
			want:     Map{"store": Map{}},
		}, {
			caseName: "set empty map on map key without spaces",
			n:        Map{},
			expr:     `.store={}`, // NOTE: trim spaces
			want:     Map{"store": Map{}},
		}, {
			caseName: "append on key starting with or",
			n:        Map{"orders": Array{}},
			expr:     `.orders += 1`,
			want:     Map{"orders": Array{NumberValue(1)}},
		}, {
			caseName: "set nested map key",
			n:        Map{},
			expr:     `.store.book = {}`,
			want:     Map{"store": Map{"book": Map{}}},
		}, {
			caseName: "set array of maps with double quotes",
			n:        Map{},
			expr:     `.store.pen = [{"color":"red"},{"color":"blue"}]`,
			want: Map{
				"store": Map{
					"pen": Array{
						Map{"color": StringValue("red")},
						Map{"color": StringValue("blue")},
					},
				},
			},
		}, {
			caseName: "set array of maps with single quotes",
			n:        Map{},
			expr:     `.store.pen = [{'color':'red'},{'color':'blue'}]`,
			want: Map{
				"store": Map{
					"pen": Array{
						Map{"color": StringValue("red")},
						Map{"color": StringValue("blue")},
					},
				},
			},
		}, {
			caseName: "set on non-map returns error",
			n:        StringValue("str"),
			expr:     `.key = {}`,
			errstr:   `cannot index string with "key"`,
		},

		// --- Append error cases ---
		{
			caseName: "append to map root returns error",
			n:        Map{"key": StringValue("str")},
			expr:     `. += {}`,
			errstr:   "cannot append to object",
		}, {
			caseName: "append to string root returns error",
			n:        StringValue("str"),
			expr:     `. += {}`,
			errstr:   "cannot append to string",
		}, {
			caseName: "append to map string value returns error",
			n:        Map{"key": StringValue("str")},
			expr:     `.key += {}`,
			errstr:   `cannot append to string`,
		}, {
			caseName: "append to string value returns error",
			n:        StringValue("str"),
			expr:     `.key += {}`,
			errstr:   `cannot index string with "key"`,
		},

		// --- Set operations on Array ---
		{
			caseName: "set on array by index",
			n:        Array{},
			expr:     `[0] = "red"`,
			want:     Array{StringValue("red")},
		}, {
			caseName: "set on nested array by index",
			n:        Array{},
			expr:     `[0][1] = "red"`,
			want:     Array{Array{nil, StringValue("red")}},
		}, {
			caseName: "set on non-array by index returns error",
			n:        StringValue("str"),
			expr:     `[0] = "red"`,
			errstr:   `cannot index string with 0`,
		}, {
			caseName: "set on array by dot-index",
			n:        Array{},
			expr:     `.0 = "red"`,
			want:     Array{StringValue("red")},
		}, {
			caseName: "set on array by dot-index creates map",
			n:        Array{},
			expr:     `.0.1 = "red"`,
			want:     Array{Map{"1": StringValue("red")}},
		}, {
			caseName: "set root to value",
			n:        Array{},
			expr:     `. = "red"`,
			want:     StringValue("red"),
		},

		// --- Append operations ---
		{
			caseName: "append to new map key creates array",
			n:        Map{},
			expr:     `.colors += "red"`,
			want:     Map{"colors": Array{StringValue("red")}},
		}, {
			caseName: "append to new map key without spaces",
			n:        Map{},
			expr:     `.colors+="red"`, // NOTE: trim spaces
			want:     Map{"colors": Array{StringValue("red")}},
		}, {
			caseName: "append to existing array in map",
			n:        Map{"colors": Array{StringValue("red"), StringValue("green")}},
			expr:     `.colors += "blue"`,
			want:     Map{"colors": Array{StringValue("red"), StringValue("green"), StringValue("blue")}},
		}, {
			caseName: "append to nested array by index",
			n:        Array{Array{StringValue("red")}},
			expr:     `[0] += "blue"`,
			want:     Array{Array{StringValue("red"), StringValue("blue")}},
		}, {
			caseName: "append to nested array by index with gap",
			n:        Array{Array{StringValue("red")}},
			expr:     `[2] += "blue"`,
			want:     Array{Array{StringValue("red")}, nil, Array{StringValue("blue")}},
		}, {
			caseName: "append to nested array by numeric key",
			n:        Map{"a": Array{Array{StringValue("red")}}},
			expr:     `.a.0 += "blue"`,
			want:     Map{"a": Array{Array{StringValue("red"), StringValue("blue")}}},
		}, {
			caseName: "append by numeric key past the end of an array",
			n:        Array{},
			expr:     `.1 += "blue"`,
			want:     Array{nil, Array{StringValue("blue")}},
		}, {
			caseName: "append by non-numeric key to an array returns error",
			n:        Array{},
			expr:     `.a += "blue"`,
			errstr:   `cannot index array with "a"`,
		}, {
			caseName: "append by non-numeric key to a pointer array returns the same error",
			n:        &Array{},
			expr:     `.a += "blue"`,
			errstr:   `cannot index array with "a"`,
		}, {
			caseName: "append by non-numeric key to an array in Any returns the same error",
			n:        Map{"x": Any{Node: Array{}}},
			expr:     `.x.a += "blue"`,
			errstr:   `cannot index array with "a"`,
		}, {
			caseName: "delete by non-numeric key from an array in Any returns the same error",
			n:        Map{"x": Any{Node: &Array{}}},
			expr:     `.x.a ^?`,
			errstr:   `cannot index array with "a"`,
		}, {
			caseName: "append before the start of an array in Any reports the index",
			n:        Map{"x": &Any{Node: Array{NumberValue(1)}}},
			expr:     `.x[-5] += 1`,
			errstr:   `cannot index array with -5`,
		}, {
			caseName: "append by non-numeric key reports set error of editor node array",
			n:        Map{"x": setFailingEditorNode{&Array{}}},
			expr:     `.x.a += "blue"`,
			errstr:   `set failed`,
		}, {
			caseName: "append through first() on a scalar names the step",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a.first() += 1`,
			errstr:   `cannot index number with first()`,
		}, {
			caseName: "delete through last() on a scalar names the step",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a.last() ^?`,
			errstr:   `cannot index number with last()`,
		}, {
			caseName: "append to non-array element returns error",
			n:        Array{StringValue("red")},
			expr:     `[0] += "blue"`,
			errstr:   `cannot append to string`,
		}, {
			caseName: "append to non-array root returns error",
			n:        StringValue("red"),
			expr:     `[0] += "blue"`,
			errstr:   `cannot index string with 0`,
		}, {
			caseName: "append to array root",
			n:        Array{},
			expr:     `. += "red"`,
			want:     Array{StringValue("red")},
		},

		// --- Delete operations ---
		{
			caseName: "delete map key",
			n:        Map{"key1": StringValue("value1"), "key2": StringValue("value2")},
			expr:     `.key1 ^?`,
			want:     Map{"key2": StringValue("value2")},
		}, {
			caseName: "delete map key without spaces",
			n:        Map{"key1": StringValue("value1"), "key2": StringValue("value2")},
			expr:     `.key1^?`, // NOTE: trim spaces
			want:     Map{"key2": StringValue("value2")},
		}, {
			caseName: "delete array element by bracket-index",
			n:        Array{StringValue("red")},
			expr:     `[0] ^?`,
			want:     Array{},
		}, {
			caseName: "delete array element by dot-index",
			n:        Array{StringValue("red")},
			expr:     `.0 ^?`,
			want:     Array{},
		}, {
			caseName: "delete root returns error",
			n:        Map{},
			expr:     `. ^?`,
			errstr:   "cannot delete .",
		}, {
			caseName: "delete key on non-map returns error",
			n:        StringValue("str"),
			expr:     `.key ^?`,
			errstr:   `cannot index string with "key"`,
		}, {
			caseName: "delete index on non-array returns error",
			n:        StringValue("str"),
			expr:     `[0] ^?`,
			errstr:   `cannot index string with 0`,
		},

		// --- Recursive walk operations ---
		{
			caseName: "walk set on nested name fields",
			n: Map{
				"users": Array{
					Map{"name": StringValue("one"), "class": StringValue("A")},
					Map{"name": StringValue("two"), "job": Map{"name": StringValue("engineer")}},
				},
			},
			expr: `..name = "NAME"`,
			want: Map{
				"users": Array{
					Map{"name": StringValue("NAME"), "class": StringValue("A")},
					Map{"name": StringValue("NAME"), "job": Map{"name": StringValue("NAME")}},
				},
			},
		}, {
			caseName: "walk append to array",
			n: Map{
				"numbers": Array{
					NumberValue(1),
					NumberValue(2),
				},
			},
			expr: `..numbers += 3`,
			want: Map{
				"numbers": Array{
					NumberValue(1),
					NumberValue(2),
					NumberValue(3),
				},
			},
		}, {
			caseName: "walk append to a scalar returns error",
			n:        Map{"a": NumberValue(1)},
			expr:     `..a += 1`,
			errstr:   `cannot append to number`,
		}, {
			caseName: "walk append stops at a scalar after inner matches",
			n:        Map{"a": NumberValue(1), "b": Map{"a": Array{}}},
			expr:     `..a += 1`,
			errstr:   `cannot append to number`,
		}, {
			caseName: "walk set by index edits nested arrays",
			n:        Map{"a": Array{Array{NumberValue(1)}, Array{NumberValue(2)}}},
			expr:     `..0 = 9`,
			want:     Map{"a": Array{NumberValue(9), Array{NumberValue(9)}}},
		}, {
			caseName: "walk delete by index edits nested arrays",
			n:        Map{"a": Array{Array{NumberValue(1)}, Array{NumberValue(2)}}},
			expr:     `..0 ^?`,
			want:     Map{"a": Array{Array{}}},
		}, {
			caseName: "walk set by index on an array root",
			n:        Array{Array{NumberValue(1)}, Array{NumberValue(2)}},
			expr:     `..0 = 9`,
			want:     Array{NumberValue(9), Array{NumberValue(9)}},
		}, {
			caseName: "walk set inside an Any",
			n:        Map{"a": Any{Node: Map{"b": NumberValue(1)}}},
			expr:     `..b = 9`,
			want:     Map{"a": Any{Node: Map{"b": NumberValue(9)}}},
		}, {
			caseName: "walk delete inside an Any wrapping an array",
			n:        Map{"a": Any{Node: Array{NumberValue(1)}}},
			expr:     `..0 ^?`,
			want:     Map{"a": Array{}},
		}, {
			caseName: "walk delete inside an Any wrapping a pointer array edits it in place",
			n:        Map{"a": Any{Node: &Array{NumberValue(1), NumberValue(2)}}},
			expr:     `..0 ^?`,
			want:     Map{"a": Any{Node: &Array{NumberValue(2)}}},
		}, {
			caseName: "walk delete inside a pointer Any wrapping a pointer array edits it in place",
			n:        Map{"a": &Any{Node: &Array{NumberValue(1), NumberValue(2)}}},
			expr:     `..0 ^?`,
			want:     Map{"a": &Any{Node: &Array{NumberValue(2)}}},
		}, {
			caseName: "walk with no match keeps an Any root",
			n:        Any{Node: Array{Map{"y": NumberValue(1)}}},
			expr:     `..x = 1`,
			want:     Any{Node: Array{Map{"y": NumberValue(1)}}},
		}, {
			caseName: "walk with no match keeps a custom array node",
			n:        Map{"a": freshArrayNode{Map{"y": NumberValue(1)}}},
			expr:     `..x = 1`,
			want:     Map{"a": freshArrayNode{Map{"y": NumberValue(1)}}},
		}, {
			caseName: "walk delete inside a custom array node replaces it with the edited array",
			n:        Map{"a": freshArrayNode{NumberValue(1), NumberValue(2)}},
			expr:     `..0 ^?`,
			want:     Map{"a": Array{NumberValue(2)}},
		}, {
			caseName: "walk append failing inside an Any keeps the wrapper",
			n:        Map{"a": Any{Node: Array{Array{NumberValue(1)}, NumberValue(2)}}},
			expr:     `..0 += 1`,
			want:     Map{"a": Any{Node: Array{Array{NumberValue(1)}, NumberValue(2)}}},
			errstr:   `cannot append to number`,
		}, {
			caseName: "walk delete key",
			n: Map{
				"users": Array{
					Map{"name": StringValue("one"), "class": StringValue("A")},
					Map{"name": StringValue("two"), "class": StringValue("B")},
				},
			},
			expr: `..class ^?`,
			want: Map{
				"users": Array{
					Map{"name": StringValue("one")},
					Map{"name": StringValue("two")},
				},
			},
		},

		// --- Filtered edit operations ---
		{
			caseName: "filtered set on all array elements",
			n: Map{
				"users": Array{
					Map{"name": StringValue("one"), "class": StringValue("A")},
					Map{"name": StringValue("two"), "class": StringValue("A")},
				},
			},
			expr: `..users[].class = "B"`,
			want: Map{
				"users": Array{
					Map{"name": StringValue("one"), "class": StringValue("B")},
					Map{"name": StringValue("two"), "class": StringValue("B")},
				},
			},
		}, {
			caseName: "filtered set with condition",
			n: Map{
				"users": Array{
					Map{"name": StringValue("one"), "class": StringValue("A")},
					Map{"name": StringValue("two"), "class": StringValue("A")},
				},
			},
			expr: `..users[.name == "two"].class = "B"`,
			want: Map{
				"users": Array{
					Map{"name": StringValue("one"), "class": StringValue("A")},
					Map{"name": StringValue("two"), "class": StringValue("B")},
				},
			},
		}, {
			caseName: "filtered set with condition without spaces",
			n: Map{
				"users": Array{
					Map{"name": StringValue("one"), "class": StringValue("A")},
					Map{"name": StringValue("two"), "class": StringValue("A")},
				},
			},
			expr: `..users[.name=="two"].class="B"`, // NOTE: trim spaces
			want: Map{
				"users": Array{
					Map{"name": StringValue("one"), "class": StringValue("A")},
					Map{"name": StringValue("two"), "class": StringValue("B")},
				},
			},
		},

		// --- Pipe operations ---
		{
			caseName: "pipe before an index is an unsupported edit query",
			n: Map{
				"users": Array{
					Map{"name": StringValue("one"), "class": StringValue("A")},
				},
			},
			expr:   `.users[] | [0].name = "ONE"`,
			errstr: `syntax error: unsupported edit query: | [0].name`,
		},

		// --- Deep nested Array write-back (mutations through value-typed Arrays) ---
		{
			caseName: "append to array nested in map nested in array",
			n: Array{
				Map{"items": Array{StringValue("a")}},
			},
			expr: `[0].items += "b"`,
			want: Array{
				Map{"items": Array{StringValue("a"), StringValue("b")}},
			},
		}, {
			caseName: "append multiple levels deep array",
			n: Map{
				"l1": Array{
					Map{
						"l2": Array{StringValue("x")},
					},
				},
			},
			expr: `.l1[0].l2 += "y"`,
			want: Map{
				"l1": Array{
					Map{
						"l2": Array{StringValue("x"), StringValue("y")},
					},
				},
			},
		}, {
			caseName: "delete from array nested in array",
			n: Array{
				Array{StringValue("a"), StringValue("b"), StringValue("c")},
			},
			expr: `[0][1] ^?`,
			want: Array{
				Array{StringValue("a"), StringValue("c")},
			},
		}, {
			caseName: "set on deeply nested array path",
			n: Map{
				"a": Array{
					Map{
						"b": Array{
							Map{"c": StringValue("old")},
						},
					},
				},
			},
			expr: `.a[0].b[0].c = "new"`,
			want: Map{
				"a": Array{
					Map{
						"b": Array{
							Map{"c": StringValue("new")},
						},
					},
				},
			},
		}, {
			caseName: "append to root array with existing elements",
			n:        Array{StringValue("a"), StringValue("b")},
			expr:     `. += "c"`,
			want:     Array{StringValue("a"), StringValue("b"), StringValue("c")},
		}, {
			caseName: "delete from root array",
			n:        Array{StringValue("a"), StringValue("b"), StringValue("c")},
			expr:     `[1] ^?`,
			want:     Array{StringValue("a"), StringValue("c")},
		}, {
			caseName: "set grows array in nested structure",
			n: Map{
				"data": Array{StringValue("x")},
			},
			expr: `.data[3] = "y"`,
			want: Map{
				"data": Array{StringValue("x"), nil, nil, StringValue("y")},
			},
		}, {
			caseName: "walk append on nested arrays",
			n: Map{
				"groups": Array{
					Map{"tags": Array{StringValue("a")}},
					Map{"tags": Array{StringValue("b")}},
				},
			},
			expr: `..tags += "z"`,
			want: Map{
				"groups": Array{
					Map{"tags": Array{StringValue("a"), StringValue("z")}},
					Map{"tags": Array{StringValue("b"), StringValue("z")}},
				},
			},
		}, {
			caseName: "walk delete from nested arrays",
			n: Map{
				"rows": Array{
					Map{"cols": Array{NumberValue(1), NumberValue(2)}},
					Map{"cols": Array{NumberValue(3), NumberValue(4)}},
				},
			},
			expr: `..cols[0] ^?`,
			want: Map{
				"rows": Array{
					Map{"cols": Array{NumberValue(2)}},
					Map{"cols": Array{NumberValue(4)}},
				},
			},
		}, {
			caseName: "filtered append on array elements",
			n: Map{
				"items": Array{
					Map{"type": StringValue("list"), "values": Array{NumberValue(1)}},
					Map{"type": StringValue("single"), "values": Array{NumberValue(2)}},
				},
			},
			expr: `.items[.type == "list"].values += 9`,
			want: Map{
				"items": Array{
					Map{"type": StringValue("list"), "values": Array{NumberValue(1), NumberValue(9)}},
					Map{"type": StringValue("single"), "values": Array{NumberValue(2)}},
				},
			},
		}, {
			caseName: "set on array in array in array",
			n:        Array{Array{Array{StringValue("deep")}}},
			expr:     `[0][0][0] = "new"`,
			want:     Array{Array{Array{StringValue("new")}}},
		}, {
			caseName: "append to array in array in array",
			n:        Array{Array{Array{StringValue("a")}}},
			expr:     `[0][0] += "b"`,
			want:     Array{Array{Array{StringValue("a"), StringValue("b")}}},
		}, {
			caseName: "delete from array in array in array",
			n:        Array{Array{Array{StringValue("a"), StringValue("b")}}},
			expr:     `[0][0][0] ^?`,
			want:     Array{Array{Array{StringValue("b")}}},
		}, {
			caseName: "set replaces entire nested array",
			n: Map{
				"data": Array{NumberValue(1), NumberValue(2)},
			},
			expr: `.data = [3, 4, 5]`,
			want: Map{
				"data": Array{NumberValue(3), NumberValue(4), NumberValue(5)},
			},
		}, {
			caseName: "edit with nil element in array",
			n:        Array{nil, StringValue("b")},
			expr:     `[0] = "a"`,
			want:     Array{StringValue("a"), StringValue("b")},
		}, {
			caseName: "delete middle element from three-element array",
			n:        Array{StringValue("a"), StringValue("b"), StringValue("c")},
			expr:     `[1] ^?`,
			want:     Array{StringValue("a"), StringValue("c")},
		}, {
			caseName: "append to empty nested array",
			n: Map{
				"list": Array{},
			},
			expr: `.list += "first"`,
			want: Map{
				"list": Array{StringValue("first")},
			},
		},

		// --- Edit-level parse / unmarshal errors ---
		{
			caseName: "invalid query expression returns parse error",
			n:        Map{},
			expr:     `[ = 1`,
			errstr:   `syntax error: unexpected character "=" at offset 2: "[ = 1"`,
		}, {
			caseName: "invalid YAML on RHS returns unmarshal error",
			n:        Map{},
			expr:     `.a = }not yaml`,
			errstr:   `yaml: did not find expected node content`,
		}, {
			caseName: "set value containing equals sign",
			n:        Map{},
			expr:     `.url = "http://x?a=1"`,
			want:     Map{"url": StringValue("http://x?a=1")},
		}, {
			caseName: "set null keeps the key",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a = null`,
			want:     Map{"a": Nil},
		}, {
			caseName: "set timestamp as its source text",
			n:        Map{},
			expr:     `.d = 2001-12-14`,
			want:     Map{"d": StringValue("2001-12-14")},
		}, {
			caseName: "set null key as null",
			n:        Map{},
			expr:     `.a = {~: 2001-12-14}`,
			want:     Map{"a": Map{"null": StringValue("2001-12-14")}},
		}, {
			caseName: "set through a select with a parenthesised left side",
			n:        Map{"k": Array{Map{"x": NumberValue(1)}, Map{"x": NumberValue(2)}}},
			expr:     `.k[(.x) == 1].y = 2`,
			want:     Map{"k": Array{Map{"x": NumberValue(1), "y": NumberValue(2)}, Map{"x": NumberValue(2)}}},
		}, {
			caseName: "set through a null literal select",
			n:        Map{"a": Array{Map{"x": Nil}, Map{"x": NumberValue(1)}, Map{}}},
			expr:     `.a[.x == null].y = 1`,
			want:     Map{"a": Array{Map{"x": Nil, "y": NumberValue(1)}, Map{"x": NumberValue(1)}, Map{"y": NumberValue(1)}}},
		}, {
			caseName: "set through a null literal select leaves a container",
			n:        Map{"a": Array{Map{"x": Map{"y": NumberValue(1)}}, Map{}}},
			expr:     `.a[.x == null].x = 0`,
			want:     Map{"a": Array{Map{"x": Map{"y": NumberValue(1)}}, Map{"x": NumberValue(0)}}},
		}, {
			caseName: "set plain value containing equals sign",
			n:        Map{},
			expr:     `.s = a=b`,
			want:     Map{"s": StringValue("a=b")},
		}, {
			caseName: "set value containing append operator",
			n:        Map{},
			expr:     `.s = "a+=b"`,
			want:     Map{"s": StringValue("a+=b")},
		}, {
			caseName: "append value containing equals sign",
			n:        Map{"a": Array{}},
			expr:     `.a += "k=v"`,
			want:     Map{"a": Array{StringValue("k=v")}},
		}, {
			caseName: "set value containing delete operator",
			n:        Map{},
			expr:     `.s = "x^?"`,
			want:     Map{"s": StringValue("x^?")},
		}, {
			caseName: "set quoted key containing operators",
			n:        Map{},
			expr:     `."a+=b" = 1`,
			want:     Map{"a+=b": NumberValue(1)},
		}, {
			caseName: "set key selected by comparison",
			n:        Array{Map{"k": StringValue("a")}, Map{"k": StringValue("b")}},
			expr:     `[.k == "b"].v = 1`,
			want:     Array{Map{"k": StringValue("a")}, Map{"k": StringValue("b"), "v": NumberValue(1)}},
		}, {
			caseName: "block scalar RHS keeps trailing newline",
			n:        Map{},
			expr:     ".a = |\n  foo\n",
			want:     Map{"a": StringValue("foo\n")},
		}, {
			caseName: "multi-line mapping RHS on following lines",
			n:        Map{},
			expr:     ".a =\n  x: 1\n  y: 2",
			want:     Map{"a": Map{"x": NumberValue(1), "y": NumberValue(2)}},
		}, {
			caseName: "RHS with tab after operator",
			n:        Map{},
			expr:     ".a=\t[1]",
			want:     Map{"a": Array{NumberValue(1)}},
		}, {
			caseName: "equals inside method args is not an operator",
			n:        Array{Map{"a=b": NumberValue(1)}},
			expr:     `[has(a=b)].v = 1`,
			want:     Array{Map{"a=b": NumberValue(1), "v": NumberValue(1)}},
		}, {
			caseName: "edit operator inside parentheses",
			n:        Map{"a": NumberValue(0)},
			expr:     `(.a = 1)`,
			errstr:   `syntax error: unexpected character "=" at offset 4: "(.a = 1)"`,
		}, {
			caseName: "edit operator inside unclosed parentheses",
			n:        Map{"a": NumberValue(0)},
			expr:     `(.a = 1`,
			errstr:   `syntax error: unexpected character "=" at offset 4: "(.a = 1"`,
		}, {
			caseName: "edit operator inside brackets",
			n:        Map{"a": Array{}},
			expr:     `.a[.b = 1].c = 2`,
			errstr:   `syntax error: unexpected character "=" at offset 6: ".a[.b = 1].c = 2"`,
		}, {
			caseName: "append operator inside parentheses",
			n:        Map{"a": NumberValue(1)},
			expr:     `(.a += 1)`,
			errstr:   `syntax error: unexpected character "+" at offset 4: "(.a += 1)"`,
		}, {
			caseName: "delete operator inside parentheses",
			n:        Map{"a": NumberValue(1)},
			expr:     `(.a ^?)`,
			errstr:   `syntax error: unexpected character "^" at offset 4: "(.a ^?)"`,
		}, {
			caseName: "append operator inside brackets",
			n:        Map{"a": Array{}},
			expr:     `.a[.b += 1].c = 2`,
			errstr:   `syntax error: unexpected character "+" at offset 6: ".a[.b += 1].c = 2"`,
		}, {
			caseName: "delete operator inside unclosed brackets",
			n:        Map{"a": Array{}},
			expr:     `.a[.b ^?`,
			errstr:   `syntax error: unexpected character "^" at offset 6: ".a[.b ^?"`,
		}, {
			caseName: "append operator inside method args is not an operator",
			n:        Array{Map{"a+=b": NumberValue(1)}},
			expr:     `[has(a+=b)].v = 1`,
			want:     Array{Map{"a+=b": NumberValue(1), "v": NumberValue(1)}},
		}, {
			caseName: "delete operator inside method args is not an operator",
			n:        Array{Map{"a^?": NumberValue(1), "v": NumberValue(2)}},
			expr:     `[has(a^?)].v ^?`,
			want:     Array{Map{"a^?": NumberValue(1)}},
		}, {
			caseName: "edit operator inside a sort expression",
			n:        Map{"a": Array{}},
			expr:     `.a.sort(.k += 1) = 1`,
			errstr:   `syntax error: unexpected character "+" at offset 3: ".k += 1"`,
		}, {
			caseName: "unpaired quote in method args before the operator",
			n:        Map{"a": Map{}},
			expr:     `.a.has(it's) = 1`,
			errstr:   `syntax error: unterminated string at offset 9: ".a.has(it's) = 1"`,
		}, {
			caseName: "empty method arg before the operator",
			n:        Array{},
			expr:     `[has((x)=1,)].v = 2`,
			errstr:   `syntax error: empty argument at offset 11: "[has((x)=1,)].v = 2"`,
		}, {
			caseName: "signed exponent after a path dot with plus",
			n:        Map{},
			expr:     `.a.1e+3 = 1`,
			errstr:   `syntax error: unexpected character "+" at offset 5: ".a.1e+3 = 1"`,
		}, {
			caseName: "signed exponent after a spaced path dot",
			n:        Map{},
			expr:     `. 1e+3 = 1`,
			errstr:   `syntax error: unexpected blank at offset 1: ". 1e+3 = 1"`,
		}, {
			caseName: "unknown character without an operator",
			n:        Map{},
			expr:     `.foo!`,
			errstr:   `syntax error: unexpected character "!" at offset 4: ".foo!"`,
		}, {
			caseName: "LHS error before an RHS error",
			n:        Map{},
			expr:     `.foo! = [`,
			errstr:   `syntax error: unexpected character "!" at offset 4: ".foo! = ["`,
		}, {
			caseName: "parser error before an RHS error",
			n:        Map{},
			expr:     `.a] = [`,
			errstr:   `syntax error: no left bracket: ".a] = ["`,
		}, {
			caseName: "unopened parenthesis before a group with an operator",
			n:        Map{},
			expr:     `.a)(.b = 1`,
			errstr:   `syntax error: no left bracket: ".a)(.b = 1"`,
		}, {
			caseName: "unopened bracket before a bracket with an operator",
			n:        Map{},
			expr:     `.a[0]] [= 1`,
			errstr:   `syntax error: no left bracket: ".a[0]] [= 1"`,
		}, {
			caseName: "unopened parenthesis before nested groups with an operator",
			n:        Map{},
			expr:     `.a)((.b = 1`,
			errstr:   `syntax error: no left bracket: ".a)((.b = 1"`,
		}, {
			caseName: "mismatched closer at depth one is left to the parser",
			n:        Map{},
			expr:     `.A(] = 1)`,
			errstr:   `syntax error: no left bracket: ".A(] = 1)"`,
		}, {
			caseName: "mismatched closer with a bracket still open",
			n:        Map{},
			expr:     `.a[(.b] = 1)`,
			errstr:   `syntax error: unexpected character "=" at offset 8: ".a[(.b] = 1)"`,
		}, {
			caseName: "unclosed method call reads the value as arguments",
			n:        Map{},
			expr:     `.a.has(x = "`,
			errstr:   `syntax error: unterminated string at offset 11: ".a.has(x = \""`,
		}, {
			caseName: "empty group before an RHS error",
			n:        Map{},
			expr:     `.a.() = [`,
			errstr:   `syntax error: empty expression: ".a.() = ["`,
		}, {
			caseName: "unsupported step before an RHS error",
			n:        Map{},
			expr:     `.a.keys() = [`,
			errstr:   `syntax error: unsupported edit query: keys()`,
		}, {
			caseName: "argument to a method that takes none",
			n:        Map{"a": Array{NumberValue(1)}},
			expr:     `.a.first(1) = 2`,
			errstr:   `first() requires no arguments, got 1`,
		}, {
			caseName: "unpaired bracket in method args",
			n:        Map{"a": Array{}},
			expr:     `.a[has(x].v = 2`,
			errstr:   `syntax error: unexpected character "]" at offset 8: ".a[has(x].v = 2"`,
		}, {
			caseName: "single-quoted method arg",
			n:        Array{Map{"a=b": NumberValue(1)}},
			expr:     `[has('a=b')].v = 1`,
			want:     Array{Map{"a=b": NumberValue(1), "v": NumberValue(1)}},
		}, {
			caseName: "nested parens inside method args",
			n:        Array{Map{"a(b)": NumberValue(1)}},
			expr:     `[has(a(b))].v = 1`,
			want:     Array{Map{"a(b)": NumberValue(1), "v": NumberValue(1)}},
		}, {
			caseName: "escaped quote in a quoted method arg",
			n:        Array{Map{`a"b`: NumberValue(1)}},
			expr:     `[has("a\"b")].v = 1`,
			want:     Array{Map{`a"b`: NumberValue(1), "v": NumberValue(1)}},
		}, {
			caseName: "escaped quote inside grouping parens keeps lexer rules",
			n:        Array{Map{"k": StringValue(`a"=)`)}},
			expr:     `[(.k == "a\"=)")].v = 1`,
			want:     Array{Map{"k": StringValue(`a"=)`), "v": NumberValue(1)}},
		}, {
			caseName: "escaped quote inside parens after and keeps lexer rules",
			n:        Array{Map{"a": NumberValue(1), "k": StringValue(`a"=)`)}},
			expr:     `[.a == 1 and(.k == "a\"=)")].v = 1`,
			want:     Array{Map{"a": NumberValue(1), "k": StringValue(`a"=)`), "v": NumberValue(1)}},
		}, {
			caseName: "escaped quote inside parens after or keeps lexer rules",
			n:        Array{Map{"a": NumberValue(1), "k": StringValue(`a"=)`)}},
			expr:     `[.a == 2 or(.k == "a\"=)")].v = 1`,
			want:     Array{Map{"a": NumberValue(1), "k": StringValue(`a"=)`), "v": NumberValue(1)}},
		}, {
			caseName: "quoted method arg inside grouping parens",
			n:        Array{Map{`a\`: NumberValue(1)}},
			expr:     `[(has("a\\") == true)].v = "x)"`,
			want:     Array{Map{`a\`: NumberValue(1), "v": StringValue("x)")}},
		}, {
			caseName: "quoted method arg inside parens after or",
			n:        Array{Map{`a"=)`: NumberValue(1)}},
			expr:     `[.k == "x" or(has("a\"=)"))].v = 1`,
			want:     Array{Map{`a"=)`: NumberValue(1), "v": NumberValue(1)}},
		}, {
			caseName: "unterminated quoted method arg is an error, not a match-all filter",
			n:        Array{Map{"v": NumberValue(0)}},
			expr:     `[has("a\"b)].v = 1`,
			errstr:   `syntax error: unterminated string at offset 5: "[has(\"a\\\"b)].v = 1"`,
		}, {
			caseName: "escaped quote in parens after an uppercase-led key keeps lexer rules",
			n:        Array{Map{"Xa": Map{`a"=)`: NumberValue(1)}}},
			expr:     `[.Xa(."a\"=)")].v = 1`,
			want:     Array{Map{"Xa": Map{`a"=)`: NumberValue(1)}, "v": NumberValue(1)}},
		}, {
			caseName: "exponent sign on the LHS is not an append",
			n:        Array{Map{"x": NumberValue(1000)}},
			expr:     `[.x == 1e+3].v = 1`,
			want:     Array{Map{"x": NumberValue(1000), "v": NumberValue(1)}},
		}, {
			caseName: "second YAML document on RHS returns syntax error",
			n:        Map{},
			expr:     ".a = 1\n---\n2",
			errstr:   `syntax error: multiple YAML documents in edit value "1\n---\n2"`,
		}, {
			caseName: "trailing content after quoted RHS returns yaml error",
			n:        Map{},
			expr:     ".a = 'x'\n.b = 2",
			errstr:   `yaml: line 1: did not find expected <document start>`,
		}, {
			caseName: "trailing content after flow sequence RHS returns yaml error",
			n:        Map{},
			expr:     ".a = [1]\n2",
			errstr:   `yaml: line 1: did not find expected <document start>`,
		}, {
			caseName: "RHS trailing comment is ignored",
			n:        Map{},
			expr:     `.a = 1 # set`,
			want:     Map{"a": NumberValue(1)},
		}, {
			caseName: "RHS comment line after value is ignored",
			n:        Map{},
			expr:     ".a = 1\n#c\n",
			want:     Map{"a": NumberValue(1)},
		}, {
			caseName: "comment-only RHS assigns null",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a = # c`,
			want:     Map{"a": Nil},
		}, {
			caseName: "multi-line flow sequence RHS",
			n:        Map{},
			expr:     ".a = [1,\n 2]",
			want:     Map{"a": Array{NumberValue(1), NumberValue(2)}},
		}, {
			caseName: "missing operator returns syntax error",
			n:        Map{},
			expr:     `.a`,
			errstr:   `syntax error: invalid edit expression ".a"`,
		}, {
			caseName: "comparison operator is not an assignment",
			n:        Map{},
			expr:     `.a ==1`,
			errstr:   `syntax error: invalid edit expression ".a ==1"`,
		}, {
			caseName: "not-equal operator is not an assignment",
			n:        Map{},
			expr:     `.a !=1`,
			errstr:   `syntax error: invalid edit expression ".a !=1"`,
		}, {
			caseName: "regexp operator is not an assignment",
			n:        Map{},
			expr:     `.a ~=1`,
			errstr:   `syntax error: invalid edit expression ".a ~=1"`,
		}, {
			caseName: "grouping parens in filter are skipped",
			n:        Array{Map{"k": StringValue("a")}, Map{"k": StringValue("b")}},
			expr:     `[(.k == "b")].v = 1`,
			want:     Array{Map{"k": StringValue("a")}, Map{"k": StringValue("b"), "v": NumberValue(1)}},
		}, {
			caseName: "delete with trailing space",
			n:        Map{"a": NumberValue(0)},
			expr:     `.a ^? `,
			want:     Map{},
		}, {
			caseName: "delete with trailing newline",
			n:        Map{"a": NumberValue(0)},
			expr:     ".a ^?\n",
			want:     Map{},
		}, {
			caseName: "unterminated paren on LHS returns syntax error",
			n:        Map{},
			expr:     `.a(b = 1`,
			errstr:   `syntax error: no right brackets: ".a(b = 1"`,
		}, {
			caseName: "unterminated quote on LHS returns syntax error",
			n:        Map{},
			expr:     `.a" = 1`,
			errstr:   `syntax error: unterminated string at offset 2: ".a\" = 1"`,
		}, {
			caseName: "less-or-equal filter on LHS",
			n:        Array{Map{"n": NumberValue(1)}, Map{"n": NumberValue(2)}},
			expr:     `[.n <= 1].v = 2`,
			want:     Array{Map{"n": NumberValue(1), "v": NumberValue(2)}, Map{"n": NumberValue(2)}},
		}, {
			caseName: "greater-or-equal filter on LHS",
			n:        Array{Map{"n": NumberValue(1)}, Map{"n": NumberValue(2)}},
			expr:     `[.n >= 1].v = 2`,
			want:     Array{Map{"n": NumberValue(1), "v": NumberValue(2)}, Map{"n": NumberValue(2), "v": NumberValue(2)}},
		}, {
			caseName: "not-equal filter on LHS",
			n:        Array{Map{"k": StringValue("a")}, Map{"k": StringValue("b")}},
			expr:     `[.k != "a"].v = 1`,
			want:     Array{Map{"k": StringValue("a")}, Map{"k": StringValue("b"), "v": NumberValue(1)}},
		}, {
			caseName: "missing RHS returns syntax error",
			n:        Map{},
			expr:     `.a = `,
			errstr:   `syntax error: invalid edit expression ".a = "`,
		}, {
			caseName: "delete with RHS returns syntax error",
			n:        Map{},
			expr:     `.a ^? 1`,
			errstr:   `syntax error: invalid edit expression ".a ^? 1"`,
		}, {
			caseName: "missing LHS returns syntax error",
			n:        Map{},
			expr:     `= 1`,
			errstr:   `syntax error: invalid edit expression "= 1"`,
		}, {
			caseName: "set non-ASCII key",
			n:        Map{"a": NumberValue(1)},
			expr:     `.名前 = 9`,
			want:     Map{"a": NumberValue(1), "名前": NumberValue(9)},
		}, {
			caseName: "unknown operator returns syntax error",
			n:        Map{},
			expr:     `.a *= 1`,
			errstr:   `syntax error: unexpected character "*" at offset 3: ".a *= 1"`,
		}, {
			caseName: "leading full-width space on LHS returns syntax error",
			n:        Map{},
			expr:     "\u3000.a = 1",
			errstr:   `syntax error: unexpected character "\u3000" at offset 0: "\u3000.a = 1"`,
		}, {
			caseName: "trailing full-width space on LHS returns syntax error",
			n:        Map{},
			expr:     ".a\u3000 = 1",
			errstr:   `syntax error: unexpected character "\u3000" at offset 2: ".a\u3000 = 1"`,
		}, {
			caseName: "form feed on LHS returns syntax error",
			n:        Map{},
			expr:     ".a\f= 1",
			errstr:   `syntax error: unexpected character "\f" at offset 2: ".a\f= 1"`,
		}, {
			caseName: "full-width space after delete returns syntax error",
			n:        Map{"a": NumberValue(1)},
			expr:     ".a ^?\u3000",
			errstr:   `syntax error: invalid edit expression ".a ^?\u3000"`,
		}, {
			caseName: "form feed after delete returns syntax error",
			n:        Map{"a": NumberValue(1)},
			expr:     ".a ^?\f",
			errstr:   `syntax error: invalid edit expression ".a ^?\f"`,
		}, {
			caseName: "blanks after delete",
			n:        Map{"a": NumberValue(1)},
			expr:     ".a ^?\t\r\n",
			want:     Map{},
		}, {
			caseName: "full-width space as the whole value returns syntax error",
			n:        Map{},
			expr:     ".a = \u3000",
			errstr:   `syntax error: invalid edit expression ".a = \u3000"`,
		}, {
			caseName: "tab and line feed around LHS",
			n:        Map{},
			expr:     "\t.a\n= 1",
			want:     Map{"a": NumberValue(1)},
		}, {
			caseName: "unknown character on LHS returns syntax error",
			n:        Map{},
			expr:     `.foo! = 9`,
			errstr:   `syntax error: unexpected character "!" at offset 4: ".foo! = 9"`,
		}, {
			caseName: "signed exponent after a path dot on LHS returns syntax error",
			n:        Map{},
			expr:     `.a.1e-3 = 1`,
			errstr:   `syntax error: invalid token -: ".a.1e-3 = 1"`,
		}, {
			caseName: "stray plus on LHS returns syntax error",
			n:        Map{"list": Array{StringValue("a")}},
			expr:     `.list + = "x"`,
			errstr:   `syntax error: unexpected character "+" at offset 6: ".list + = \"x\""`,
		}, {
			caseName: "double plus on LHS returns syntax error",
			n:        Map{},
			expr:     `.c++ = 1`,
			errstr:   `syntax error: unexpected character "+" at offset 2: ".c++ = 1"`,
		}, {
			caseName: "unquoted plus in key returns syntax error",
			n:        Map{},
			expr:     `.a+b = 1`,
			errstr:   `syntax error: unexpected character "+" at offset 2: ".a+b = 1"`,
		},

		// --- Intermediate-step edge cases in resolveAndEdit ---
		{
			caseName: "pipe-prefixed query is an empty expression",
			n:        Map{"a": StringValue("v")},
			expr:     `| [0] = "x"`,
			errstr:   `syntax error: empty expression: "| [0] = \"x\""`,
		}, {
			caseName: "bare .. before an index is dropped like .",
			n:        Map{},
			expr:     `..[0] = 1`,
			want:     Map{"0": NumberValue(1)},
		}, {
			caseName: "dot before an index appends to an empty array",
			n:        Array{},
			expr:     `.[0] = 1`,
			want:     Array{NumberValue(1)},
		}, {
			caseName: "dot before an index creates an array under a null key",
			n:        Map{"a": Nil},
			expr:     `.a.[0] = 1`,
			want:     Map{"a": Array{NumberValue(1)}},
		}, {
			caseName: "dot before an index replaces a null root",
			n:        Nil,
			expr:     `.[0] = 1`,
			want:     Array{NumberValue(1)},
		}, {
			caseName: "dot before an index deletes the element",
			n:        Array{NumberValue(1)},
			expr:     `.[0] ^?`,
			want:     Array{},
		}, {
			caseName: "dot before an index appends under a null root",
			n:        Nil,
			expr:     `.[0] += 1`,
			want:     Array{Array{NumberValue(1)}},
		}, {
			caseName: "edit ending in a piped dot is an unsupported edit query",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a | . = 1`,
			errstr:   `syntax error: unsupported edit query: | .`,
		}, {
			caseName: "trailing bare dot on a null root sets the key",
			n:        Nil,
			expr:     `.a. = 1`,
			want:     Map{"a": NumberValue(1)},
		}, {
			caseName: "trailing bare dot on a missing key sets it",
			n:        Map{},
			expr:     `.a. = 1`,
			want:     Map{"a": NumberValue(1)},
		}, {
			caseName: "two trailing bare dots on a missing key set it",
			n:        Map{},
			expr:     `.a.. = 1`,
			want:     Map{"a": NumberValue(1)},
		}, {
			caseName: "trailing bare dot after a walk",
			n:        Map{"a": Map{"b": NumberValue(1)}},
			expr:     `..b. = 2`,
			want:     Map{"a": Map{"b": NumberValue(2)}},
		}, {
			caseName: "trailing bare dot after [] edits every element",
			n:        Map{"a": Array{NumberValue(1), NumberValue(2)}},
			expr:     `.a[]. = 9`,
			want:     Map{"a": Array{NumberValue(9), NumberValue(9)}},
		}, {
			caseName: "trailing bare dot after a select edits the matches",
			n:        Array{Map{"b": NumberValue(1)}, Map{"b": NumberValue(2)}},
			expr:     `.[.b == 1]. = 9`,
			want:     Array{NumberValue(9), Map{"b": NumberValue(2)}},
		}, {
			caseName: "trailing bare dot after a slice edits the elements in range",
			n:        Array{NumberValue(1), NumberValue(2)},
			expr:     `.[0:1]. = 9`,
			want:     Array{NumberValue(9), NumberValue(2)},
		}, {
			caseName: "trailing bare dot after a slice sets a null element",
			n:        Array{Nil, NumberValue(1)},
			expr:     `.[0:2]. = 9`,
			want:     Array{NumberValue(9), NumberValue(9)},
		}, {
			caseName: "trailing bare dot after a slice leaves null elements out of range",
			n:        Map{"a": Array{Nil, Nil}},
			expr:     `.a[0:1]. = 9`,
			want:     Map{"a": Array{NumberValue(9), Nil}},
		}, {
			caseName: "trailing bare dot after [] sets a null element",
			n:        Map{"a": Array{Nil, NumberValue(1)}},
			expr:     `.a[]. = 9`,
			want:     Map{"a": Array{NumberValue(9), NumberValue(9)}},
		}, {
			caseName: "trailing bare dot after [] on a map sets a null value",
			n:        Map{"m": Map{"k": Nil}},
			expr:     `.m[]. = 9`,
			want:     Map{"m": Map{"k": NumberValue(9)}},
		}, {
			caseName: "trailing bare dot after [] appends to a null element",
			n:        Array{Nil},
			expr:     `.[]. += 1`,
			want:     Array{Array{NumberValue(1)}},
		}, {
			caseName: "trailing bare dot after [] appends to arrays and null elements",
			n:        Map{"a": Array{Array{NumberValue(1)}, Nil}},
			expr:     `.a[]. += 1`,
			want:     Map{"a": Array{Array{NumberValue(1), NumberValue(1)}, Array{NumberValue(1)}}},
		}, {
			caseName: "trailing bare dot after a slice appends to a null element",
			n:        Array{Nil, Nil},
			expr:     `.[1:]. += 1`,
			want:     Array{Nil, Array{NumberValue(1)}},
		}, {
			caseName: "trailing bare dot after [] deletes a null element",
			n:        Array{Nil},
			expr:     `.[]. ^?`,
			want:     Array{},
		}, {
			caseName: "bare dot between [] and an index is dropped",
			n:        Array{Array{NumberValue(1)}, Array{NumberValue(2)}},
			expr:     `.[].[0] = 9`,
			want:     Array{Array{NumberValue(9)}, Array{NumberValue(9)}},
		}, {
			caseName: "delete through a trailing bare dot after a key",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a. ^?`,
			want:     Map{},
		}, {
			caseName: "delete through a trailing bare dot after a walk",
			n:        Map{"a": Map{"b": NumberValue(1)}},
			expr:     `..b. ^?`,
			want:     Map{"a": Map{}},
		}, {
			caseName: "delete through a trailing bare dot after [] deletes every element",
			n:        Map{"a": Array{NumberValue(1), Nil}},
			expr:     `.a[]. ^?`,
			want:     Map{"a": Array{}},
		}, {
			caseName: "delete through a trailing bare dot after a select deletes the matches",
			n:        Map{"a": Array{NumberValue(1), NumberValue(2), NumberValue(1), NumberValue(3), NumberValue(1)}},
			expr:     `.a[. == 1]. ^?`,
			want:     Map{"a": Array{NumberValue(2), NumberValue(3)}},
		}, {
			caseName: "delete through a trailing bare dot after a slice deletes the elements in range",
			n:        Map{"a": Array{NumberValue(0), NumberValue(1), NumberValue(2)}},
			expr:     `.a[1:]. ^?`,
			want:     Map{"a": Array{NumberValue(0)}},
		}, {
			caseName: "delete through a trailing bare dot after [] on a map deletes every key",
			n:        Map{"m": Map{"a": NumberValue(1), "b": NumberValue(2)}},
			expr:     `.m[]. ^?`,
			want:     Map{"m": Map{}},
		}, {
			caseName: "delete through a trailing bare dot after a select on a map deletes the matching keys",
			n:        Map{"m": Map{"a": NumberValue(1), "b": NumberValue(2), "c": NumberValue(1)}},
			expr:     `.m[. == 1]. ^?`,
			want:     Map{"m": Map{"b": NumberValue(2)}},
		}, {
			caseName: "delete through a trailing bare dot after a select on a map deletes nothing when the selector fails",
			n:        Map{"m": Map{"a": Map{"t": Array{NumberValue(1)}}, "b": Map{"t": Array{NumberValue(1), NumberValue(2)}}}},
			expr:     `.m[.t[] == 1]. ^?`,
			want:     Map{"m": Map{"a": Map{"t": Array{NumberValue(1)}}, "b": Map{"t": Array{NumberValue(1), NumberValue(2)}}}},
			errstr:   `.t[] returns more than one value [1 2]`,
		}, {
			caseName: "delete through a trailing bare dot after a select deletes nothing when the selector fails",
			n:        Map{"a": Array{Map{"t": Array{NumberValue(1)}}, Map{"t": Array{NumberValue(1), NumberValue(2)}}}},
			expr:     `.a[.t[] == 1]. ^?`,
			want:     Map{"a": Array{Map{"t": Array{NumberValue(1)}}, Map{"t": Array{NumberValue(1), NumberValue(2)}}}},
			errstr:   `.t[] returns more than one value [1 2]`,
		}, {
			caseName: "delete through a trailing bare dot after a select edits a pointer array in place",
			n:        Map{"a": &Array{NumberValue(1), NumberValue(2), NumberValue(1)}},
			expr:     `.a[. == 1]. ^?`,
			want:     Map{"a": &Array{NumberValue(2)}},
		}, {
			caseName: "delete through a trailing bare dot after [] keeps the wrapper of a pointer array",
			n:        Map{"a": Any{Node: &Array{NumberValue(1), NumberValue(2)}}},
			expr:     `.a[]. ^?`,
			want:     Map{"a": Any{Node: &Array{}}},
		}, {
			caseName: "delete through a trailing bare dot after a select on a custom editor node",
			n:        Map{"x": &pointerEditorNode{Map{"k": NumberValue(1), "j": NumberValue(2)}}},
			expr:     `.x[. == 1]. ^?`,
			want:     Map{"x": &pointerEditorNode{Map{"j": NumberValue(2)}}},
		}, {
			caseName: "delete through a trailing bare dot after a select on a custom editor node array deletes back to front",
			n:        Map{"x": &pointerEditorNode{&Array{NumberValue(1), NumberValue(2), NumberValue(1), NumberValue(3), NumberValue(1)}}},
			expr:     `.x[. == 1]. ^?`,
			want:     Map{"x": &pointerEditorNode{&Array{NumberValue(2), NumberValue(3)}}},
		}, {
			caseName: "delete through a trailing bare dot after a slice on a custom editor node array deletes the elements in range",
			n:        Map{"x": &pointerEditorNode{&Array{NumberValue(0), NumberValue(1), NumberValue(2)}}},
			expr:     `.x[1:]. ^?`,
			want:     Map{"x": &pointerEditorNode{&Array{NumberValue(0)}}},
		}, {
			caseName: "delete through a trailing bare dot after [] reports delete error of editor node",
			n:        Map{"x": deleteFailingEditorNode{Map{"k": NumberValue(1)}}},
			expr:     `.x[]. ^?`,
			errstr:   `delete failed`,
		}, {
			caseName: "delete through a trailing bare dot after [] reports delete error of editor node array",
			n:        Map{"x": deleteFailingEditorNode{&Array{NumberValue(1)}}},
			expr:     `.x[]. ^?`,
			errstr:   `delete failed`,
		}, {
			caseName: "delete by index reports delete error of editor node",
			n:        Map{"x": deleteFailingEditorNode{&Array{NumberValue(1), NumberValue(2)}}},
			expr:     `.x[0] ^?`,
			want:     Map{"x": deleteFailingEditorNode{&Array{NumberValue(1), NumberValue(2)}}},
			errstr:   `delete failed`,
		}, {
			caseName: "delete by key reports delete error of editor node",
			n:        Map{"x": deleteFailingEditorNode{Map{"k": NumberValue(1)}}},
			expr:     `.x.k ^?`,
			want:     Map{"x": deleteFailingEditorNode{Map{"k": NumberValue(1)}}},
			errstr:   `delete failed`,
		}, {
			caseName: "delete through a trailing bare dot after [] on null is a no-op",
			n:        Map{"a": Nil},
			expr:     `.a[]. ^?`,
			want:     Map{"a": Nil},
		}, {
			caseName: "delete through a trailing bare dot after [] on a scalar fails",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a[]. ^?`,
			errstr:   `cannot iterate over number`,
		}, {
			caseName: "delete through a trailing bare dot after a slice on a scalar fails",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a[1:]. ^?`,
			errstr:   `cannot index number with [1:]`,
		}, {
			caseName: "delete after [] and a key leaves the elements",
			n:        Map{"a": Array{Map{"b": NumberValue(1)}, Map{"b": NumberValue(2), "c": NumberValue(3)}}},
			expr:     `.a[].b ^?`,
			want:     Map{"a": Array{Map{}, Map{"c": NumberValue(3)}}},
		}, {
			caseName: "missing map key with non-collection next is a no-op",
			n:        Map{},
			expr:     `.missing[].x = 1`,
			want:     Map{},
		}, {
			caseName: "non-numeric map key on Array errors",
			n:        Map{"arr": Array{NumberValue(1)}},
			expr:     `.arr.badkey.x = 1`,
			errstr:   `cannot index array with "badkey"`,
		}, {
			caseName: "non-numeric map key on empty Array errors",
			n:        Map{"x": Array{}},
			expr:     `.x.foo.c = 1`,
			errstr:   `cannot index array with "foo"`,
		}, {
			caseName: "non-numeric map key on empty Array at final step errors the same way",
			n:        Map{"x": Array{}},
			expr:     `.x.foo = 1`,
			errstr:   `cannot index array with "foo"`,
		}, {
			caseName: "delete through non-numeric map key on Array errors",
			n:        Map{"x": Array{}},
			expr:     `.x.foo.c ^?`,
			errstr:   `cannot index array with "foo"`,
		}, {
			caseName: "nil element at Array MapQuery step with non-collection next is a no-op",
			n:        Map{"arr": Array{nil, nil}},
			expr:     `.arr.0[].x = 1`,
			want:     Map{"arr": Array{nil, nil}},
		}, {
			caseName: "nil element at Array ArrayQuery step with non-collection next is a no-op",
			n:        Array{nil, nil},
			expr:     `[0][].x = 1`,
			want:     Array{nil, nil},
		}, {
			caseName: "MapQuery intermediate on non-collection errors",
			n:        Map{"s": StringValue("hi")},
			expr:     `.s.x.y = 1`,
			errstr:   `cannot index string with "x"`,
		}, {
			caseName: "delete through MapQuery intermediate on non-collection errors",
			n:        Map{"x": NumberValue(1)},
			expr:     `.x.y.c ^?`,
			errstr:   `cannot index number with "y"`,
		}, {
			caseName: "null intermediate reached through select is replaced",
			n:        Map{"a": Array{NilValue{}}},
			expr:     `.a[].x.y = 1`,
			want:     Map{"a": Array{Map{"x": Map{"y": NumberValue(1)}}}},
		}, {
			caseName: "ArrayQuery intermediate on non-collection errors",
			n:        Map{"s": StringValue("hi")},
			expr:     `.s[0].x = 1`,
			errstr:   `cannot index string with 0`,
		}, {
			caseName: "null ArrayQuery intermediate reached through select is replaced",
			n:        Map{"a": Array{NilValue{}}},
			expr:     `.a[][0].y = 1`,
			want:     Map{"a": Array{Array{Map{"y": NumberValue(1)}}}},
		}, {
			caseName: "nil element reached through select is replaced",
			n:        Map{"a": Array{nil}},
			expr:     `.a[].x = 1`,
			want:     Map{"a": Array{Map{"x": NumberValue(1)}}},
		}, {
			caseName: "unsupported last step errors before reaching a null through select",
			n:        Map{"a": Array{Nil}},
			expr:     `.a[].b.sort() = 1`,
			errstr:   `syntax error: unsupported edit query: sort()`,
		}, {
			caseName: "unsupported last step errors before reaching a null by key",
			n:        Map{"a": Nil},
			expr:     `.a.b.sort() = 1`,
			errstr:   `syntax error: unsupported edit query: sort()`,
		}, {
			caseName: "first() as the last step creates what it needs like [0]",
			n:        Map{"a": Array{nil}},
			expr:     `.a[0].b.first() = 1`,
			want:     Map{"a": Array{Map{"b": Array{NumberValue(1)}}}},
		}, {
			caseName: "nil map value reached through select is replaced",
			n:        Map{"a": Map{"k": nil}},
			expr:     `.a[].x = 1`,
			want:     Map{"a": Map{"k": Map{"x": NumberValue(1)}}},
		}, {
			caseName: "delete through nil element reached through select keeps it nil",
			n:        Map{"a": Array{nil}},
			expr:     `.a[].x ^?`,
			want:     Map{"a": Array{nil}},
		}, {
			caseName: "null element reached by index is replaced",
			n:        Map{"a": Array{Nil}},
			expr:     `.a[0].x = 1`,
			want:     Map{"a": Array{Map{"x": NumberValue(1)}}},
		}, {
			caseName: "nil element reached by index is replaced",
			n:        Map{"a": Array{nil, nil, NumberValue(1)}},
			expr:     `.a[1].x = 1`,
			want:     Map{"a": Array{nil, Map{"x": NumberValue(1)}, NumberValue(1)}},
		}, {
			caseName: "append to nil element creates an array",
			n:        Map{"a": Array{nil, nil, NumberValue(1)}},
			expr:     `.a[0] += 1`,
			want:     Map{"a": Array{Array{NumberValue(1)}, nil, NumberValue(1)}},
		}, {
			caseName: "append to null element creates an array",
			n:        Map{"a": Array{Nil}},
			expr:     `.a[-1] += 1`,
			want:     Map{"a": Array{Array{NumberValue(1)}}},
		}, {
			caseName: "append to null map value creates an array",
			n:        Map{"a": Nil},
			expr:     `.a += 1`,
			want:     Map{"a": Array{NumberValue(1)}},
		}, {
			caseName: "set through nil element in a slice creates it",
			n:        Map{"a": Array{nil, nil, NumberValue(1)}},
			expr:     `.a[1:2][0].x = 1`,
			want:     Map{"a": Array{nil, Array{Map{"x": NumberValue(1)}}, NumberValue(1)}},
		}, {
			caseName: "nil element reached through first() is created",
			n:        Map{"a": Array{nil}},
			expr:     `.a.first().x = 1`,
			want:     Map{"a": Array{Map{"x": NumberValue(1)}}},
		}, {
			caseName: "delete past null reached through walk is a no-op",
			n:        Map{"b": Nil},
			expr:     `..b.c ^?`,
			want:     Map{"b": Nil},
		}, {
			caseName: "set on nil element in a slice creates the array",
			n:        Map{"a": Array{nil, NumberValue(1)}},
			expr:     `.a[0:1][0] = 1`,
			want:     Map{"a": Array{Array{NumberValue(1)}, NumberValue(1)}},
		}, {
			caseName: "ArrayQuery intermediate on Map uses EditorNode branch",
			n:        Map{"m": Map{"0": Map{"x": StringValue("old")}}},
			expr:     `.m[0].x = "new"`,
			want:     Map{"m": Map{"0": Map{"x": StringValue("new")}}},
		}, {
			caseName: "typed-nil map reached by index through editor node is replaced",
			n:        Map{"m": Map{"0": Map(nil)}},
			expr:     `.m[0].x = 1`,
			want:     Map{"m": Map{"0": Map{"x": NumberValue(1)}}},
		}, {
			caseName: "typed-nil map in pointer array reached by index is replaced",
			n:        Map{"a": &Array{Map(nil)}},
			expr:     `.a[0].x = 1`,
			want:     Map{"a": &Array{Map{"x": NumberValue(1)}}},
		}, {
			caseName: "typed-nil array in pointer array reached by index is replaced",
			n:        Map{"a": &Array{Array(nil)}},
			expr:     `.a[0][0] = 1`,
			want:     Map{"a": &Array{Array{NumberValue(1)}}},
		}, {
			caseName: "ArrayQuery intermediate on Map creates missing key via emptyIntermediate",
			n:        Map{"arr": Map{"x": StringValue("v")}},
			expr:     `.arr[0].y = 1`,
			want:     Map{"arr": Map{"0": Map{"y": NumberValue(1)}, "x": StringValue("v")}},
		}, {
			caseName: "SelectQuery intermediate iterates Map values",
			n: Map{
				"items": Map{
					"a": Map{"active": BoolValue(true), "name": StringValue("old")},
					"b": Map{"active": BoolValue(false), "name": StringValue("old2")},
				},
			},
			expr: `.items[].name = "new"`,
			want: Map{
				"items": Map{
					"a": Map{"active": BoolValue(true), "name": StringValue("new")},
					"b": Map{"active": BoolValue(false), "name": StringValue("new")},
				},
			},
		},

		// --- Recursion error propagation from terminal step ---
		{
			caseName: "error from MapQuery terminal propagates through map step",
			n:        Map{"s": StringValue("hi")},
			expr:     `.s.x = 1`,
			errstr:   `cannot index string with "x"`,
		}, {
			caseName: "error from MapQuery terminal propagates through Array map step",
			n:        Map{"arr": Array{StringValue("hi")}},
			expr:     `.arr.0.x = 1`,
			errstr:   `cannot index string with "x"`,
		}, {
			caseName: "error from MapQuery terminal propagates through ArrayQuery step",
			n:        Array{StringValue("hi")},
			expr:     `[0].x = 1`,
			errstr:   `cannot index string with "x"`,
		}, {
			caseName: "error from SelectQuery Array branch propagates through iteration",
			n:        Map{"items": Array{StringValue("oops")}},
			expr:     `.items[].name = "x"`,
			errstr:   `cannot index string with "name"`,
		}, {
			caseName: "error from SelectQuery Map branch propagates through iteration",
			n:        Map{"items": Map{"a": StringValue("oops")}},
			expr:     `.items[].name = "x"`,
			errstr:   `cannot index string with "name"`,
		}, {
			caseName: "error from WalkQuery intermediate recursion propagates up",
			n:        Map{"outer": Map{"name": StringValue("str")}},
			expr:     `..name.x = 1`,
			errstr:   `cannot index string with "x"`,
		}, {
			caseName: "error from default-branch terminal step propagates up",
			n:        Array{StringValue("hi")},
			expr:     `..[0].x = 1`,
			errstr:   `cannot index string with "x"`,
		}, {
			caseName: "EditorNode ArrayQuery intermediate with missing key and non-collection next is a no-op",
			n:        Map{"arr": Map{"x": StringValue("v")}},
			expr:     `.arr[0][].y = 1`,
			want:     Map{"arr": Map{"x": StringValue("v")}},
		}, {
			caseName: "error from EditorNode ArrayQuery branch recursion propagates up",
			n:        Map{"arr": Map{"0": StringValue("oops")}},
			expr:     `.arr[0].x = 1`,
			errstr:   `cannot index string with "x"`,
		}, {
			caseName: "slice step on a map errors",
			n:        Map{"items": Map{"x": StringValue("v")}},
			expr:     `.items[1:2].x = 1`,
			errstr:   `cannot index object with [1:2]`,
		}, {
			caseName: "[] as the last step sets each element like a trailing .",
			n:        Map{"items": Array{NumberValue(1), Nil}},
			expr:     `.items[] = "new"`,
			want:     Map{"items": Array{StringValue("new"), StringValue("new")}},
		}, {
			caseName: "select as the last step deletes each match like a trailing .",
			n:        Map{"items": Array{NumberValue(1), NumberValue(2), NumberValue(1)}},
			expr:     `.items[. == 1] ^?`,
			want:     Map{"items": Array{NumberValue(2)}},
		}, {
			caseName: "slice as the last step appends to each element like a trailing .",
			n:        Map{"items": Array{Array{}, Nil, Array{}}},
			expr:     `.items[1:] += 1`,
			want:     Map{"items": Array{Array{}, Array{NumberValue(1)}, Array{NumberValue(1)}}},
		}, {
			caseName: "[] on an object as the last step sets each value",
			n:        Map{"m": Map{"a": NumberValue(1), "b": NumberValue(2)}},
			expr:     `.m[] = 0`,
			want:     Map{"m": Map{"a": NumberValue(0), "b": NumberValue(0)}},
		}, {
			caseName: "delete through a select that is not the last step keeps what it deleted before a failing selector",
			n:        Map{"a": Array{Map{"t": Array{NumberValue(1)}, "b": NumberValue(1)}, Map{"t": Array{NumberValue(1), NumberValue(2)}, "b": NumberValue(1)}}},
			expr:     `.a[.t[] == 1].b ^?`,
			want:     Map{"a": Array{Map{"t": Array{NumberValue(1)}}, Map{"t": Array{NumberValue(1), NumberValue(2)}, "b": NumberValue(1)}}},
			errstr:   `.t[] returns more than one value [1 2]`,
		}, {
			caseName: "select as the last step deletes from a pointer array in place",
			n:        Map{"a": &Array{NumberValue(1), NumberValue(2), NumberValue(1)}},
			expr:     `.a[. == 1] ^?`,
			want:     Map{"a": &Array{NumberValue(2)}},
		}, {
			caseName: "[] as the last step sets the values of a custom editor node",
			n:        Map{"x": mapCopyingEditorNode{Map{"k": NumberValue(0)}}},
			expr:     `.x[] = 1`,
			want:     Map{"x": mapCopyingEditorNode{Map{"k": NumberValue(1)}}},
		}, {
			caseName: "[] as the last step after a walk sets every element of every match",
			n:        Map{"x": Map{"a": Array{NumberValue(1)}}, "y": Map{"a": Array{NumberValue(2)}}},
			expr:     `..a[] = 9`,
			want:     Map{"x": Map{"a": Array{NumberValue(9)}}, "y": Map{"a": Array{NumberValue(9)}}},
		}, {
			caseName: "chained [] as the last step sets every inner element",
			n:        Map{"a": Array{Array{NumberValue(1)}, Array{NumberValue(2)}}},
			expr:     `.a[][] = 9`,
			want:     Map{"a": Array{Array{NumberValue(9)}, Array{NumberValue(9)}}},
		}, {
			caseName: "[] in a group as the last step is flattened",
			n:        Map{"a": Array{NumberValue(1)}},
			expr:     `(.a[]) = 0`,
			want:     Map{"a": Array{NumberValue(0)}},
		}, {
			caseName: "SelectQuery intermediate on a scalar returns error",
			n:        Map{"s": StringValue("hi")},
			expr:     `.s[].x = 1`,
			errstr:   "cannot iterate over string",
		}, {
			caseName: "[] on a scalar returns error",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a[]. = 9`,
			errstr:   "cannot iterate over number",
		}, {
			caseName: "select on a scalar returns error",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a[. == 1]. = 9`,
			errstr:   "cannot iterate over number",
		}, {
			caseName: "[] on null is a no-op",
			n:        Map{"a": Nil},
			expr:     `.a[]. = 9`,
			want:     Map{"a": Nil},
		}, {
			caseName: "[] on a pointer to a nil array is a no-op",
			n:        Map{"a": new(Array)},
			expr:     `.a[]. = 9`,
			want:     Map{"a": new(Array)},
		}, {
			caseName: "select on a pointer to a nil array is a no-op",
			n:        Map{"a": new(Array)},
			expr:     `.a[. == 1]. = 9`,
			want:     Map{"a": new(Array)},
		}, {
			caseName: "slice on a pointer to a nil array is a no-op",
			n:        Map{"a": new(Array)},
			expr:     `.a[1:]. = 9`,
			want:     Map{"a": new(Array)},
		}, {
			caseName: "[] on an Any wrapping a nil array is a no-op",
			n:        Map{"a": Any{Node: Array(nil)}},
			expr:     `.a[]. = 9`,
			want:     Map{"a": Any{Node: Array(nil)}},
		}, {
			caseName: "set by index on an Any wrapping a nil array replaces it like null",
			n:        Map{"a": Any{Node: Array(nil)}},
			expr:     `.a[0] = 1`,
			want:     Map{"a": Array{NumberValue(1)}},
		}, {
			caseName: "set by index on an Any wrapping a nil array as root replaces it like null",
			n:        Any{Node: Array(nil)},
			expr:     `[0] = 1`,
			want:     Array{NumberValue(1)},
		}, {
			caseName: "negative index on an Any wrapping a nil array is a no-op",
			n:        Map{"a": Any{Node: Array(nil)}},
			expr:     `.a[-1] = 1`,
			want:     Map{"a": Any{Node: Array(nil)}},
		}, {
			caseName: "set by key on an Any wrapping a nil map replaces it like null",
			n:        Map{"a": Any{Node: Map(nil)}},
			expr:     `.a.x = 1`,
			want:     Map{"a": Map{"x": NumberValue(1)}},
		}, {
			caseName: "set by key on a pointer Any wrapping a nil map replaces it like null",
			n:        Map{"a": &Any{Node: Map(nil)}},
			expr:     `.a.x.y = 1`,
			want:     Map{"a": Map{"x": Map{"y": NumberValue(1)}}},
		}, {
			caseName: "SelectQuery with selector iterates Map values matching comparator",
			n: Map{
				"items": Map{
					"a": Map{"x": NumberValue(1), "name": StringValue("old")},
					"b": Map{"x": NumberValue(2), "name": StringValue("old2")},
				},
			},
			expr: `.items[.x == 1].name = "new"`,
			want: Map{
				"items": Map{
					"a": Map{"x": NumberValue(1), "name": StringValue("new")},
					"b": Map{"x": NumberValue(2), "name": StringValue("old2")},
				},
			},
		},

		// --- Negative array index ---
		{
			caseName: "set on negative index targets last element",
			n:        Map{"arr": Array{NumberValue(1), NumberValue(2), NumberValue(3)}},
			expr:     `.arr[-1] = 99`,
			want:     Map{"arr": Array{NumberValue(1), NumberValue(2), NumberValue(99)}},
		}, {
			caseName: "delete on negative index removes last element",
			n:        Map{"arr": Array{NumberValue(1), NumberValue(2), NumberValue(3)}},
			expr:     `.arr[-1] ^?`,
			want:     Map{"arr": Array{NumberValue(1), NumberValue(2)}},
		}, {
			caseName: "intermediate negative index walks last element",
			n:        Map{"arr": Array{Map{"k": NumberValue(1)}, Map{"k": NumberValue(2)}}},
			expr:     `.arr[-1].k = 99`,
			want:     Map{"arr": Array{Map{"k": NumberValue(1)}, Map{"k": NumberValue(99)}}},
		}, {
			caseName: "negative index set on map sets the key",
			n:        Map{"x": StringValue("v")},
			expr:     `[-1] = "z"`,
			want:     Map{"x": StringValue("v"), "-1": StringValue("z")},
		}, {
			caseName: "negative index set on nested map replaces the key",
			n:        Map{"m": Map{"-1": NumberValue(1), "0": NumberValue(2)}},
			expr:     `.m[-1] = 9`,
			want:     Map{"m": Map{"-1": NumberValue(9), "0": NumberValue(2)}},
		}, {
			caseName: "negative index append on map appends to the key",
			n:        Map{"x": StringValue("v")},
			expr:     `[-1] += "z"`,
			want:     Map{"x": StringValue("v"), "-1": Array{StringValue("z")}},
		}, {
			caseName: "negative index append on map extends the key's array",
			n:        Map{"-1": Array{NumberValue(1)}},
			expr:     `[-1] += 2`,
			want:     Map{"-1": Array{NumberValue(1), NumberValue(2)}},
		}, {
			caseName: "negative index delete on map deletes the key",
			n:        Map{"x": StringValue("v"), "-1": NumberValue(1)},
			expr:     `[-1] ^?`,
			want:     Map{"x": StringValue("v")},
		}, {
			caseName: "negative index set on scalar errors",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a[-1] = 1`,
			errstr:   `cannot index number with -1`,
		}, {
			caseName: "walk set with value containing the same key",
			n:        Map{"a": Map{"b": NumberValue(1)}},
			expr:     `..b = {"b": 1}`,
			want:     Map{"a": Map{"b": Map{"b": NumberValue(1)}}},
		}, {
			caseName: "walk append with value containing the same key",
			n:        Map{"b": Array{}},
			expr:     `..b += {"b": []}`,
			want:     Map{"b": Array{Map{"b": Array{}}}},
		}, {
			caseName: "set index at array limit errors",
			n:        Map{"a": Array{}},
			expr:     `.a[16777216] = 1`,
			errstr:   `array index 16777216 exceeds maximum 16777215`,
		}, {
			caseName: "set int32 max index errors",
			n:        Map{},
			expr:     `.a[2147483647] = 1`,
			errstr:   `array index 2147483647 exceeds maximum 16777215`,
		}, {
			caseName: "set through index beyond array limit errors",
			n:        Map{"a": Array{}},
			expr:     `.a[16777216].b = 1`,
			errstr:   `array index 16777216 exceeds maximum 16777215`,
		}, {
			caseName: "set through numeric key beyond array limit errors",
			n:        Map{"a": Array{}},
			expr:     `.a.16777216.b = 1`,
			errstr:   `array index 16777216 exceeds maximum 16777215`,
		}, {
			caseName: "append at index beyond array limit errors",
			n:        Map{"a": Array{}},
			expr:     `.a[16777216] += 1`,
			errstr:   `array index 16777216 exceeds maximum 16777215`,
		}, {
			caseName: "delete through index beyond array limit changes nothing",
			n:        Map{"a": Array{NumberValue(0)}},
			expr:     `.a[16777216].b ^?`,
			want:     Map{"a": Array{NumberValue(0)}},
		}, {
			caseName: "delete through numeric key beyond array limit changes nothing",
			n:        Map{"a": Array{NumberValue(0)}},
			expr:     `.a.16777216[0] ^?`,
			want:     Map{"a": Array{NumberValue(0)}},
		}, {
			caseName: "set through index beyond array limit that writes nothing changes nothing",
			n:        Map{"a": Array{NumberValue(0)}},
			expr:     `.a[16777216][] = 1`,
			want:     Map{"a": Array{NumberValue(0)}},
		}, {
			caseName: "walk intermediate set with value containing the same path",
			n:        Map{"b": Map{"c": NumberValue(1)}},
			expr:     `..b.c = {"b": {"c": 1}}`,
			want:     Map{"b": Map{"c": Map{"b": Map{"c": NumberValue(1)}}}},
		}, {
			caseName: "walk intermediate append with value containing the same path",
			n:        Map{"b": Map{"c": Array{}}},
			expr:     `..b.c += {"b": {"c": []}}`,
			want:     Map{"b": Map{"c": Array{Map{"b": Map{"c": Array{}}}}}},
		}, {
			caseName: "negative index out of range on intermediate array errors",
			n:        Array{},
			expr:     `[-5].a = 1`,
			errstr:   `cannot index array with -5`,
		}, {
			caseName: "negative index out of range on nested intermediate array errors",
			n:        Map{"a": Array{}},
			expr:     `.a[-5].b = 1`,
			errstr:   `cannot index array with -5`,
		}, {
			caseName: "set via negative index on map key",
			n:        Map{"m": Map{}},
			expr:     `.m[-1].x = 1`,
			want:     Map{"m": Map{"-1": Map{"x": NumberValue(1)}}},
		}, {
			caseName: "negative index on scalar errors",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a[-1].b = 1`,
			errstr:   `cannot index number with -1`,
		}, {
			caseName: "walk intermediate set edits inner match first and fails on its shape",
			n:        Map{"b": Map{"c": Map{"b": Array{}}}},
			expr:     `..b.c = 1`,
			errstr:   `cannot index array with "c"`,
		}, {
			caseName: "walk intermediate set fails on scalar inner match",
			n:        Map{"b": Map{"c": Map{"b": NumberValue(1)}}},
			expr:     `..b.c = 1`,
			errstr:   `cannot index number with "c"`,
		}, {
			caseName: "walk set does not edit the assigned value",
			n:        Map{"b": Map{"b": NumberValue(0)}},
			expr:     `..b = {"b": 9}`,
			want:     Map{"b": Map{"b": NumberValue(9)}},
		}, {
			caseName: "set past end grows with nil holes",
			n:        Array{},
			expr:     `[2] = 1`,
			want:     Array{nil, nil, NumberValue(1)},
		}, {
			caseName: "walk intermediate set skips the assigned value",
			n:        Map{"b": Map{"b": Map{"b": Map{}}}},
			expr:     `..b.b = {"x": 1}`,
			want:     Map{"b": Map{"b": Map{"x": NumberValue(1)}}},
		}, {
			caseName: "walk intermediate set fails on scalar below inner match",
			n:        Map{"b": Map{"b": Map{"b": NumberValue(0)}}},
			expr:     `..b.b.b = {"x": 1}`,
			errstr:   `cannot index number with "b"`,
		}, {
			caseName: "walk intermediate set fails on scalar inner match with index",
			n:        Map{"b": Array{Map{"b": NumberValue(0)}}},
			expr:     `..b[0].b = [{"c": 0}]`,
			errstr:   `cannot index number with 0`,
		}, {
			caseName: "walk intermediate append edits inner matches first",
			n:        Map{"b": Map{"b": Map{"b": Map{"c": Array{}}}}},
			expr:     `..b.b.c += {"b": {"c": []}}`,
			want: Map{"b": Map{"b": Map{
				"b": Map{"b": Map{"c": Array{Map{"b": Map{"c": Array{}}}}}, "c": Array{Map{"b": Map{"c": Array{}}}}},
				"c": Array{Map{"b": Map{"c": Array{}}}},
			}}},
		}, {
			caseName: "walk intermediate delete edits inner matches first",
			n:        Map{"b": Map{"b": Map{"b": Map{}}}},
			expr:     `..b.b ^?`,
			want:     Map{"b": Map{}},
		}, {
			caseName: "nested walk set lets the outer match overwrite the inner one",
			n:        Map{"b": Map{"b": Map{"c": NumberValue(0)}}},
			expr:     `..b..c = {"c": 1}`,
			want:     Map{"b": Map{"b": Map{"c": Map{"c": NumberValue(1)}}}},
		}, {
			caseName: "nested walk append skips the value appended by the inner match",
			n:        Map{"b": Map{"b": Map{"c": Array{}}}},
			expr:     `..b..c += {"c": []}`,
			want:     Map{"b": Map{"b": Map{"c": Array{Map{"c": Array{}}, Map{"c": Array{}}}}}},
		}, {
			caseName: "nested walk set with a path after it skips the value set by the inner match",
			n:        Map{"b": Map{"b": Map{"c": Map{}}}},
			expr:     `..b..c.d = {"c": 1}`,
			want:     Map{"b": Map{"b": Map{"c": Map{"d": Map{"c": NumberValue(1)}}}}},
		}, {
			caseName: "walk intermediate set fails on scalar inner match before assigning",
			n:        Map{"b": Map{"b": Map{"b": NumberValue(0)}}},
			expr:     `..b.b = []`,
			errstr:   `cannot index number with "b"`,
		}, {
			caseName: "walk set on value-typed editor node does not edit the assigned value",
			n:        Map{"b": valueEditorNode{Map{"b": NumberValue(0)}}},
			expr:     `..b = {"b": 9}`,
			want:     Map{"b": Map{"b": NumberValue(9)}},
		}, {
			caseName: "walk intermediate set grows an existing empty array",
			n:        Map{"b": Array{}, "x": Map{"b": Array{}}},
			expr:     `..b[0] = []`,
			want:     Map{"b": Array{Array{}}, "x": Map{"b": Array{Array{}}}},
		}, {
			caseName: "walk set on value-typed editor node",
			n:        Map{"a": Map{"b": NumberValue(0)}, "x": valueEditorNode{Map{"b": NumberValue(1)}}},
			expr:     `..b = 9`,
			want:     Map{"a": Map{"b": NumberValue(9)}, "x": valueEditorNode{Map{"b": NumberValue(9)}}},
		}, {
			caseName: "walk intermediate set on value-typed editor node",
			n:        Map{"x": valueEditorNode{Map{"b": Map{"c": NumberValue(1)}}}},
			expr:     `..b.c = 9`,
			want:     Map{"x": valueEditorNode{Map{"b": Map{"c": NumberValue(9)}}}},
		}, {
			caseName: "negative index out of range set reports the index",
			n:        Array{NumberValue(1), NumberValue(2)},
			expr:     `[-5] = 1`,
			errstr:   `cannot index array with -5`,
		}, {
			caseName: "negative index out of range set on pointer array reports the index",
			n:        &Array{NumberValue(1), NumberValue(2)},
			expr:     `[-5] = 1`,
			errstr:   `cannot index array with -5`,
		}, {
			caseName: "walk set reports set error of editor node",
			n:        Map{"x": setFailingEditorNode{Map{"b": NumberValue(0)}}},
			expr:     `..b = 1`,
			errstr:   `set failed`,
		}, {
			caseName: "walk append reports set error of editor node",
			n:        Map{"x": setFailingEditorNode{Map{"b": Array{}}}},
			expr:     `..b += 1`,
			errstr:   `set failed`,
		}, {
			caseName: "walk append reports the error it stopped for before a set error of editor node",
			n:        Map{"x": setFailingEditorNode{Map{"y": Array{Array{NumberValue(0), Array{}}, NumberValue(5)}}}},
			expr:     `..1 += 1`,
			want:     Map{"x": setFailingEditorNode{Map{"y": Array{Array{NumberValue(0), Array{NumberValue(1)}}, NumberValue(5)}}}},
			errstr:   `cannot append to number`,
		}, {
			caseName: "walk set fails on editor node an outer match would replace",
			n:        Map{"b": setFailingEditorNode{Map{"b": NumberValue(0)}}},
			expr:     `..b = 1`,
			errstr:   `set failed`,
		}, {
			caseName: "walk delete fails on editor node under a key an outer match would delete",
			n:        Map{"b": deleteFailingEditorNode{Map{"b": NumberValue(0)}}},
			expr:     `..b ^?`,
			errstr:   `delete failed`,
		}, {
			caseName: "walk delete reports delete error of editor node",
			n:        Map{"x": deleteFailingEditorNode{Map{"b": NumberValue(0)}}},
			expr:     `..b ^?`,
			errstr:   `delete failed`,
		}, {
			caseName: "intermediate map step reports set error of editor node",
			n:        Map{"x": setFailingEditorNode{Map{"y": Map{"c": NumberValue(0)}}}},
			expr:     `.x.y.c = 1`,
			errstr:   `set failed`,
		}, {
			caseName: "intermediate map step edits editor node without map",
			n:        Map{"x": mapHidingEditorNode{Map{"y": Map{"c": NumberValue(0)}}}},
			expr:     `.x.y.c = 1`,
			want:     Map{"x": mapHidingEditorNode{Map{"y": Map{"c": NumberValue(1)}}}},
		}, {
			caseName: "intermediate map step creates missing key in editor node without map",
			n:        Map{"x": mapHidingEditorNode{Map{}}},
			expr:     `.x.new.c = 1`,
			want:     Map{"x": mapHidingEditorNode{Map{"new": Map{"c": NumberValue(1)}}}},
		}, {
			caseName: "intermediate map step replaces nil value in editor node",
			n:        Map{"x": valueEditorNode{Map{"y": nil}}},
			expr:     `.x.y.c = 1`,
			want:     Map{"x": valueEditorNode{Map{"y": Map{"c": NumberValue(1)}}}},
		}, {
			caseName: "intermediate map step replaces nil value in editor node without map",
			n:        Map{"x": mapHidingEditorNode{Map{"y": nil}}},
			expr:     `.x.y.c = 1`,
			want:     Map{"x": mapHidingEditorNode{Map{"y": Map{"c": NumberValue(1)}}}},
		}, {
			caseName: "select step edits an editor node without map",
			n:        Map{"x": mapHidingEditorNode{Map{"k": Map{}}}},
			expr:     `.x[].y = 1`,
			want:     Map{"x": mapHidingEditorNode{Map{"k": Map{"y": NumberValue(1)}}}},
		}, {
			caseName: "trailing bare dot after a select sets values of an editor node without map",
			n:        Map{"x": mapHidingEditorNode{Map{"k": NumberValue(0)}}},
			expr:     `.x[]. = 1`,
			want:     Map{"x": mapHidingEditorNode{Map{"k": NumberValue(1)}}},
		}, {
			caseName: "select step writes back through an editor node whose map is a copy",
			n:        Map{"x": mapCopyingEditorNode{Map{"k": Nil}}},
			expr:     `.x[].y = 1`,
			want:     Map{"x": mapCopyingEditorNode{Map{"k": Map{"y": NumberValue(1)}}}},
		}, {
			caseName: "trailing bare dot after a select sets values through an editor node whose map is a copy",
			n:        Map{"x": mapCopyingEditorNode{Map{"k": NumberValue(0)}}},
			expr:     `.x[]. = 1`,
			want:     Map{"x": mapCopyingEditorNode{Map{"k": NumberValue(1)}}},
		}, {
			caseName: "select step writes through the map of a wrapper that is not an editor node",
			n:        Map{"x": Any{Node: Map{"k": Map{}}}},
			expr:     `.x[].y = 1`,
			want:     Map{"x": Any{Node: Map{"k": Map{"y": NumberValue(1)}}}},
		}, {
			caseName: "select step on a scalar editor node returns error",
			n:        Map{"x": leafEditorNode{StringValue("s")}},
			expr:     `.x[].y = 1`,
			errstr:   "cannot iterate over string",
		}, {
			caseName: "trailing bare dot after a select on a scalar editor node returns error",
			n:        Map{"x": leafEditorNode{StringValue("s")}},
			expr:     `.x[]. = 1`,
			errstr:   "cannot iterate over string",
		}, {
			caseName: "select with a condition on a scalar editor node returns error",
			n:        Map{"x": leafEditorNode{StringValue("s")}},
			expr:     `.x[.y == 1].z = 1`,
			errstr:   "cannot iterate over string",
		}, {
			caseName: "select step on a null editor node is a no-op",
			n:        Map{"x": leafEditorNode{Nil}},
			expr:     `.x[].y = 1`,
			want:     Map{"x": leafEditorNode{Nil}},
		}, {
			caseName: "select step reports the set error of an editor node",
			n:        Map{"x": setFailingEditorNode{Map{"k": Map{}}}},
			expr:     `.x[].y = 1`,
			errstr:   `set failed`,
		}, {
			caseName: "first() on a scalar editor node reports its set error as [0] does",
			n:        Map{"x": leafEditorNode{StringValue("s")}},
			expr:     `.x.first() = 1`,
			errstr:   "leaf set",
		}, {
			caseName: "first() step on a scalar editor node reports its set error as [0] does",
			n:        Map{"x": leafEditorNode{StringValue("s")}},
			expr:     `.x.first().y = 1`,
			errstr:   "leaf set",
		}, {
			caseName: "first() += on a scalar editor node reports its set error as [0] does",
			n:        Map{"x": leafEditorNode{StringValue("s")}},
			expr:     `.x.first() += 1`,
			errstr:   "leaf set",
		}, {
			caseName: "last() ^? on a scalar editor node reports its delete error as [-1] does",
			n:        Map{"x": leafEditorNode{StringValue("s")}},
			expr:     `.x.last() ^?`,
			errstr:   "leaf delete",
		}, {
			caseName: "key with a quote and a tab is quoted as the query prints it",
			n:        Map{"a": NumberValue(1)},
			expr:     ".a.\"b\\\"c\td\" = 1",
			errstr:   "cannot index number with \"b\\\"c\td\"",
		}, {
			caseName: "first() on an editor node without map errors as on a map",
			n:        Map{"x": mapHidingEditorNode{Map{"k": NumberValue(1)}}},
			expr:     `.x.first() = 1`,
			errstr:   `cannot index object with first()`,
		}, {
			caseName: "last() step on an editor node without map errors as on a map",
			n:        Map{"x": mapHidingEditorNode{Map{"k": NumberValue(1)}}},
			expr:     `.x.last().y = 1`,
			errstr:   `cannot index object with last()`,
		}, {
			caseName: "intermediate map step on editor node wrapping nil map reports its own set error",
			n:        Map{"x": valueEditorNode{Map(nil)}},
			expr:     `.x.y.c = 1`,
			errstr:   `cannot set "y" in a nil map`,
			want:     Map{"x": valueEditorNode{Map(nil)}},
		}, {
			caseName: "last map step on editor node wrapping nil map reports its own set error",
			n:        Map{"x": valueEditorNode{Map(nil)}},
			expr:     `.x.k = 1`,
			errstr:   `cannot set "k" in a nil map`,
		}, {
			caseName: "last index step on editor node wrapping nil map reports its own set error",
			n:        Map{"x": valueEditorNode{Map(nil)}},
			expr:     `.x[0] = 1`,
			errstr:   `cannot set 0 in a nil map`,
		}, {
			caseName: "numeric map step on editor node wrapping a pointer to a nil array grows it in place",
			n:        Map{"x": valueEditorNode{new(Array)}},
			expr:     `.x.0.c = 1`,
			want:     Map{"x": valueEditorNode{&Array{Map{"c": NumberValue(1)}}}},
		}, {
			caseName: "intermediate map step on editor node wrapping a pointer to a nil array rejects a non-numeric key",
			n:        Map{"x": valueEditorNode{new(Array)}},
			expr:     `.x.y.c = 1`,
			errstr:   `cannot index array with "y"`,
			want:     Map{"x": valueEditorNode{new(Array)}},
		}, {
			caseName: "intermediate map step replaces null value",
			n:        Map{"y": Nil},
			expr:     `.y.c = 1`,
			want:     Map{"y": Map{"c": NumberValue(1)}},
		}, {
			caseName: "intermediate map step keeps pointer array",
			n:        Map{"x": &Array{Map{"c": NumberValue(0)}}},
			expr:     `.x.0.c = 1`,
			want:     Map{"x": &Array{Map{"c": NumberValue(1)}}},
		}, {
			caseName: "intermediate map step grows pointer array",
			n:        Map{"x": &Array{}},
			expr:     `.x.2.c = 1`,
			want:     Map{"x": &Array{nil, nil, Map{"c": NumberValue(1)}}},
		}, {
			caseName: "intermediate map step rejects non-numeric key on pointer array",
			n:        Map{"x": &Array{}},
			expr:     `.x.foo.c = 1`,
			errstr:   `cannot index array with "foo"`,
		}, {
			caseName: "intermediate map step rejects non-numeric key on a pointer to a nil array",
			n:        Map{"x": new(Array)},
			expr:     `.x.y.c = 1`,
			errstr:   `cannot index array with "y"`,
		}, {
			caseName: "intermediate map step keeps nil pointer array",
			n:        Map{"x": new(Array)},
			expr:     `.x[0].c = 1`,
			want:     Map{"x": &Array{Map{"c": NumberValue(1)}}},
		}, {
			caseName: "numeric map step grows a pointer to a nil array in place",
			n:        Map{"x": new(Array)},
			expr:     `.x.0.c = 1`,
			want:     Map{"x": &Array{Map{"c": NumberValue(1)}}},
		}, {
			caseName: "set through a pointer to a nil map",
			n:        Map{"a": new(Map)},
			expr:     `.a.x = 1`,
			want:     Map{"a": &Map{"x": NumberValue(1)}},
		}, {
			caseName: "append through a pointer to a nil map",
			n:        Map{"a": new(Map)},
			expr:     `.a.x += 1`,
			want:     Map{"a": &Map{"x": Array{NumberValue(1)}}},
		}, {
			caseName: "intermediate map step through a pointer to a nil map",
			n:        Map{"a": new(Map)},
			expr:     `.a.x.y = 1`,
			want:     Map{"a": &Map{"x": Map{"y": NumberValue(1)}}},
		}, {
			caseName: "index step through a pointer to a nil map sets the key",
			n:        Map{"a": new(Map)},
			expr:     `.a[0].y = 1`,
			want:     Map{"a": &Map{"0": Map{"y": NumberValue(1)}}},
		}, {
			caseName: "set through a pointer to a nil map in Any",
			n:        Map{"a": Any{Node: new(Map)}},
			expr:     `.a.x = 1`,
			want:     Map{"a": Any{Node: &Map{"x": NumberValue(1)}}},
		}, {
			caseName: "set on a pointer to a nil map root",
			n:        new(Map),
			expr:     `.x = 1`,
			want:     &Map{"x": NumberValue(1)},
		}, {
			caseName: "index step under a pointer array writes through a pointer to a nil map",
			n:        &Array{new(Map)},
			expr:     `.[0].x = 1`,
			want:     &Array{&Map{"x": NumberValue(1)}},
		}, {
			caseName: "index step under a pointer array writes through a pointer to a nil array",
			n:        &Array{new(Array)},
			expr:     `.[0][0] = 1`,
			want:     &Array{&Array{NumberValue(1)}},
		}, {
			caseName: "index step under a pointer array replaces a nil pointer map",
			n:        &Array{(*Map)(nil)},
			expr:     `.[0].x = 1`,
			want:     &Array{Map{"x": NumberValue(1)}},
		}, {
			caseName: "index step under a pointer array on editor node wrapping nil map reports its own set error",
			n:        &Array{valueEditorNode{Map(nil)}},
			expr:     `.[0].y = 1`,
			errstr:   `cannot set "y" in a nil map`,
		}, {
			caseName: "index step under a pointer array fails on a custom node wrapping a nil map",
			n:        &Array{plainNode{Map(nil)}},
			expr:     `.[0].x = 1`,
			errstr:   `cannot index object with "x"`,
			want:     &Array{plainNode{Map(nil)}},
		}, {
			caseName: "index step under a pointer array fails on a custom node wrapping a nil array",
			n:        &Array{plainNode{Array(nil)}},
			expr:     `.[0][0] = 1`,
			errstr:   `cannot index array with 0`,
			want:     &Array{plainNode{Array(nil)}},
		}, {
			caseName: "index step under an array fails on a custom node wrapping a nil map",
			n:        Array{plainNode{Map(nil)}},
			expr:     `.[0].x = 1`,
			errstr:   `cannot index object with "x"`,
			want:     Array{plainNode{Map(nil)}},
		}, {
			caseName: "intermediate map step fails on a custom node wrapping a nil map",
			n:        Map{"a": plainNode{Map(nil)}},
			expr:     `.a.x.y = 1`,
			errstr:   `cannot index object with "x"`,
			want:     Map{"a": plainNode{Map(nil)}},
		}, {
			caseName: "intermediate index step fails on a custom node wrapping a nil map",
			n:        Map{"a": plainNode{Map(nil)}},
			expr:     `.a[0].y = 1`,
			errstr:   `cannot index object with 0`,
			want:     Map{"a": plainNode{Map(nil)}},
		}, {
			caseName: "intermediate delete fails on a custom node wrapping a nil map",
			n:        Map{"a": plainNode{Map(nil)}},
			expr:     `.a.x.y ^?`,
			errstr:   `cannot index object with "x"`,
			want:     Map{"a": plainNode{Map(nil)}},
		}, {
			caseName: "intermediate append fails on a custom node wrapping a nil map",
			n:        Map{"a": plainNode{Map(nil)}},
			expr:     `.a.x.y += 1`,
			errstr:   `cannot index object with "x"`,
			want:     Map{"a": plainNode{Map(nil)}},
		}, {
			caseName: "intermediate map step fails on a custom node wrapping a nil array",
			n:        Map{"a": plainNode{Array(nil)}},
			expr:     `.a.x.y = 1`,
			errstr:   `cannot index array with "x"`,
			want:     Map{"a": plainNode{Array(nil)}},
		}, {
			caseName: "intermediate index step fails on a custom node wrapping a nil array",
			n:        Map{"a": plainNode{Array(nil)}},
			expr:     `.a[0].y = 1`,
			errstr:   `cannot index array with 0`,
			want:     Map{"a": plainNode{Array(nil)}},
		}, {
			caseName: "intermediate map step fails on a custom root wrapping a nil map",
			n:        plainNode{Map(nil)},
			expr:     `.x.y = 1`,
			errstr:   `cannot index object with "x"`,
			want:     plainNode{Map(nil)},
		}, {
			caseName: "intermediate index step fails on a custom root wrapping a nil array",
			n:        plainNode{Array(nil)},
			expr:     `.[0].y = 1`,
			errstr:   `cannot index array with 0`,
			want:     plainNode{Array(nil)},
		}, {
			caseName: "intermediate map step under a pointer array fails on a custom node wrapping a nil map",
			n:        &Array{plainNode{Map(nil)}},
			expr:     `.[0].x.y = 1`,
			errstr:   `cannot index object with "x"`,
			want:     &Array{plainNode{Map(nil)}},
		}, {
			caseName: "intermediate index step under a pointer array fails on a custom node wrapping a nil array",
			n:        &Array{plainNode{Array(nil)}},
			expr:     `.[0][0].y = 1`,
			errstr:   `cannot index array with 0`,
			want:     &Array{plainNode{Array(nil)}},
		}, {
			caseName: "iterate step fails on a custom node wrapping a nil map",
			n:        Map{"a": Array{plainNode{Map(nil)}, Map{}}},
			expr:     `.a[].x.y = 1`,
			errstr:   `cannot index object with "x"`,
			want:     Map{"a": Array{plainNode{Map(nil)}, Map{}}},
		}, {
			caseName: "iterate step stops at a custom node wrapping a nil map after an earlier match",
			n:        Map{"a": Array{Map{}, plainNode{Map(nil)}}},
			expr:     `.a[].x.y = 1`,
			errstr:   `cannot index object with "x"`,
			want:     Map{"a": Array{Map{"x": Map{"y": NumberValue(1)}}, plainNode{Map(nil)}}},
		}, {
			caseName: "walk step fails on a custom node wrapping a nil map",
			n:        Map{"b": Map{"a": plainNode{Map(nil)}}},
			expr:     `..a.x.y = 1`,
			errstr:   `cannot index object with "x"`,
			want:     Map{"b": Map{"a": plainNode{Map(nil)}}},
		}, {
			caseName: "walk step fails on a custom node wrapping a nil array",
			n:        Map{"b": Map{"a": plainNode{Array(nil)}}},
			expr:     `..a[0].y = 1`,
			errstr:   `cannot index array with 0`,
			want:     Map{"b": Map{"a": plainNode{Array(nil)}}},
		}, {
			caseName: "intermediate last() step fails on a custom node wrapping a nil array",
			n:        Map{"a": plainNode{Array(nil)}},
			expr:     `.a.last().y = 1`,
			errstr:   `cannot index array with -1`,
			want:     Map{"a": plainNode{Array(nil)}},
		}, {
			caseName: "intermediate delete fails on a custom node wrapping a nil array",
			n:        Map{"a": plainNode{Array(nil)}},
			expr:     `.a[0].y ^?`,
			errstr:   `cannot index array with 0`,
			want:     Map{"a": plainNode{Array(nil)}},
		}, {
			caseName: "intermediate append fails on a custom node wrapping a nil array",
			n:        Map{"a": plainNode{Array(nil)}},
			expr:     `.a[0].y += 1`,
			errstr:   `cannot index array with 0`,
			want:     Map{"a": plainNode{Array(nil)}},
		}, {
			caseName: "intermediate delete under a pointer array fails on a custom node wrapping a nil array",
			n:        &Array{plainNode{Array(nil)}},
			expr:     `.[0][0].y ^?`,
			errstr:   `cannot index array with 0`,
			want:     &Array{plainNode{Array(nil)}},
		}, {
			caseName: "intermediate append on a custom root wrapping a nil array fails",
			n:        plainNode{Array(nil)},
			expr:     `.[0].y += 1`,
			errstr:   `cannot index array with 0`,
			want:     plainNode{Array(nil)},
		}, {
			caseName: "walk step stops at a custom node wrapping a nil map after an earlier match",
			n:        Map{"b": Map{"a": Map{}}, "c": Map{"a": plainNode{Map(nil)}}},
			expr:     `..a.x.y = 1`,
			errstr:   `cannot index object with "x"`,
			want:     Map{"b": Map{"a": Map{"x": Map{"y": NumberValue(1)}}}, "c": Map{"a": plainNode{Map(nil)}}},
		}, {
			caseName: "intermediate delete on a custom root wrapping null is a no-op",
			n:        plainNode{Nil},
			expr:     `.x.y ^?`,
			want:     plainNode{Nil},
		}, {
			caseName: "intermediate map step fails on an Any wrapping a custom node over a nil map",
			n:        Map{"a": Any{plainNode{Map(nil)}}},
			expr:     `.a.x.y = 1`,
			errstr:   `cannot index object with "x"`,
			want:     Map{"a": Any{plainNode{Map(nil)}}},
		}, {
			caseName: "intermediate map step fails on a custom node wrapping a pointer to a nil map",
			n:        Map{"a": plainNode{new(Map)}},
			expr:     `.a.x.y = 1`,
			errstr:   `cannot index object with "x"`,
			want:     Map{"a": plainNode{new(Map)}},
		}, {
			caseName: "intermediate delete fails on a custom node wrapping a pointer to a nil map",
			n:        Map{"a": plainNode{new(Map)}},
			expr:     `.a.x.y ^?`,
			errstr:   `cannot index object with "x"`,
			want:     Map{"a": plainNode{new(Map)}},
		}, {
			caseName: "intermediate map step fails on a custom scalar node reporting IsNil",
			n:        Map{"a": nilScalarNode{}},
			expr:     `.a.x.y = 1`,
			errstr:   `cannot index string with "x"`,
			want:     Map{"a": nilScalarNode{}},
		}, {
			caseName: "delete through a pointer to a nil map is a no-op",
			n:        Map{"a": new(Map)},
			expr:     `.a.x ^?`,
			want:     Map{"a": new(Map)},
		}, {
			caseName: "delete through null intermediate is a no-op",
			n:        Map{"x": Map{"y": Nil}},
			expr:     `.x.y.z ^?`,
			want:     Map{"x": Map{"y": Nil}},
		}, {
			caseName: "delete through missing intermediate is a no-op",
			n:        Map{"x": Map{}},
			expr:     `.x.y[0].z ^?`,
			want:     Map{"x": Map{}},
		},
		// --- Null-like nodes are replaced however they are reached (#147) ---
		{
			caseName: "set past null reached through walk creates a map",
			n:        Map{"a": Map{"b": Nil}},
			expr:     `..b.x = 1`,
			want:     Map{"a": Map{"b": Map{"x": NumberValue(1)}}},
		}, {
			caseName: "set two keys past null reached through walk creates nested maps",
			n:        Map{"a": Map{"b": Nil}},
			expr:     `..b.x.y = 1`,
			want:     Map{"a": Map{"b": Map{"x": Map{"y": NumberValue(1)}}}},
		}, {
			caseName: "set index past null reached through walk creates an array",
			n:        Map{"a": Map{"b": Nil}},
			expr:     `..b[0] = 1`,
			want:     Map{"a": Map{"b": Array{NumberValue(1)}}},
		}, {
			caseName: "append past null reached through walk creates an array",
			n:        Map{"a": Map{"b": Nil}},
			expr:     `..b.x += 1`,
			want:     Map{"a": Map{"b": Map{"x": Array{NumberValue(1)}}}},
		}, {
			caseName: "set past go nil reached through walk creates a map",
			n:        Map{"a": Map{"b": nil}},
			expr:     `..b.x = 1`,
			want:     Map{"a": Map{"b": Map{"x": NumberValue(1)}}},
		}, {
			caseName: "set on nil map value replaces it",
			n:        Map{"m": Map(nil)},
			expr:     `.m.k = 1`,
			want:     Map{"m": Map{"k": NumberValue(1)}},
		}, {
			caseName: "append on nil map value replaces it",
			n:        Map{"m": Map(nil)},
			expr:     `.m.k += 1`,
			want:     Map{"m": Map{"k": Array{NumberValue(1)}}},
		}, {
			caseName: "set two keys past nil map value replaces it",
			n:        Map{"m": Map(nil)},
			expr:     `.m.k.x = 1`,
			want:     Map{"m": Map{"k": Map{"x": NumberValue(1)}}},
		}, {
			caseName: "set index on nil array value replaces it",
			n:        Map{"m": Array(nil)},
			expr:     `.m[0] = 1`,
			want:     Map{"m": Array{NumberValue(1)}},
		}, {
			caseName: "delete on nil map value is a no-op",
			n:        Map{"m": Map(nil)},
			expr:     `.m.k ^?`,
			want:     Map{"m": Map(nil)},
		}, {
			caseName: "set on nil map element reached through select replaces it",
			n:        Map{"a": Array{Map(nil)}},
			expr:     `.a[].k = 1`,
			want:     Map{"a": Array{Map{"k": NumberValue(1)}}},
		}, {
			caseName: "set on nil map reached through walk replaces it",
			n:        Map{"a": Map{"b": Map(nil)}},
			expr:     `..b.k = 1`,
			want:     Map{"a": Map{"b": Map{"k": NumberValue(1)}}},
		}, {
			caseName: "set on null root creates a map",
			n:        Nil,
			expr:     `.k = 1`,
			want:     Map{"k": NumberValue(1)},
		}, {
			caseName: "set two keys on null root creates nested maps",
			n:        Nil,
			expr:     `.a.b = 1`,
			want:     Map{"a": Map{"b": NumberValue(1)}},
		}, {
			caseName: "set on nil map root replaces it",
			n:        Map(nil),
			expr:     `.k = 1`,
			want:     Map{"k": NumberValue(1)},
		}, {
			caseName: "delete on null root is a no-op",
			n:        Nil,
			expr:     `.k ^?`,
			want:     Nil,
		}, {
			caseName: "delete through a method step on a null root is a no-op",
			n:        Nil,
			expr:     `.a.first().b ^?`,
			want:     Nil,
		}, {
			caseName: "delete with an unsupported query on a null root is a syntax error",
			n:        Nil,
			expr:     `"x" ^?`,
			errstr:   `syntax error: unsupported edit query: "x"`,
		}, {
			caseName: "delete with [] on a null root leaves it",
			n:        Nil,
			expr:     `.[] ^?`,
			want:     Nil,
		}, {
			caseName: "append to nil array value creates the array",
			n:        Map{"m": Array(nil)},
			expr:     `.m += 1`,
			want:     Map{"m": Array{NumberValue(1)}},
		}, {
			caseName: "append to nil map value creates the array",
			n:        Map{"m": Map(nil)},
			expr:     `.m += 1`,
			want:     Map{"m": Array{NumberValue(1)}},
		}, {
			caseName: "append to nil array element by index creates the array",
			n:        Map{"a": Array{Array(nil)}},
			expr:     `.a[0] += 1`,
			want:     Map{"a": Array{Array{NumberValue(1)}}},
		}, {
			caseName: "walk append on null creates the array",
			n:        Map{"b": Nil},
			expr:     `..b += 1`,
			want:     Map{"b": Array{NumberValue(1)}},
		}, {
			caseName: "walk append on nil array creates the array",
			n:        Map{"b": Array(nil)},
			expr:     `..b += 1`,
			want:     Map{"b": Array{NumberValue(1)}},
		}, {
			caseName: "walk append on nested null creates the array",
			n:        Map{"x": Map{"b": Nil}},
			expr:     `..b += 1`,
			want:     Map{"x": Map{"b": Array{NumberValue(1)}}},
		}, {
			caseName: "nil map reached through first() is replaced for an index step",
			n:        Map{"a": Array{Map(nil)}},
			expr:     `.a.first()[0].x = 1`,
			want:     Map{"a": Array{Array{Map{"x": NumberValue(1)}}}},
		}, {
			caseName: "nil map reached through first() is replaced",
			n:        Map{"a": Array{Map(nil)}},
			expr:     `.a.first().k = 1`,
			want:     Map{"a": Array{Map{"k": NumberValue(1)}}},
		},
		// --- Edit paths: groups, slices and methods ---
		{
			caseName: "group without a pipe is flattened",
			n:        Map{"a": Array{}},
			expr:     `(.a[0]).b = 1`,
			want:     Map{"a": Array{Map{"b": NumberValue(1)}}},
		}, {
			caseName: "group without a pipe is flattened on a null root",
			n:        Nil,
			expr:     `(.a[0]).b = 1`,
			want:     Map{"a": Array{Map{"b": NumberValue(1)}}},
		}, {
			caseName: "group with a pipe is an unsupported edit query",
			n:        Map{"a": Array{Map{"b": NumberValue(0)}}},
			expr:     `(.a | .[0]).b = 1`,
			errstr:   `syntax error: unsupported edit query: (.a | .[0])`,
		}, {
			caseName: "group around the whole query is checked like a top-level pipe",
			n:        Map{"a": Array{Map{"x": NumberValue(1)}}},
			expr:     `(.a | .[0]) = 9`,
			errstr:   `syntax error: unsupported edit query: | .[0]`,
		}, {
			caseName: "one step and a trailing dot after a pipe is an unsupported edit query",
			n:        Map{"a": Array{NumberValue(1)}},
			expr:     `.a | .[]. = 9`,
			errstr:   `syntax error: unsupported edit query: | .[].`,
		}, {
			caseName: "delete one step after a pipe is an unsupported edit query",
			n:        Map{"a": Array{NumberValue(1)}},
			expr:     `.a | .[0] ^?`,
			errstr:   `syntax error: unsupported edit query: | .[0]`,
		}, {
			caseName: "two steps after a pipe are an unsupported edit query",
			n:        Map{"a": Array{Map{"x": NumberValue(1)}, Map{"x": NumberValue(2)}}},
			expr:     `.a[] | .[].x = 9`,
			errstr:   `syntax error: unsupported edit query: | .[].x`,
		}, {
			caseName: "a walk after a pipe is an unsupported edit query",
			n:        Map{"a": Array{Map{"x": NumberValue(1)}}},
			expr:     `.a | ..x = 9`,
			errstr:   `syntax error: unsupported edit query: | ..x`,
		}, {
			caseName: "a walk delete after a pipe is an unsupported edit query",
			n:        Map{"a": Array{Map{"x": NumberValue(1)}}},
			expr:     `.a | ..x ^?`,
			errstr:   `syntax error: unsupported edit query: | ..x`,
		}, {
			caseName: "a walk and a trailing dot after a pipe is an unsupported edit query",
			n:        Map{"a": Array{Map{"x": NumberValue(1)}}},
			expr:     `.a | ..x. = 9`,
			errstr:   `syntax error: unsupported edit query: | ..x.`,
		}, {
			caseName: "a numeric walk after a pipe is an unsupported edit query",
			n:        Map{"a": Map{"0": NumberValue(1), "b": Map{"0": NumberValue(2)}}},
			expr:     `.a | ..0 = 9`,
			errstr:   `syntax error: unsupported edit query: | ..0`,
		}, {
			caseName: "a pipe right after a pipe is an empty expression",
			n:        Map{"a": NumberValue(1)},
			expr:     `.a | | = 9`,
			errstr:   `syntax error: empty expression: ".a | | = 9"`,
		}, {
			caseName: "a method after a pipe is reported with the pipe",
			n:        Map{"a": Array{NumberValue(1)}},
			expr:     `.a | sort() = 9`,
			errstr:   `syntax error: unsupported edit query: | sort()`,
		}, {
			caseName: "a method before a pipe is reported as the method",
			n:        Map{"a": Array{Map{"x": NumberValue(1)}}},
			expr:     `.a.sort() | .b | .[0].x = 9`,
			errstr:   `syntax error: unsupported edit query: sort()`,
		}, {
			caseName: "a delete through a pipe is rejected before it duplicates an element",
			n:        Map{"a": Array{Map{"x": NumberValue(1)}, Map{"x": NumberValue(2)}}},
			expr:     `.a | .[0][0] ^?`,
			errstr:   `syntax error: unsupported edit query: | .[0][0]`,
		}, {
			caseName: "a set through a pipe is rejected before it is lost",
			n:        Map{"a": Array{Map{"x": NumberValue(1)}}},
			expr:     `.a | .[0][5] = 9`,
			errstr:   `syntax error: unsupported edit query: | .[0][5]`,
		}, {
			caseName: "the first of two pipes is reported with what follows it",
			n:        Map{"a": Array{Map{"x": NumberValue(1)}}},
			expr:     `.a | .b | .[0].x = 9`,
			errstr:   `syntax error: unsupported edit query: | .b | .[0].x`,
		}, {
			caseName: "a pipe behind sort is reported as sort",
			n:        Map{"a": Array{Map{"k": NumberValue(2)}, Map{"k": NumberValue(1)}}},
			expr:     `.a.sort(.k) | .[0][0].k = 9`,
			errstr:   `syntax error: unsupported edit query: sort(".k")`,
		}, {
			caseName: "a pipe behind count is reported as count",
			n:        Map{"a": Array{Map{"k": NumberValue(1)}}},
			expr:     `.a.count() | ..k = 9`,
			errstr:   `syntax error: unsupported edit query: count()`,
		}, {
			caseName: "a pipe inside a selector is only read",
			n: Map{"a": Array{
				Map{"b": Array{NumberValue(1)}, "c": NumberValue(0)},
				Map{"b": Array{}, "c": NumberValue(0)},
				Map{"b": StringValue("s"), "c": NumberValue(0)},
			}},
			expr: `.a[.b[] | count()].c = 1`,
			want: Map{"a": Array{
				Map{"b": Array{NumberValue(1)}, "c": NumberValue(1)},
				Map{"b": Array{}, "c": NumberValue(0)},
				Map{"b": StringValue("s"), "c": NumberValue(0)},
			}},
		}, {
			caseName: "a group after a pipe is reported flattened",
			n:        Map{"a": Array{Map{"b": Map{"c": NumberValue(0)}}}},
			expr:     `.a | (.b).c = 1`,
			errstr:   `syntax error: unsupported edit query: | .b.c`,
		}, {
			caseName: "first() alone after a pipe is an unsupported edit query",
			n:        Map{"a": Array{NumberValue(1)}},
			expr:     `.a | first() = 9`,
			errstr:   `syntax error: unsupported edit query: | first()`,
		}, {
			caseName: "slice step edits each element in range",
			n:        Map{"a": Array{Map{"b": NumberValue(0)}, Map{"b": NumberValue(5)}}},
			expr:     `.a[1:].b = 1`,
			want:     Map{"a": Array{Map{"b": NumberValue(0)}, Map{"b": NumberValue(1)}}},
		}, {
			caseName: "slice step writes back a grown element",
			n:        Map{"a": Array{Array{}, Array{}}},
			expr:     `.a[0:1][0] = 1`,
			want:     Map{"a": Array{Array{NumberValue(1)}, Array{}}},
		}, {
			caseName: "delete through a slice step",
			n:        Map{"a": Array{Map{"b": NumberValue(0), "c": NumberValue(1)}, Map{"b": NumberValue(5)}}},
			expr:     `.a[:1].b ^?`,
			want:     Map{"a": Array{Map{"c": NumberValue(1)}, Map{"b": NumberValue(5)}}},
		}, {
			caseName: "empty slice step is a no-op",
			n:        Map{"a": Array{NumberValue(1), NumberValue(2)}},
			expr:     `.a[2:1][0] = 9`,
			want:     Map{"a": Array{NumberValue(1), NumberValue(2)}},
		}, {
			caseName: "slice step on a string errors",
			n:        Map{"s": StringValue("hi")},
			expr:     `.s[0:1].x = 1`,
			errstr:   `cannot index string with [0:1]`,
		}, {
			caseName: "last() step edits the last element",
			n:        Map{"a": Array{Map{"b": NumberValue(0)}, Map{"b": NumberValue(5)}}},
			expr:     `.a.last().b = 1`,
			want:     Map{"a": Array{Map{"b": NumberValue(0)}, Map{"b": NumberValue(1)}}},
		}, {
			caseName: "first() as the last step sets the first element",
			n:        Map{"a": Array{NumberValue(1), NumberValue(2)}},
			expr:     `.a.first() = 9`,
			want:     Map{"a": Array{NumberValue(9), NumberValue(2)}},
		}, {
			caseName: "last() as the last step deletes the last element",
			n:        Map{"a": Array{NumberValue(1), NumberValue(2)}},
			expr:     `.a.last() ^?`,
			want:     Map{"a": Array{NumberValue(1)}},
		}, {
			caseName: "first() step on null creates the array",
			n:        Map{"a": Nil},
			expr:     `.a.first().x = 1`,
			want:     Map{"a": Array{Map{"x": NumberValue(1)}}},
		}, {
			caseName: "last() on null creates nothing",
			n:        Map{"a": Nil},
			expr:     `.a.last() = 1`,
			want:     Map{"a": Nil},
		}, {
			caseName: "last() step on null creates nothing",
			n:        Map{"a": Nil},
			expr:     `.a.last().c = 1`,
			want:     Map{"a": Nil},
		}, {
			caseName: "negative index on null creates nothing",
			n:        Map{"a": Nil},
			expr:     `.a[-1] = 1`,
			want:     Map{"a": Nil},
		}, {
			caseName: "negative index after a created map creates nothing",
			n:        Map{"a": Nil},
			expr:     `.a.b[-1].c = 1`,
			want:     Map{"a": Nil},
		}, {
			caseName: "last() on a null root leaves it null",
			n:        Nil,
			expr:     `.last() = 1`,
			want:     Nil,
		}, {
			caseName: "negative index on a null root leaves it null",
			n:        Nil,
			expr:     `.[-1] = 1`,
			want:     Nil,
		}, {
			caseName: "append at a negative index on a null root leaves it null",
			n:        Nil,
			expr:     `.[-1] += 1`,
			want:     Nil,
		}, {
			caseName: "delete at a negative index on a null root is a no-op",
			n:        Nil,
			expr:     `.[-1] ^?`,
			want:     Nil,
		}, {
			caseName: "delete last() on a null root is a no-op",
			n:        Nil,
			expr:     `.last() ^?`,
			want:     Nil,
		}, {
			caseName: "last() step on a null root leaves it null",
			n:        Nil,
			expr:     `.last().a = 1`,
			want:     Nil,
		}, {
			caseName: "first() step on a map errors",
			n:        Map{"m": Map{"k": NumberValue(1)}},
			expr:     `.m.first().x = 1`,
			errstr:   `cannot index object with first()`,
		}, {
			caseName: "last() as the last step on a map errors",
			n:        Map{"m": Map{"k": NumberValue(1)}},
			expr:     `.m.last() = 1`,
			errstr:   `cannot index object with last()`,
		}, {
			caseName: "other method step is an unsupported edit query",
			n:        Map{"a": Array{Map{"b": NumberValue(0)}}},
			expr:     `.a.sort()[0] = 9`,
			errstr:   `syntax error: unsupported edit query: sort()`,
		}, {
			caseName: "other method as the last step is an unsupported edit query",
			n:        Map{"a": Map{"b": NumberValue(0)}},
			expr:     `.a.keys() = 1`,
			errstr:   `syntax error: unsupported edit query: keys()`,
		}, {
			caseName: "literal query is an unsupported edit query",
			n:        Map{},
			expr:     `"x" = 1`,
			errstr:   `syntax error: unsupported edit query: "x"`,
		}, {
			caseName: "literal next to a step is a syntax error",
			n:        Map{},
			expr:     `"x".b = 1`,
			errstr:   `syntax error: unexpected literal "x": "\"x\".b = 1"`,
		}, {
			caseName: "empty group step is a syntax error",
			n:        Map{"a": Array{NumberValue(1)}},
			expr:     `.a.first ().b = 1`,
			errstr:   `syntax error: empty expression: ".a.first ().b = 1"`,
		}, {
			caseName: "empty group as the last step is a syntax error",
			n:        Map{},
			expr:     `.a.() = 1`,
			errstr:   `syntax error: empty expression: ".a.() = 1"`,
		}, {
			caseName: "unsupported last step errors before reaching missing data",
			n:        Map{},
			expr:     `.a.sort() = 1`,
			errstr:   `syntax error: unsupported edit query: sort()`,
		}, {
			caseName: "unsupported step errors before reaching missing data",
			n:        Map{},
			expr:     `.a.sort().b = 1`,
			errstr:   `syntax error: unsupported edit query: sort()`,
		}, {
			caseName: "trailing pipe is an unsupported edit query on missing data",
			n:        Map{},
			expr:     `.a |= 1`,
			errstr:   `syntax error: unsupported edit query: |`,
		}, {
			caseName: "trailing pipe is an unsupported edit query on present data",
			n:        Map{"a": Map{"b": NumberValue(1)}},
			expr:     `.a.b |= 2`,
			errstr:   `syntax error: unsupported edit query: |`,
		}, {
			caseName: "trailing pipe after a select is an unsupported edit query",
			n:        Map{},
			expr:     `.a[] |= 1`,
			errstr:   `syntax error: unsupported edit query: |`,
		}, {
			caseName: "slice step keeps a *Array",
			n:        Map{"a": &Array{Map{"x": NumberValue(1)}}},
			expr:     `.a[0:1].x = 9`,
			want:     Map{"a": &Array{Map{"x": NumberValue(9)}}},
		}, {
			caseName: "slice step creates a nil element in a *Array",
			n:        Map{"a": &Array{nil}},
			expr:     `.a[0:1].x = 1`,
			want:     Map{"a": &Array{Map{"x": NumberValue(1)}}},
		}, {
			caseName: "select step creates a nil element in a *Array",
			n:        Map{"a": &Array{nil}},
			expr:     `.a[].x = 1`,
			want:     Map{"a": &Array{Map{"x": NumberValue(1)}}},
		}, {
			caseName: "slice step keeps a custom EditorNode",
			n:        Map{"a": &pointerEditorNode{&Array{nil}}},
			expr:     `.a[0:1].x = 1`,
			want:     Map{"a": &pointerEditorNode{&Array{Map{"x": NumberValue(1)}}}},
		},

		// --- Nil pointer nodes ---
		{
			caseName: "nil *Array treated as null on set through it",
			n:        Map{"a": (*Array)(nil)},
			expr:     `.a.x = 1`,
			want:     Map{"a": Map{"x": NumberValue(1)}},
		}, {
			caseName: "nil *Map treated as null on set through an index",
			n:        Map{"a": (*Map)(nil)},
			expr:     `.a[0].x = 1`,
			want:     Map{"a": Array{Map{"x": NumberValue(1)}}},
		}, {
			caseName: "nil *Any left as it is by an iterate",
			n:        Map{"a": (*Any)(nil)},
			expr:     `.a[].x = 1`,
			want:     Map{"a": (*Any)(nil)},
		}, {
			caseName: "nil *StringValue treated as null on append",
			n:        Map{"a": (*StringValue)(nil)},
			expr:     `.a += 1`,
			want:     Map{"a": Array{NumberValue(1)}},
		}, {
			caseName: "nil custom pointer node treated as null",
			n:        Map{"a": (*leafEditorNode)(nil)},
			expr:     `.a.x = 1`,
			want:     Map{"a": Map{"x": NumberValue(1)}},
		}, {
			caseName: "nil pointer node skipped by a walk",
			n:        Map{"a": (*Map)(nil), "x": NumberValue(0)},
			expr:     `..x = 1`,
			want:     Map{"a": (*Map)(nil), "x": NumberValue(1)},
		}, {
			caseName: "nil pointer root replaced like a null root",
			n:        (*Map)(nil),
			expr:     `.x = 1`,
			want:     Map{"x": NumberValue(1)},
		}, {
			caseName: "pointer Any wrapping nil treated as null on set through it",
			n:        Map{"a": &Any{}},
			expr:     `.a.x = 1`,
			want:     Map{"a": Map{"x": NumberValue(1)}},
		}, {
			caseName: "delete by index inside an Any edits the pointer array it wraps",
			n:        Map{"a": Any{Node: &Array{NumberValue(1), NumberValue(2)}}},
			expr:     `.a[0] ^?`,
			want:     Map{"a": Any{Node: &Array{NumberValue(2)}}},
		}, {
			caseName: "set past the end inside an Any grows the pointer array it wraps",
			n:        Map{"a": Any{Node: &Array{NumberValue(1)}}},
			expr:     `.a[2] = 5`,
			want:     Map{"a": Any{Node: &Array{NumberValue(1), nil, NumberValue(5)}}},
		}, {
			caseName: "delete by key inside a pointer Any edits the map it wraps",
			n:        Map{"a": &Any{Node: &pointerEditorNode{Map{"b": NumberValue(1)}}}},
			expr:     `.a.b ^?`,
			want:     Map{"a": &Any{Node: &pointerEditorNode{Map{}}}},
		}, {
			caseName: "delete by index on an Any root edits the pointer array it wraps",
			n:        Any{Node: &Array{NumberValue(1), NumberValue(2)}},
			expr:     `[0] ^?`,
			want:     Any{Node: &Array{NumberValue(2)}},
		}, {
			caseName: "append to a nil pointer root",
			n:        (*Array)(nil),
			expr:     `. += 1`,
			want:     Array{NumberValue(1)},
		}, {
			caseName: "append to a nil root",
			n:        nil,
			expr:     `. += 1`,
			want:     Array{NumberValue(1)},
		}, {
			caseName: "append to a null root",
			n:        Nil,
			expr:     `. += 1`,
			want:     Array{NumberValue(1)},
		}, {
			caseName: "append to a pointer to a nil array",
			n:        Map{"a": new(Array)},
			expr:     `.a += 1`,
			want:     Map{"a": Array{NumberValue(1)}},
		}, {
			caseName: "failing set leaves no intermediate on a map",
			n:        Map{},
			expr:     `.a[16777216] = 1`,
			want:     Map{},
			errstr:   "array index 16777216 exceeds maximum 16777215",
		}, {
			caseName: "failing set leaves a null root as it was",
			n:        Nil,
			expr:     `.a[16777216] = 1`,
			want:     Nil,
			errstr:   "array index 16777216 exceeds maximum 16777215",
		}, {
			caseName: "failing append leaves a null root as it was",
			n:        Nil,
			expr:     `.a[16777216] += 1`,
			want:     Nil,
			errstr:   "array index 16777216 exceeds maximum 16777215",
		}, {
			caseName: "failing set leaves a nil pointer root as it was",
			n:        (*Map)(nil),
			expr:     `.a[16777216] = 1`,
			want:     (*Map)(nil),
			errstr:   "array index 16777216 exceeds maximum 16777215",
		}, {
			caseName: "failing set leaves a null key as it was",
			n:        Map{"a": Nil},
			expr:     `.a.b[16777216] = 1`,
			want:     Map{"a": Nil},
			errstr:   "array index 16777216 exceeds maximum 16777215",
		}, {
			caseName: "failing set leaves an array ungrown",
			n:        Map{"a": Array{NumberValue(0)}},
			expr:     `.a[3][16777216] = 1`,
			want:     Map{"a": Array{NumberValue(0)}},
			errstr:   "array index 16777216 exceeds maximum 16777215",
		}, {
			caseName: "failing set leaves no intermediate in a pointer array",
			n:        Map{"a": &Array{}},
			expr:     `.a[0].b[16777216] = 1`,
			want:     Map{"a": &Array{}},
			errstr:   "array index 16777216 exceeds maximum 16777215",
		}, {
			caseName: "failing set leaves no intermediate in a custom node",
			n:        &pointerEditorNode{Map{}},
			expr:     `.a.b[16777216] = 1`,
			want:     &pointerEditorNode{Map{}},
			errstr:   "array index 16777216 exceeds maximum 16777215",
		}, {
			caseName: "append to a scalar root returns error",
			n:        NumberValue(1),
			expr:     `. += 2`,
			errstr:   "cannot append to number",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			err := Edit(&(tc.n), tc.expr)
			if tc.errstr != "" {
				if err == nil {
					t.Fatalf("no error; want %s", tc.errstr)
				}
				if err.Error() != tc.errstr {
					t.Errorf("got error %s; want %s", err.Error(), tc.errstr)
				}
				if tc.want != nil && !reflect.DeepEqual(tc.n, tc.want) {
					t.Errorf("got %#v after the error; want %#v", tc.n, tc.want)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %+v", err)
			}
			got := tc.n
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v; want %#v", got, tc.want)
			}
		})
	}
}

func TestEditSequence(t *testing.T) {
	testCases := []struct {
		caseName string
		n        Node
		exprs    []string
		want     Node
		errstr   string
	}{
		{
			caseName: "walk set empty array then append through separate paths",
			n:        Map{"a": Map{"b": Nil}, "c": Map{"b": Nil}},
			exprs:    []string{`..b = []`, `.a.b += 1`, `.c.b += 2`},
			want:     Map{"a": Map{"b": Array{NumberValue(1)}}, "c": Map{"b": Array{NumberValue(2)}}},
		}, {
			caseName: "walk append after select set appends once to each element's copy",
			n:        Map{"a": Array{Map{}, Map{}}},
			exprs:    []string{`.a[].x = {"b": []}`, `..b += {"b": []}`},
			want: Map{"a": Array{
				Map{"x": Map{"b": Array{Map{"b": Array{}}}}},
				Map{"x": Map{"b": Array{Map{"b": Array{}}}}},
			}},
		}, {
			caseName: "walk set map then edit one match leaves the others",
			n:        Map{"a": Map{"b": Nil}, "c": Map{"b": Nil}},
			exprs:    []string{`..b = {}`, `.a.b.x = 1`},
			want:     Map{"a": Map{"b": Map{"x": NumberValue(1)}}, "c": Map{"b": Map{}}},
		}, {
			caseName: "walk intermediate set map then edit one match leaves the others",
			n:        Map{"a": Map{"b": Map{}}, "c": Map{"b": Map{}}},
			exprs:    []string{`..b.d = {}`, `.a.b.d.x = 1`},
			want:     Map{"a": Map{"b": Map{"d": Map{"x": NumberValue(1)}}}, "c": Map{"b": Map{"d": Map{}}}},
		}, {
			caseName: "walk append map then edit one match leaves the others",
			n:        Map{"a": Map{"b": Array{}}, "c": Map{"b": Array{}}},
			exprs:    []string{`..b += {}`, `.a.b[0].x = 1`},
			want:     Map{"a": Map{"b": Array{Map{"x": NumberValue(1)}}}, "c": Map{"b": Array{Map{}}}},
		}, {
			caseName: "select set empty array then append through separate elements",
			n:        Array{Map{"b": NumberValue(0)}, Map{"b": NumberValue(0)}},
			exprs:    []string{`.[].b = []`, `[0].b += 1`, `[1].b += 2`},
			want:     Array{Map{"b": Array{NumberValue(1)}}, Map{"b": Array{NumberValue(2)}}},
		}, {
			caseName: "select set map then edit one element leaves the others",
			n:        Map{"a": Array{Map{}, Map{}}},
			exprs:    []string{`.a[].x = {"k": 1}`, `.a[0].x.k = 2`},
			want:     Map{"a": Array{Map{"x": Map{"k": NumberValue(2)}}, Map{"x": Map{"k": NumberValue(1)}}}},
		}, {
			caseName: "select set map then delete in one element leaves the others",
			n:        Map{"a": Array{Map{}, Map{}}},
			exprs:    []string{`.a[].x = {"k": 1}`, `.a[0].x.k ^?`},
			want:     Map{"a": Array{Map{"x": Map{}}, Map{"x": Map{"k": NumberValue(1)}}}},
		}, {
			caseName: "slice set array then edit one element leaves the others",
			n:        Map{"a": Array{Map{}, Map{}}},
			exprs:    []string{`.a[0:2].x = [1, 2]`, `.a[0].x[0] = 9`},
			want: Map{"a": Array{
				Map{"x": Array{NumberValue(9), NumberValue(2)}},
				Map{"x": Array{NumberValue(1), NumberValue(2)}},
			}},
		}, {
			caseName: "select with a condition set map then edit one match leaves the others",
			n:        Map{"a": Array{Map{"t": NumberValue(1)}, Map{"t": NumberValue(1)}}},
			exprs:    []string{`.a[.t == 1].x = {"k": 1}`, `.a[1].x.k = 2`},
			want: Map{"a": Array{
				Map{"t": NumberValue(1), "x": Map{"k": NumberValue(1)}},
				Map{"t": NumberValue(1), "x": Map{"k": NumberValue(2)}},
			}},
		}, {
			caseName: "select over a map set map then edit one value leaves the others",
			n:        Map{"m": Map{"a": Map{}, "b": Map{}}},
			exprs:    []string{`.m[].x = {"k": 1}`, `.m.a.x.k = 2`},
			want:     Map{"m": Map{"a": Map{"x": Map{"k": NumberValue(2)}}, "b": Map{"x": Map{"k": NumberValue(1)}}}},
		}, {
			caseName: "trailing bare dot set map on null elements then edit one leaves the others",
			n:        Map{"a": Array{Nil, Nil}},
			exprs:    []string{`.a[]. = {"x": 0}`, `.a[0].x = 1`},
			want:     Map{"a": Array{Map{"x": NumberValue(1)}, Map{"x": NumberValue(0)}}},
		}, {
			caseName: "select append map then edit one element's appended value leaves the others",
			n:        Map{"a": Array{Map{}, Map{}}},
			exprs:    []string{`.a[].x += {"k": 1}`, `.a[0].x[0].k = 2`},
			want: Map{"a": Array{
				Map{"x": Array{Map{"k": NumberValue(2)}}},
				Map{"x": Array{Map{"k": NumberValue(1)}}},
			}},
		}, {
			caseName: "select set map through a custom EditorNode then edit one element leaves the others",
			n:        Map{"a": &pointerEditorNode{&Array{Map{}, Map{}}}},
			exprs:    []string{`.a[].x = {"k": 1}`, `.a[0].x.k = 2`},
			want: Map{"a": &pointerEditorNode{&Array{
				Map{"x": Map{"k": NumberValue(2)}},
				Map{"x": Map{"k": NumberValue(1)}},
			}}},
		}, {
			caseName: "walk then select set map then edit one element leaves the others",
			n:        Map{"b": Array{Map{}, Map{}}},
			exprs:    []string{`..b[].x = {"k": 1}`, `.b[0].x.k = 2`},
			want:     Map{"b": Array{Map{"x": Map{"k": NumberValue(2)}}, Map{"x": Map{"k": NumberValue(1)}}}},
		}, {
			caseName: "select set on holes left by array growth",
			n:        Map{"a": Array{}},
			exprs:    []string{`.a[2] = 1`, `.a[].x = 1`},
			errstr:   `cannot index number with "x"`,
		}, {
			caseName: "select intermediate set on holes left by array growth",
			n:        Map{"a": Array{}},
			exprs:    []string{`.a[2] = 1`, `.a[].x.y = 1`},
			errstr:   `cannot index number with "x"`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			var err error
			for _, expr := range tc.exprs {
				if err = Edit(&(tc.n), expr); err != nil {
					break
				}
			}
			if tc.errstr != "" {
				if err == nil {
					t.Fatalf("no error; want %s", tc.errstr)
				}
				if err.Error() != tc.errstr {
					t.Errorf("got error %s; want %s", err.Error(), tc.errstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %+v", err)
			}
			if !reflect.DeepEqual(tc.n, tc.want) {
				t.Errorf("got %#v; want %#v", tc.n, tc.want)
			}
		})
	}
}

func TestEditResolveSelectStepSelectorError(t *testing.T) {
	selector := &testSelectorDelegator{
		matchesFunc: func(Node) (bool, error) {
			return false, errors.New("selector boom")
		},
	}
	fq := FilterQuery{
		MapQuery("items"),
		SelectQuery{Selector: selector},
		MapQuery("name"),
	}
	testCases := []struct {
		caseName string
		n        Node
	}{
		{
			caseName: "Array branch propagates selector error",
			n:        Map{"items": Array{Map{"name": StringValue("a")}}},
		}, {
			caseName: "Map branch propagates selector error",
			n:        Map{"items": Map{"a": Map{"name": StringValue("a")}}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			err := resolveAndEdit(&tc.n, fq, 0, "=", StringValue("x"), nil)
			if err == nil {
				t.Fatalf("no error; want %q", "selector boom")
			}
			if err.Error() != "selector boom" {
				t.Errorf("got error %q; want %q", err.Error(), "selector boom")
			}
		})
	}
}

// FuzzEdit exercises the Edit expression parser and evaluator with
// arbitrary JSON input and two edit expressions applied in turn. It
// only requires that invalid input or expressions return an error
// rather than panicking.
func FuzzEdit(f *testing.F) {
	seeds := [][3]string{
		{`{}`, `.a = 1`, ``},
		{`{}`, `.a = "x"`, ``},
		{`{}`, `.a += 1`, ``},
		{`{}`, `.a.b = true`, ``},
		{`{}`, `.a = [1, 2, 3]`, ``},
		{`{}`, `.a = {"k": "v"}`, ``},
		{`{}`, `delete .a`, ``},
		{`{"a":[]}`, `.a[2] = 1`, `.a[].x = 1`},
		{`{"a":[]}`, `.a[2] = 1`, `.a[].x.y = 1`},
		{`{"a":[]}`, `.a[2] = 1`, `.a[0] += 1`},
		{`{"a":[]}`, `.a[2] = 1`, `.a[1:2][0].x = 1`},
		{`{"a":[]}`, `.a[2] = 1`, `.a[.x == 1]`},
		{`{"a":[]}`, `.a[2] = 1`, `.a[0].x.sort(.y)`},
	}
	for _, s := range seeds {
		f.Add(s[0], s[1], s[2])
	}
	f.Fuzz(func(t *testing.T, input, expr1, expr2 string) {
		n, err := UnmarshalJSON([]byte(input))
		if err != nil {
			return
		}
		if err := Edit(&n, expr1); err != nil {
			return
		}
		_ = Edit(&n, expr2)
		_, _ = Find(n, expr2)
	})
}

// BenchmarkEdit measures Edit performance across different operations
// and tree depths. These benchmarks serve as the baseline for
// comparing the arrayHolder implementation against future alternatives.
func BenchmarkEdit(b *testing.B) {
	testCases := []struct {
		caseName string
		setup    func() Node
		expr     string
	}{
		{
			caseName: "set_shallow",
			setup:    func() Node { return mustBenchNode(b) },
			expr:     `.store.bicycle.color = "blue"`,
		},
		{
			caseName: "set_deep_array",
			setup:    func() Node { return mustBenchNode(b) },
			expr:     `.store.book[2].title = "New Title"`,
		},
		{
			caseName: "append_to_array",
			setup:    func() Node { return mustBenchNode(b) },
			expr:     `.store.book += {"author":"New","title":"Book"}`,
		},
		{
			caseName: "delete_from_array",
			setup:    func() Node { return mustBenchNode(b) },
			expr:     `.store.book[0] ^?`,
		},
		{
			caseName: "walk_set",
			setup:    func() Node { return mustBenchNode(b) },
			expr:     `..price = 0`,
		},
		{
			caseName: "filtered_set",
			setup:    func() Node { return mustBenchNode(b) },
			expr:     `.store.book[.category == "fiction"].price = 9.99`,
		},
		{
			caseName: "nested_array_append",
			setup:    func() Node { return mustBenchNode(b) },
			expr:     `.store.book[0].tags += {"name":"new","value":"tag"}`,
		},
	}
	for _, tc := range testCases {
		b.Run(tc.caseName, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				n := tc.setup()
				if err := Edit(&n, tc.expr); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestEditWalkValue(t *testing.T) {
	custom := mapHidingEditorNode{Map{"k": NumberValue(1)}}
	shared := func() Node {
		m := Map{"b": Array{}}
		return Map{"a": Array{m, m}}
	}
	sharedInner := func() Node {
		m := Map{"b": Map{}}
		return Map{"a": Array{m, m}}
	}
	appended := Map{"b": Array{Map{"b": Array{}}, Map{"b": Array{}}}}
	ptr := &pointerEditorNode{Map{"b": NumberValue(0)}}
	docSet := Map{"x": Map{"a": NumberValue(1)}, "a": NumberValue(0)}
	docAppend := Map{"x": Map{"a": Array{NumberValue(1)}}, "a": Array{}}
	docNested := Map{"y": Map{"x": Map{"a": NumberValue(1)}, "a": NumberValue(2)}}
	resliced := Array{NumberValue(1), Map{"k": NumberValue(0)}}
	reslicedAppend := Array{NumberValue(1), Map{"k": Array{}}}
	sharedScalar := func() Node {
		m := Map{"b": NumberValue(0)}
		return Map{"a": m, "c": m}
	}
	sharedArray := func() Node {
		m := Map{"b": Array{}}
		return Map{"a": m, "c": m}
	}
	testCases := []struct {
		caseName string
		n        Node
		q        Query
		op       string
		v        Node
		want     Node
	}{
		{
			caseName: "walk set stores a custom value as given",
			n:        Map{"x": Map{}},
			q:        WalkQuery("x"),
			op:       "=",
			v:        custom,
			want:     Map{"x": custom},
		}, {
			caseName: "walk append stores a custom value as given",
			n:        Map{"x": Array{}},
			q:        WalkQuery("x"),
			op:       "+=",
			v:        custom,
			want:     Map{"x": Array{custom}},
		}, {
			caseName: "walk set stores a nil value as given",
			n:        Map{"x": Map{}},
			q:        WalkQuery("x"),
			op:       "=",
			v:        nil,
			want:     Map{"x": nil},
		}, {
			caseName: "walk set stores a custom value nested in a map as given",
			n:        Map{"x": Map{}},
			q:        WalkQuery("x"),
			op:       "=",
			v:        Map{"c": custom},
			want:     Map{"x": Map{"c": custom}},
		}, {
			caseName: "walk set stores a nil map as given",
			n:        Map{"x": Map{}},
			q:        WalkQuery("x"),
			op:       "=",
			v:        Map(nil),
			want:     Map{"x": Map(nil)},
		}, {
			caseName: "walk set keeps a pointer array",
			n:        Map{"x": Map{}},
			q:        WalkQuery("x"),
			op:       "=",
			v:        &Array{NumberValue(1)},
			want:     Map{"x": &Array{NumberValue(1)}},
		}, {
			caseName: "walk set stores a nil element as given",
			n:        Map{"x": Map{}},
			q:        WalkQuery("x"),
			op:       "=",
			v:        Array{nil},
			want:     Map{"x": Array{nil}},
		}, {
			caseName: "walk append on a shared map skips the value it appended",
			n:        shared(),
			q:        WalkQuery("b"),
			op:       "+=",
			v:        Map{"b": Array{}},
			want:     Map{"a": Array{appended, appended}},
		}, {
			caseName: "walk intermediate set on a shared map skips the value it set",
			n:        sharedInner(),
			q:        FilterQuery{WalkQuery("b"), MapQuery("b")},
			op:       "=",
			v:        Array{NumberValue(1)},
			want:     Map{"a": Array{Map{"b": Map{"b": Array{NumberValue(1)}}}, Map{"b": Map{"b": Array{NumberValue(1)}}}}},
		}, {
			caseName: "walk set on a shared map does not edit inside the pointer custom value it stored",
			n:        sharedScalar(),
			q:        WalkQuery("b"),
			op:       "=",
			v:        ptr,
			want:     Map{"a": Map{"b": ptr}, "c": Map{"b": ptr}},
		}, {
			caseName: "walk append on a shared map does not edit inside the pointer custom value it appended",
			n:        sharedArray(),
			q:        WalkQuery("b"),
			op:       "+=",
			v:        ptr,
			want:     Map{"a": Map{"b": Array{ptr, ptr}}, "c": Map{"b": Array{ptr, ptr}}},
		}, {
			caseName: "walk set with a value from the document does not edit inside it",
			n:        docSet,
			q:        WalkQuery("a"),
			op:       "=",
			v:        docSet.Get("x"),
			want:     Map{"a": Map{"a": NumberValue(1)}, "x": Map{"a": NumberValue(1)}},
		}, {
			caseName: "walk append with a value from the document does not edit inside it",
			n:        docAppend,
			q:        WalkQuery("a"),
			op:       "+=",
			v:        docAppend.Get("x"),
			want:     Map{"a": Array{Map{"a": Array{NumberValue(1)}}}, "x": Map{"a": Array{NumberValue(1)}}},
		}, {
			caseName: "walk set with a reslice of a document array still edits the other elements",
			n:        Map{"a": resliced},
			q:        WalkQuery("k"),
			op:       "=",
			v:        resliced[:1],
			want:     Map{"a": Array{NumberValue(1), Map{"k": Array{NumberValue(1)}}}},
		}, {
			caseName: "walk append with a reslice of a document array still edits the other elements",
			n:        Map{"a": reslicedAppend},
			q:        WalkQuery("k"),
			op:       "+=",
			v:        reslicedAppend[:1],
			want:     Map{"a": Array{NumberValue(1), Map{"k": Array{Array{NumberValue(1)}}}}},
		}, {
			caseName: "walk intermediate set skips a value taken from the document",
			n:        docNested,
			q:        FilterQuery{MapQuery("y"), WalkQuery("a")},
			op:       "=",
			v:        docNested.Get("y", "x"),
			want:     Map{"y": Map{"a": Map{"a": NumberValue(1)}, "x": Map{"a": NumberValue(1)}}},
		}, {
			caseName: "walk intermediate set stores a custom value as given",
			n:        Map{"x": Map{}},
			q:        FilterQuery{WalkQuery("x"), MapQuery("y")},
			op:       "=",
			v:        custom,
			want:     Map{"x": Map{"y": custom}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			if err := editQuery(&tc.n, tc.q, tc.op, tc.v); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(tc.n, tc.want) {
				t.Errorf("got %#v; want %#v", tc.n, tc.want)
			}
			if !reflect.DeepEqual(ptr.EditorNode, Map{"b": NumberValue(0)}) {
				t.Errorf("custom value changed: %#v", ptr.EditorNode)
			}
		})
	}
}

func TestNewAssigned(t *testing.T) {
	testCases := []struct {
		caseName string
		expr     string
		want     bool
	}{
		{caseName: "no walk", expr: ".a.b", want: false},
		{caseName: "leading walk", expr: "..a.b", want: true},
		{caseName: "single walk after a step", expr: ".a..b", want: true},
		{caseName: "two walks", expr: "..a..b", want: true},
		{caseName: "two walks with a step between", expr: "..a.x..b", want: true},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			q, err := ParseQuery(tc.expr)
			if err != nil {
				t.Fatal(err)
			}
			fq, ok := q.(FilterQuery)
			if !ok {
				t.Fatalf("got %T; want FilterQuery", q)
			}
			if got := newAssigned(fq) != nil; got != tc.want {
				t.Errorf("got %v; want %v", got, tc.want)
			}
		})
	}
}

func TestEditNopQuerySteps(t *testing.T) {
	testCases := []struct {
		caseName string
		q        Query
	}{
		{caseName: "value", q: FilterQuery{NopQuery{}, ArrayQuery(0)}},
		{caseName: "pointer", q: FilterQuery{&NopQuery{}, ArrayQuery(0)}},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			var n Node = Array{}
			if err := editQuery(&n, tc.q, "=", NumberValue(1)); err != nil {
				t.Fatal(err)
			}
			if want := (Array{NumberValue(1)}); !reflect.DeepEqual(n, want) {
				t.Errorf("got %#v; want %#v", n, want)
			}
		})
	}
}

func TestEditAppendErrorGetsChildOnce(t *testing.T) {
	testCases := []struct {
		caseName string
		node     func(gets *int) Node
		expr     string
		wantGets int
	}{
		{
			caseName: "key step",
			node:     func(gets *int) Node { return countingEditorNode{Map{"a": NumberValue(1)}, gets} },
			expr:     `.a += 1`,
			wantGets: 1,
		}, {
			caseName: "index step",
			node:     func(gets *int) Node { return countingEditorNode{&Array{NumberValue(1)}, gets} },
			expr:     `.[0] += 1`,
			wantGets: 1,
		}, {
			caseName: "walk step",
			node:     func(gets *int) Node { return Map{"x": countingEditorNode{Map{"a": NumberValue(1)}, gets}} },
			expr:     `..a += 1`,
			wantGets: 2, // the walk also reads a to descend into it
		},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			gets := 0
			n := tc.node(&gets)
			err := Edit(&n, tc.expr)
			if err == nil || err.Error() != "cannot append to number" {
				t.Fatalf("got error %v; want cannot append to number", err)
			}
			if gets != tc.wantGets {
				t.Errorf("got %d Get calls; want %d", gets, tc.wantGets)
			}
		})
	}
}

// TestEditSetParity pins .[k] = v, += v and ^? to Set and Delete; see docs/query.md.
func TestEditSetParity(t *testing.T) {
	keys := []any{"a", "", "0", "1", "-1", 0, 1, 5, -1, -5}
	v := V(9)
	// goEdit applies op to a clone of n through the Go API.
	goEdit := func(n Node, op string, k any) (Node, error) {
		c := CloneDeep(n)
		var en EditorNode
		var a Array
		if m := c.Map(); m != nil {
			en = m
		} else {
			a = c.Array()
			en = &a
		}
		if i, ok := k.(int); ok && i < 0 && c.Type().IsArray() {
			k = len(a) + i // deviation: a negative index counts from the end
		}
		var err error
		switch op {
		case "=":
			err = en.Set(k, v)
		case "+=":
			child := en.Get(k)
			if !isNull(child) && child.Array() == nil {
				return nil, errors.New("not an array")
			}
			err = en.Set(k, append(child.Array(), v))
		case "^?":
			err = en.Delete(k)
		}
		if a != nil {
			return a, err
		}
		return c, err
	}
	testCases := []struct {
		caseName string
		n        Node
	}{
		{caseName: "map", n: Map{"a": V(1), "": A(1), "0": V("zero"), "1": Nil, "-1": V("minus")}},
		{caseName: "array", n: Array{V("x"), Nil, A(1)}},
		{caseName: "empty map", n: Map{}},
		{caseName: "empty array", n: Array{}},
	}
	for _, tc := range testCases {
		for _, op := range []string{"=", "+=", "^?"} {
			for _, k := range keys {
				expr := fmt.Sprintf(".[%q] %s", k, op)
				if i, ok := k.(int); ok {
					expr = fmt.Sprintf(".[%d] %s", i, op)
				}
				if op != "^?" {
					expr += " 9"
				}
				t.Run(tc.caseName+"/"+expr, func(t *testing.T) {
					want, wantErr := goEdit(tc.n, op, k)
					got := CloneDeep(tc.n)
					err := Edit(&got, expr)
					if (err != nil) != (wantErr != nil) {
						t.Fatalf("got error %v; want error %v", err, wantErr)
					}
					if err == nil && !Equal(got, want) {
						t.Errorf("got %v; want %v", got, want)
					}
				})
			}
		}
	}
}

// TestEditWritesThroughNilMapPointer pins that an edit through new(Map) keeps the original pointer and fills the Map it points to.
func TestEditWritesThroughNilMapPointer(t *testing.T) {
	testCases := []struct {
		caseName string
		doc      func(m *Map) Node
		expr     string
		ptr      func(n Node) Node
		want     Map
	}{
		{
			caseName: "key",
			doc:      func(m *Map) Node { return Map{"a": m} },
			expr:     `.a.x = 1`,
			ptr:      func(n Node) Node { return n.(Map)["a"] },
			want:     Map{"x": NumberValue(1)},
		}, {
			caseName: "append",
			doc:      func(m *Map) Node { return Map{"a": m} },
			expr:     `.a.x += 1`,
			ptr:      func(n Node) Node { return n.(Map)["a"] },
			want:     Map{"x": Array{NumberValue(1)}},
		}, {
			caseName: "intermediate key",
			doc:      func(m *Map) Node { return Map{"a": m} },
			expr:     `.a.x.y = 1`,
			ptr:      func(n Node) Node { return n.(Map)["a"] },
			want:     Map{"x": Map{"y": NumberValue(1)}},
		}, {
			caseName: "intermediate index",
			doc:      func(m *Map) Node { return Map{"a": m} },
			expr:     `.a[0].y = 1`,
			ptr:      func(n Node) Node { return n.(Map)["a"] },
			want:     Map{"0": Map{"y": NumberValue(1)}},
		}, {
			caseName: "under a pointer array",
			doc:      func(m *Map) Node { return &Array{m} },
			expr:     `.[0].x = 1`,
			ptr:      func(n Node) Node { return (*n.(*Array))[0] },
			want:     Map{"x": NumberValue(1)},
		}, {
			caseName: "root",
			doc:      func(m *Map) Node { return m },
			expr:     `.x = 1`,
			ptr:      func(n Node) Node { return n },
			want:     Map{"x": NumberValue(1)},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			m := new(Map)
			n := tc.doc(m)
			if err := Edit(&n, tc.expr); err != nil {
				t.Fatal(err)
			}
			if p, ok := tc.ptr(n).(*Map); !ok || p != m {
				t.Errorf("got %#v; want the original *Map", tc.ptr(n))
			}
			if !reflect.DeepEqual(*m, tc.want) {
				t.Errorf("got %#v; want %#v", *m, tc.want)
			}
		})
	}
}

// TestEditDocExamples runs the edit examples in docs/query.md; add a row for each example added there.
func TestEditDocExamples(t *testing.T) {
	testCases := []struct {
		caseName string
		input    string
		expr     string
		want     string
		errstr   string
	}{
		// Edits
		{caseName: "value is YAML", input: `{}`, expr: `.url = "http://x?a=1"`, want: `{"url": "http://x?a=1"}`},
		{caseName: "array value", input: `{}`, expr: `.a = [1, 2]`, want: `{"a": [1, 2]}`},
		{caseName: "comparison is not an assignment", input: `{"a": [{"b": 1}, {"b": 2}]}`, expr: `.a[.b == 1].c = 2`, want: `{"a": [{"b": 1, "c": 2}, {"b": 2}]}`},
		{caseName: "== alone", input: `{}`, expr: `.a ==1`, errstr: `syntax error: invalid edit expression ".a ==1"`},
		{caseName: "quoted =", input: `{}`, expr: `.a = "=1"`, want: `{"a": "=1"}`},
		// Go equivalents
		{caseName: "negative index on an object", input: `{"m": {}}`, expr: `.m[-1] = 1`, want: `{"m": {"-1": 1}}`},
		{caseName: "numeric key on an array", input: `{"a": []}`, expr: `.a.1 = 1`, want: `{"a": [null, 1]}`},
		{caseName: "grow an array", input: `{"a": [0]}`, expr: `.a[3] = 1`, want: `{"a": [0, null, null, 1]}`},
		{caseName: "delete a missing key", input: `{"a": {}}`, expr: `.a.zz ^?`, want: `{"a": {}}`},
		{caseName: "delete past the end", input: `{"a": [1]}`, expr: `.a[5] ^?`, want: `{"a": [1]}`},
		{caseName: "set null keeps the key", input: `{"a": 1}`, expr: `.a = null`, want: `{"a": null}`},
		{caseName: "delete removes the key", input: `{"a": 1}`, expr: `.a ^?`, want: `{}`},
		{caseName: "first() on a scalar", input: `{"a": 1}`, expr: `.a.first() = 1`, errstr: `cannot index number with first()`},
		// Paths
		{caseName: "unsupported method", input: `{"a": []}`, expr: `.a.sort()[0] = 1`, errstr: `syntax error: unsupported edit query: sort()`},
		{caseName: "[] as the last step", input: `{"a": [null, 2]}`, expr: `.a[] = 1`, want: `{"a": [1, 1]}`},
		{caseName: "slice sets each element in range unlike jq", input: `{"a": [0, 1, 2]}`, expr: `.a[1:] = 9`, want: `{"a": [0, 9, 9]}`},
		{caseName: "trailing pipe", input: `{"a": 1}`, expr: `.a |= 1`, errstr: `syntax error: unsupported edit query: |`},
		{caseName: "group without a pipe", input: `{"a": [{}]}`, expr: `(.a[0]).b = 1`, want: `{"a": [{"b": 1}]}`},
		{caseName: "group with a pipe", input: `{"a": [1]}`, expr: `(.a | .[0]) = 9`, errstr: `syntax error: unsupported edit query: | .[0]`},
		{caseName: "one step after a pipe", input: `{"a": [1]}`, expr: `.a | .[0] = 9`, errstr: `syntax error: unsupported edit query: | .[0]`},
		{caseName: "pipe with a final []", input: `{"a": [1]}`, expr: `.a | .[] = 9`, errstr: `syntax error: unsupported edit query: | .[]`},
		{caseName: "group with a pipe and a final []", input: `{"a": [1]}`, expr: `(.a | .[]) = 9`, errstr: `syntax error: unsupported edit query: | .[]`},
		{caseName: "two steps after a pipe", input: `{"a": [{"x": 1}]}`, expr: `.a[] | .[].x = 9`, errstr: `syntax error: unsupported edit query: | .[].x`},
		{caseName: "a walk after a pipe", input: `{"a": [{"x": 1}]}`, expr: `.a | ..x = 9`, errstr: `syntax error: unsupported edit query: | ..x`},
		{caseName: "a select without a pipe edits every match", input: `{"a": [{"x": 1, "y": 0}, {"x": 2, "y": 0}, {"x": 1, "y": 0}]}`, expr: `.a[.x == 1].y = 9`, want: `{"a": [{"x": 1, "y": 9}, {"x": 2, "y": 0}, {"x": 1, "y": 9}]}`},
		{caseName: "the first match of a select after a pipe", input: `{"a": [{"x": 1, "y": 0}, {"x": 2, "y": 0}, {"x": 1, "y": 0}]}`, expr: `.a[.x == 1] | .[0].y = 9`, errstr: `syntax error: unsupported edit query: | .[0].y`},
		{caseName: "a step after a select applies to each match", input: `{"a": [{"x": 1, "y": 0}, {"x": 2, "y": 0}, {"x": 1, "y": 0}]}`, expr: `.a[.x == 1][0].y = 9`, want: `{"a": [{"0": {"y": 9}, "x": 1, "y": 0}, {"x": 2, "y": 0}, {"0": {"y": 9}, "x": 1, "y": 0}]}`},
		{caseName: "the path without a pipe", input: `{"a": [{"x": 1}]}`, expr: `.a[].x = 9`, want: `{"a": [{"x": 9}]}`},
		{caseName: "a walk without a pipe", input: `{"a": [{"x": 1}]}`, expr: `.a..x = 9`, want: `{"a": [{"x": 9}]}`},
		{caseName: "the first unsupported step is reported", input: `{"a": [{"x": 1}]}`, expr: `.a.sort() | .[0].x = 9`, errstr: `syntax error: unsupported edit query: sort()`},
		{caseName: "a pipe inside a selector", input: `{"a": [{"b": [1], "c": 0}, {"b": {"k": 1}, "c": 0}, {"b": [], "c": 0}, {"b": "s", "c": 0}]}`, expr: `.a[.b[] | count()].c = 1`, want: `{"a": [{"b": [1], "c": 1}, {"b": {"k": 1}, "c": 1}, {"b": [], "c": 0}, {"b": "s", "c": 0}]}`},
		{caseName: "bare dot before an index", input: `[1]`, expr: `.[0] = 9`, want: `[9]`},
		{caseName: "trailing bare dot after a key", input: `{"a": 1}`, expr: `.a. = 9`, want: `{"a": 9}`},
		{caseName: "trailing bare dot after a walk", input: `{"b": 1, "c": {"b": 2}}`, expr: `..b. ^?`, want: `{"c": {}}`},
		{caseName: "trailing bare dot edits like the last step", input: `{"a": [null, 2]}`, expr: `.a[]. = 1`, want: `{"a": [1, 1]}`},
		{caseName: "last [] appends to null elements", input: `{"a": [null, [2]]}`, expr: `.a[] += 1`, want: `{"a": [[1], [2, 1]]}`},
		{caseName: "last [] deletes elements", input: `{"a": [1, null]}`, expr: `.a[] ^?`, want: `{"a": []}`},
		{caseName: "last select deletes the matches", input: `{"a": [1, 2, 1]}`, expr: `.a[. == 1] ^?`, want: `{"a": [2]}`},
		{caseName: "last slice deletes the elements in range", input: `{"a": [0, 1, 2]}`, expr: `.a[1:] ^?`, want: `{"a": [0]}`},
		{caseName: "last [] on an object deletes every key", input: `{"m": {"a": 1, "b": 2}}`, expr: `.m[] ^?`, want: `{"m": {}}`},
		{caseName: "last select on an object deletes the matching keys", input: `{"m": {"a": 1, "b": 2, "c": 1}}`, expr: `.m[. == 1] ^?`, want: `{"m": {"b": 2}}`},
		{caseName: "[] on null", input: `{"a": null}`, expr: `.a[] = 1`, want: `{"a": null}`},
		{caseName: "slice on null", input: `{"a": null}`, expr: `.a[1:] = 1`, want: `{"a": null}`},
		{caseName: "slice", input: `{"a": [0, 0, 0]}`, expr: `.a[1:] = 1`, want: `{"a": [0, 1, 1]}`},
		// Multiple matches
		{caseName: "walk never edits the RHS", input: `{"b": {"b": 2}}`, expr: `..b = {"b": 1}`, want: `{"b": {"b": 1}}`},
		{caseName: "walk stops at a mismatch", input: `{"b": {"c": {"b": []}}}`, expr: `..b.c = 1`, errstr: `cannot index array with "c"`},
		{caseName: "walk append stops at a scalar", input: `{"a": 1, "b": {"a": []}}`, expr: `..a += 1`, want: `{"a": 1, "b": {"a": [1]}}`, errstr: `cannot append to number`},
		{caseName: "walk by index edits arrays", input: `{"a": [[1], [2]]}`, expr: `..0 = 9`, want: `{"a": [9, [9]]}`},
		// Null intermediates
		{caseName: "null element", input: `{"a": [null]}`, expr: `.a[0].x = 1`, want: `{"a": [{"x": 1}]}`},
		{caseName: "append to null", input: `{"a": null}`, expr: `.a += 1`, want: `{"a": [1]}`},
		{caseName: "null before []", input: `{"a": null}`, expr: `.a.b[].c = 1`, want: `{"a": null}`},
		{caseName: "null before last()", input: `{"a": null}`, expr: `.a.last() = 1`, want: `{"a": null}`},
		{caseName: "null root", input: `null`, expr: `.a.b = 1`, want: `{"a": {"b": 1}}`},
		{caseName: "append to a null root", input: `null`, expr: `. += 1`, want: `[1]`},
		{caseName: "negative index on a null root", input: `null`, expr: `.[-1] = 1`, want: `null`},
		{caseName: "delete under a null key", input: `{"a": null}`, expr: `.a.b ^?`, want: `{"a": null}`},
		{caseName: "delete a null key", input: `{"a": null}`, expr: `.a ^?`, want: `{}`},
		{caseName: "last [] deletes a null element", input: `{"a": [null]}`, expr: `.a[] ^?`, want: `{"a": []}`},
		// Edit errors
		{caseName: "blank before a key before a missing value", input: `{}`, expr: `. a =`, errstr: `syntax error: unexpected blank at offset 1: ". a ="`},
		{caseName: "literal next to a step before a missing value", input: `{}`, expr: `.a x =`, errstr: `syntax error: invalid edit expression ".a x ="`},
		{caseName: "key on a scalar", input: `{"a": 1}`, expr: `.a.b = 1`, errstr: `cannot index number with "b"`},
		{caseName: "append before the start", input: `{"a": []}`, expr: `.a[-5] += 1`, errstr: `cannot index array with -5`},
		{caseName: "delete before the start", input: `{"a": [1]}`, expr: `.a[-5] ^?`, errstr: `cannot index array with -5`},
		{caseName: "append is one element", input: `{"a": [0]}`, expr: `.a += [1]`, want: `{"a": [0, [1]]}`},
		{caseName: "key on an array", input: `{"a": []}`, expr: `.a.b = 1`, errstr: `cannot index array with "b"`},
		{caseName: "append by a key on an array", input: `{"a": []}`, expr: `.a.b += 1`, errstr: `cannot index array with "b"`},
		{caseName: "delete by a key on an array", input: `{"a": []}`, expr: `.a.b ^?`, errstr: `cannot index array with "b"`},
		{caseName: "index on a scalar", input: `{"a": 1}`, expr: `.a[0] = 1`, errstr: `cannot index number with 0`},
		{caseName: "slice on an object", input: `{"a": {}}`, expr: `.a[1:] = 1`, errstr: `cannot index object with [1:]`},
		{caseName: "negative index before the start", input: `{"a": []}`, expr: `.a[-5] = 1`, errstr: `cannot index array with -5`},
		{caseName: "last() on an empty array", input: `{"a": []}`, expr: `.a.last() = 1`, errstr: `cannot index array with -1`},
		{caseName: "append to a scalar", input: `{"a": 1}`, expr: `.a += 1`, errstr: `cannot append to number`},
		{caseName: "delete on a scalar", input: `{"a": 1}`, expr: `.a.b ^?`, errstr: `cannot index number with "b"`},
		{caseName: "first() on an object", input: `{"a": {}}`, expr: `.a.first() = 1`, errstr: `cannot index object with first()`},
		{caseName: "[] on a scalar", input: `{"a": 1}`, expr: `.a[] = 1`, errstr: `cannot iterate over number`},
		{caseName: "slice printed without spaces", input: `{"a": 1}`, expr: `.a[ 1 : ] = 1`, errstr: `cannot index number with [1:]`},
		{caseName: "slice on a scalar", input: `{"a": 1}`, expr: `.a[1:] = 1`, errstr: `cannot index number with [1:]`},
		{caseName: "index too large", input: `{}`, expr: `.a[16777216] = 1`, want: `{}`, errstr: `array index 16777216 exceeds maximum 16777215`},
		{caseName: "index too large on a null root", input: `null`, expr: `.a[16777216] = 1`, want: `null`, errstr: `array index 16777216 exceeds maximum 16777215`},
		{caseName: "index too large before the last step", input: `{}`, expr: `.a[16777216].b = 1`, want: `{}`, errstr: `array index 16777216 exceeds maximum 16777215`},
		{caseName: "index too large with ^?", input: `{"a": [0]}`, expr: `.a[16777216] ^?`, want: `{"a": [0]}`},
		{caseName: "index too large before the last step with ^?", input: `{"a": [0]}`, expr: `.a[16777216].b ^?`, want: `{"a": [0]}`},
		{caseName: "= keeps the matches edited before the one whose selector fails", input: `{"a": [{"t": [1]}, {"t": [1, 2]}]}`, expr: `.a[.t[] == 1] = 9`, want: `{"a": [9, {"t": [1, 2]}]}`, errstr: `.t[] returns more than one value [1 2]`},
		{caseName: "last select deletes from the containers before the one whose selector fails", input: `{"x": {"a": [{"t": [1]}]}, "y": {"a": [{"t": [1, 2]}]}}`, expr: `..a[.t[] == 1] ^?`, want: `{"x": {"a": []}, "y": {"a": [{"t": [1, 2]}]}}`, errstr: `.t[] returns more than one value [1 2]`},
		{caseName: "append to a scalar root", input: `1`, expr: `. += 1`, errstr: `cannot append to number`},
		{caseName: "last [] fails to append to other elements", input: `{"a": [1]}`, expr: `.a[] += 1`, errstr: `cannot append to number`},
		{caseName: "delete the root", input: `{}`, expr: `. ^?`, errstr: `cannot delete .`},
		{caseName: "edit operator inside brackets", input: `{"a": []}`, expr: `.a[.b = 1].c = 2`, errstr: `syntax error: unexpected character "=" at offset 6: ".a[.b = 1].c = 2"`},
		{caseName: "syntax error quotes the whole edit", input: `{}`, expr: `.foo! = 9`, errstr: `syntax error: unexpected character "!" at offset 4: ".foo! = 9"`},
		{caseName: "query error before value error", input: `{}`, expr: `.a] = [`, errstr: `syntax error: no left bracket: ".a] = ["`},
		{caseName: "unsupported step before value error", input: `{"a": []}`, expr: `.a.sort()[0] = [`, errstr: `syntax error: unsupported edit query: sort()`},
		{caseName: "edit operator inside a method argument", input: `[{"a=b": 1}, {"c": 1}]`, expr: `[has(a=b)].v = 1`, want: `[{"a=b": 1, "v": 1}, {"c": 1}]`},
		{caseName: "edit operator inside a sort expression", input: `{"a": []}`, expr: `.a.sort(.k = 1) = 1`, errstr: `syntax error: unexpected character "=" at offset 3: ".k = 1"`},
		{caseName: "missing value before a query error", input: `{"a": []}`, expr: `.a.sort()[0] =`, errstr: `syntax error: invalid edit expression ".a.sort()[0] ="`},
		{caseName: "form feed as the whole value", input: `{}`, expr: ".a = \f", errstr: `syntax error: invalid edit expression ".a = \f"`},
		{caseName: "full-width space as the whole append value", input: `{}`, expr: ".a += 　", errstr: `syntax error: invalid edit expression ".a += \u3000"`},
		{caseName: "empty argument before a missing value", input: `{}`, expr: `.a.has(,) =`, errstr: `syntax error: empty argument at offset 7: ".a.has(,) ="`},
		{caseName: "missing right parenthesis before a missing value", input: `{}`, expr: `.a.has(x =`, errstr: `syntax error: no right brackets: ".a.has(x ="`},
		{caseName: "no query", input: `{}`, expr: `= 1`, errstr: `syntax error: invalid edit expression "= 1"`},
		{caseName: "no operator", input: `{}`, expr: `.a`, errstr: `syntax error: invalid edit expression ".a"`},
		{caseName: "missing value before a parser error", input: `{}`, expr: `.a] =`, errstr: `syntax error: invalid edit expression ".a] ="`},
		{caseName: "lexer error before a missing value", input: `{}`, expr: `.foo! =`, errstr: `syntax error: unexpected character "!" at offset 4: ".foo! ="`},
		{caseName: "arity error after a missing value", input: `{"a": {}}`, expr: `.a.has() =`, errstr: `syntax error: invalid edit expression ".a.has() ="`},
		{caseName: "sort expression error after a missing value", input: `{"a": []}`, expr: `.a.sort(.k!) =`, errstr: `syntax error: invalid edit expression ".a.sort(.k!) ="`},
		{caseName: "comparison side with more than one value", input: `{"a": [{"b": [1, 2]}]}`, expr: `.a[.b[] == 1].c = 1`, errstr: `.b[] returns more than one value [1 2]`},
		{caseName: "value error before a comparison side error", input: `{"a": [{"b": [1, 2]}]}`, expr: `.a[.b[] == 1].c = [`, errstr: `yaml: line 1: did not find expected node content`},
		{caseName: "invalid edit expression", input: `{"a": 1}`, expr: `.a ^? x`, errstr: `syntax error: invalid edit expression ".a ^? x"`},
		{caseName: "value that is not valid YAML", input: `{}`, expr: `.a = [`, errstr: `yaml: line 1: did not find expected node content`},
		{caseName: "blanks after delete", input: `{"a": 1, "b": 2}`, expr: ".a ^?\t\r\n", want: `{"b": 2}`},
		{caseName: "literal alone", input: `{}`, expr: `"x" = 1`, errstr: `syntax error: unsupported edit query: "x"`},
		{caseName: "pipe group inside a longer path", input: `{"a": [{"b": 1}]}`, expr: `(.a | .[0]).b = 1`, errstr: `syntax error: unsupported edit query: (.a | .[0])`},
		{caseName: "parentheses around the whole query", input: `{"a": 1}`, expr: `(.a) = 2`, want: `{"a": 2}`},
		{caseName: "select on null edits nothing", input: `{"a": null}`, expr: `.a[. == 1] = 9`, want: `{"a": null}`},
		{caseName: "unknown method in an edit", input: `{"a": []}`, expr: `.a.foo() = 1`, errstr: `unknown method: foo`},
		{caseName: "wrong argument count in an edit", input: `{"a": []}`, expr: `.a.has() = 1`, errstr: `has() requires exactly 1 argument, got 0`},
		{caseName: "slice append", input: `{"a": [0, [1], null]}`, expr: `.a[1:] += 9`, want: `{"a": [0, [1, 9], [9]]}`},
		{caseName: "several YAML documents", input: `{}`, expr: ".a = 1\n---\n2", errstr: `syntax error: multiple YAML documents in edit value "1\n---\n2"`},
	}
	for _, tc := range testCases {
		t.Run(tc.caseName, func(t *testing.T) {
			n, err := UnmarshalJSON([]byte(tc.input))
			if err != nil {
				t.Fatal(err)
			}
			err = Edit(&n, tc.expr)
			if tc.errstr != "" {
				if err == nil || err.Error() != tc.errstr {
					t.Fatalf("got error %v; want %s", err, tc.errstr)
				}
				if tc.want == "" {
					return
				}
			} else if err != nil {
				t.Fatal(err)
			}
			want, err := UnmarshalJSON([]byte(tc.want))
			if err != nil {
				t.Fatal(err)
			}
			if !Equal(n, want) {
				t.Errorf("got %v; want %s", n, tc.want)
			}
		})
	}
}
