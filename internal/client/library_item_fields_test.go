package client

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestStripReadOnly(t *testing.T) {
	const in = `{"z":"<","password_set":true,"a":{"x_set":false},"l":[{"y_set":true,"n":1.10}],` +
		`"data_set":"kept","channels":[1]}`
	const common = `"data_set":"kept","l":[{"n":1.10}],"z":"\u003c"}`
	cases := map[string]string{
		"custom_settings": `{"a":{},` + common,
		"passport":        `{"a":{},"channels":[1],` + common,
	}
	for itemType, want := range cases {
		got, err := StripReadOnly(itemType, json.RawMessage(in))
		if err != nil || string(got) != want {
			t.Errorf("%s: StripReadOnly = %s, %v, want %s", itemType, got, err, want)
		}
	}
	nested, err := StripReadOnly("custom_settings", json.RawMessage(`{"a":{"channels":1}}`))
	if err != nil || string(nested) != `{"a":{"channels":1}}` {
		t.Errorf("only configuration.channels is read-only: %s, %v", nested, err)
	}
	if _, err := StripReadOnly("passport", json.RawMessage(`{`)); err == nil {
		t.Error("invalid JSON: want an error")
	}
}

func TestStripReadOnly_Secrets(t *testing.T) {
	cases := []struct{ name, itemType, in, want string }{
		{"airplay", "airplay_security", `{"security":{"password":"s","type":"t"}}`, `{"security":{"type":"t"}}`},
		{"802.1X password", "ethernet", `{"authentication":{"credentials":{"password":"s","username":"u"}}}`,
			`{"authentication":{"credentials":{"username":"u"}}}`},
		{"identity password", "ethernet", `{"identity_certificate":{"password":"s"}}`, `{"identity_certificate":{}}`},
		{"identity challenge", "ethernet", `{"identity_certificate":{"challenge":"s"}}`, `{"identity_certificate":{}}`},
		{"identity data", "ethernet", `{"identity_certificate":{"certificate_data":"s"}}`, `{"identity_certificate":{}}`},
		{"proxy", "ethernet", `{"proxy":{"password":null,"port":8}}`, `{"proxy":{"port":8}}`},
		{"public certificate", "ethernet", `{"trust":{"trusted_certificates":[{"certificate_data":"c"}]}}`,
			`{"trust":{"trusted_certificates":[{"certificate_data":"c"}]}}`},
		{"laps", "laps", `{"users":[{"initial_password":"s","n":"a"},{"initial_password":null}]}`,
			`{"users":[{"n":"a"},{}]}`},
		{"liftoff", "liftoff", `{"exit_password":"s"}`, `{}`},
		{"login window", "login_window", `{"auto_login":{"password":"s"}}`, `{"auto_login":{}}`},
		{"passport", "passport", `{"authentication":{"client_secret":"s"}}`, `{"authentication":{}}`},
		{"recovery value", "recovery_password", `{"password":{"value":"s"}}`, `{"password":{}}`},
		{"legacy passwords", "recovery_password", `{"legacy_passwords":["s","t"]}`, `{}`},
		{"scep", "scep", `{"shared":{"challenge":"s"}}`, `{"shared":{}}`},
		{"sso", "sso_extension", `{"platform_sso":{"registration_token":"s"}}`, `{"platform_sso":{}}`},
		{"same names, other type", "filevault", `{"legacy_passwords":["s"],"proxy":{"password":"s"}}`,
			`{"legacy_passwords":["s"],"proxy":{"password":"s"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := StripReadOnly(tc.itemType, json.RawMessage(tc.in))
			if err != nil || string(got) != tc.want {
				t.Errorf("StripReadOnly = %s, %v, want %s", got, err, tc.want)
			}
		})
	}
}

func TestSecretPaths(t *testing.T) {
	cases := []struct {
		itemType, configuration string
		want                    []string
	}{
		{"airplay_security", `{"security":{"password":"s"}}`, []string{"security/password"}},
		{"laps", `{"users":[{"name":"a"},{"initial_password":"s"}]}`, []string{"users/1/initial_password"}},
		{"liftoff", `{"exit_password":"s"}`, []string{"exit_password"}},
		{"login_window", `{"auto_login":{"password":"s"}}`, []string{"auto_login/password"}},
		{"passport", `{"authentication":{"client_secret":"s"}}`, []string{"authentication/client_secret"}},
		{"recovery_password", `{"password":{"value":"s"}}`, []string{"password/value"}},
		{"scep", `{"shared":{"challenge":"s"}}`, []string{"shared/challenge"}},
		{"ethernet", `{"authentication":{"credentials":{"password":"s"}}}`,
			[]string{"authentication/credentials/password"}},
		{"ethernet", `{"identity_certificate":{"password":"s"}}`, []string{"identity_certificate/password"}},
		{"ethernet", `{"identity_certificate":{"challenge":"s"}}`, []string{"identity_certificate/challenge"}},
		{"ethernet", `{"identity_certificate":{"certificate_data":"s"}}`,
			[]string{"identity_certificate/certificate_data"}},
		{"ethernet", `{"proxy":{"password":"s"}}`, []string{"proxy/password"}},
		{"ethernet", `{"proxy":{"password":"s"},"identity_certificate":{"challenge":"s","password":""},` +
			`"authentication":{"credentials":{"password":"s"}}}`,
			[]string{"authentication/credentials/password", "identity_certificate/password",
				"identity_certificate/challenge", "proxy/password"}},
		{"ethernet", `{"trust":{"trusted_certificates":[{"certificate_data":"c"}]}}`, nil},
		{"recovery_password", `{"legacy_passwords":["s","t"]}`, []string{"legacy_passwords"}},
		{"recovery_password", `{"legacy_passwords":["s"],"password":{"value":"s"}}`,
			[]string{"password/value", "legacy_passwords"}},
		{"recovery_password", `{"legacy_passwords":null,"password":{"value":null}}`, nil},
		{"scep", `{"shared":{"challenge":null}}`, nil},
		{"laps", `{"users":[{"initial_password":null},{"initial_password":"s"}]}`,
			[]string{"users/1/initial_password"}},
		{"sso_extension", `{"platform_sso":{"registration_token":"s"}}`, []string{"platform_sso/registration_token"}},
		{"airplay_security", `{"security":{"type":"none"}}`, nil},
		{"filevault", `{"security":{"password":"s"},"exit_password":"s"}`, nil},
		{"laps", `{"users":{"initial_password":"s"}}`, nil},
	}
	for _, tc := range cases {
		got, err := SecretPaths(tc.itemType, json.RawMessage(tc.configuration))
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s %s: SecretPaths = %q, %v, want %q", tc.itemType, tc.configuration, got, err, tc.want)
		}
	}
	if _, err := SecretPaths("liftoff", json.RawMessage(`{`)); err == nil {
		t.Error("invalid JSON: want an error")
	}
}
