# Iru (Kandji) API reference — clean-room notes

Facts extracted from the Iru Endpoint Management API Postman collection (v1) and
the published OpenAPI document of API v2, a Preview. "Verified live" marks what
was confirmed on a real tenant. These are API facts (endpoints,
JSON shapes, enums) used to build the provider independently. Not derived from
any other provider's source.

Base URL: `https://<subdomain>.api.kandji.io` (US) / `.api.eu.kandji.io` (EU).
Auth: `Authorization: Bearer <token>`. List envelope:
`{count, next, previous, results[]}` with `?page=` / `?limit=&offset=`
pagination (limit max 300).

## Assigning library items (verified live)

- Assigning an inactive item to a blueprint fails (400
  `"Library Item is not active."`).

## IPA Apps — /api/v1/library/ipa-apps (4-step upload)

1. POST `/upload` (JSON `{filename: "<file>"}`) →
   `{id, filename, sha256, expires, post_url, post_data{...}, file_key}`; `id`
   is the pending upload id
2. POST to S3 → 204
3. Poll GET `/upload/{pending_upload_id}/status` (~1s) until `VALIDATED`;
   `UPLOADING` and `VALIDATING` are in progress, `UPLOAD_FAILED` /
   `VALIDATE_FAILED` are terminal
4. POST `/library/ipa-apps` (JSON):
   `file_key, name, runs_on_iphone, runs_on_ipad, runs_on_tv, active` → 201, no
   documented body

- PATCH `/{id}` (JSON); pass `file_key` only to replace. No documented body.
- GET returns:
  `id`, `name`, `file_key`, `active`, `icon`, `ipad_icon`, `identifier`,
  `app_identifier`, `app_name`, `app_version`, `supported_device_families[]`,
  `minimum_os_version`, `file_url`, `sha256`, `file_size`, `file_updated`,
  `created_at`, `updated_at`, `runs_on_iphone`, `runs_on_ipad`, `runs_on_tv`,
  `runs_on_mac`, `runs_on_ipod`, `runs_on_watch`

## Blueprints — /api/v1/blueprints

- POST (urlencoded):
  `name`, `color`, `description`, `icon`, `type`, `enrollment_code.code`,
  `enrollment_code.is_active`, `source.type`, `source.id`. `type` can only be
  `map`: `classic` answers 400 "Invalid blueprint type" (verified live).
- PATCH `/{id}` (urlencoded). GET list / GET `/{id}` / DELETE `/{id}`.
- GET `/{id}/list-library-items` — items assigned to a blueprint.
- POST `/{id}/assign-library-item` (JSON):
  `{library_item_id, assignment_node_id?}` (`assignment_node_id` not required
  for maps without conditional logic).

## Blueprint assignment maps — /api/v2/blueprints (Preview)

Reads, PATCH and the dry run are verified live.

- GET `/{id}`, PATCH `/{id}` and GET list with `?fields=assignment_map`. Single
  objects are `{"data": {...}}`; lists are `{"data": [...]}`, continued by the
  `cursor` parameter of `Link: <url>; rel="next"`.
- `assignment_map`: `all_devices{library_item_ids[]}`, `conditional_blocks[]`.
  Block: `id, conditional_nodes[], else_node`. Branch:
  `id, conditions, library_item_ids[], nested_block`; `else_node` is a branch
  without `conditions`, and `nested_block` is a block or null. Condition:
  `type, attribute_id, operator, value, nodes[]`.
- PATCH `{assignment_map}` replaces the parts it sends.
  - It keeps the supplied ids of blocks, branches, else branches and nested
    blocks. Omitted ids are generated.
  - It keeps the order of blocks, branches, `library_item_ids` and `value`
    arrays, and version strings such as `"26.10"`.
  - `else_node: {}` is accepted.
- PATCH with `?dry_run=true` answers 204 and saves nothing.
- A refused rule answers 422 with a `pointer` to it. Errors are
  `application/problem+json`: `{"errors": [{title, detail, status, pointer}]}`.
- A condition with the operator `is_present` comes back without `value`.
- `any_of` groups are in the published schema, but every variant tried was
  refused with 422 "Conditions on node ... are invalid". The cause is unknown.

## Library items — /api/v2/library-items (Preview)

From the published OpenAPI document, not verified live except where marked.

- GET list, POST, and GET, PATCH and DELETE `/{id}`. Envelope, paging and errors
  as for assignment maps. There is no dry run.
- Item: `id, type, name, is_active, install_on_device_families[],
  configuration`, and for some types `catalog_reference{entry_id}, label,
  icon_id, self_service, liftoff`. Only the shape of `configuration` depends on
  `type`.
- The list takes `type` and returns `configuration` only with
  `?fields=configuration`, at most 100 items per page. It leaves it out for
  types that the API does not support yet, and never returns `icon_id`,
  `self_service` or `liftoff`.
- POST requires `catalog_reference` for `auto_app`, `tvos_managed_os` and
  `windows_managed_os`, whose name comes from the catalog. It cannot be changed
  later. `legacy_passcode` can be read, changed and deleted, but not created.
- PATCH changes only the fields it sends, with two exceptions: a nested object
  that comes with the field that chooses its kind, such as `mode`, is replaced
  as a whole, and so are arrays.
- Secrets are write-only. Most are returned as a boolean `<field>_set`. A secret
  left out of a PATCH keeps its value, but not inside a nested object that is
  replaced. The document does not say what happens to it when the same `mode` is
  sent again.
- `laps`: PATCH matches users by `id`. A user without one is a new account and
  needs `initial_password`, which sets the stored bootstrap password again when
  sent.

### Scripts, profiles and apps

Verified live: scripts and apps are created, updated in place, switched to
another mode and deleted.

- `custom_script`: `configuration` has `execution_frequency` (`once`,
  `every_15_minutes`, `daily`, `self_service_only`), `audit_script`,
  `remediation_script` and `restart_after_execution`.
- `custom_profile`: `configuration.mobileconfig` is the file in base64, returned
  as it was uploaded. Read-only: `effective_mobileconfig`, `is_signed`,
  `payload_uuid`, `payload_identifier`, `scope`. The families are in
  `install_on_device_families` of the item (`mac`, `iphone`, `ipad`, `tv`,
  `vision`).
- `custom_app`: `configuration` has `installer` (`mode` `package`, `disk_image`
  or `zip`, `file_id`, and `unzip_location` with `zip`), `install_enforcement`
  (`mode` `install_once`, `audit_and_enforce` or `self_service_only`, and
  `audit_script` with `audit_and_enforce`), `preinstall_script`,
  `postinstall_script` and `restart_after_install`.
- `self_service_only` requires `self_service`. A script or app without Liftoff
  settings is returned with the `liftoff` mode `during_liftoff`.
- **Scripts are stored exactly as sent** (verified live), with leading and
  trailing whitespace. V1 may have trimmed them.
- **A PATCH that names another `mode` drops the fields of the old mode**
  (verified live) in `installer` and `install_enforcement`. Switching back
  without them answers 422 "A value is required for this field".
- Old items can have null in fields that are now required:
  `execution_frequency`, `self_service.category_id`, `unzip_location` and the
  `audit_script` of an app.

## Uploads — /api/v2/uploads (Preview)

From the published OpenAPI document, not verified live except where marked.

Verified live: create, send and complete a `custom_app_installer` with
`s3_presigned_post`, attach it to an app, and replace it.

- POST `{file_type, filename, file_size}` answers `id`, `state`, `expires_at`
  and `upload`, whose `strategy` says how to send the file. The field that takes
  the `id` accepts one `file_type`.
- `s3_presigned_post`: POST a multipart form to `url` with every entry of
  `fields`, then the file. For files up to 5 GB. The provider supports only
  this one.
- `s3_multipart`: for larger files (`custom_app_installer`, up to 30 GB) and for
  every Linux package.
- GET `/{id}`: poll until `state` is `uploaded`. States: `pending`, `uploaded`,
  `attached` (an item uses it) and `detached` (none does any more). `sha256` and
  `md5` can be null.
- An upload that no item ever uses expires. A `library_item_icon` file is
  deleted when the icon is replaced or its item is deleted.
- After its app was deleted, a `custom_app_installer` stayed `detached` (verified
  live). For how long Iru keeps such a file is unknown.
- `attached_library_item_id` names a single item. Whether several items can use
  one upload, and what an item does with a `file_id` that it already has, is
  unknown.
- There is no list and no DELETE.

## Tags — /api/v2/tags (Preview)

From the published OpenAPI document, not verified live except where marked.

- GET list, POST `{name}`, and GET, PATCH `{name}` and DELETE `/{id}`. Envelope,
  paging and errors as for assignment maps.
- A tag has the same `id` as in v1 (verified live).
- `name` is unique (409 otherwise), 1 to 50 characters, without a comma.
- DELETE removes the tag from every device. It answers 409 `resource-in-use`
  while a rule of an assignment map or of Blueprint Routing uses the tag. GET
  `/{id}/rule-usage` lists those.

## Self Service categories — /api/v2/self-service/categories (Preview)

From the published OpenAPI document, not verified live except where marked.

- GET list, in display order: `id`, `slug`, `name`, `icon`, `description`,
  `position`. The built-in sections have the `slug` `recommended` or `all`; it
  is null for the others. Those have the same `id` as in v1 (verified live).
- POST `{name, description}`, and GET, PATCH and DELETE `/{id}`. In a PATCH, a
  field left out stays and a null `description` clears it. `name` has 1 to 255
  characters.
- `icon` cannot be set: POST gives the default one, and PATCH cannot change it.
- DELETE answers 409 for a built-in section, and while library items use the
  category.
- POST `/reorder` `{ids}` replaces the whole order and answers the categories in
  their new order. `ids` must have every category exactly once, with
  `recommended` and `all` at the positions 0 and 1.

## Self Service branding — /api/v2/self-service/branding (Preview)

From the published OpenAPI document. GET is verified live, PATCH is not.

- One per tenant. GET and PATCH: `text`, `subtext`, `logo_id`, `dark_logo_id`,
  each null when it is not set. In a PATCH, a field left out stays and a null
  clears it.
- `text` has 1 to 30 characters and `subtext` 1 to 64. GET may return a longer
  one that was saved earlier.
- `logo_id` takes an upload of the `file_type` `self_service_branding_logo`, and
  `dark_logo_id` one of `self_service_branding_dark_logo`. PNG only, at most
  4 MB; a square one is recommended.
- `dark_logo_id` needs `logo_id`. One PATCH can set or clear both. Without a
  dark logo, dark mode shows the logo.
- What Iru does with the file of a logo that was replaced is unknown.

## ADE integrations — /api/v2/ade-integrations (Preview)

From the published OpenAPI document. GET is verified live, the writes are not.

- GET list and GET, PATCH and DELETE `/{id}`: `device_assignment`,
  `support_email`, `support_phone`, `apple{server_name, ...}`,
  `server_token{expires_at, ...}`, `sync` and `device_counts`. The support
  contact and the server name can be null. At most 50 per tenant.
- `device_assignment`: `{mode: "blueprint", blueprint_id}` or
  `{mode: "blueprint_routing"}`. It is replaced as a whole.
- POST takes the settings and `server_token`: the `.p7m` file of the MDM server
  in Apple Business Manager, in base64, at most 65536 characters. It is never
  returned. Apple Business Manager makes the token for the key of GET
  `/public-key`. APNs must be set up first.
- PATCH changes only the fields it sends, and refuses null. A change of
  `device_assignment` also moves the devices that have not enrolled and are
  still on the old blueprint.
- POST `/{id}/renew` `{server_token}` replaces the token with a new one for the
  same MDM server. A token that Apple refuses, or one for another server,
  answers 422 and changes nothing.
- DELETE removes the devices of the integration from the ADE list. Enrolled
  devices stay managed, and Apple is not told. It answers 409 while a library
  item or a rule needs the integration.

## ADE devices — /api/v2/ade-devices (Preview)

From the published OpenAPI document. The list, its `is_enrolled` filter and GET
are verified live, PATCH is not. A device without an asset tag has null or `""`
in `asset_tag` (verified live).

- GET list, enrolled or not, and GET and PATCH `/{id}`. There is no POST and no
  DELETE. Filters: `ade_integration_id`, `apple__serial_number` (exact),
  `is_enrolled` and others.
- Settings: `device_assignment` as above, `user_id`, `asset_tag`, `tag_ids[]`
  and `ade_library_item_id`. Read-only: `ade_integration_id`, `device_id`,
  `apple{serial_number, model, device_family, ...}` and
  `enrollment_profile{status, last_assignment_result, ...}`.
- `device_id` is the ID in the Devices API. It is null until the device enrolls,
  and again after the enrolled device is deleted. `is_enrolled` means that there
  is one.
- `device_assignment` is null after its blueprint was deleted.
- PATCH: a field left out stays. Null clears `user_id`, `asset_tag` and
  `ade_library_item_id`. `device_assignment` and `tag_ids` refuse null; an empty
  list removes all tags. `asset_tag` has 1 to 128 characters after trimming.
- PATCH answers 409 for an enrolled device.
- After a change of `device_assignment` or `ade_library_item_id`, the enrollment
  profile goes to Apple in the background. `last_assignment_result` is null until
  Apple answers `success`, `failed` or `not_accessible`.

## Devices — /api/v1/devices

Device reads and the list of notes are verified live. The device PATCH and the
calls for one note are not.

- GET list returns a **bare array** (no envelope); `limit` (max 300) / `offset`
  paging. Filters: `blueprint_id`, `platform` (`Mac|iPad|iPhone|AppleTV`),
  `serial_number`, `device_name`, `user_email`, `user_name` (substring),
  `asset_tag`, `model`, `os_version`, `mac_address`, `filevault_enabled`,
  `ordering`.
- GET `/{device_id}`:
  `device_id`, `device_name`, `model`, `serial_number`, `platform`,
  `os_version`, `last_check_in`, `user{id,email,name,is_archived}`,
  `asset_tag`, `blueprint_id`, `blueprint_name`, `mdm_enabled`,
  `agent_installed`, `agent_version`, `is_missing`, `is_removed`,
  `first_enrollment`, `last_enrollment`, `tags[]`.
  Polymorphic: non-applicable fields are blank. `user` is `""` when unassigned.
- GET `/{device_id}/details`: large nested record, shape varies by platform.
- PATCH `/{device_id}`, secrets under `/{device_id}/secrets/*`.
- Notes: GET `/{device_id}/notes` returns `{device_id, notes[]}`, also when
  `notes` is empty. POST `{content}` (201), GET, PATCH `{content}` and DELETE
  `/{device_id}/notes/{note_id}`. Item:
  `note_id, device_id, created_at, updated_at, author, content`. Notes written
  in the UI come back as HTML (`<p>...&nbsp;</p>`).

## Blueprint Routing — /api/v1/blueprint-routing/

GET and the activity are verified live, PATCH is not.

- At most one setting per tenant. Every endpoint returns 404 while routing is
  disabled on the tenant. Where it was never set up, GET `/` and the activity
  answer 404 `{"detail":"Blueprint routing configuration not found."}` (verified
  live). GET/PATCH `/`:
  `{enrollment_code{code,is_active}}`; PATCH takes either key. Routing rules are
  not exposed.
- GET `/activity`: `{count,next,previous,results[]}`, limit/offset (max 300).
  Item: `id` (int), `activity_time`, `activity_type` (`routing_departure`,
  `computer_enrollment`, `enrollment`, `routing_config_edited`, ...),
  `user{id,email}` or null, `device_id` or null, `details` (shape varies by
  type).

## Users — /api/v1/users (verified live)

- GET list: `{next, previous, results[]}` with a **cursor** in `next` (absolute
  URL; may name the web host, not the API host). Default 25 per page. Filters:
  `email`, `id`, `integration_id`, `archived`.
- Item:
  `id`, `name`, `email`, `active`, `archived`, `department`, `job_title`,
  `device_count`, `deprecated_user_id`, `created_at`, `updated_at`,
  `integration{id,uuid,name,type}`
  (nullable).
- GET `/{user_id}`, DELETE `/{user_id}`.
