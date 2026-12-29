package provider

import (
	"strings"
	"testing"
)

const customAppType typedResource = "iru_custom_app"

// appJSON is an app as the API returns it, with fields laid over it.
func appJSON(configuration, fields string) string {
	return itemJSON("custom_app", configuration, defaultLiftoff+`,"self_service":null,"icon_id":null`+fields)
}

func appServer(configuration, fields string) *itemServer {
	return &itemServer{item: appJSON(configuration, fields)}
}

// appConfiguration returns the JSON of the configuration of an app without scripts.
func appConfiguration(installer, enforcement string) string {
	return `{"installer":` + installer + `,"install_enforcement":` + enforcement +
		`,"preinstall_script":null,"postinstall_script":null,"restart_after_install":false}`
}

// smallApp has only what is required, and fullApp has every attribute. Each comes with
// its state and with the JSON of its configuration. The other fields of fullApp in the
// API are fullFields.
var (
	smallApp = attrs{
		"name": "Lock", "installer": attrs{"mode": "package", "file_id": "f1"},
		"install_enforcement": attrs{"mode": "install_once"},
	}
	smallAppState = smallApp.with(attrs{"id": "i1", "is_active": true, "restart_after_install": false})

	smallAppConfiguration = appConfiguration(`{"mode":"package","file_id":"f1"}`, `{"mode":"install_once"}`)

	fullApp = attrs{
		"name": "Lock", "is_active": false, "icon_id": "c1", "self_service": fullSelfService,
		"liftoff":             attrs{"mode": "during_liftoff", "friendly_name": "Tools"},
		"installer":           attrs{"mode": "zip", "file_id": "f1", "unzip_location": "/opt/tool"},
		"install_enforcement": attrs{"mode": "audit_and_enforce", "audit_script": "exit 1"},
		"preinstall_script":   "exit 2", "postinstall_script": "exit 3", "restart_after_install": true,
	}
	fullAppState = fullApp.with(attrs{"id": "i1"})

	zipJSON              = `{"mode":"zip","file_id":"f1","unzip_location":"/opt/tool"}`
	auditJSON            = `{"mode":"audit_and_enforce","audit_script":"exit 1"}`
	fullAppConfiguration = `{"installer":` + zipJSON + `,"install_enforcement":` + auditJSON +
		`,"preinstall_script":"exit 2","postinstall_script":"exit 3","restart_after_install":true}`
)

func TestCustomApp_Lifecycle(t *testing.T) {
	const noPresentation = `"is_active":true,"icon_id":null,"self_service":null,"liftoff":null`
	selfService := `,"self_service":` + fullSelfServiceJSON
	diskImage := attrs{
		"installer":           attrs{"mode": "disk_image", "file_id": "f2"},
		"install_enforcement": attrs{"mode": "self_service_only"}, "self_service": fullSelfService,
	}
	diskImageConfiguration := appConfiguration(`{"mode":"disk_image","file_id":"f2"}`, `{"mode":"self_service_only"}`)
	for name, tc := range map[string]struct {
		api           *itemServer
		config, state attrs
		create        string // the fields of the request besides type and name
	}{
		"package, install_once": {appServer(smallAppConfiguration, ``), smallApp, smallAppState,
			noPresentation + `,"configuration":` + smallAppConfiguration},
		"zip, audit_and_enforce": {appServer(fullAppConfiguration, fullFields), fullApp, fullAppState,
			strings.TrimPrefix(fullFields, ",") + `,"configuration":` + fullAppConfiguration},
		"disk_image, self_service_only": {appServer(diskImageConfiguration, selfService),
			smallApp.with(diskImage), smallAppState.with(diskImage),
			`"is_active":true,"icon_id":null,"liftoff":null` + selfService + `,"configuration":` + diskImageConfiguration},
	} {
		t.Run(name, func(t *testing.T) {
			customAppType.expectLifecycle(t, tc.api, tc.config, tc.state, `{"type":"custom_app","name":"Lock",`+tc.create+`}`)
		})
	}
}

// patchConfiguration is the update of fullApp that replaces old in its configuration.
func patchConfiguration(old, changed string) itemRequest {
	return patchItem(`{"configuration":` + strings.Replace(fullAppConfiguration, old, changed, 1) + `}`)
}

// appUpdate is a change to an app with its request.
type appUpdate struct {
	changes attrs
	want    itemRequest
}

// appUpdates are changes to fullApp. The API documents that a PATCH which names the mode
// switches to that choice, so installer and install_enforcement are always sent whole,
// without fields of another mode. That Iru then drops the fields of the previous mode has
// not been confirmed on a tenant.
var appUpdates = map[string]appUpdate{
	"nothing": {nil, getItem()},
	"name":    {attrs{"name": "New"}, patchItem(`{"name":"New"}`)},
	"icon_id": {attrs{"icon_id": nil}, patchItem(`{"icon_id":null}`)},
	"liftoff": {attrs{"liftoff": nil}, patchItem(`{"liftoff":null}`)},
	"zip to package": {attrs{"installer": attrs{"mode": "package", "file_id": "f2"}},
		patchConfiguration(zipJSON, `{"mode":"package","file_id":"f2"}`)},
	"zip to disk_image": {attrs{"installer": attrs{"mode": "disk_image", "file_id": "f1"}},
		patchConfiguration(zipJSON, `{"mode":"disk_image","file_id":"f1"}`)},
	"unzip_location": {attrs{"installer": attrs{"mode": "zip", "file_id": "f1", "unzip_location": "/opt/new"}},
		patchConfiguration("/opt/tool", "/opt/new")},
	"audit to install_once": {attrs{"install_enforcement": attrs{"mode": "install_once"}},
		patchConfiguration(auditJSON, `{"mode":"install_once"}`)},
	"audit to self_service_only": {attrs{"install_enforcement": attrs{"mode": "self_service_only"}},
		patchConfiguration(auditJSON, `{"mode":"self_service_only"}`)},
	"audit_script": {attrs{"install_enforcement": attrs{"mode": "audit_and_enforce", "audit_script": "exit 9"}},
		patchConfiguration("exit 1", "exit 9")},
	"no preinstall_script":  {attrs{"preinstall_script": nil}, patchConfiguration(`"exit 2"`, `null`)},
	"no postinstall_script": {attrs{"postinstall_script": nil}, patchConfiguration(`"exit 3"`, `null`)},
}

// smallAppUpdates are changes to smallApp, to a mode that has a field of its own.
var smallAppUpdates = map[string]appUpdate{
	"package to zip": {attrs{"installer": fullApp["installer"]},
		patchItem(`{"configuration":` + appConfiguration(zipJSON, `{"mode":"install_once"}`) + `}`)},
	"install_once to audit": {attrs{"install_enforcement": fullApp["install_enforcement"]},
		patchItem(`{"configuration":` + appConfiguration(`{"mode":"package","file_id":"f1"}`, auditJSON) + `}`)},
}

func TestCustomApp_UpdateSendsOnlyChanges(t *testing.T) {
	expectAppUpdates(t, appServer(fullAppConfiguration, fullFields), fullAppState, fullApp, appUpdates)
	expectAppUpdates(t, appServer(smallAppConfiguration, ``), smallAppState, smallApp, smallAppUpdates)
}

// expectAppUpdates applies each update to the app that api has.
func expectAppUpdates(t *testing.T, api *itemServer, state, config attrs, updates map[string]appUpdate) {
	t.Helper()
	for name, tc := range updates {
		t.Run(name, func(t *testing.T) {
			tf := customAppType.terraform(t, api)
			got, _ := tf.apply(state, config.with(tc.changes))
			api.expectRequests(t, tc.want)
			expectValue(t, got, tf.value(state.with(tc.changes)))
		})
	}
}

// Leaving Self Service and the mode that needs it goes in one request.
func TestCustomApp_LeavesSelfService(t *testing.T) {
	api := appServer(smallAppConfiguration, ``)
	tf := customAppType.terraform(t, api)
	offered := attrs{"install_enforcement": attrs{"mode": "self_service_only"}, "self_service": fullSelfService}
	state, diags := tf.apply(smallAppState.with(offered), smallApp)
	expectNoDiagnostics(t, diags)
	expectValue(t, state, tf.value(smallAppState))
	api.expectRequests(t, patchItem(`{"self_service":null,"configuration":`+smallAppConfiguration+`}`))
}

// The ID of a replaced iru_upload is unknown until apply.
func TestCustomApp_NewInstaller(t *testing.T) {
	newFile := func(id any) attrs {
		return attrs{"installer": attrs{"mode": "zip", "file_id": id, "unzip_location": "/opt/tool"}}
	}
	changed := strings.Replace(fullAppConfiguration, "f1", "f2", 1)
	api := appServer(changed, fullFields)
	tf := customAppType.terraform(t, api)

	expectNoDiagnostics(t, tf.validate(fullApp.with(newFile(unknown))))
	expectValue(t, tf.plan(fullAppState, fullApp.with(newFile(unknown))), tf.value(fullAppState.with(newFile(unknown))))
	if tf.replaces(fullAppState, fullApp.with(newFile(unknown))) {
		t.Error("a new installer replaces the app")
	}
	state, diags := tf.apply(fullAppState, fullApp.with(newFile("f2")))
	expectNoDiagnostics(t, diags)
	expectValue(t, state, tf.value(fullAppState.with(newFile("f2"))))
	api.expectRequests(t, patchItem(`{"configuration":`+changed+`}`))
}

// What was changed in the console shows as a difference.
func TestCustomApp_ReadShowsDrift(t *testing.T) {
	tf := customAppType.terraform(t, appServer(fullAppConfiguration, fullFields))
	expectValue(t, tf.read(smallAppState), tf.value(fullAppState))
	tf = customAppType.terraform(t, appServer(smallAppConfiguration, ``))
	expectValue(t, tf.read(fullAppState), tf.value(smallAppState))
}

func TestCustomApp_OuterWhitespace(t *testing.T) {
	const configured = "\n\techo hi \n"
	scripts := func(text string) attrs {
		return attrs{
			"install_enforcement": attrs{"mode": "audit_and_enforce", "audit_script": text},
			"preinstall_script":   text, "postinstall_script": text,
		}
	}
	tf := customAppType.terraform(t, appServer(`{"installer":{"mode":"package","file_id":"f1"},`+
		`"install_enforcement":{"mode":"audit_and_enforce","audit_script":"echo hi"},"preinstall_script":"echo hi",`+
		`"postinstall_script":"echo hi","restart_after_install":false}`, ``))
	config, imported := smallApp.with(scripts(configured)), smallAppState.with(scripts("echo hi"))

	// The configured text stays in state.
	created, diags := tf.apply(nil, config)
	expectNoDiagnostics(t, diags)
	expectValue(t, created, tf.value(smallAppState.with(scripts(configured))))
	tf.expectSettled(smallAppState.with(scripts(configured)), config)
	// So does the text of Iru, after an import.
	expectValue(t, tf.plan(imported, config), tf.value(imported))
	// Whitespace inside a script is a difference.
	changed := scripts("echo  hi")
	expectValue(t, tf.plan(imported, smallApp.with(changed)), tf.value(smallAppState.with(changed)))
}

// Old items can lack values that Iru now requires. The configuration has to add them.
func TestCustomApp_OldItem(t *testing.T) {
	api := appServer(appConfiguration(`{"mode":"zip","file_id":"f1","unzip_location":null}`,
		`{"mode":"audit_and_enforce","audit_script":null}`), ``)
	tf := customAppType.terraform(t, api)
	old := smallAppState.with(attrs{
		"installer": attrs{"mode": "zip", "file_id": "f1"}, "install_enforcement": attrs{"mode": "audit_and_enforce"},
	})
	imported, diags := tf.importItem()
	expectNoDiagnostics(t, diags)
	expectValue(t, imported, tf.value(old))
	expectValue(t, tf.read(old), tf.value(old))

	api.expectRequests(t, getItem(), getItem())
	_, _ = tf.apply(old, smallApp.with(attrs{
		"installer": fullApp["installer"], "install_enforcement": fullApp["install_enforcement"],
	}))
	api.expectRequests(t, patchItem(`{"configuration":`+appConfiguration(zipJSON, auditJSON)+`}`))
}

// The API promises both objects. Without them the read must still not fail or crash.
func TestCustomApp_WithoutObjects(t *testing.T) {
	tf := customAppType.terraform(t, appServer(`{"installer":null}`, ``))
	want := tf.value(smallAppState.with(attrs{"installer": nil, "install_enforcement": nil}))
	expectValue(t, tf.read(smallAppState), want)
	imported, diags := tf.importItem()
	expectNoDiagnostics(t, diags)
	expectValue(t, imported, want)
}
