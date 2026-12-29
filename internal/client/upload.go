package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
)

// UploadTarget is the presigned S3 POST returned by the ipa-app upload
// endpoint.
type UploadTarget struct {
	PostURL  string            `json:"post_url"`
	PostData map[string]string `json:"post_data"`
	FileKey  string            `json:"file_key"`
}

// UploadFile streams the file at path to a presigned S3 POST. The policy fields go
// first and the file last, as S3 requires. The request carries no Iru credentials.
func (c *Client) UploadFile(ctx context.Context, t UploadTarget, path string) error {
	return c.postFile(ctx, t.PostURL, t.PostData, filepath.Base(path), path)
}

// postFile is UploadFile with a chosen file name. S3 rejects chunked POSTs, so the
// body length is computed up front instead of buffering the whole file.
func (c *Client) postFile(ctx context.Context, url string, fields map[string]string, filename, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("opening upload file: %w", err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("reading upload file: %w", err)
	}
	head, tail, contentType, err := formAround(fields, filename)
	if err != nil {
		return fmt.Errorf("building upload form: %w", err)
	}

	body := io.MultiReader(bytes.NewReader(head), &sizedReader{f, info.Size()}, bytes.NewReader(tail))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return fmt.Errorf("building upload request: %w", err)
	}
	req.ContentLength = int64(len(head)) + info.Size() + int64(len(tail))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", c.userAgent)
	return c.sendForm(req)
}

var errSizeChanged = errors.New("the file could not be sent completely, because its size changed meanwhile")

// sizedReader fails when Reader has more or fewer bytes than left.
type sizedReader struct {
	io.Reader
	left int64
}

func (r *sizedReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.left -= int64(n)
	if r.left < 0 || (err == io.EOF && r.left > 0) {
		return 0, errSizeChanged
	}
	return n, err
}

// formAround returns the parts of a multipart form that go before and after the
// bytes of the file.
func formAround(fields map[string]string, filename string) (head, tail []byte, contentType string, err error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		if err := mw.WriteField(k, fields[k]); err != nil {
			return nil, nil, "", err
		}
	}
	if _, err := mw.CreateFormFile("file", filename); err != nil {
		return nil, nil, "", err
	}
	tail = []byte("\r\n--" + mw.Boundary() + "--\r\n")
	return buf.Bytes(), tail, mw.FormDataContentType(), nil
}

func (c *Client) sendForm(req *http.Request) error {
	resp, err := c.uploadClient.Do(req)
	if err != nil {
		return fmt.Errorf("uploading file: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &APIError{StatusCode: resp.StatusCode, Body: string(b)}
	}
	return nil
}
