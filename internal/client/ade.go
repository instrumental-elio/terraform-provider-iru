package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// Automated Device Enrollment (ADE) of API v2 (Preview).

const adeIntegrationsPath = "/api/v2/ade-integrations"

// DeviceAssignment says how a device gets its blueprint. BlueprintID is set only with the
// mode blueprint. Iru replaces the whole object.
type DeviceAssignment struct {
	Mode        string  `json:"mode"`
	BlueprintID *string `json:"blueprint_id,omitempty"`
}

// ADEIntegration is the connection to an MDM server of Apple Business Manager. Iru never
// returns its server token.
type ADEIntegration struct {
	ID               string           `json:"id"`
	DeviceAssignment DeviceAssignment `json:"device_assignment"`
	SupportEmail     *string          `json:"support_email"`
	SupportPhone     *string          `json:"support_phone"`
	Apple            ADEAppleServer   `json:"apple"`
	ServerToken      ADEServerToken   `json:"server_token"`
}

// ADEAppleServer is the MDM server as Apple reports it.
type ADEAppleServer struct {
	ServerName *string `json:"server_name"`
}

// ADEServerToken describes the current server token.
type ADEServerToken struct {
	ExpiresAt string `json:"expires_at"`
}

// ADEIntegrationInput holds the settings of an integration. It omits nil fields.
type ADEIntegrationInput struct {
	DeviceAssignment *DeviceAssignment `json:"device_assignment,omitempty"`
	SupportEmail     *string           `json:"support_email,omitempty"`
	SupportPhone     *string           `json:"support_phone,omitempty"`
}

func adeIntegrationPath(id string) string {
	return adeIntegrationsPath + "/" + url.PathEscape(id)
}

// ListADEIntegrations returns every integration.
func (c *Client) ListADEIntegrations(ctx context.Context) ([]ADEIntegration, error) {
	return listV2[ADEIntegration](ctx, c, adeIntegrationsPath, nil)
}

// CreateADEIntegration connects the MDM server that serverToken, a file in base64, is for.
// The returned integration always has an ID.
func (c *Client) CreateADEIntegration(ctx context.Context, serverToken string, in ADEIntegrationInput) (*ADEIntegration, error) {
	body := struct {
		ADEIntegrationInput
		ServerToken string `json:"server_token"`
	}{in, serverToken}
	return createV2(ctx, c, adeIntegrationsPath, "ADE integration", body,
		func(integration *ADEIntegration) string { return integration.ID })
}

// GetADEIntegration reads one integration.
func (c *Client) GetADEIntegration(ctx context.Context, id string) (*ADEIntegration, error) {
	return getV2[ADEIntegration](ctx, c, adeIntegrationPath(id))
}

// UpdateADEIntegration changes the fields set in in and leaves the others as they are.
func (c *Client) UpdateADEIntegration(ctx context.Context, id string, in ADEIntegrationInput) (*ADEIntegration, error) {
	return requestV2[ADEIntegration](ctx, c.DoJSON, http.MethodPatch, adeIntegrationPath(id), in)
}

// RenewADEIntegration replaces the server token with another one for the same MDM server.
// A renewal that Iru may have applied is not sent again.
func (c *Client) RenewADEIntegration(ctx context.Context, id, serverToken string) (*ADEIntegration, error) {
	body := map[string]string{"server_token": serverToken}
	integration, err := requestV2[ADEIntegration](ctx, c.DoJSON, http.MethodPost, adeIntegrationPath(id)+"/renew", body)
	if err == nil && integration.ID == "" {
		err = errNoID
	}
	if isUnusableAnswer(err) {
		return nil, fmt.Errorf("the ADE integration may have the new server token, so check Iru before applying again: %w", err)
	}
	return integration, err
}

// DeleteADEIntegration disconnects an integration. Iru refuses it while a library item or
// a rule needs the integration.
func (c *Client) DeleteADEIntegration(ctx context.Context, id string) error {
	return c.DoJSON(ctx, http.MethodDelete, adeIntegrationPath(id), nil, nil)
}
