package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
)

const (
	adeIntegrationsPath = "/api/v2/ade-integrations"
	// firstExpiry is of the token of a new integration, and renewedExpiry of a renewed one.
	firstExpiry, renewedExpiry = "2027-01-01T00:00:00Z", "2028-01-01T00:00:00Z"
)

// answerWith is a refusal of the fake API.
type answerWith struct {
	status int
	body   string
}

// adeServer is an API for Automated Device Enrollment. An integration that it creates gets
// the ID a1, a2 and so on. Like Iru, it never returns a token.
type adeServer struct {
	requestLog
	integrations []client.ADEIntegration
	created      int
	// refuse answers a method, or "renew", with a refusal and changes nothing.
	refuse map[string]answerWith
}

// integration returns an integration that sends new devices to blueprint b1.
func integration(id, serverName string) client.ADEIntegration {
	blueprint, email, phone := "b1", "it@example.com", "555-0100"
	return client.ADEIntegration{
		ID:               id,
		DeviceAssignment: client.DeviceAssignment{Mode: "blueprint", BlueprintID: &blueprint},
		SupportEmail:     &email, SupportPhone: &phone,
		Apple:       client.ADEAppleServer{ServerName: &serverName},
		ServerToken: client.ADEServerToken{ExpiresAt: firstExpiry},
	}
}

func exampleIntegrations() []client.ADEIntegration {
	return []client.ADEIntegration{integration("a1", "Example MDM")}
}

func (s *adeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	body := s.record(r)
	// Iru finds an integration by its ID in any spelling.
	id, renew := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, adeIntegrationsPath+"/"), "/renew")
	operation := r.Method
	if renew {
		operation = "renew"
	}
	if refusal, refused := s.refuse[operation]; refused {
		w.WriteHeader(refusal.status)
		_, _ = w.Write([]byte(refusal.body))
		return
	}
	if r.URL.Path == adeIntegrationsPath {
		s.serveAll(w, r, body)
		return
	}
	i := slices.IndexFunc(s.integrations, func(a client.ADEIntegration) bool { return strings.EqualFold(a.ID, id) })
	if i < 0 {
		http.NotFound(w, r)
		return
	}
	s.serveOne(w, operation, i, body)
}

func (s *adeServer) serveAll(w http.ResponseWriter, r *http.Request, body []byte) {
	if r.Method != http.MethodPost {
		answerData(w, s.integrations)
		return
	}
	s.created++
	s.integrations = append(s.integrations, integration(fmt.Sprintf("a%d", s.created), "Example MDM"))
	s.serveOne(w, http.MethodPatch, len(s.integrations)-1, body)
}

func (s *adeServer) serveOne(w http.ResponseWriter, operation string, i int, body []byte) {
	switch operation {
	case http.MethodDelete:
		s.integrations = slices.Delete(s.integrations, i, i+1)
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodPatch:
		changeIntegration(&s.integrations[i], body)
	case "renew":
		s.integrations[i].ServerToken.ExpiresAt = renewedExpiry
	}
	answerData(w, s.integrations[i])
}

// changeIntegration sets the fields that body has. An assignment is replaced whole.
func changeIntegration(integration *client.ADEIntegration, body []byte) {
	var in client.ADEIntegrationInput
	_ = json.Unmarshal(body, &in)
	if in.DeviceAssignment != nil {
		integration.DeviceAssignment = *in.DeviceAssignment
	}
	if in.SupportEmail != nil {
		integration.SupportEmail = in.SupportEmail
	}
	if in.SupportPhone != nil {
		integration.SupportPhone = in.SupportPhone
	}
}

func getIntegration(id string) itemRequest {
	return itemRequest{"GET", adeIntegrationsPath + "/" + id, ""}
}
func postIntegration(body string) itemRequest {
	return itemRequest{"POST", adeIntegrationsPath, body}
}
func patchIntegration(id, body string) itemRequest {
	return itemRequest{"PATCH", adeIntegrationsPath + "/" + id, body}
}
func renewIntegration(id, token string) itemRequest {
	body, _ := json.Marshal(map[string]string{"server_token": token})
	return itemRequest{"POST", adeIntegrationsPath + "/" + id + "/renew", string(body)}
}
func deleteIntegration(id string) itemRequest {
	return itemRequest{"DELETE", adeIntegrationsPath + "/" + id, ""}
}
