package client

import (
	"bytes"
	"encoding/json"
	"slices"
)

// Comparison of assignment maps.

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

// equalElse treats a missing else branch as one that assigns nothing. Two branches
// that assign nothing are equal whatever their IDs.
func equalElse(a, b *AssignmentNode) bool {
	if a == nil {
		a = &AssignmentNode{}
	}
	if b == nil {
		b = &AssignmentNode{}
	}
	if assignsNothing(*a) && assignsNothing(*b) {
		return true
	}
	return equalNode(*a, *b)
}

func assignsNothing(node AssignmentNode) bool {
	return len(node.LibraryItemIDs) == 0 && node.NestedBlock == nil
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
