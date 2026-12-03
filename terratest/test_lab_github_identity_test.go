package test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTestLabGitHubRepositoryFollowsVerifiedAccount(t *testing.T) {
	for _, action := range []string{"github-status", "github-poll"} {
		for _, tc := range []struct {
			login      string
			retainRepo bool
		}{{"second", false}, {"FIRST", true}} {
			t.Run(action+"/"+tc.login, func(t *testing.T) {
				s := testLabFixture(t)
				s.library.GitHub = testLabGitHub{Login: "first", Repository: "org/workspace", CreatedRepository: true, RepositoryStatus: "Connected"}
				s.credential.AccessToken = "fixture-token"
				s.device = testLabDevice{DeviceCode: "fixture-code", ExpiresAt: time.Now().Add(time.Minute)}
				s.client = &http.Client{Transport: testLabRoundTrip(func(r *http.Request) (*http.Response, error) {
					var body string
					switch r.Method + " " + r.URL.Path {
					case "POST /login/oauth/access_token":
						body = `{"access_token":"fixture-token"}`
					case "GET /user":
						body = fmt.Sprintf(`{"login":%q}`, tc.login)
					case "GET /repos/org/workspace":
						if !tc.retainRepo {
							t.Fatal("verified the previous account's repository after switching accounts")
						}
						body = `{"private":true,"full_name":"org/workspace"}`
					default:
						t.Fatalf("unexpected request: %s %s", r.Method, r.URL)
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
				})}
				if _, err := s.githubAction(context.Background(), testLabRequest{Action: action}); err != nil {
					t.Fatal(err)
				}
				want := testLabGitHub{Login: tc.login, Connected: true}
				if tc.retainRepo {
					want.Repository, want.CreatedRepository, want.RepositoryStatus = "org/workspace", true, "Connected"
				}
				if s.library.GitHub != want {
					t.Fatalf("got %+v, want %+v", s.library.GitHub, want)
				}
			})
		}
	}
}
