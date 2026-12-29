# Terraform Provider for Iru (Kandji)

> **Community provider, not an official Iru release.** It is built and
> maintained independently, and is not affiliated with, endorsed by or supported
> by Iru (formerly Kandji).

A Terraform provider for [Iru](https://www.iru.com) (formerly Kandji) endpoint
management: blueprints and their assignments, custom scripts, custom profiles,
custom and in-house apps, other library items such as Auto Apps and FileVault,
tags, device assignments and Automated Device Enrollment (ADE), as code, plus
lookups of devices and users.

Published to the Terraform Registry as
[`instrumental-elio/iru`](https://registry.terraform.io/providers/instrumental-elio/iru),
with full documentation there. This is a fork of
[`dmcphearson/terraform-provider-iru`](https://github.com/dmcphearson/terraform-provider-iru)
that works with Iru API v2; see
[how to move from `dmcphearson/iru`](./docs/guides/import-existing-tenant.md#move-the-state).

- **Existing tenants can be adopted.** Resources import by ID or identity, and
  `terraform query` can list a tenant and generate the config and import blocks.
- **Files upload from a local path.** `iru_upload` sends an installer, icon or
  image to Iru, and again only when its SHA256 changes. `iru_in_house_app` does
  the same with an `.ipa`.
- **Known API rules fail at plan, not halfway through apply.** Settings the Iru
  API is known to reject are caught during `terraform plan` with a clear
  message.

## Requirements

- Terraform 1.0 or later. Secrets of `iru_library_item` and the server token of
  `iru_ade_integration` need Terraform 1.11 or later, and import by resource
  identity needs 1.12 or later.
- An Iru API token with permissions for the endpoints you manage.

OpenTofu is not verified yet.

## Usage

```hcl
terraform {
  required_providers {
    iru = {
      source  = "instrumental-elio/iru"
      version = "~> 1.0" # the first release with the resources shown here
    }
  }
}

provider "iru" {
  # Read from the environment by default:
  #   export IRU_API_URL="https://acme.api.kandji.io"
  #   export IRU_API_TOKEN="..."   # keep tokens out of config
}

resource "iru_custom_script" "hello" {
  name                = "Hello"
  execution_frequency = "once"
  audit_script        = file("${path.module}/hello.sh")
}
```

An installer is uploaded by `iru_upload`, which the app then names:

```hcl
resource "iru_upload" "tool" {
  file_type = "custom_app_installer"
  source    = "${path.module}/example-tool.pkg"
}

resource "iru_custom_app" "tool" {
  name                = "Example Tool"
  installer           = { mode = "package", file_id = iru_upload.tool.id }
  install_enforcement = { mode = "install_once" }
}
```

## Before you use it

- **State holds contents.** Terraform stores the text of scripts and the content
  of profiles in its state as plain text. A profile or script with a password
  puts that password there, so protect the state and the plan files.
- **Installers must be present at every plan.** `iru_upload` hashes the file at
  `source` each time, so the file must be readable wherever Terraform plans, in
  CI too.
- **One upload per item.** Give each item its own `iru_upload`, even for the same
  file. Whether items can share one is not confirmed.
- **Uploaded files may stay in Iru.** The API cannot delete an upload, so
  destroying an `iru_upload` does not remove a sensitive file from Iru.
- **Destroying `iru_ade_integration` disconnects Apple Business Manager.** Set
  `prevent_destroy`, and know
  [its limit](./docs/guides/import-existing-tenant.md#guard-against-a-deletion).
- **One owner per app.** Another tool that changes the same app, such as Iru's
  public [`irupkg`](https://github.com/kandji-inc/irupkg), conflicts with
  Terraform: the next plan shows its change as a difference, and the next apply
  tries to undo it.

## Upgrading from 0.3.2 or earlier

`iru_custom_script`, `iru_custom_profile` and `iru_custom_app` moved to Iru API
v2, with other attribute names. A state written by an earlier version cannot be
read: remove these resources from it and import them again. The import guide has
the
[old and new names and the steps](./docs/guides/import-existing-tenant.md#moving-from-api-v1-names).

### Which API each resource uses

API v2 is a **Preview**, so Iru may change it.

- **API v2:** `iru_ade_device`, `iru_ade_integration`,
  `iru_blueprint_assignment_map`, `iru_custom_app`, `iru_custom_profile`,
  `iru_custom_script`, `iru_library_item`, `iru_self_service_branding`,
  `iru_self_service_category`, `iru_self_service_category_order`, `iru_tag` and
  `iru_upload`, and the data sources `iru_ade_devices`, `iru_custom_profiles`,
  `iru_custom_scripts`, `iru_library_items`, `iru_self_service_categories` and
  `iru_tags`.
- **API v1:** `iru_blueprint`, `iru_blueprint_assignment`,
  `iru_blueprint_routing`, `iru_device`, `iru_device_note` and
  `iru_in_house_app`, and the other data sources. V2 has no equivalent, or lacks
  attributes that they manage.

## Authentication

The provider talks to one Iru tenant with a bearer API token. Set `IRU_API_URL`
and `IRU_API_TOKEN` in the environment (preferred), or the `api_url` and
`api_token` provider arguments.

Keep the token out of plaintext: never put `api_token` in a `.tf` file, and load
the environment variable from a secret store. With [direnv](https://direnv.net),
a `.envrc` in your Terraform repo loads it when you `cd` in and unloads it when
you leave.

From 1Password (needs the `op` CLI):

```shell
export IRU_API_URL="https://<your-tenant-api-url>"
export IRU_API_TOKEN="$(op read 'op://<vault>/<item>/credential')"
```

From the macOS Keychain, after storing it once with
`security add-generic-password -a "$USER" -s iru-api-token -w`:

```shell
export IRU_API_TOKEN="$(security find-generic-password -a "$USER" -s iru-api-token -w)"
```

Run `direnv allow` once. In CI, set `IRU_API_TOKEN` from the CI system's secret
store.

Iru API tokens are scoped per endpoint, and a missing permission shows up as a
403. The registry lists the
[permissions that each resource and data source needs][permissions].

[permissions]: https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs#api-token-permissions

## Resources and data sources

| Name | Kind | Manages |
|------|------|---------|
| [`iru_blueprint`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/blueprint) | resource | Blueprints (new ones are `map`; existing classic blueprints can be imported) |
| [`iru_blueprint_assignment`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/blueprint_assignment) | resource | Assign a library item to a blueprint |
| [`iru_blueprint_assignment_map`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/blueprint_assignment_map) | resource | The complete assignment map of a blueprint, with its conditional rules (Iru API v2, Preview; destroy leaves the assignments as is) |
| [`iru_custom_app`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/custom_app) | resource | Custom apps, with their Self Service page, Liftoff and icon; `iru_upload` uploads the installer (Iru API v2, Preview) |
| [`iru_in_house_app`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/in_house_app) | resource | In-house `.ipa` apps for iPhone, iPad and Apple TV; uploads from `source` |
| [`iru_custom_profile`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/custom_profile) | resource | Custom configuration profiles from a `.mobileconfig` (Iru API v2, Preview) |
| [`iru_custom_script`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/custom_script) | resource | Custom scripts, with optional remediation, their Self Service page, Liftoff and icon (Iru API v2, Preview) |
| [`iru_blueprint_routing`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/blueprint_routing) | resource | The tenant's Blueprint Routing enrollment code (import only; destroy leaves the setting as is) |
| [`iru_device`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/device) | resource | Asset tag, user, blueprint and tags of an enrolled device (import only; destroy never touches the device) |
| [`iru_device_note`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/device_note) | resource | A note on a device; changes only the note, never the device |
| [`iru_tag`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/tag) | resource | Tags (Iru API v2, Preview) |
| [`iru_upload`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/upload) | resource | Uploads an installer, icon or image for other resources to use (Iru API v2, Preview) |
| [`iru_library_item`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/library_item) | resource | Any other library item, such as an Auto App, FileVault or Passport, with its secrets kept out of state (Iru API v2, Preview; destroy deletes the item) |
| [`iru_self_service_category`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/self_service_category) | resource | Custom Self Service categories; the API cannot set their icon (Iru API v2, Preview) |
| [`iru_self_service_category_order`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/self_service_category_order) | resource | The display order of the custom Self Service categories (Iru API v2, Preview; import only, destroy leaves the order as is) |
| [`iru_self_service_branding`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/self_service_branding) | resource | The header texts and logos of Self Service (Iru API v2, Preview; import only, destroy leaves the branding as is) |
| [`iru_ade_integration`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/ade_integration) | resource | The connection to an MDM server of Apple Business Manager for ADE, with its server token kept out of state (Iru API v2, Preview; destroy disconnects it) |
| [`iru_ade_device`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/resources/ade_device) | resource | Blueprint, user, asset tag and tags of a device that has not enrolled yet (Iru API v2, Preview; import only, destroy never touches the device) |
| [`iru_ade_devices`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/ade_devices) | data source | List the devices from Apple Business Manager, filtered by integration, serial number or enrollment (Iru API v2, Preview) |
| [`iru_blueprints`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/blueprints) | data source | List blueprints, optionally by name |
| [`iru_blueprint_library_items`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/blueprint_library_items) | data source | Library items assigned to a blueprint, including ones assigned outside Terraform |
| [`iru_library_items`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/library_items) | data source | Look up library items of any type (Iru API v2, Preview) |
| [`iru_blueprint_routing_activity`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/blueprint_routing_activity) | data source | Recent Blueprint Routing activity: enrollments, routing decisions, config changes |
| [`iru_custom_profiles`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/custom_profiles) | data source | List custom profiles, optionally by name |
| [`iru_custom_scripts`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/custom_scripts) | data source | List custom scripts, optionally by name |
| [`iru_tags`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/tags) | data source | List tags, optionally by name |
| [`iru_devices`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/devices) | data source | List devices, filtered by blueprint, platform, serial, name, user or asset tag |
| [`iru_device`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/device) | data source | One device by ID or exact serial number |
| [`iru_device_details`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/device_details) | data source | A device's full detail record, as JSON |
| [`iru_users`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/users) | data source | List directory users |
| [`iru_user`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/user) | data source | One user by ID or email |
| [`iru_self_service_categories`](https://registry.terraform.io/providers/instrumental-elio/iru/latest/docs/data-sources/self_service_categories) | data source | Look up Self Service category IDs |

## Importing existing objects

Every resource imports by its Iru ID, except assignments (below) and
`iru_upload`, which has no import. With Terraform 1.12 or later you can also use
resource identity:

```hcl
import {
  to       = iru_tag.engineering
  identity = { id = "00000000-0000-0000-0000-000000000000" }
}
```

Blueprint assignments import as `blueprint_id:library_item_id`, plus
`:assignment_node_id` on map blueprints that use conditional logic. Assignment
maps import by the blueprint ID.

Three resources manage a setting that a tenant has only once. They can only be
imported, by a fixed ID: `iru_blueprint_routing` by `blueprint_routing`,
`iru_self_service_category_order` by `self_service_category_order` and
`iru_self_service_branding` by `self_service_branding`.

Devices are only imported too: `iru_ade_device` takes one that has not enrolled,
by its ADE device ID, and `iru_device` one that has, by its device ID. An
`iru_ade_integration` is imported without its token. See
[Adopt Automated Device Enrollment](./docs/guides/import-existing-tenant.md#adopt-automated-device-enrollment).

To adopt a whole tenant at once, every resource except `iru_upload` has a list
resource for `terraform query` (Terraform 1.14 or later), which writes the
import blocks and config for you. See the
[import an existing tenant guide](./docs/guides/import-existing-tenant.md).

## Known API limits

The Iru API enforces these. The provider checks the first three at plan time.

- New blueprints must be `type = "map"`. Classic blueprints can be imported and
  managed but not created.
- Scripts and custom apps that are `self_service_only` must set `self_service`.
- A custom app needs `installer.unzip_location` with the mode `zip`, and
  `install_enforcement.audit_script` with the mode `audit_and_enforce`. Iru
  refuses both with the other modes.
- `iru_upload` takes files up to 5 GB, and no Linux packages.
- `iru_library_item`: a wrong field in `configuration` is refused only at apply,
  because the API has no dry run for library items. Items whose configuration
  the API does not return cannot be managed with it.
- The API cannot set the icon of a Self Service category. A category that is
  deleted and created again gets the default icon.
- Iru refuses to delete a Self Service category while library items use it. Moving
  the items and removing the category
  [takes two applies](./docs/guides/import-existing-tenant.md#remove-a-category).
- Iru refuses changes to an `iru_ade_device` once the device has enrolled. Plans
  then show a warning until you move it to `iru_device`.
- Only active library items can be assigned to a blueprint.
- Blueprint Routing endpoints return 404 where routing was never set up. Set it
  up in the Iru console before you import `iru_blueprint_routing`. What they
  answer while routing is disabled is not confirmed.

## Status

Actively maintained. Coverage grows each release; open an issue to request a
resource or report a bug.

## Installing on managed Macs

To deploy the provider through Iru itself, as a filesystem mirror with no
registry access, see the
[filesystem mirror guide](./docs/guides/filesystem-mirror.md).

## Development

```bash
make build      # compile
make test       # unit tests (mocked, no token needed)
make install    # install to $GOPATH/bin for dev_overrides
make generate   # regenerate docs/ from schemas, examples and templates/
```

To run against a local build, add a `dev_overrides` block to `~/.terraformrc`
pointing `instrumental-elio/iru` at your `$GOPATH/bin`, then run Terraform normally
(skip `terraform init`).

## Contributing

Pull requests aren't accepted for now, because I don't have the time to review
them properly. I'm open to working with people on it, though: if you'd like to
collaborate, open an issue describing what you have in mind before writing any
code.

## License

[MPL-2.0](./LICENSE).

## Acknowledgements

Built independently against the public Iru/Kandji REST API and the HashiCorp
Terraform Plugin Framework. Iru and Kandji are trademarks of their respective
owners; this provider is not affiliated with or endorsed by Iru (formerly
Kandji).
