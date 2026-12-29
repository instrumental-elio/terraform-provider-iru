package provider

import (
	"encoding/base64"
	"testing"
)

const customProfileType typedResource = "iru_custom_profile"

const (
	profileText = "<plist>é &amp; b</plist>\n"
	otherText   = "<plist>changed</plist>"
)

func encoded(content string) string { return base64.StdEncoding.EncodeToString([]byte(content)) }

// profileJSON is a profile as the API returns it, with fields laid over it.
func profileJSON(content, families, fields string) string {
	return itemJSON("custom_profile", `{"mobileconfig":"`+encoded(content)+`","effective_mobileconfig":"<other/>",`+
		`"is_signed":false,"payload_uuid":null,"payload_identifier":"com.example.wifi","scope":"system"}`,
		`,"install_on_device_families":`+families+fields)
}

func profileServer(content string) *itemServer {
	return &itemServer{item: profileJSON(content, `["vision","mac"]`, ``)}
}

var (
	textProfile = attrs{
		"name": "Lock", "install_on_device_families": []string{"vision", "mac"}, "mobileconfig": profileText,
	}
	textProfileState = textProfile.with(attrs{"id": "i1", "is_active": true})
)

// asBase64 returns the changes that hold content in mobileconfig_base64.
func asBase64(content string) attrs {
	return attrs{"mobileconfig": nil, "mobileconfig_base64": encoded(content)}
}

func TestCustomProfile_Lifecycle(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		form    attrs
	}{
		"text":   {profileText, nil},
		"base64": {"0\x82\xff signed", asBase64("0\x82\xff signed")},
		// As the base64 command writes it.
		"wrapped base64": {"abcdef", attrs{"mobileconfig": nil, "mobileconfig_base64": "YWJj\nZGVm\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			api := profileServer(tc.content)
			tf := customProfileType.terraform(t, api)
			config, state := textProfile.with(tc.form), textProfileState.with(tc.form)
			expectNoDiagnostics(t, tf.validate(config))
			created, diags := tf.apply(nil, config)
			expectNoDiagnostics(t, diags)
			expectValue(t, created, tf.value(state))
			// A profile has no self_service, liftoff or icon_id, not even null.
			api.expectRequests(t, postItem(`{"type":"custom_profile","name":"Lock","is_active":true,`+
				`"install_on_device_families":["mac","vision"],"configuration":{"mobileconfig":"`+encoded(tc.content)+`"}}`))
			tf.expectSettled(state, config)
		})
	}
}

func TestCustomProfile_UpdateSendsOnlyChanges(t *testing.T) {
	for name, tc := range map[string]struct {
		changes attrs
		want    itemRequest
	}{
		"nothing":   {nil, getItem()},
		"name":      {attrs{"name": "New"}, patchItem(`{"name":"New"}`)},
		"is_active": {attrs{"is_active": false}, patchItem(`{"is_active":false}`)},
		"families": {attrs{"install_on_device_families": []string{"tv", "ipad", "iphone"}},
			patchItem(`{"install_on_device_families":["ipad","iphone","tv"]}`)},
		"same families": {attrs{"install_on_device_families": []string{"mac", "vision"}}, getItem()},
		"content":       {attrs{"mobileconfig": otherText}, patchItem(`{"configuration":{"mobileconfig":"` + encoded(otherText) + `"}}`)},
		"whitespace": {attrs{"mobileconfig": profileText + "\n"},
			patchItem(`{"configuration":{"mobileconfig":"` + encoded(profileText+"\n") + `"}}`)},
		"same content in base64": {asBase64(profileText), getItem()},
		"other content in base64": {asBase64(otherText),
			patchItem(`{"configuration":{"mobileconfig":"` + encoded(otherText) + `"}}`)},
	} {
		t.Run(name, func(t *testing.T) {
			api := profileServer(profileText)
			tf := customProfileType.terraform(t, api)
			state, _ := tf.apply(textProfileState, textProfile.with(tc.changes))
			api.expectRequests(t, tc.want)
			expectValue(t, state, tf.value(textProfileState.with(tc.changes)))
		})
	}
}

func TestCustomProfile_SameContentGivesNoWarning(t *testing.T) {
	tf := customProfileType.terraform(t, profileServer(profileText))
	inBase64 := asBase64(profileText)
	for _, change := range [][2]attrs{{nil, inBase64}, {inBase64, nil}} {
		_, diags := tf.apply(textProfileState.with(change[0]), textProfile.with(change[1]))
		expectNoDiagnostics(t, diags)
	}
}

// The content stays in the attribute of the state, so the plan shows a single change.
func TestCustomProfile_ContentDrift(t *testing.T) {
	const binary = "bplist00\xd1"
	for name, tc := range map[string]struct {
		inIru       string
		state, want attrs
	}{
		"text":             {otherText, nil, attrs{"mobileconfig": otherText}},
		"whitespace":       {profileText + " ", nil, attrs{"mobileconfig": profileText + " "}},
		"base64":           {otherText, asBase64(profileText), asBase64(otherText)},
		"text to binary":   {binary, nil, asBase64(binary)},
		"binary to binary": {binary, asBase64("\xff"), asBase64(binary)},
	} {
		t.Run(name, func(t *testing.T) {
			tf := customProfileType.terraform(t, profileServer(tc.inIru))
			state, config := textProfileState.with(tc.state), textProfile.with(tc.state)
			drifted := textProfileState.with(tc.want)
			expectValue(t, tf.read(state), tf.value(drifted))
			expectValue(t, tf.plan(drifted, config), tf.value(state))
		})
	}
	t.Run("other attributes", func(t *testing.T) {
		tf := customProfileType.terraform(t, &itemServer{item: profileJSON(profileText, `[]`, `,"is_active":false,"name":"New"`)})
		expectValue(t, tf.read(textProfileState), tf.value(textProfileState.with(
			attrs{"name": "New", "is_active": false, "install_on_device_families": []string{}})))
	})
}

func TestCustomProfile_Import(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		want    attrs
	}{
		"XML":                {profileText, nil},
		"XML with CRLF, BOM": {"\ufeff<a/>\r\n", attrs{"mobileconfig": "\ufeff<a/>\r\n"}},
		"binary":             {"bplist00\xd1\x01\x02", asBase64("bplist00\xd1\x01\x02")},
		"invalid UTF-8":      {"<plist>\xe9</plist>", asBase64("<plist>\xe9</plist>")},
		// Terraform would turn it into the composed character, which has other bytes.
		"decomposed Unicode": {"<plist>e\u0301</plist>", asBase64("<plist>e\u0301</plist>")},
	} {
		t.Run(name, func(t *testing.T) {
			tf := customProfileType.terraform(t, profileServer(tc.content))
			imported, diags := tf.importItem()
			expectNoDiagnostics(t, diags)
			state := textProfileState.with(tc.want)
			expectValue(t, imported, tf.value(state))
			tf.expectSettled(state, textProfile.with(tc.want))
		})
	}
}

func TestCustomProfile_UnexpectedContent(t *testing.T) {
	for name, configuration := range map[string]string{
		"missing": `{}`, "empty": `{"mobileconfig":""}`, "not base64": `{"mobileconfig":"<plist/>"}`,
	} {
		t.Run(name, func(t *testing.T) {
			tf := customProfileType.terraform(t, &itemServer{item: itemJSON("custom_profile", configuration, ``)})
			_, diags := tf.importItem()
			expectDiagnostic(t, diags, isError, unexpectedResponse)
			expectNoSecret(t, tf.value(nil), diags, "plist")
		})
	}
}

func TestCustomProfile_Validation(t *testing.T) {
	for name, tc := range map[string]struct {
		changes attrs
		want    string // text of the error, or "" for none
	}{
		"both":                 {attrs{"mobileconfig_base64": "YQ=="}, "mobileconfig_base64"},
		"neither":              {attrs{"mobileconfig": nil}, "mobileconfig_base64"},
		"both, one unknown":    {attrs{"mobileconfig_base64": unknown}, ""},
		"unknown":              {attrs{"mobileconfig": unknown}, ""},
		"unknown base64":       {attrs{"mobileconfig": nil, "mobileconfig_base64": unknown}, ""},
		"empty":                {attrs{"mobileconfig": ""}, "mobileconfig"},
		"empty base64":         {attrs{"mobileconfig": nil, "mobileconfig_base64": ""}, "base64"},
		"only a line end":      {attrs{"mobileconfig": nil, "mobileconfig_base64": "\n"}, "base64"},
		"invalid base64":       {attrs{"mobileconfig": nil, "mobileconfig_base64": "<plist/>"}, "filebase64"},
		"every family":         {attrs{"install_on_device_families": []string{"mac", "iphone", "ipad", "tv", "vision"}}, ""},
		"unknown families":     {attrs{"install_on_device_families": unknown}, ""},
		"no families":          {attrs{"install_on_device_families": nil}, "install_on_device_families"},
		"empty families":       {attrs{"install_on_device_families": []string{}}, "install_on_device_families"},
		"other family":         {attrs{"install_on_device_families": []string{"mac", "watch"}}, "watch"},
		"family in upper case": {attrs{"install_on_device_families": []string{"Mac"}}, "Mac"},
	} {
		t.Run(name, func(t *testing.T) {
			diags := customProfileType.terraform(t, &itemServer{}).validate(textProfile.with(tc.changes))
			if tc.want == "" {
				expectNoDiagnostics(t, diags)
				return
			}
			expectDiagnostic(t, diags, isError, tc.want)
			expectNoSecret(t, noItem, diags, "<plist")
		})
	}
}
