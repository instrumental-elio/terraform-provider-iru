# There is one order of the categories per tenant; its ID is always
# self_service_category_order. Destroy only removes it from state.
terraform import iru_self_service_category_order.this self_service_category_order
