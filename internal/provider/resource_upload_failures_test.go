package provider

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// applyCreate creates source and returns the whole answer, identity included.
func applyCreate(ctx context.Context, t *testing.T, tf terraform, source string) *tfprotov6.ApplyResourceChangeResponse {
	t.Helper()
	plan := planUpload(t, tf, noUpload, source)
	expectNoDiagnostics(t, plan.Diagnostics)
	resp, err := tf.server.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
		TypeName: tf.typeName, PriorState: dynamic(t, noUpload),
		PlannedState: plan.PlannedState, Config: dynamic(t, uploadValue(nil, source, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// expectKept checks a failed create that saved the ID, so that Terraform taints it.
func expectKept(t *testing.T, tf terraform, api *uploadServer, resp *tfprotov6.ApplyResourceChangeResponse,
	source, want string) {
	t.Helper()
	sum, err := fileSHA256(source)
	if err != nil {
		t.Fatal(err)
	}
	if got := tf.static(resp.NewState); !got.Equal(uploadValue("up-1", source, sum)) {
		t.Errorf("state = %v, want the id with every value known", got)
	}
	if resp.NewIdentity == nil {
		t.Error("no identity")
	}
	if len(resp.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %v", resp.Diagnostics)
	}
	text := resp.Diagnostics[0].Summary + ": " + resp.Diagnostics[0].Detail
	if !strings.Contains(text, want) {
		t.Errorf("error = %q, want %q in it", text, want)
	}
	storage, err := url.Parse(api.storageURL)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{storage.Host, "signed-path", "secret-policy"} {
		if strings.Contains(text, secret) {
			t.Errorf("error leaks %q: %q", secret, text)
		}
	}
}

func TestUpload_StorageFailureKeepsID(t *testing.T) {
	tf, api := newUploadTerraform(t)
	api.refuse = true
	source := sourceFile(t, "icon.png", "png")
	expectKept(t, tf, api, applyCreate(context.Background(), t, tf, source), source, "status 403")
}

// The context ends while the upload is pending, as at the end of the polling limit.
func TestUpload_PollingTimeoutKeepsID(t *testing.T) {
	tf, api := newUploadTerraform(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api.state, api.onRead = "pending", cancel
	source := sourceFile(t, "icon.png", "png")
	expectKept(t, tf, api, applyCreate(ctx, t, tf, source), source, "context canceled")
}

func TestUpload_HashFromIru(t *testing.T) {
	source := sourceFile(t, "icon.png", "png")
	sum, err := fileSHA256(source)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("same", func(t *testing.T) {
		tf, api := newUploadTerraform(t)
		api.sha256 = strings.ToUpper(sum)
		expectNoDiagnostics(t, applyCreate(context.Background(), t, tf, source).Diagnostics)
	})
	t.Run("other", func(t *testing.T) {
		tf, api := newUploadTerraform(t)
		api.sha256 = strings.Repeat("0", 64)
		resp := applyCreate(context.Background(), t, tf, source)
		expectKept(t, tf, api, resp, source, "changed while it was uploaded")
	})
}

func TestUpload_ReadDetached(t *testing.T) {
	tf, api := newUploadTerraform(t)
	state := createUpload(t, tf, sourceFile(t, "icon.png", "png"))
	for _, tc := range []struct {
		fileType, state string
		removed         bool
	}{
		{"library_item_icon", "detached", true},
		{"library_item_icon", "pending", false},
		{"library_item_icon", "uploaded", false},
		{"library_item_icon", "attached", false},
		{"webclip_icon", "detached", false},
	} {
		api.state = tc.state
		prior := with(t, state, "file_type", tc.fileType)
		read, diags := tf.read(prior)
		expectNoDiagnostics(t, diags)
		want := prior
		if tc.removed {
			want = tftypes.NewValue(uploadObject, nil)
		}
		if !read.Equal(want) {
			t.Errorf("%s %s: read %v, want %v", tc.state, tc.fileType, read, want)
		}
	}
}
