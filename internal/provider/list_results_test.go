package provider

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// listedItems serves the items i1 to i4. Reading an item in answers gives that status.
func listedItems(answers map[string]int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var items []string
		for i := range 4 {
			id := fmt.Sprintf("i%d", i+1)
			item := itemJSON("screensaver", `{}`, `,"id":"`+id+`","name":"Item `+id+`"`)
			if strings.HasSuffix(r.URL.Path, "/"+id) {
				if status := answers[id]; status != 0 {
					w.WriteHeader(status)
					_, _ = w.Write([]byte(body))
					return
				}
				_, _ = w.Write([]byte(`{"data":` + item + `}`))
				return
			}
			items = append(items, item)
		}
		_, _ = w.Write([]byte(`{"data":[` + strings.Join(items, ",") + `]}`))
	}
}

// queryItems lists as `terraform query` does. It returns the display names in order,
// and every diagnostic. Terraform reads nothing more once it has limit results.
func queryItems(t *testing.T, api http.Handler, limit int64) (names []string, diags []*tfprotov6.Diagnostic) {
	t.Helper()
	return query(t, libraryItemType, "type", api, limit)
}

// query is queryItems for any resource, whose list takes the filter filterAttr.
func query(t *testing.T, typeName, filterAttr string, api http.Handler, limit int64) (names []string, diags []*tfprotov6.Diagnostic) {
	t.Helper()
	configType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{filterAttr: tftypes.String}}
	config := tftypes.NewValue(configType, map[string]tftypes.Value{filterAttr: tftypes.NewValue(tftypes.String, nil)})
	server := newItemTerraform(t, api).server.(tfprotov6.ListResourceServer)
	stream, err := server.ListResource(context.Background(), &tfprotov6.ListResourceRequest{
		TypeName: typeName, Config: dynamic(t, config), IncludeResource: true, Limit: limit,
	})
	if err != nil {
		t.Fatal(err)
	}
	for result := range stream.Results {
		diags = append(diags, result.Diagnostics...)
		if result.Identity != nil {
			names = append(names, result.DisplayName)
		}
		if limit > 0 && int64(len(names)) >= limit {
			break
		}
	}
	return names, diags
}

func TestList_LimitReached(t *testing.T) {
	all := []string{"Item i1", "Item i2", "Item i3", "Item i4"}
	for limit, warning := range map[int64]string{0: "", 3: "limit of 3 results", 4: "", 5: ""} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			names, diags := queryItems(t, listedItems(nil, ``), limit)
			want := all
			if limit > 0 {
				want = all[:min(limit, 4)]
			}
			if !slices.Equal(names, want) {
				t.Errorf("listed %q, want %q", names, want)
			}
			if warning == "" {
				expectNoDiagnostics(t, diags)
				return
			}
			expectDiagnostic(t, diags, isWarning, warning)
		})
	}
}

func TestList_SkipsUnreadableItem(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusConflict} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			// The skipped item does not count towards the limit.
			names, diags := queryItems(t, listedItems(map[string]int{"i2": status}, `old format`), 3)
			if want := []string{"Item i1", "Item i3", "Item i4"}; !slices.Equal(names, want) {
				t.Errorf("listed %q, want %q", names, want)
			}
			expectDiagnostic(t, diags, isWarning, `"Item i2"`)
		})
	}
}

func TestList_StopsOnFailureOfEveryRequest(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusOK} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			names, diags := queryItems(t, listedItems(map[string]int{"i2": status}, `<html>`), 100)
			if want := []string{"Item i1"}; !slices.Equal(names, want) {
				t.Errorf("listed %q, want %q", names, want)
			}
			expectDiagnostic(t, diags, isError, `"Item i2"`)
		})
	}
}

// Such a detail may quote a part of the script. The error still tells which requests
// will fail too.
func TestList_HidesBodyDetails(t *testing.T) {
	const refusal = `{"errors":[{"detail":"near 'rm x'","pointer":"/configuration/audit_script"}]}`
	unreadable := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/i1") {
				w.WriteHeader(status)
				_, _ = w.Write([]byte(refusal))
				return
			}
			_, _ = w.Write([]byte(`{"data":[` + scriptJSON(smallConfiguration, ``) + `]}`))
		}
	}
	for name, tc := range map[string]struct {
		api      http.Handler
		severity tfprotov6.DiagnosticSeverity
	}{
		"listing":         {refuseAll(refusal), isError},
		"item":            {unreadable(http.StatusBadRequest), isWarning},
		"item, forbidden": {unreadable(http.StatusForbidden), isError},
	} {
		t.Run(name, func(t *testing.T) {
			_, diags := query(t, string(customScriptType), "name", tc.api, 100)
			expectDiagnostic(t, diags, tc.severity, "details hidden (/configuration/audit_script)")
			expectNoSecret(t, noItem, diags, "rm x")
		})
	}
}
