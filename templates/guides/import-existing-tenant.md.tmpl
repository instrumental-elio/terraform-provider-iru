---
page_title: "Import an existing tenant"
subcategory: ""
description: |-
  Bring existing Iru objects under Terraform in bulk with terraform query.
---

# Import an existing tenant

Every resource in this provider except `iru_upload` has a list resource of the
same name. With
Terraform 1.14 or later, `terraform query` uses them to find existing objects
and write import blocks and resource config for them, so a tenant that was set
up by hand can be adopted without writing an import block per object.

## 1. Write a query file

Create `tenant.tfquery.hcl` next to your configuration, which must be valid:
`terraform query` checks the whole directory. Include the types you want to
adopt; `include_resource = true` is needed to generate config. Set `limit` above
the number of objects you have: without it, Terraform stops at 100 per list.

```terraform
list "iru_blueprint" "all" {
  provider         = iru
  include_resource = true
  limit            = 1000
}

list "iru_custom_script" "all" {
  provider         = iru
  include_resource = true
  limit            = 1000
}

list "iru_blueprint_assignment" "all" {
  provider         = iru
  include_resource = true
  limit            = 1000
}
```

For a map blueprint with conditional rules, list `iru_blueprint_assignment_map`
instead of `iru_blueprint_assignment`: it brings in the rules as well. Never
manage one blueprint with both.

List `iru_library_item` for the library items without a resource of their own,
such as Auto Apps and FileVault.

Each list resource takes an optional filter: `name` for most types, `type` for
`iru_library_item`, `blueprint_id` for `iru_blueprint_assignment` and
`iru_device`, `device_id` for `iru_device_note`, and `serial_number` for
`iru_ade_device`. `iru_blueprint_routing`,
`iru_self_service_category_order` and `iru_self_service_branding` need none.
Every tenant has one category order and one branding. A tenant has a routing
setting only if Blueprint Routing was set up in the Iru console; where it was
never set up, the list is empty.

## 2. Generate config

```shell
terraform init
terraform query -generate-config-out=generated.tf
```

Read the warnings before you go on:

- "Not every ... was listed": the list stopped at its `limit`. Raise it, delete
  `generated.tf` and run the query again.
- "Left out ...": the object could not be read, for example because it was
  deleted in the meantime. The others are still listed.

## 3. Review the generated config

Generated config is a starting point. Before planning:

- **`iru_in_house_app`:** set `source` to the path of the `.ipa`; it can't be
  read back from Iru. If the file matches what Iru holds, nothing is uploaded.
- **`iru_custom_app`:** `installer.file_id` is the literal ID of the file that
  Iru holds. Keep it until you have a new installer, then see
  [Upload an installer and an icon](#upload-an-installer-and-an-icon).
- **`iru_custom_profile`:** the profile is inline, in `mobileconfig`, or in
  `mobileconfig_base64` when Terraform cannot keep the file unchanged as text.
  Consider moving it to a `.mobileconfig` file and using `file()` or
  `filebase64()`.
- **`iru_custom_script` and `iru_custom_app`:** scripts are inline. If you move
  one to a file, whitespace at its start or end counts, so a final newline that
  Iru does not have is a difference.
- **Contents in state:** the text of scripts and the content of profiles are in
  the generated file and in the Terraform state as plain text. A profile with a
  password puts that password there, so protect both.
- **Missing values in old items:** Iru can return null for values that it now
  requires: `execution_frequency`, `self_service.category_id`,
  `installer.unzip_location` and `install_enforcement.audit_script`. Add them to
  the generated config.
- **`iru_blueprint_assignment`:** node IDs on map blueprints can't be read back,
  so generated assignments have no `assignment_node_id`. Moving an item between
  nodes in the Iru UI doesn't cause drift.
- **`iru_blueprint_assignment_map`:** the rules are in `conditional_blocks`,
  with the IDs of blocks and branches. Blueprints without a map, such as classic
  ones, are left out. If you also listed `iru_blueprint_assignment`, delete the
  generated assignments of every blueprint whose map you keep.
- **`iru_library_item`:**
  - Destroying it deletes the item from Iru:
    [guard against that](#guard-against-a-deletion).
  - The config holds everything Iru returns, except the secrets that the
    provider knows. Look for secrets in free-form configuration, such as a
    `custom_settings` payload: they are in the generated file and enter state.
  - Known secrets are not in the config, which does not show that they are
    missing. Add them to `configuration_wo` before you change `configuration`,
    because Iru may otherwise clear them. The plan warns about this. For an
    item that has no secret, set `configuration_wo = jsonencode({})` and
    `configuration_wo_version = 1` to silence the warning.
  - Items whose configuration the Iru API does not return are left out. The
    `iru_library_items` data source finds them.
  - Iru returns null in some fields where it refuses null in a change. If an
    apply is refused for one of these, remove it from the configuration. Where
    Iru requires the field, as marked, set a value instead or remove the object
    around it:
    - `auto_app` and `custom_printer`: `self_service.category_id`
    - `custom_printer`: `driver.path` and `driver.file_id` (required), and
      `software_package.file_id`
    - `liftoff`: `complete_screen.links[].icon_id` (required)
    - `windows_bitlocker`: `system_drives.recovery_screen.message` and `.url`
      (required)
    - `windows_managed_os`: `days` and `grace_period_days` in
      `feature_updates.deadline` and `quality_updates.deadline`
    - `windows_update`: `wsus.url` (to stop using WSUS, set `wsus` to null)
- **`iru_device`:** devices can only be imported, never created, and destroying
  one only removes it from state. Remove `tags`, `user_id` or `asset_tag` from
  the generated config if you don't want Terraform to manage them.
- **`iru_ade_integration` and `iru_ade_device`:** see
  [Adopt Automated Device Enrollment](#adopt-automated-device-enrollment).
- **`iru_self_service_category_order` and `iru_self_service_branding`:** see
  [Adopt Self Service](#adopt-self-service).
- Replace the IDs in references with resource references, for example
  `blueprint_id = iru_blueprint.core.id`, so Terraform orders changes correctly.

## 4. Plan and apply

```shell
terraform plan
```

The plan should show imports and few or no changes. Apply it, then remove the
import blocks.

### Guard against a deletion

Destroying a library item or a Self Service category deletes it from Iru, and
creating it again does not bring everything back, such as the icon of a category.
Destroying an ADE integration disconnects it from Apple Business Manager. So add
`prevent_destroy` to the resource:

```terraform
lifecycle {
  prevent_destroy = true
}
```

**It works only while the block stays in the configuration.** When you remove or
rename the block, `prevent_destroy` goes with it, and Terraform plans to destroy
the object. So:

- To rename a resource, or to move it into a module, add a `moved` block.

- To stop managing an object without deleting it, replace its block with a
  `removed` block (Terraform 1.7 or later):

  ```terraform
  removed {
    from = iru_self_service_category.developer_tools

    lifecycle {
      destroy = false
    }
  }
  ```

  If `iru_self_service_category_order` lists the category, put its literal ID
  there instead of the reference.

- After every rename or removal, check that the plan destroys no library item, no
  category and no ADE integration that you want to keep.

## Adopt Self Service

Three resources manage Self Service: `iru_self_service_category` for each custom
category, `iru_self_service_category_order` for their order, and
`iru_self_service_branding` for the texts and logos. The order and the branding
always exist, so they can only be imported.

1. Put the three lists in the query file, then
   [generate the config](#2-generate-config):

   ```terraform
   list "iru_self_service_category" "all" {
     provider         = iru
     include_resource = true
     limit            = 1000
   }

   list "iru_self_service_category_order" "this" {
     provider         = iru
     include_resource = true
   }

   list "iru_self_service_branding" "this" {
     provider         = iru
     include_resource = true
   }
   ```

   Without `terraform query`, write the resources and these import blocks. The
   `iru_self_service_categories` data source finds the IDs of the categories.

   ```terraform
   import {
     to = iru_self_service_category.developer_tools
     id = "00000000-0000-0000-0000-000000000000"
   }

   import {
     to = iru_self_service_category_order.this
     id = "self_service_category_order"
   }

   import {
     to = iru_self_service_branding.this
     id = "self_service_branding"
   }
   ```

2. First check the categories. The built-in sections cannot be managed, so they
   are not listed.

3. Then replace the literal IDs in `category_ids` of the order with references,
   such as `iru_self_service_category.developer_tools.id`, and keep their order.
   Terraform then creates a new category before it puts it in the order.

4. Last, check the branding. An attribute that is null or left out is cleared in
   Iru, so keep every text and logo that you want. Iru can hold a longer text
   than it accepts now: shorten a `text` of more than 30 characters and a
   `subtext` of more than 64, which the plan then shows as a change.

5. Run `terraform plan`. Apart from texts that you shortened, it must show only
   imports: nothing to add, to change or to destroy. **If it wants to create a
   category, stop: its import block is missing**, and applying would create a
   second one. Apply it, and the next plan must be empty.

Know these before you change something:

- **A deleted category loses its icon.** The API cannot set icons, so a category
  that is deleted and created again gets the default one. Change its name and
  description in place instead, and
  [guard against a deletion](#guard-against-a-deletion).
- A category that library items use
  [takes two applies to remove](#remove-a-category).
- To add a category, add its ID to `category_ids` too. An apply puts a category
  that is not listed after the others, and the next plan shows it as a
  difference. The same goes for one that somebody creates in the Iru console.
- With literal IDs in `category_ids`, or with a new category that is not in it,
  Terraform may create or delete a category while the order changes. Iru may then
  refuse the order; a second apply settles it.
- Destroying the order or the branding only removes it from the state.
- **Not confirmed on a real tenant:** creating, renaming and deleting categories,
  the refusal to delete one in use, changing the order and the branding, and what
  Iru does with the file of a logo that was replaced. Reading and importing all
  three resources was confirmed. The API is a Preview, and the provider follows
  its published description.

### Remove a category

Iru refuses to delete a category while library items use it (error 409). Moving
the items and removing the category in the same apply fails every time: Terraform
deletes the category first, Iru refuses, and Terraform then skips the changes to
the items. It takes two applies:

1. Give the items another category, keep the block of the old one, and apply.
2. Remove that block and its ID in `category_ids`, and apply again.

### Upload the logos

The two logos have different file types, so each one needs its own `iru_upload`,
even if both use the same file:

```terraform
resource "iru_upload" "logo" {
  file_type = "self_service_branding_logo"
  source    = "${path.module}/logo.png"
}

resource "iru_upload" "dark_logo" {
  file_type = "self_service_branding_dark_logo"
  source    = "${path.module}/logo-dark.png"
}

resource "iru_self_service_branding" "this" {
  text         = "Example Corp"
  subtext      = "Apps and tools for work"
  logo_id      = iru_upload.logo.id
  dark_logo_id = iru_upload.dark_logo.id
}
```

- A logo must be a PNG of at most 4 MB, and Iru recommends a square one. The
  provider does not check the file.
- `dark_logo_id` needs `logo_id`. Without a dark logo, dark mode shows the logo.
- An imported branding has the literal IDs of its logos. Keep them until you have
  new files.
- When a file changes, it is uploaded again and the branding is updated in place.

## Adopt Automated Device Enrollment

Automated Device Enrollment (ADE) has two resources: `iru_ade_integration` for
the connection to an MDM server in Apple Business Manager, and `iru_ade_device`
for a device that has not enrolled yet.

**Confirmed on a real tenant:** reading integrations and devices, and planning
their import, which shows no change. **Everything else about ADE is not
confirmed:** creating, changing, renewing and deleting an integration, and
changing a device. The API is a Preview, and the provider follows its published
description. Try a change on a single device or a test integration first.

### Import the integration

An import needs no token, and does not renew or change the one that Iru holds.

1. List the integrations, then [generate the config](#2-generate-config):

   ```terraform
   list "iru_ade_integration" "all" {
     provider         = iru
     include_resource = true
   }
   ```

2. Leave `server_token_wo` and `server_token_wo_version` out. If Iru has no
   support email or phone number, add one: both are required, and the plan shows
   it as a change.

3. Add `prevent_destroy`, because destroying the resource disconnects the
   integration. **It does not help when the block is removed or renamed:** see
   [Guard against a deletion](#guard-against-a-deletion).

   ```terraform
   resource "iru_ade_integration" "business_manager" {
     device_assignment = {
       mode         = "blueprint"
       blueprint_id = iru_blueprint.core.id
     }
     support_email = "it@example.com"
     support_phone = "555-0100"

     lifecycle {
       prevent_destroy = true
     }
   }
   ```

4. Run `terraform plan`. It must show only the import. **If it wants to create an
   integration, stop: its import block is missing.**

**A change of `device_assignment` also moves devices:** those of this integration
that have not enrolled and are still on the old blueprint. The plan does not list
them. Enrolled devices, and devices on another blueprint, stay where they are. A
device that you also manage with `iru_ade_device` may be moved too, and its next
plan then shows that as a difference.

### Renew the server token

The server token expires. `server_token_expires_at` says when, and this check
warns in every plan of the last 30 days:

```terraform
check "ade_token" {
  assert {
    condition = timecmp(
      iru_ade_integration.business_manager.server_token_expires_at,
      timeadd(plantimestamp(), "720h")
    ) > 0
    error_message = "Renew the ADE server token within 30 days."
  }
}
```

To renew it:

1. In Apple Business Manager, download a new server token for **the same MDM
   server**. Iru refuses one for another server.

2. Store the `.p7m` file in base64, on one line, as `ade_server_token` in a file
   encrypted with [SOPS](https://getsops.io), and delete the `.p7m` file. This
   prints the value:

   ```shell
   base64 < server_token.p7m | tr -d '\n'
   ```

3. Read it as an ephemeral value, which is in neither the plan nor the state.
   This needs Terraform 1.11 or later, and version 1.3 or later of the
   `carlpett/sops` provider:

   ```terraform
   terraform {
     required_providers {
       sops = {
         source  = "carlpett/sops"
         version = "~> 1.3"
       }
     }
   }

   ephemeral "sops_file" "ade" {
     source_file = "${path.module}/ade.enc.yaml"
   }
   ```

   Do not use the data source `sops_file` for this: it puts the token in the
   state.

4. Set the token and raise its version, then apply:

   ```terraform
   resource "iru_ade_integration" "business_manager" {
     # The other attributes stay as they are.
     server_token_wo         = ephemeral.sops_file.ade.data["ade_server_token"]
     server_token_wo_version = 2 # raise it for every new token
   }
   ```

Terraform cannot see that the token changed, so only a new
`server_token_wo_version` renews it. An imported integration has no version:
**the first apply with a token and a version renews it**. So add them when you
have a new token, not at the import. If a renewal fails, the state keeps the old
version, and the next apply tries again.

### Prepare a device

Which resource manages a device depends on whether it has enrolled:

- **Not enrolled yet:** `iru_ade_device`. Its blueprint, user, asset tag and tags
  apply when it enrolls.
- **Enrolled:** `iru_device`. Iru then refuses changes through ADE, and
  `iru_ade_device` cannot import the device.

Most devices need neither: a new one gets the `device_assignment` of its
integration. Use `iru_ade_device` for the exceptions.

1. Find the ID of the device by its serial number, and import it:

   ```terraform
   data "iru_ade_devices" "loaner" {
     serial_number = "EXAMPLE001"
   }

   import {
     to = iru_ade_device.loaner
     id = "00000000-0000-0000-0000-000000000000"
   }
   ```

   To adopt many, list `iru_ade_device`, which returns only devices that have not
   enrolled.

   **An enrolled device in an `import` block fails the whole plan.** If a device
   enrolls before you apply the import, remove its `import` block and its
   resource, then plan again.

2. Check the settings. All of them are declared: one that you leave out is
   cleared in Iru. If the blueprint of the device was deleted, the generated
   config has `device_assignment = null`, which is not valid: set one.

3. After an apply that changes `device_assignment` or `ade_library_item_id`, Iru
   sends a new enrollment profile to Apple in the background. The apply does not
   wait for it. Look at `last_assignment_result` in `iru_ade_devices` before you
   hand out the device: null means that Apple has not answered yet.

When the device enrolls, plans show a warning and keep the settings that are in
the state. If your configuration equals them, there is no difference, and nothing
else is blocked. **If it differs, the difference stays, and its apply fails** until
you remove the block. So move the device to `iru_device`:

1. Remove the `iru_ade_device` block, and its `import` block if it is still there.
   The destroy in the plan only removes the device from the state; nothing changes
   in Iru.

2. Import the device into `iru_device` by the `device_id` in the warning. It names
   tags by their name, not by their ID:

   ```terraform
   import {
     to = iru_device.loaner
     id = "11111111-1111-1111-1111-111111111111"
   }
   ```

## Upload an installer and an icon

`iru_upload` sends a local file to Iru, and other resources name it by `id`:

```terraform
resource "iru_upload" "editor" {
  file_type = "custom_app_installer"
  source    = "${path.module}/example-editor.dmg"
}

resource "iru_upload" "editor_icon" {
  file_type = "library_item_icon"
  source    = "${path.module}/example-editor.png"
}

resource "iru_custom_app" "editor" {
  name    = "Example Editor"
  icon_id = iru_upload.editor_icon.id

  installer = {
    mode    = "disk_image"
    file_id = iru_upload.editor.id
  }

  install_enforcement = {
    mode = "install_once"
  }
}
```

- `file_type` depends on the attribute that takes the ID:
  - `installer.file_id`: `custom_app_installer`
  - `icon_id`: `library_item_icon`
  - `self_service.icon_id`: `self_service_icon`
- **The file must be readable at every plan**, in CI too, because `iru_upload`
  hashes it each time. When the content changes, the file is uploaded again and
  the app is updated in place. Other changes to the app do not send the
  installer again.
- **Use one `iru_upload` for each item and each attribute**, even if several
  items use the same file, as [below](#use-one-file-in-several-items).
- **Iru may keep a file that no item uses any more**, and its API cannot delete
  one. Destroying an `iru_upload` therefore does not remove a sensitive file from
  Iru.
- An `iru_upload` cannot be imported. Replacing the literal ID of an imported
  app with one uploads your file and updates the app, even if Iru already holds
  the same file.
- Files can have up to 5 GB. Linux packages are not supported.
- **Let only one tool manage an app.** If another one, such as Iru's public tool
  [`irupkg`](https://github.com/kandji-inc/irupkg), changes the same app, the
  next plan shows that as a difference, and the next apply tries to put back the
  installer that Terraform declares.

### Use one file in several items

Iru reports a single library item for each upload, and whether items can share
one is not confirmed. Iru also deletes the file of a `library_item_icon` when its
item is deleted or gets another icon, which could take the icon from the other
items. So upload the file once for each item, with `for_each`:

```terraform
locals {
  tools = {
    editor = "Example Editor"
    viewer = "Example Viewer"
  }
}

resource "iru_upload" "tool_icon" {
  for_each  = local.tools
  file_type = "library_item_icon"
  source    = "${path.module}/company.png"
}

resource "iru_custom_script" "tool" {
  for_each            = local.tools
  name                = "Set up ${each.value}"
  execution_frequency = "once"
  audit_script        = file("${path.module}/${each.key}.sh")
  icon_id             = iru_upload.tool_icon[each.key].id
}
```

## Moving from API v1 names

Up to version 0.3.2 of `dmcphearson/iru`, `iru_custom_script`,
`iru_custom_profile` and `iru_custom_app` used Iru API v1. They now use API v2,
a **Preview** that Iru may change, and its names. Neither the configuration nor
the state of the old names works.

### Scripts and apps

| Old attribute              | New attribute                    |
| -------------------------- | -------------------------------- |
| `active`                   | `is_active`                      |
| `show_in_self_service`     | `self_service` (leave out: off)  |
| `self_service_category_id` | `self_service.category_id`       |
| `self_service_recommended` | `self_service.is_recommended`    |

### Scripts

| Old attribute         | New attribute             |
| --------------------- | ------------------------- |
| `script`              | `audit_script`            |
| `remediation_script`  | the same                  |
| `restart`             | `restart_after_execution` |
| `execution_frequency` | the same, other values    |

| Old `execution_frequency` | New `execution_frequency` |
| ------------------------- | ------------------------- |
| `once`                    | `once`                    |
| `every_15_min`            | `every_15_minutes`        |
| `every_day`               | `daily`                   |
| `no_enforcement`          | `self_service_only`       |

### Profiles

| Old attribute           | New attribute                           |
| ----------------------- | --------------------------------------- |
| `active`                | `is_active`                             |
| `profile_file`          | `mobileconfig` or `mobileconfig_base64` |
| `runs_on_mac = true`    | `"mac"` in `install_on_device_families` |
| `runs_on_iphone = true` | `"iphone"` in the same set              |
| `runs_on_ipad = true`   | `"ipad"` in the same set                |
| `runs_on_tv = true`     | `"tv"` in the same set                  |

The set also takes `"vision"`, and must not be empty.

### Apps

| Old attribute         | New attribute                               |
| --------------------- | ------------------------------------------- |
| `source`              | `source` of an `iru_upload`                 |
| `source_sha256`       | `source_sha256` of the `iru_upload`         |
| `file_key`            | `installer.file_id`, the ID of an upload    |
| `install_type`        | `installer.mode`, other values              |
| `unzip_location`      | `installer.unzip_location`                  |
| `install_enforcement` | `install_enforcement.mode`, other values    |
| `audit_script`        | `install_enforcement.audit_script`          |
| `preinstall_script`   | the same                                    |
| `postinstall_script`  | the same                                    |
| `restart`             | `restart_after_install`                     |

`file_url`, `file_size`, `file_updated` and `sha256` are gone.

| Old `install_type` | New `installer.mode` |
| ------------------ | -------------------- |
| `package`          | `package`            |
| `zip`              | `zip`                |
| `image`            | `disk_image`         |

| Old `install_enforcement` | New `install_enforcement.mode` |
| ------------------------- | ------------------------------ |
| `install_once`            | `install_once`                 |
| `continuously_enforce`    | `audit_and_enforce`            |
| `no_enforcement`          | `self_service_only`            |

### Data sources

- `iru_custom_scripts` and `iru_custom_profiles`: `active` is `is_active` in the
  results.
- `iru_custom_scripts`: `execution_frequency` has the new values.
- `iru_custom_profiles`: `mdm_identifier` is `payload_identifier`, and
  `install_on_device_families` is new.

### What else is different

- **The whole item is declared.** An attribute that you leave out goes back to
  its default at the next apply. The old version kept the value of the server
  for most of them. Look for Self Service texts, icons and Liftoff settings that
  were set in the Iru console: the import brings them into the generated config.
- **Whitespace around scripts counts.** API v1 may have trimmed scripts, and v2
  stores them exactly as sent. The first apply may therefore update a script
  whose file starts or ends with whitespace, such as a final newline.

`iru_tag` moved to API v2 too, with the same attributes. A tag has the same ID in
both versions, so its state and configuration stay as they are. Custom Self
Service categories have the same ID in both versions too, so a `category_id`
stays valid. Both were compared on a real tenant.

### Move the state

An old state makes every plan fail with "Unable to Upgrade Resource State".
Import the three types again and remove the old resources from the state.
Nothing in Iru changes along the way. Keep the order of the steps: the old
resources stay in the state until the new configuration is ready.

1. Create an empty directory outside your configuration. `terraform query` checks
   the whole directory it runs in, so next to a configuration with the old names
   it fails. Put this in `main.tf`:

   ```terraform
   terraform {
     required_providers {
       iru = {
         source  = "instrumental-elio/iru"
         version = "~> 1.0"
       }
     }
   }

   provider "iru" {}
   ```

   Version 1.0 is the first one with the new names. Put this in
   `items.tfquery.hcl`:

   ```terraform
   list "iru_custom_script" "all" {
     provider         = iru
     include_resource = true
     limit            = 1000
   }

   list "iru_custom_profile" "all" {
     provider         = iru
     include_resource = true
     limit            = 1000
   }

   list "iru_custom_app" "all" {
     provider         = iru
     include_resource = true
     limit            = 1000
   }
   ```

2. In that directory, generate the config, then review it as in
   [step 3 at the top](#3-review-the-generated-config):

   ```shell
   terraform init
   terraform query -generate-config-out=generated.tf
   ```

3. Change your own configuration:

   - Set the provider source to `instrumental-elio/iru` and the version to
     `~> 1.0` in every `required_providers`, modules included.
   - Rename the attributes with the tables above, or replace each resource with
     the generated one. For an app, keep the generated `installer.file_id` for
     now, unless you want to upload the installer again.
   - Copy the import block of every item into the root module. Change `to` to the
     address that your configuration uses, such as
     `module.macs.iru_custom_script.setup["lab"]`.
   - Delete the line `provider = iru` from what you copy. Terraform refuses it in
     an import block for a resource that does not have the same line.

   Then check the result, and go on only when it is valid:

   ```shell
   terraform init -upgrade
   terraform validate
   ```

4. Back up the state, then remove the old resources. `state rm` only edits the
   state; it never touches Iru.

   ```shell
   terraform state pull > before-api-v2.tfstate
   terraform state list |
   grep -E '^(module\.[^.[]+(\[[^]]*\])?\.)*iru_custom_(script|profile|app)\.' |
   tr '\n' '\0' | xargs -0 -n1 terraform state rm
   ```

   The other resources, such as blueprints and tags, stay in the state. Give them
   the new provider, which also edits only the state:

   ```shell
   terraform state replace-provider dmcphearson/iru instrumental-elio/iru
   terraform init
   ```

5. Run `terraform plan`. It should show imports, and updates only for differences
   that you expect, such as whitespace around a script.

   **If the plan wants to create one of these items, stop: its import block is
   missing.** Applying that plan would create a duplicate in Iru.

6. Apply. Then remove the import blocks and delete the directory of step 1, whose
   generated file holds your scripts and profiles.

## Coming from another Iru provider

State from another provider can't be handed over: resource names may match, but
the schemas differ. Re-import instead, with the steps of
[Move the state](#move-the-state). Nothing in Iru changes along the way. These
steps differ:

- **Step 1:** list every type that the old provider manages, not only scripts,
  profiles and apps.

- **Step 3:** also set the provider source to `instrumental-elio/iru` in every
  `required_providers`, modules included.

- **Step 4:** remove everything of the old provider. First check the output of
  `terraform state list` for resources that this provider doesn't support, and
  leave those out:

  ```shell
  terraform state pull > before-migration.tfstate
  terraform state list |
  grep -E '^(module\.[^.[]+(\[[^]]*\])?\.)*(data\.)?iru_' |
  tr '\n' '\0' | xargs -0 -n1 terraform state rm
  ```

- **Step 5:** the plan should show only imports. Fix any attribute that it wants
  to change.

Coming from `MScottBlake/iru`, these differ:

- `iru_blueprint_library_item` is `iru_blueprint_assignment`, with the same
  attributes.
- `enrollment_code_active` on `iru_blueprint` and `iru_blueprint_routing` is
  `enrollment_code = { is_active = ... }`; the code itself is
  `enrollment_code.code`.
- `iru_device`: `device_name` is `name`.
- `iru_in_house_app` uploads from `source` (a local `.ipa`) instead of
  `file_key`.
- `iru_custom_script`, `iru_custom_profile` and `iru_custom_app` use the names
  of API v2. The [tables above](#moving-from-api-v1-names) list the names of API
  v1.
- `iru_custom_profile`: `runs_on_vision` is `vision` in
  `install_on_device_families`.
- `iru_ade_integration`: `email` is `support_email` and `phone` is
  `support_phone`. There is no `mdm_server_token_file`: leave the token out, as
  in [Import the integration](#import-the-integration).
- `iru_ade_integration` and `iru_ade_device`: `blueprint_id` and
  `use_blueprint_routing` are `device_assignment`.
- `iru_ade_device`: devices that have enrolled cannot be imported. Import them
  into `iru_device`.
- Prism exports aren't supported yet. Leave them out of the `state rm` in step 4
  and keep them on the old provider.
