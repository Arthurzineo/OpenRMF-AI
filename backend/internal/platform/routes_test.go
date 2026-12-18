package platform

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestPublicInvitationRejectsOversizedBodyBeforeDatabase(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, NewHandler(NewService(nil)), func(next http.Handler) http.Handler { return next }, nil)
	request := httptest.NewRequest(http.MethodPost, "/invitations/accept", strings.NewReader(`{"token":"`+strings.Repeat("a", 9000)+`"}`))
	record := httptest.NewRecorder()
	r.ServeHTTP(record, request)
	if record.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized invitation status=%d body=%s", record.Code, record.Body.String())
	}
}

func TestPlatformPaginationRejectsOffsetOverflow(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/platform/organizations?page="+strconv.Itoa(math.MaxInt), nil)
	w := httptest.NewRecorder()
	if _, ok := platformPagination(w, r); ok || w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("overflow page accepted: ok=%t status=%d", ok, w.Code)
	}
}
