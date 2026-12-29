package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// A blueprint's assignment map (API v2) decides which library items a device
// receives. A write replaces the parts it sends, so everything read must be kept.

const blueprintsV2Path = "/api/v2/blueprints"

// AssignmentMap is the complete set of assignment rules of a blueprint.
type AssignmentMap struct {
	AllDevices        AllDevices         `json:"all_devices"`
	ConditionalBlocks []ConditionalBlock `json:"conditional_blocks"`
}

// AllDevices holds the library items every device of the blueprint receives.
type AllDevices struct {
	LibraryItemIDs []string `json:"library_item_ids"`
}

// ConditionalBlock is an if / else-if / else chain. The order of its nodes matters.
type ConditionalBlock struct {
	ID               string            `json:"id,omitempty"`
	ConditionalNodes []ConditionalNode `json:"conditional_nodes"`
	ElseNode         *AssignmentNode   `json:"else_node"`
}

// AssignmentNode is what one branch assigns.
type AssignmentNode struct {
	ID             string            `json:"id,omitempty"`
	LibraryItemIDs []string          `json:"library_item_ids"`
	NestedBlock    *ConditionalBlock `json:"nested_block"`
}

// ConditionalNode is a branch taken when its conditions match.
type ConditionalNode struct {
	AssignmentNode
	Conditions Condition `json:"conditions"`
}

// Condition is a single test or a group of them.
type Condition struct {
	Type        string          `json:"type"`
	AttributeID string          `json:"attribute_id,omitempty"`
	Operator    string          `json:"operator,omitempty"`
	Value       json.RawMessage `json:"value,omitempty"`
	Nodes       []Condition     `json:"nodes,omitempty"`
}

// BlueprintMap is a blueprint and its assignment map.
type BlueprintMap struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	AssignmentMap AssignmentMap `json:"assignment_map"`
}

// blueprintMapResponse leaves the map undecoded, so that only it is read strictly:
// other blueprint fields may be added by the API at any time.
type blueprintMapResponse struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	AssignmentMap json.RawMessage `json:"assignment_map"`
}

type assignmentMapRequest struct {
	AssignmentMap AssignmentMap `json:"assignment_map"`
}

func (r blueprintMapResponse) hasMap() bool {
	return len(r.AssignmentMap) > 0 && string(r.AssignmentMap) != "null"
}

func (r blueprintMapResponse) decode() (*BlueprintMap, error) {
	if !r.hasMap() {
		return nil, fmt.Errorf("blueprint %s has no assignment map", r.ID)
	}
	blueprint := &BlueprintMap{ID: r.ID, Name: r.Name}
	if err := decodeStrict(r.AssignmentMap, &blueprint.AssignmentMap); err != nil {
		return nil, fmt.Errorf("the assignment map of blueprint %s has content this provider cannot keep, "+
			"so the provider must be updated: %w", r.ID, err)
	}
	if err := requireParts(r.AssignmentMap); err != nil {
		return nil, fmt.Errorf("the assignment map of blueprint %s is incomplete: %w", r.ID, err)
	}
	return blueprint, nil
}

// requireParts rejects a map that lacks a part, which would read as having no rules.
func requireParts(assignmentMap json.RawMessage) error {
	var parts map[string]json.RawMessage
	if err := json.Unmarshal(assignmentMap, &parts); err != nil {
		return err
	}
	for _, name := range []string{"all_devices", "conditional_blocks"} {
		if part, found := parts[name]; !found || string(part) == "null" {
			return fmt.Errorf("it has no %s", name)
		}
	}
	return nil
}

func blueprintMapPath(blueprintID string) string {
	return blueprintsV2Path + "/" + url.PathEscape(blueprintID)
}

// GetBlueprintMap reads the assignment map of a blueprint.
func (c *Client) GetBlueprintMap(ctx context.Context, blueprintID string) (*BlueprintMap, error) {
	raw, err := getV2[blueprintMapResponse](ctx, c, blueprintMapPath(blueprintID))
	if err != nil {
		return nil, err
	}
	return raw.decode()
}

// UpdateBlueprintMap replaces the whole assignment map of a blueprint. It is never
// retried: a replay could overwrite a change made in Iru after the first attempt.
func (c *Client) UpdateBlueprintMap(ctx context.Context, blueprintID string, m AssignmentMap) (*BlueprintMap, error) {
	body := assignmentMapRequest{AssignmentMap: m.writable()}
	raw, err := patchOnceV2[blueprintMapResponse](ctx, c, blueprintMapPath(blueprintID), body)
	if err != nil {
		return nil, err
	}
	return raw.decode()
}

// ValidateBlueprintMap asks the API to check a map without saving it.
func (c *Client) ValidateBlueprintMap(ctx context.Context, blueprintID string, m AssignmentMap) error {
	body := assignmentMapRequest{AssignmentMap: m.writable()}
	return c.dryRunV2(ctx, http.MethodPatch, blueprintMapPath(blueprintID), body)
}

// ListBlueprintMaps returns every blueprint that has an assignment map.
func (c *Client) ListBlueprintMaps(ctx context.Context) ([]BlueprintMap, error) {
	query := url.Values{"fields": {"assignment_map"}}
	rows, err := listV2[blueprintMapResponse](ctx, c, blueprintsV2Path, query)
	if err != nil {
		return nil, err
	}
	maps := make([]BlueprintMap, 0, len(rows))
	for _, row := range rows {
		if !row.hasMap() {
			continue
		}
		blueprint, err := row.decode()
		if err != nil {
			return nil, err
		}
		maps = append(maps, *blueprint)
	}
	return maps, nil
}
