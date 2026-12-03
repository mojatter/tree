// Package tree reads, queries and edits JSON or YAML of unknown structure as one tree of [Node] values.
//
// A tree is made of [Map], [Array] and the scalar values [StringValue], [NumberValue], [BoolValue] and [Nil].
// A tree decodes from and encodes to both JSON and YAML, so a document read as one can be written as the other.
//
//	n, err := tree.UnmarshalJSON(data)
//	out, err := tree.MarshalYAML(n)
//
// # Get, Find and Edit
//
// [Node.Get] follows keys and indexes, giving [Nil] where there is nothing:
//
//	n.Get("store", "book", 0, "title")
//
// [Find] runs a query, a jq-like path with selects, slices, ..key and built-in methods such as count() and sort():
//
//	rs, err := tree.Find(n, `.store.book[.price < 10].title`)
//
// [Edit] sets, appends to or deletes the nodes a query matches, parsing the value after = or += as YAML:
//
//	err := tree.Edit(&n, `.store.book[].price = 0`)
//	err = tree.Edit(&n, `.store.bicycle ^?`)
//
// See https://github.com/mojatter/tree/blob/main/docs/query.md for the query and edit language.
//
// # Related packages
//
// Package [github.com/mojatter/tree/schema] validates a tree against rules keyed by queries; it is not a JSON Schema implementation.
// The tq command (github.com/mojatter/tree/cmd/tq) runs queries and edits on JSON or YAML from the command line.
package tree
