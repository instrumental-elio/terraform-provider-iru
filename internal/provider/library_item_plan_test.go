package provider

import "testing"

// How the plan follows what is in state and in Iru.

func TestLibraryItem_SecondPlanIsEmpty(t *testing.T) {
	for name, tc := range map[string]struct {
		api           *itemServer
		config, state attrs
	}{
		"plain": {
			&itemServer{item: itemJSON("screensaver", `{"idle":5,"module":"Flurry"}`, `,"icon_id":"c1"`)},
			attrs{"type": "screensaver", "name": "Lock", "configuration": `{"idle":5}`},
			attrs{"type": "screensaver", "name": "Lock", "configuration": `{"idle":5}`,
				"id": "i1", "is_active": true, "install_on_device_families": []string{"mac"}},
		},
		"catalog": {autoAppServer(), autoApp, autoAppState},
		"secrets": {&itemServer{item: airplayInIru}, airplay, airplayState},
	} {
		t.Run(name, func(t *testing.T) {
			tf := newItemTerraform(t, tc.api)
			created, diags := tf.apply(nil, tc.config)
			expectNoDiagnostics(t, diags)
			expectValue(t, created, tc.state.value())
			read, diags := tf.read(tc.state)
			expectNoDiagnostics(t, diags)
			expectValue(t, read, tc.state.value())
			planned, diags := tf.plan(tc.state, tc.config)
			expectNoDiagnostics(t, diags)
			expectValue(t, planned, tc.state.value())
		})
	}
}

func TestLibraryItem_PlanAfterImportIsEmpty(t *testing.T) {
	for name, tc := range map[string]struct {
		api           *itemServer
		config, state attrs
	}{
		"plain":   {&itemServer{item: itemJSON("screensaver", `{"idle":5}`, ``)}, screensaver, screensaverState},
		"catalog": {autoAppServer(), autoApp, autoAppState},
	} {
		t.Run(name, func(t *testing.T) {
			tf := newItemTerraform(t, tc.api)
			imported, diags := tf.importItem()
			expectNoDiagnostics(t, diags)
			expectValue(t, imported, tc.state.value())
			planned, diags := tf.plan(tc.state, tc.config)
			expectNoDiagnostics(t, diags)
			expectValue(t, planned, tc.state.value())
		})
	}
}

func TestLibraryItem_Replacement(t *testing.T) {
	for name, tc := range map[string]struct {
		prior, config attrs
		want          bool
	}{
		"type":                  {screensaverState, screensaver.with(attrs{"type": "filevault"}), true},
		"catalog item to named": {autoAppState, screensaver, true},
		"other catalog entry":   {autoAppState, autoApp.with(attrs{"catalog_entry_id": "e2"}), true},
		"unknown catalog entry": {autoAppState, autoApp.with(attrs{"catalog_entry_id": unknown}), true},
		"first catalog entry":   {autoAppState.with(attrs{"catalog_entry_id": nil}), autoApp, true},
		"catalog entry removed": {autoAppState, autoApp.with(attrs{"catalog_entry_id": nil}), false},
		"label":                 {autoAppState, autoApp.with(attrs{"label": "x"}), false},
	} {
		t.Run(name, func(t *testing.T) {
			tf := newItemTerraform(t, &itemServer{})
			if got := tf.replaces(tc.prior, tc.config); got != tc.want {
				t.Errorf("replaces = %t, want %t", got, tc.want)
			}
		})
	}
}

// Taking the catalog entry out of the configuration and putting it back changes nothing.
func TestLibraryItem_CatalogEntryRemovedAndAddedBack(t *testing.T) {
	tf := newItemTerraform(t, autoAppServer())
	removed := autoApp.with(attrs{"catalog_entry_id": nil})
	planned, diags := tf.plan(autoAppState, removed)
	expectNoDiagnostics(t, diags)
	expectValue(t, planned, autoAppState.value())

	labelled := autoAppState.with(attrs{"label": "x"})
	state, _ := tf.apply(autoAppState, removed.with(attrs{"label": "x"}))
	expectValue(t, state, labelled.value())
	state, _ = tf.read(autoAppState.with(attrs{"catalog_entry_id": nil}))
	expectValue(t, state, autoAppState.value())

	planned, diags = tf.plan(labelled, autoApp.with(attrs{"label": "x"}))
	expectNoDiagnostics(t, diags)
	expectValue(t, planned, labelled.value())
}

func TestLibraryItem_NameOnCatalogItem(t *testing.T) {
	const want = "The catalog sets the name"
	api := autoAppServer()
	tf := newItemTerraform(t, api)
	config := autoApp.with(attrs{"catalog_entry_id": nil, "name": "Mine"})
	_, diags := tf.plan(autoAppState, config)
	expectDiagnostic(t, diags, isError, want)

	// The name was unknown at plan.
	_, diags = tf.plan(autoAppState, config.with(attrs{"name": unknown}))
	expectNoDiagnostics(t, diags)
	planned := autoAppState.with(attrs{"name": "Mine"})
	state, diags := tf.applyConfig(autoAppState.value(), planned.value(), config.value())
	expectDiagnostic(t, diags, isError, want)
	expectValue(t, state, autoAppState.value())
	api.expectRequests(t)
}

// An imported item has no trace of its secret, which the next change may clear.
func TestLibraryItem_WarnsOfMissingSecrets(t *testing.T) {
	imported := airplayState.with(attrs{"configuration_wo_version": nil})
	config := airplay.with(attrs{"configuration_wo": nil, "configuration_wo_version": nil})
	changed := attrs{"configuration": `{"security":{"mode":"x"}}`}
	for name, tc := range map[string]struct {
		prior, config attrs
		want          string // text of the warning, or "" for none
	}{
		"configuration changed": {imported, config.with(changed), "security/password"},
		"configuration unknown": {imported, config.with(attrs{"configuration": unknown}), "security/password"},
		"with secrets":          {imported, airplay.with(changed), ""},
		"declared without any":  {imported, config.with(changed).with(attrs{"configuration_wo": `{}`, "configuration_wo_version": 1}), ""},
		"unknown secrets":       {imported, config.with(changed).with(attrs{"configuration_wo": unknown, "configuration_wo_version": 1}), ""},
		"other attribute":       {imported, config.with(attrs{"name": "New"}), ""},
		"other spelling":        {imported, config.with(attrs{"configuration": `{ "security": {"mode":"password"} }`}), ""},
		"configuration removed": {imported, config.with(attrs{"configuration": nil}), ""},
		"new item":              {nil, config, ""},
		"type without secrets":  {screensaverState, screensaver.with(changed), ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, diags := newItemTerraform(t, &itemServer{}).plan(tc.prior, tc.config)
			if tc.want == "" {
				expectNoDiagnostics(t, diags)
				return
			}
			expectDiagnostic(t, diags, isWarning, tc.want)
		})
	}
}

func TestLibraryItem_UpdateKeepsID(t *testing.T) {
	api := &itemServer{item: itemJSON("screensaver", `{"idle":5}`, `,"id":"other"`)}
	state, diags := newItemTerraform(t, api).apply(screensaverState.with(attrs{"name": "Old"}), screensaver)
	expectNoDiagnostics(t, diags)
	expectValue(t, state, screensaverState.value())
}

func TestLibraryItem_CreateWithoutID(t *testing.T) {
	api := &itemServer{item: `{"name":"Lock","type":"screensaver"}`}
	state, diags := newItemTerraform(t, api).apply(nil, screensaver)
	expectDiagnostic(t, diags, isError, "check Iru before applying again")
	expectValue(t, state, noItem)
}
