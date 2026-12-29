package provider

import "testing"

func withInstaller(mode, unzipLocation any) attrs {
	return attrs{"installer": attrs{"mode": mode, "file_id": "f1", "unzip_location": unzipLocation}}
}

func withEnforcement(mode, auditScript any) attrs {
	return attrs{"install_enforcement": attrs{"mode": mode, "audit_script": auditScript}}
}

// appChecks are changes to fullApp, which is offered in Self Service.
var appChecks = map[string]configCheck{
	"zip without unzip_location":      {withInstaller("zip", nil), "unzip_location"},
	"zip, unknown unzip_location":     {withInstaller("zip", unknown), ""},
	"package":                         {withInstaller("package", nil), ""},
	"package with unzip_location":     {withInstaller("package", "/opt"), "unzip_location"},
	"disk_image with unzip_location":  {withInstaller("disk_image", "/opt"), "unzip_location"},
	"package, unknown unzip_location": {withInstaller("package", unknown), ""},
	"unknown installer mode":          {withInstaller(unknown, "/opt"), ""},
	"other installer mode":            {withInstaller("image", nil), "mode"},
	"unzip_location, longest":         {withInstaller("zip", long(1024)), ""},
	"unzip_location, too long":        {withInstaller("zip", long(1025)), "unzip_location"},
	"unknown installer":               {attrs{"installer": unknown}, ""},
	"no installer":                    {attrs{"installer": nil}, "installer"},
	"no file_id":                      {attrs{"installer": attrs{"mode": "package"}}, "file_id"},
	"empty file_id":                   {attrs{"installer": attrs{"mode": "package", "file_id": ""}}, "file_id"},
	"audit without audit_script":      {withEnforcement("audit_and_enforce", nil), "audit_script"},
	"audit, empty audit_script":       {withEnforcement("audit_and_enforce", ""), "audit_script"},
	"audit, unknown audit_script":     {withEnforcement("audit_and_enforce", unknown), ""},
	"install_once with audit_script":  {withEnforcement("install_once", "exit 0"), "audit_script"},
	"self_service_only, audit_script": {withEnforcement("self_service_only", "exit 0"), "audit_script"},
	"install_once, unknown script":    {withEnforcement("install_once", unknown), ""},
	"unknown enforcement mode":        {withEnforcement(unknown, "exit 0"), ""},
	"other enforcement mode":          {withEnforcement("no_enforcement", nil), "mode"},
	"unknown install_enforcement":     {attrs{"install_enforcement": unknown, "self_service": nil}, ""},
	"no install_enforcement":          {attrs{"install_enforcement": nil}, "install_enforcement"},
	"self_service_only, offered":      {withEnforcement("self_service_only", nil), ""},
	"self_service_only, not offered":  {withEnforcement("self_service_only", nil).with(attrs{"self_service": nil}), "self_service_only"},
	"self_service_only, unknown":      {withEnforcement("self_service_only", nil).with(attrs{"self_service": unknown}), ""},
	"install_once, not offered":       {withEnforcement("install_once", nil).with(attrs{"self_service": nil}), ""},
	"empty preinstall_script":         {attrs{"preinstall_script": ""}, "preinstall_script"},
	"empty postinstall_script":        {attrs{"postinstall_script": ""}, "postinstall_script"},
	"friendly_name, hidden":           {withLiftoff("during_liftoff_hidden", "Tools"), "friendly_name"},
}

func TestCustomApp_Validation(t *testing.T) {
	for name, tc := range appChecks {
		t.Run(name, func(t *testing.T) {
			tc.expect(t, customAppType.terraform(t, &itemServer{}).validate(fullApp.with(tc.changes)))
		})
	}
}
