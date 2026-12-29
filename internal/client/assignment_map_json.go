package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

// Parsing and formatting of assignment maps.

// ParseConditionalBlocks reads the JSON array of conditional blocks. It rejects
// unknown, wrongly cased and repeated fields and misplaced nulls, which would each
// drop or alter a rule.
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
	values := json.NewDecoder(bytes.NewReader(data))
	values.UseNumber()
	return checkValue(values, reflect.TypeOf(v), "", false)
}

// checkValue walks the next value of already decoded JSON and rejects what
// encoding/json accepts silently: repeated keys, keys that match a field of t only
// when case is ignored, and, if notNull, null. A nil t accepts any key. path locates
// the value in error messages.
func checkValue(decoder *json.Decoder, t reflect.Type, path string, notNull bool) error {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch token {
	case nil:
		if notNull {
			return fmt.Errorf("null is not allowed at %s", path)
		}
		return nil
	case json.Delim('{'):
		err = checkObject(decoder, t, path)
	case json.Delim('['):
		err = checkArray(decoder, t, path)
	default:
		return nil
	}
	if err != nil {
		return err
	}
	_, err = decoder.Token() // the closing delimiter
	return err
}

func checkObject(decoder *json.Decoder, t reflect.Type, path string) error {
	fields := jsonFields(t)
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		key, _ := token.(string)
		child := strings.TrimPrefix(path+"."+key, ".")
		if seen[key] {
			return fmt.Errorf("duplicate field %q at %s", key, child)
		}
		seen[key] = true
		field, known := fields[key]
		if fields != nil && !known {
			return fmt.Errorf("unknown field %q at %s", key, child)
		}
		// A struct held by value cannot be null; a pointer, as else_node, can.
		notNull := field != nil && field.Kind() == reflect.Struct
		if err := checkValue(decoder, field, child, notNull); err != nil {
			return err
		}
	}
	return nil
}

func checkArray(decoder *json.Decoder, t reflect.Type, path string) error {
	var element reflect.Type
	if t != nil && t.Kind() == reflect.Slice {
		element = t.Elem()
	}
	// Blocks, branches, conditions and item IDs. A condition value may hold nulls.
	notNull := element != nil && (element.Kind() == reflect.Struct || element.Kind() == reflect.String)
	for i := 0; decoder.More(); i++ {
		if err := checkValue(decoder, element, fmt.Sprintf("%s[%d]", path, i), notNull); err != nil {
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
