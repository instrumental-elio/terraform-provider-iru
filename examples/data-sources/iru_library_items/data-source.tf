# The ID of one item, for example for a blueprint assignment map.
data "iru_library_items" "filevault" {
  type = "filevault"
  name = "FileVault"
}

output "filevault_id" {
  value = one(data.iru_library_items.filevault.results).id
}

# Items that can only be managed in the Iru console.
data "iru_library_items" "all" {}

output "console_only" {
  value = [for i in data.iru_library_items.all.results : i.name if !i.manageable]
}
