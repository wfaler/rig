package project

import (
	"bytes"
	"reflect"

	"gopkg.in/yaml.v3"
)

// isRecreateOnlyKey reports whether a top-level .rig.yml key only affects the
// container (it is applied by recreating it), not the image, so it is left
// out of the image hash.
func isRecreateOnlyKey(key string) bool {
	switch key {
	case "mounts", "mcp", "persist", "persist_credentials":
		return true
	default:
		return false
	}
}

// imageAffectingContent returns the bytes of a config that the image hash is
// computed from: the config with its recreate-only top-level keys removed.
//
// A config without those keys, an invalid one, or one whose document is not
// a mapping is returned unchanged, so it hashes exactly as the raw file does.
// Otherwise the lines of the removed keys are cut from the raw bytes, so the
// result equals the file as if those blocks had never been written; when
// cutting by lines cannot be shown to remove exactly those keys (flow style,
// unusual layout, aliases into a removed value), the stripped document's
// effective data is re-encoded instead.
func imageAffectingContent(data []byte) []byte {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return data
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return data
	}
	root := doc.Content[0]
	keys := topLevelKeys(root)
	if !removeRecreateOnlyKeys(root) {
		return data
	}
	if cut, ok := cutTopLevelBlocks(data, keys); ok && sameContent(cut, &doc) {
		return cut
	}
	return reencodeEffective(root, data)
}

// maxExpandedNodes bounds the nodes alias expansion may create, so a config
// built to expand exponentially ("billion laughs") hashes its raw bytes
// instead of exhausting memory.
const maxExpandedNodes = 100000

// reencodeEffective encodes a mapping node with its aliases expanded, so a
// value reached through an anchor in a removed key (directly or through a
// merge key) still affects the result. Scalars keep their source text, so
// spellings that resolve to the same number (3.10 and 3.1) stay distinct, as
// they are to the config, which reads them as strings. It falls back to data,
// which hashes conservatively, if expansion grows too large or the node cannot
// be encoded.
func reencodeEffective(mapping *yaml.Node, data []byte) []byte {
	budget := maxExpandedNodes
	expanded, ok := expandAliases(mapping, &budget)
	if !ok {
		return data
	}
	encoded, err := yaml.Marshal(expanded)
	if err != nil {
		return data
	}
	return encoded
}

// expandAliases returns a deep copy of node with every alias replaced by a
// copy of its target and every anchor dropped. It reports false when the copy
// would exceed budget nodes or an alias has no target.
func expandAliases(node *yaml.Node, budget *int) (*yaml.Node, bool) {
	if node.Kind == yaml.AliasNode {
		if node.Alias == nil {
			return nil, false
		}
		return expandAliases(node.Alias, budget)
	}
	*budget--
	if *budget < 0 {
		return nil, false
	}
	copied := *node
	copied.Anchor = ""
	copied.Content = make([]*yaml.Node, 0, len(node.Content))
	for _, child := range node.Content {
		expanded, ok := expandAliases(child, budget)
		if !ok {
			return nil, false
		}
		copied.Content = append(copied.Content, expanded)
	}
	return &copied, true
}

// topLevelKeys returns the key nodes of a mapping, in order.
func topLevelKeys(mapping *yaml.Node) []*yaml.Node {
	keys := make([]*yaml.Node, 0, len(mapping.Content)/2)
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		keys = append(keys, mapping.Content[i])
	}
	return keys
}

// isRecreateOnlyKeyNode reports whether a mapping key node is a recreate-only key.
func isRecreateOnlyKeyNode(key *yaml.Node) bool {
	return key.Kind == yaml.ScalarNode && isRecreateOnlyKey(key.Value)
}

// removeRecreateOnlyKeys drops the recreate-only key/value pairs from a
// mapping node in place and reports whether it dropped any.
func removeRecreateOnlyKeys(mapping *yaml.Node) bool {
	kept := make([]*yaml.Node, 0, len(mapping.Content))
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if !isRecreateOnlyKeyNode(mapping.Content[i]) {
			kept = append(kept, mapping.Content[i], mapping.Content[i+1])
		}
	}
	removed := len(kept) != len(mapping.Content)
	mapping.Content = kept
	return removed
}

// cutTopLevelBlocks removes the lines of each recreate-only key's block from
// data. keys are all the top-level keys in document order. A block runs from
// its key's line up to the next key's line (or the end of the document),
// keeping the blank and column-one comment lines just before the next key.
// It refuses keys that do not start a line, as in flow mappings.
func cutTopLevelBlocks(data []byte, keys []*yaml.Node) ([]byte, bool) {
	lines := splitLines(data)
	drop := make([]bool, len(lines))
	for i, key := range keys {
		if !isRecreateOnlyKeyNode(key) {
			continue
		}
		start := key.Line - 1
		if key.Column != 1 || start < 0 || start >= len(lines) {
			return nil, false
		}
		bound := documentEnd(lines, start)
		if i+1 < len(keys) {
			bound = keys[i+1].Line - 1
		}
		if bound <= start || bound > len(lines) {
			return nil, false
		}
		for line := start; line < blockEnd(lines, start, bound); line++ {
			drop[line] = true
		}
	}
	var out bytes.Buffer
	for i, line := range lines {
		if !drop[i] {
			out.Write(line)
		}
	}
	return out.Bytes(), true
}

// documentEnd returns the index of the first line after start that ends the
// document ("---" or "..." in the first column), or the number of lines.
func documentEnd(lines [][]byte, start int) int {
	for i := start + 1; i < len(lines); i++ {
		if bytes.HasPrefix(lines[i], []byte("---")) || bytes.HasPrefix(lines[i], []byte("...")) {
			return i
		}
	}
	return len(lines)
}

// splitLines splits data after each line break as the YAML parser counts
// them (CRLF, CR, LF, NEL, LS, PS), so that line i matches Node.Line i+1.
func splitLines(data []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i := 0; i < len(data); {
		width := lineBreakWidth(data[i:])
		if width == 0 {
			i++
			continue
		}
		i += width
		lines = append(lines, data[start:i])
		start = i
	}
	return append(lines, data[start:])
}

// lineBreakWidth returns the length of the line break data starts with, or 0.
func lineBreakWidth(data []byte) int {
	switch {
	case bytes.HasPrefix(data, []byte("\r\n")):
		return 2
	case data[0] == '\r', data[0] == '\n':
		return 1
	case bytes.HasPrefix(data, []byte("\u0085")):
		return 2
	case bytes.HasPrefix(data, []byte("\u2028")), bytes.HasPrefix(data, []byte("\u2029")):
		return 3
	default:
		return 0
	}
}

// blockEnd returns the index just past the last line of the block that
// starts at line start and may run up to bound: blank lines and comments in
// the first column just before bound belong to what follows, not the block.
func blockEnd(lines [][]byte, start, bound int) int {
	end := bound
	for end > start+1 && separatesBlocks(lines[end-1]) {
		end--
	}
	return end
}

// separatesBlocks reports whether a line is blank or a comment in the first column.
func separatesBlocks(line []byte) bool {
	return len(line) == 0 || line[0] == '#' || lineBreakWidth(line) == len(line)
}

// sameContent reports whether cut parses to the same data as the stripped
// document, ignoring comments and layout.
func sameContent(cut []byte, stripped *yaml.Node) bool {
	var want, got any
	if err := stripped.Decode(&want); err != nil {
		return false
	}
	if err := yaml.Unmarshal(cut, &got); err != nil {
		return false
	}
	if got == nil {
		if m, ok := want.(map[string]any); ok && len(m) == 0 {
			return true
		}
	}
	return reflect.DeepEqual(want, got)
}
