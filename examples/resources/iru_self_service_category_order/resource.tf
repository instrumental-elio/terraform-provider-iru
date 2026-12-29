# The order always exists: import it (see Import below), then manage it here.
resource "iru_self_service_category_order" "this" {
  category_ids = [
    iru_self_service_category.developer_tools.id,
    iru_self_service_category.design.id,
  ]
}

resource "iru_self_service_category" "developer_tools" {
  name = "Developer tools"
}

resource "iru_self_service_category" "design" {
  name = "Design"
}
