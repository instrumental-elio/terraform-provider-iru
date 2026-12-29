# The ID of one item, for example for a blueprint assignment map.
data "iru_library_items" "filevault" {
  type = "filevault"
  name = "FileVault"
}

output "filevault_id" {
  value = one(data.iru_library_items.filevault.results).id
}

# Items that iru_library_item cannot manage, because the API returns no configuration.
data "iru_library_items" "all" {}

output "not_manageable" {
  value = [for i in data.iru_library_items.all.results : i.name if !i.manageable]
}
