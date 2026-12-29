package client

// Tag models /api/v1/tags. There is no GET-by-id endpoint; Read lists and filters.
type Tag struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

// SelfServiceCategory models an item of the flat array returned by
// /api/v1/self-service/categories.
type SelfServiceCategory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
