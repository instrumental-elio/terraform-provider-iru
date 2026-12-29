# Changelog

## [1.0.0](https://github.com/instrumental-elio/terraform-provider-iru/compare/v0.3.1...v1.0.0) (2026-12-29)


### ⚠ BREAKING CHANGES

* the source is instrumental-elio/iru. Change it in every required_providers and run terraform state replace-provider, as in the guide.
* manage tags through API v2 and document the move
* iru_custom_app takes installer instead of source, file_key, install_type and unzip_location, install_enforcement is an object, and the other attributes have the names of API v2. An old state cannot be read: remove the resource from it and import it again.
* iru_custom_profile takes mobileconfig or mobileconfig_base64 instead of profile_file, install_on_device_families instead of runs_on_*, and is_active instead of active. The results of iru_custom_profiles have payload_identifier instead of mdm_identifier and is_active instead of active. An old state cannot be read: remove the resource from it and import it again.
* iru_custom_script and iru_custom_scripts use the attribute names of API v2. An old state cannot be read: remove the resource from the state and import it again.

### Features

* add iru_ade_device resource and iru_ade_devices data source ([a94e012](https://github.com/instrumental-elio/terraform-provider-iru/commit/a94e012f355d21ee6dacecf8f24f1d2ba77e53df))
* add iru_ade_integration resource ([71069a4](https://github.com/instrumental-elio/terraform-provider-iru/commit/71069a448a54ad3b849192f1cdbc4903e7e00faf))
* add iru_blueprint_assignment_map resource ([8cf30ed](https://github.com/instrumental-elio/terraform-provider-iru/commit/8cf30ed3a69198290e47288f19f2c0561616c482))
* add iru_library_item resource ([fa50d70](https://github.com/instrumental-elio/terraform-provider-iru/commit/fa50d70f488e683abbbc590f40259364c69ec264))
* add iru_self_service_category resource ([bfe7c60](https://github.com/instrumental-elio/terraform-provider-iru/commit/bfe7c608baf0c58a2df0795b345f56c16a8205e9))
* add iru_upload resource ([9aae0af](https://github.com/instrumental-elio/terraform-provider-iru/commit/9aae0afd61cf75d9ea9ddaad5905816c88442edb))
* add Self Service category order and branding resources ([10a5c2e](https://github.com/instrumental-elio/terraform-provider-iru/commit/10a5c2ee0a53452109a9fde73496a1e5bbea6ef0))
* **client:** add API v2 library items ([e3d8c3e](https://github.com/instrumental-elio/terraform-provider-iru/commit/e3d8c3ef06a758125a67d6cb7869e015ee16d5b7))
* **client:** add API v2 requests, pagination and errors ([633abfc](https://github.com/instrumental-elio/terraform-provider-iru/commit/633abfc5a273a069a113d0d8f988260f655dfb7d))
* **client:** read and write blueprint assignment maps ([a0421d8](https://github.com/instrumental-elio/terraform-provider-iru/commit/a0421d8a8112b3f6254396da0f570ff506cbf473))
* list and look up library items ([9c00833](https://github.com/instrumental-elio/terraform-provider-iru/commit/9c00833a1cbc49b26db7a1486463d5b1517538a7))
* manage custom apps through API v2 ([7c2a497](https://github.com/instrumental-elio/terraform-provider-iru/commit/7c2a4979a8244ba9991b5a6dc5727294d94d706c))
* manage custom profiles through API v2 ([533db80](https://github.com/instrumental-elio/terraform-provider-iru/commit/533db8069472ff495b4404368bbfaeb57a88222a))
* manage custom scripts through API v2 ([3b46d73](https://github.com/instrumental-elio/terraform-provider-iru/commit/3b46d7334658d2b0e3ce0949d1682b7bb7b36256))
* manage tags through API v2 and document the move ([340f59e](https://github.com/instrumental-elio/terraform-provider-iru/commit/340f59ec1b16497c1981d2aea23abb599dba3cdf))
* publish the provider as instrumental-elio/iru ([df967c4](https://github.com/instrumental-elio/terraform-provider-iru/commit/df967c493422fdf7b1c0b7ce9fcf65c576ebe145))


### Bug Fixes

* accept an import by an ID in another spelling ([368a025](https://github.com/instrumental-elio/terraform-provider-iru/commit/368a0257c4bb5f874af45f5951a4e7208ff43319))
* accept an import of a device note by an ID in another spelling ([a3cd856](https://github.com/instrumental-elio/terraform-provider-iru/commit/a3cd8560de04d8a0006ffbc13fb444bee4fabd0d))
* **client:** do not replay a POST that may have been applied ([34e8c2b](https://github.com/instrumental-elio/terraform-provider-iru/commit/34e8c2b0bb064e97ee1cc6d70d4689e7059524da))
* **client:** tighten assignment map comparison and parsing ([c30ba52](https://github.com/instrumental-elio/terraform-provider-iru/commit/c30ba52d11dea44221fbf23346377b8f7d9ca636))
* **client:** treat every library item secret as secret ([c002eaa](https://github.com/instrumental-elio/terraform-provider-iru/commit/c002eaa80d8a9253298f02b54e3baf0f5e18f1fc))
* compare scripts exactly as API v2 stores them ([e730124](https://github.com/instrumental-elio/terraform-provider-iru/commit/e730124285fc0c1d4df8716dee57b903884535f5))
* hide every quoted part of the ADE server token in errors ([7a76af9](https://github.com/instrumental-elio/terraform-provider-iru/commit/7a76af9eed55faeb3b4c16447a0726dcedfb8035))
* hide script and profile details in list errors ([339e746](https://github.com/instrumental-elio/terraform-provider-iru/commit/339e746895cbce0f2a6af564bf7bd982aeaa9fc8))
* hide script details in errors and refuse empty texts ([986df86](https://github.com/instrumental-elio/terraform-provider-iru/commit/986df86f317bf871ceadb1727345f65097112cbf))
* keep failed uploads in state and drop deleted icons ([c9c6152](https://github.com/instrumental-elio/terraform-provider-iru/commit/c9c615216f6b96af004010d2d582f3985de558d8))
* keep identity when an item was deleted in Iru ([557ac6a](https://github.com/instrumental-elio/terraform-provider-iru/commit/557ac6a9c4952fcdbb374b3ad3c7da27fb59f72c))
* list no Blueprint Routing on a tenant where it is not set up ([45d68d3](https://github.com/instrumental-elio/terraform-provider-iru/commit/45d68d3b8c8481625450f5f0a04e11fbffb82d36))
* name storage certificate and size errors and hide lookup details ([0603ced](https://github.com/instrumental-elio/terraform-provider-iru/commit/0603ced78f3efdf8fd5059852aecb08200a7d9e0))
* **provider:** stop sending unset attributes as false ([507d471](https://github.com/instrumental-elio/terraform-provider-iru/commit/507d47116db716a6888d40a74570a732284f56d3))
* read an empty asset tag of an ADE device as none ([2e79e09](https://github.com/instrumental-elio/terraform-provider-iru/commit/2e79e09b75c691c6f78f7e9caeef888cf566a8e8))
* read the notes of a device from the object that Iru returns ([5128d21](https://github.com/instrumental-elio/terraform-provider-iru/commit/5128d210d421c58d273ef8027c645245888ba087))
* refuse a list of device notes that has no notes field ([502719d](https://github.com/instrumental-elio/terraform-provider-iru/commit/502719d34e97c94519febb665479a062ea488e65))
* refuse an ADE server token that is not in base64 ([3d7a463](https://github.com/instrumental-elio/terraform-provider-iru/commit/3d7a463957bb92e6c704c1eba7a20f3cf7629ace))
* refuse library items that lose a secret or cannot be created ([ce019a8](https://github.com/instrumental-elio/terraform-provider-iru/commit/ce019a88945871e3a4f43803a564a424ecff31f2))
* send only the changed configuration of an item ([f07cc44](https://github.com/instrumental-elio/terraform-provider-iru/commit/f07cc44009ccad83d3857df2eb0b5ab373788d5c))
* send secrets with every configuration change and keep them out of state ([9f212d1](https://github.com/instrumental-elio/terraform-provider-iru/commit/9f212d1e03c7d3bfb65a0369b9eae4f32d24f598))
* tell a missing Blueprint Routing from any other 404 ([cf50b03](https://github.com/instrumental-elio/terraform-provider-iru/commit/cf50b03721c3e58f7a205b44a635f1581e6d7c4c))
* warn of missing secrets and keep listing after an unreadable item ([2bccdfb](https://github.com/instrumental-elio/terraform-provider-iru/commit/2bccdfb2d3af04bc69a0611f774d7f948fcd326c))
* write an assignment map only once per check ([3d193ea](https://github.com/instrumental-elio/terraform-provider-iru/commit/3d193ea4a5d27e54ffeb7e577640bf610f018015))
