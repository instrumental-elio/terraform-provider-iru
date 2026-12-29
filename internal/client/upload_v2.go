package client

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"syscall"
	"time"
)

// Uploads (API v2, Preview) store a file that a library item then names by ID.

const (
	uploadsPath   = "/api/v2/uploads"
	presignedPost = "s3_presigned_post"
)

// Variables so that tests do not wait.
var (
	uploadPollEvery = 2 * time.Second
	uploadPollLimit = 10 * time.Minute
)

// Upload is an uploaded file. It may have no hash.
type Upload struct {
	ID       string  `json:"id"`
	State    string  `json:"state"`
	FileType string  `json:"file_type"`
	Filename string  `json:"filename"`
	SHA256   *string `json:"sha256"`
	MD5      *string `json:"md5"`
}

// uploadTicket says where to send the bytes. The URL and fields are credentials.
type uploadTicket struct {
	ID     string `json:"id"`
	Upload struct {
		Strategy string            `json:"strategy"`
		URL      string            `json:"url"`
		Fields   map[string]string `json:"fields"`
	} `json:"upload"`
}

// CreateUpload uploads the file at path and waits until Iru has it. Once Iru has
// given the upload an ID, the upload is returned with it even with an error.
func (c *Client) CreateUpload(ctx context.Context, fileType, filename, path string) (*Upload, error) {
	ticket, err := c.requestUpload(ctx, fileType, filename, path)
	if err != nil {
		return nil, fmt.Errorf("creating the upload: %w", err)
	}
	upload, err := c.finishUpload(ctx, ticket, filename, path)
	if err != nil {
		return &Upload{ID: ticket.ID}, fmt.Errorf("upload %s: %w", ticket.ID, err)
	}
	return upload, nil
}

func (c *Client) finishUpload(ctx context.Context, ticket *uploadTicket, filename, path string) (*Upload, error) {
	if err := c.sendUpload(ctx, ticket, filename, path); err != nil {
		return nil, err
	}
	return c.waitForUpload(ctx, ticket.ID)
}

// GetUpload reads one upload.
func (c *Client) GetUpload(ctx context.Context, id string) (*Upload, error) {
	return getV2[Upload](ctx, c, uploadsPath+"/"+url.PathEscape(id))
}

func (c *Client) requestUpload(ctx context.Context, fileType, filename, path string) (*uploadTicket, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"file_type": fileType, "filename": filename, "file_size": info.Size()}
	ticket, err := requestV2[uploadTicket](ctx, c.DoJSON, http.MethodPost, uploadsPath, body)
	if err == nil && ticket.ID == "" {
		err = errNoID
	}
	return ticket, err
}

func (c *Client) sendUpload(ctx context.Context, ticket *uploadTicket, filename, path string) error {
	target := ticket.Upload
	if target.Strategy != presignedPost {
		return fmt.Errorf("iru asks for the upload strategy %q, and the provider supports only %s, "+
			"which takes files up to 5 GB and no Linux packages", target.Strategy, presignedPost)
	}
	if err := c.postFile(ctx, target.URL, target.Fields, filename, path); err != nil {
		return fmt.Errorf("sending the file to storage: %w", withoutCredentials(err))
	}
	return nil
}

// withoutCredentials drops what may quote the upload URL, its host or its fields:
// the body of a storage answer and the text of a transport error.
func withoutCredentials(err error) error {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return fmt.Errorf("storage answered status %d", apiErr.StatusCode)
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return transportCause(urlErr.Err)
	}
	return err
}

// transportCause says what kind of failure err is. The errors of the net and tls
// packages name the host, so only texts known to have none are kept.
func transportCause(err error) error {
	for _, known := range []error{context.Canceled, context.DeadlineExceeded, errSizeChanged} {
		if errors.Is(err, known) {
			return known
		}
	}
	var certificateErr *tls.CertificateVerificationError
	if errors.As(err, &certificateErr) {
		return errors.New("the certificate of the storage host could not be verified")
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return errors.New("looking up the storage host failed")
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno
	}
	return errors.New("the connection to storage failed")
}

func (c *Client) waitForUpload(ctx context.Context, id string) (*Upload, error) {
	ctx, cancel := context.WithTimeout(ctx, uploadPollLimit)
	defer cancel()
	for {
		upload, err := c.GetUpload(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("waiting for the file: %w", err)
		}
		if upload.State == "uploaded" {
			return upload, nil
		}
		if err := wait(ctx, uploadPollEvery); err != nil {
			return nil, fmt.Errorf("still %s: %w", upload.State, err)
		}
	}
}
