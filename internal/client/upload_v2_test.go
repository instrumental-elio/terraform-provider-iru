package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// fastUploadPolls keeps the tests from waiting for the real polling interval.
func fastUploadPolls(t *testing.T) {
	t.Helper()
	every, limit := uploadPollEvery, uploadPollLimit
	uploadPollEvery = time.Millisecond
	t.Cleanup(func() { uploadPollEvery, uploadPollLimit = every, limit })
}

func storageServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

func ticketJSON(strategy, url string) string {
	return `{"data":{"id":"up-1","state":"pending","upload":{"strategy":"` + strategy +
		`","method":"POST","url":"` + url + `","fields":{"key":"secret-key","policy":"secret-policy"}}}}`
}

// formParts returns the name of each part in order, and the file with its name.
func formParts(t *testing.T, r *http.Request) (names []string, filename, content string) {
	t.Helper()
	reader, err := r.MultipartReader()
	if err != nil {
		t.Error(err)
		return nil, "", ""
	}
	for {
		part, err := reader.NextPart()
		if err != nil {
			return names, filename, content
		}
		names = append(names, part.FormName())
		if part.FormName() == "file" {
			b, _ := io.ReadAll(part)
			filename, content = part.FileName(), string(b)
		}
	}
}

// sentForm is what storage received.
type sentForm struct {
	names             []string
	filename, content string
}

// uploadingAPI takes one upload, which is pending on the first read.
func uploadingAPI(t *testing.T, storageURL string, posted *map[string]any, polls *int) *Client {
	t.Helper()
	return newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/v2/uploads":
			_ = json.NewDecoder(r.Body).Decode(posted)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(ticketJSON("s3_presigned_post", storageURL)))
		case "GET /api/v2/uploads/up-1":
			*polls++
			state := []string{"pending", "uploaded"}[min(*polls, 2)-1]
			_, _ = w.Write([]byte(`{"data":{"id":"up-1","state":"` + state +
				`","file_type":"webclip_icon","filename":"logo.png","sha256":null,"md5":"abc"}}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
}

func TestCreateUpload(t *testing.T) {
	fastUploadPolls(t)
	var sent sentForm
	storage := storageServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the Iru token went to storage")
		}
		sent.names, sent.filename, sent.content = formParts(t, r)
		w.WriteHeader(http.StatusNoContent)
	})
	var posted map[string]any
	polls := 0
	c := uploadingAPI(t, storage.URL, &posted, &polls)

	got, err := c.CreateUpload(context.Background(), "webclip_icon", "logo.png", writeTempFile(t, "a.bin", "bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if posted["file_type"] != "webclip_icon" || posted["filename"] != "logo.png" || posted["file_size"] != 5.0 || len(posted) != 3 {
		t.Errorf("POST body = %v", posted)
	}
	if !slices.Equal(sent.names, []string{"key", "policy", "file"}) || sent.filename != "logo.png" || sent.content != "bytes" {
		t.Errorf("form = %+v", sent)
	}
	if polls != 2 || got.ID != "up-1" || got.State != "uploaded" || got.FileType != "webclip_icon" ||
		got.Filename != "logo.png" || got.SHA256 != nil || got.MD5 == nil || *got.MD5 != "abc" {
		t.Errorf("upload = %+v after %d polls", got, polls)
	}
}

// uploadAPI answers the POST with ticket and every GET with a pending upload.
func uploadAPI(t *testing.T, ticket string, onPoll func()) *Client {
	t.Helper()
	return newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(ticket))
			return
		}
		onPoll()
		_, _ = w.Write([]byte(`{"data":{"id":"up-1","state":"pending"}}`))
	}))
}

// expectUploadError checks that the error says want and leaks no credential.
func expectUploadError(t *testing.T, err error, storageURL string, want ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("want an error")
	}
	for _, text := range want {
		if !strings.Contains(err.Error(), text) {
			t.Errorf("error = %q, want %q in it", err, text)
		}
	}
	for _, secret := range []string{storageURL, "secret-key", "secret-policy", "signed-path"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error leaks %q: %q", secret, err)
		}
	}
}

// failingUpload creates an upload that does not finish and returns its error.
func failingUpload(ctx context.Context, t *testing.T, ticket string, onPoll func()) error {
	t.Helper()
	_, err := uploadAPI(t, ticket, onPoll).CreateUpload(ctx, "webclip_icon", "a.bin", writeTempFile(t, "a.bin", "bytes"))
	return err
}

func noPoll(t *testing.T) func() {
	return func() { t.Error("unexpected poll") }
}

func acceptingStorage(t *testing.T) *httptest.Server {
	t.Helper()
	return storageServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
}

// The errors of storage name neither the URL nor what it was sent.
func TestCreateUpload_StorageFailures(t *testing.T) {
	refusing := storageServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<Error><Policy>secret-policy</Policy></Error>`))
	})
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	for name, tc := range map[string]struct{ url, want string }{
		"refuses":     {refusing.URL, "403"},
		"unreachable": {closed.URL, "sending the file"},
	} {
		t.Run(name, func(t *testing.T) {
			ticket := ticketJSON("s3_presigned_post", tc.url+"/signed-path")
			err := failingUpload(context.Background(), t, ticket, noPoll(t))
			expectUploadError(t, err, tc.url, "up-1", tc.want)
		})
	}
}

func TestCreateUpload_UnusableTicket(t *testing.T) {
	storage := acceptingStorage(t)
	ctx := context.Background()
	err := failingUpload(ctx, t, ticketJSON("s3_multipart", storage.URL), noPoll(t))
	expectUploadError(t, err, storage.URL, "up-1", "s3_multipart", "5 GB")
	expectUploadError(t, failingUpload(ctx, t, `{"data":{}}`, noPoll(t)), storage.URL, "no id")
}

func TestCreateUpload_PollingEnds(t *testing.T) {
	fastUploadPolls(t)
	storage := acceptingStorage(t)
	ticket := ticketJSON("s3_presigned_post", storage.URL)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	expectUploadError(t, failingUpload(ctx, t, ticket, cancel), storage.URL, "up-1", "context canceled")

	uploadPollLimit = 20 * time.Millisecond
	err := failingUpload(context.Background(), t, ticket, func() {})
	expectUploadError(t, err, storage.URL, "up-1", "deadline")
}
