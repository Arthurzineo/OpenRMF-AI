package evidences

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func TestEvidenceMutationRoutesUseSpecificCapabilities(t *testing.T) {
	for _, test := range []struct {
		method string
		path   string
		want   auth.Action
	}{
		{http.MethodPost, "/evidences/", auth.Action("evidence.upload")},
		{http.MethodPut, "/evidences/00000000-0000-0000-0000-000000000001", auth.Action("evidence.review")},
		{http.MethodPost, "/evidences/expire", auth.Action("evidence.review")},
		{http.MethodDelete, "/evidences/00000000-0000-0000-0000-000000000001", auth.Action("evidence.delete")},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			var got auth.Action
			router := chi.NewRouter()
			identity := func(next http.Handler) http.Handler { return next }
			capture := func(action auth.Action) func(http.Handler) http.Handler {
				return func(next http.Handler) http.Handler {
					return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						got = action
						w.WriteHeader(http.StatusTeapot)
					})
				}
			}
			Mount(router, NewHandler(nil, 1), identity, identity, capture)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(test.method, test.path, nil))
			if rec.Code != http.StatusTeapot {
				t.Fatalf("status = %d, want route middleware to run", rec.Code)
			}
			if got != test.want {
				t.Fatalf("capability = %q, want %q", got, test.want)
			}
		})
	}
}
