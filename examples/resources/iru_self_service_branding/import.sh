# There is one Self Service branding per tenant; its ID is always
# self_service_branding. Destroy only removes it from state.
terraform import iru_self_service_branding.this self_service_branding
