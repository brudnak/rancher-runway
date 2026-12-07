package imagelookup

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

func TestInspectReportsTheResolvedManifestAndConfirmedPlatform(t *testing.T) {
	handler := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	transport := imageLookupTestRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		// Match the server-side request contract for empty registry upload requests.
		request = request.Clone(request.Context())
		if request.Body == nil {
			request.Body = http.NoBody
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		response := recorder.Result()
		response.Request = request
		return response, nil
	})
	service := &Service{transport: transport, keychain: imageLookupAnonymousTestKeychain{}, allowHTTP: true}
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	image := newImageLookupFixtureImage(t, "arm64", "", created, nil)
	different := newImageLookupFixtureImage(t, "arm64", "", created.Add(time.Minute), nil)
	conflicting := newImageLookupFixtureImage(t, "arm64", "v9", created, nil)
	entry := func(image mutate.Appendable, variant string) mutate.IndexAddendum {
		return mutate.IndexAddendum{Add: image, Descriptor: v1.Descriptor{Platform: &v1.Platform{
			OS: "linux", Architecture: "arm64", Variant: variant,
		}}}
	}
	index := func(entries ...mutate.IndexAddendum) v1.ImageIndex {
		return mutate.IndexMediaType(mutate.AppendManifests(empty.Index, entries...), types.OCIImageIndex)
	}
	for _, test := range []struct {
		tag      string
		index    v1.ImageIndex
		leaf     v1.Image
		platform string
	}{
		{"generic-v8", index(entry(image, "v8")), image, "linux/arm64/v8"},
		{"generic-v9", index(entry(different, "v9")), different, "linux/arm64/v9"},
		{"nested", index(entry(index(entry(image, "v8")), "v8")), image, ""},
		{"duplicate", index(entry(image, "v8"), entry(image, "v9")), image, ""},
		{"conflict", index(entry(conflicting, "v8"), entry(different, "v9")), conflicting, ""},
	} {
		t.Run(test.tag, func(t *testing.T) {
			ref, err := name.NewTag("localhost:5000/rancher/rancher:"+test.tag, name.Insecure)
			if err != nil {
				t.Fatal(err)
			}
			if err = remote.WriteIndex(ref, test.index, remote.WithTransport(transport)); err != nil {
				t.Fatal(err)
			}
			report, err := service.Inspect(context.Background(), InspectRequest{Reference: ref.Name(), Platform: "linux/arm64"})
			if err != nil {
				t.Fatal(err)
			}
			expected, err := test.leaf.Digest()
			if err != nil {
				t.Fatal(err)
			}
			if report.SelectedManifestDigest != expected.String() || report.SelectedPlatform != test.platform {
				t.Errorf("observed manifest %s on %q, want %s on %q", report.SelectedManifestDigest, report.SelectedPlatform, expected, test.platform)
			}
		})
	}
}
