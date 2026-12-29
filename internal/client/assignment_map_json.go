package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
)

// Parsing, formatting and comparison of assignment maps.

// ParseConditionalBlocks reads the JSON array of conditional blocks. It rejects
// unknown, wrongly cased and repeated fields, which would each drop a rule.
func ParseConditionalBlocks(s string) ([]ConditionalBlock, error) {
	var blocks []ConditionalBlock
	if err := decodeStrict([]byte(s), &blocks); err != nil {
		return nil, fmt.Errorf("parsing conditional blocks: %w", err)
	}
	if blocks == nil {
		return nil, errors.New("parsing conditional blocks: want an array, got null")
	}
	return blocks, nil
}

// decodeStrict decodes the single JSON value in data into the pointer v.
func decodeStrict(data []byte, v any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("unexpected content after the JSON value")
	}
	keys := json.NewDecoder(bytes.NewReader(data))
	keys.UseNumber()
	return checkKeys(keys, reflect.TypeOf(v))
}

// checkKeys walks the next value of already decoded JSON and rejects what
// encoding/json accepts silently: repeated keys, and keys that match a field of t
// only when case is ignored. A nil t accepts any key.
func checkKeys(decoder *json.Decoder, t reflect.Type) error {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch token {
	case json.Delim('{'):
		err = checkObjectKeys(decoder, t)
	case json.Delim('['):
		err = checkArrayKeys(decoder, t)
	default:
		return nil
	}
	if err != nil {
		return err
	}
	_, err = decoder.Token() // the closing delimiter
	return err
}

func checkObjectKeys(decoder *json.Decoder, t reflect.Type) error {
	fields := jsonFields(t)
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		key, _ := token.(string)
		if seen[key] {
			return fmt.Errorf("duplicate field %q", key)
		}
		seen[key] = true
		field, known := fields[key]
		if fields != nil && !known {
			return fmt.Errorf("unknown field %q", key)
		}
		if err := checkKeys(decoder, field); err != nil {
			return err
		}
	}
	return nil
}

func checkArrayKeys(decoder *json.Decoder, t reflect.Type) error {
	var element reflect.Type
	if t != nil && t.Kind() == reflect.Slice {
		element = t.Elem()
	}
	for decoder.More() {
		if err := checkKeys(decoder, element); err != nil {
			return err
		}
	}
	return nil
}

// jsonFields maps the JSON names of a struct to their types, or returns nil when t
// is not a struct.
func jsonFields(t reflect.Type) map[string]reflect.Type {
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	fields := map[string]reflect.Type{}
	for _, field := range reflect.VisibleFields(t) {
		if !field.Anonymous {
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			fields[name] = field.Type
		}
	}
	return fields
}

// FormatConditionalBlocks writes blocks as Terraform's jsonencode does: compact,
// with sorted object keys and <, > and & escaped. Numbers keep their text.
func FormatConditionalBlocks(blocks []ConditionalBlock) (string, error) {
	encoded, err := canonicalJSON(copyBlocks(blocks, false))
	if err != nil {
		return "", fmt.Errorf("formatting conditional blocks: %w", err)
	}
	return string(encoded), nil
}

// canonicalJSON encodes v with sorted object keys and unchanged number text.
func canonicalJSON(v any) ([]byte, error) {
	encoded, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var generic any
	if err := decoder.Decode(&generic); err != nil {
		return nil, err
	}
	return json.Marshal(generic)
}

// writable returns a copy the API accepts: arrays instead of null, and an object
// for every else branch.
func (m AssignmentMap) writable() AssignmentMap {
	return AssignmentMap{
		AllDevices:        AllDevices{LibraryItemIDs: orEmpty(m.AllDevices.LibraryItemIDs)},
		ConditionalBlocks: copyBlocks(m.ConditionalBlocks, true),
	}
}

// copyBlocks copies blocks with no nil slice. fillElse also adds missing else branches.
func copyBlocks(blocks []ConditionalBlock, fillElse bool) []ConditionalBlock {
	out := make([]ConditionalBlock, len(blocks))
	for i, block := range blocks {
		out[i] = copyBlock(block, fillElse)
	}
	return out
}

func copyBlock(block ConditionalBlock, fillElse bool) ConditionalBlock {
	nodes := make([]ConditionalNode, len(block.ConditionalNodes))
	for i, node := range block.ConditionalNodes {
		node.AssignmentNode = copyNode(node.AssignmentNode, fillElse)
		nodes[i] = node
	}
	block.ConditionalNodes = nodes
	if fillElse && block.ElseNode == nil {
		block.ElseNode = &AssignmentNode{}
	}
	if block.ElseNode != nil {
		elseNode := copyNode(*block.ElseNode, fillElse)
		block.ElseNode = &elseNode
	}
	return block
}

func copyNode(node AssignmentNode, fillElse bool) AssignmentNode {
	node.LibraryItemIDs = orEmpty(node.LibraryItemIDs)
	if node.NestedBlock != nil {
		nested := copyBlock(*node.NestedBlock, fillElse)
		node.NestedBlock = &nested
	}
	return node
}

func orEmpty(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// Equal reports whether two maps assign the same items by the same rules.
func (m AssignmentMap) Equal(other AssignmentMap) bool {
	return sameElements(m.AllDevices.LibraryItemIDs, other.AllDevices.LibraryItemIDs) &&
		EqualConditionalBlocks(m.ConditionalBlocks, other.ConditionalBlocks)
}

// IsEmpty reports whether the map has neither items nor rules.
func (m AssignmentMap) IsEmpty() bool {
	return len(m.AllDevices.LibraryItemIDs) == 0 && len(m.ConditionalBlocks) == 0
}

// EqualConditionalBlocks compares rules. The order of blocks, branches and
// conditions matters; an ID that one side leaves out does not.
func EqualConditionalBlocks(a, b []ConditionalBlock) bool {
	return slices.EqualFunc(a, b, equalBlock)
}

func equalBlock(a, b ConditionalBlock) bool {
	return equalID(a.ID, b.ID) &&
		slices.EqualFunc(a.ConditionalNodes, b.ConditionalNodes, equalConditionalNode) &&
		equalElse(a.ElseNode, b.ElseNode)
}

func equalConditionalNode(a, b ConditionalNode) bool {
	return equalNode(a.AssignmentNode, b.AssignmentNode) && equalCondition(a.Conditions, b.Conditions)
}

// equalElse treats a missing else branch as one that assigns nothing.
func equalElse(a, b *AssignmentNode) bool {
	if a == nil {
		a = &AssignmentNode{}
	}
	if b == nil {
		b = &AssignmentNode{}
	}
	return equalNode(*a, *b)
}

func equalNode(a, b AssignmentNode) bool {
	if !equalID(a.ID, b.ID) || !sameElements(a.LibraryItemIDs, b.LibraryItemIDs) {
		return false
	}
	if a.NestedBlock == nil || b.NestedBlock == nil {
		return a.NestedBlock == b.NestedBlock
	}
	return equalBlock(*a.NestedBlock, *b.NestedBlock)
}

func equalID(a, b string) bool { return a == "" || b == "" || a == b }

func equalCondition(a, b Condition) bool {
	return a.Type == b.Type && a.AttributeID == b.AttributeID && a.Operator == b.Operator &&
		equalValue(a.Value, b.Value) && slices.EqualFunc(a.Nodes, b.Nodes, equalCondition)
}

// sameElements compares two lists ignoring order, without reordering them.
func sameElements(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// equalValue compares condition values. An array is compared without order; a
// missing value only equals a missing value.
func equalValue(a, b json.RawMessage) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	return sameElements(valueElements(a), valueElements(b)) && isArray(a) == isArray(b)
}

func isArray(value json.RawMessage) bool {
	return bytes.HasPrefix(bytes.TrimSpace(value), []byte("["))
}

// valueElements returns the canonical text of each element of an array, or of the
// value itself. Text that is not JSON is compared as it is.
func valueElements(value json.RawMessage) []string {
	var elements []json.RawMessage
	if !isArray(value) || json.Unmarshal(value, &elements) != nil {
		elements = []json.RawMessage{value}
	}
	texts := make([]string, len(elements))
	for i, element := range elements {
		canonical, err := canonicalJSON(element)
		if err != nil {
			canonical = element
		}
		texts[i] = string(canonical)
	}
	return texts
}
