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

Create `tenant.tfquery.hcl` next to your configuration. Include the types you
want to adopt; `include_resource = true` is needed to generate config. Set
`limit` above the number of objects you have: without it, Terraform stops at 100
per list.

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
`iru_device`, and `device_id` for `iru_device_note`. `iru_blueprint_routing`
needs none.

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
  - Destroying it deletes the item from Iru, so add `prevent_destroy`.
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
- Replace the IDs in references with resource references, for example
  `blueprint_id = iru_blueprint.core.id`, so Terraform orders changes correctly.

## 4. Plan and apply

```shell
terraform plan
```

The plan should show imports and few or no changes. Apply it, then remove the
import blocks.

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
  the app is updated in place.
- An `iru_upload` cannot be imported. Replacing the literal ID of an imported
  app with one uploads your file and updates the app, even if Iru already holds
  the same file.
- Files can have up to 5 GB. Linux packages are not supported.
- **Let only one tool manage an app.** If another one, such as `irupkg`, changes
  the same app, the next plan shows that as a difference, and the next apply
  tries to put back the installer that Terraform declares.

## Moving from API v1 names

Up to version 0.3.2, `iru_custom_script`, `iru_custom_profile` and
`iru_custom_app` used Iru API v1. They now use API v2, a **Preview** that Iru
may change, and its names. Neither the configuration nor the state of the old
names works.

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
- **Whitespace around scripts counts.** API v1 trimmed scripts, and v2 stores
  them exactly as sent. The first apply may therefore update a script whose file
  starts or ends with whitespace, such as a final newline.

`iru_tag` moved to API v2 too, with the same attributes, so its state and
configuration stay as they are. Not confirmed on a real tenant is that a tag has
the same ID in both versions; the first plan would show it as a tag to create.

### Move the state

An old state makes every plan fail with "Unable to Upgrade Resource State".
Remove the three resources from the state and import them again. Nothing in Iru
changes along the way.

1. Back up the state, then remove the resources. `state rm` only edits the
   state; it never touches Iru.

   ```shell
   terraform state pull > before-api-v2.tfstate
   terraform state list |
     grep -E '(^|\.)iru_custom_(script|profile|app)\.' |
     tr '\n' '\0' | xargs -0 -n1 terraform state rm
   ```

2. Upgrade the provider with `terraform init -upgrade`.

3. List `iru_custom_script`, `iru_custom_profile` and `iru_custom_app` as in
   steps 1 and 2 at the top. In the generated import blocks, change `to` to the
   addresses that your configuration uses.

4. Rename the attributes of your configuration with the tables above, or use the
   generated config. For an app, keep the generated `installer.file_id` for now,
   unless you want to upload the installer again.

5. Plan. It should show imports, and updates only for differences that you
   expect, such as whitespace around a script.

## Coming from another Iru provider

State from another provider can't be handed over: resource names may match, but
the schemas differ. Re-import instead. Nothing in Iru changes along the way.

1. Back up state, then remove the old provider's resources from it. `state rm`
   only edits state; it never touches Iru.

   ```shell
   terraform state pull > before-migration.tfstate
   terraform state list | grep '^iru_' | xargs -n1 terraform state rm
   ```

2. Set the provider source to `dmcphearson/iru` in `required_providers` and run
   `terraform init -upgrade`.

3. Generate imports and config with steps 1 and 2 above. Either keep the
   generated config, or keep the import blocks and adapt your existing config.

4. Plan. It should show only imports; fix any attribute it wants to change.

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
- ADE devices and integrations and Prism exports aren't supported yet. Exclude
  them from the `state rm` in step 1 and keep them on the old provider.
