package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func TestPositionRankHTTP(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	create := func(form url.Values) *httptest.ResponseRecorder {
		req := tagFormRequest(http.MethodPost, "/management/positions/new", form)
		req = addTestUser(req, admin, "csrf-token")
		rec := httptest.NewRecorder()
		h.positionCreate(rec, req)

		return rec
	}

	rec := create(url.Values{"name": {"Директор"}, "rank": {"5"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create with rank status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	positions, err := h.store.Positions(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	var director domain.Position
	for _, position := range positions {
		if position.Name == "Директор" {
			director = position
		}
	}
	if director.ID == 0 || director.Rank != 5 {
		t.Fatalf("created position = %+v, want rank 5", director)
	}

	rec = create(url.Values{"name": {"Стажёр"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create default rank status = %d, want 303", rec.Code)
	}
	positions, err = h.store.Positions(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	var intern domain.Position
	for _, position := range positions {
		if position.Name == "Стажёр" {
			intern = position
		}
	}
	if intern.ID == 0 || intern.Rank != domain.PositionRankDefault {
		t.Fatalf("default rank position = %+v, want rank %d", intern, domain.PositionRankDefault)
	}

	for _, raw := range []string{"0", "10000", "abc", "-1"} {
		rec = create(url.Values{"name": {"Плохая"}, "rank": {raw}})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("rank %q status = %d, want 400", raw, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), msgPositionRankInvalid) {
			t.Errorf("rank %q response lacks validation message", raw)
		}
	}

	editReq := httptest.NewRequest(
		http.MethodGet, "/management/positions/"+strconv.Itoa(director.ID)+"/edit", nil,
	)
	editReq.SetPathValue("id", strconv.Itoa(director.ID))
	editReq = addTestUser(editReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.positionEdit(rec, editReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit form status = %d, want 200", rec.Code)
	}
	for _, fragment := range []string{`name="rank"`, `value="5"`, "Ранг должности"} {
		if !strings.Contains(rec.Body.String(), fragment) {
			t.Errorf("edit form does not contain %q", fragment)
		}
	}

	update := func(rank string) *httptest.ResponseRecorder {
		req := tagFormRequest(
			http.MethodPost,
			"/management/positions/"+strconv.Itoa(director.ID)+"/edit",
			url.Values{"name": {"Генеральный директор"}, "rank": {rank}},
		)
		req.SetPathValue("id", strconv.Itoa(director.ID))
		req = addTestUser(req, admin, "csrf-token")
		rec := httptest.NewRecorder()
		h.positionUpdate(rec, req)

		return rec
	}

	rec = update("10000")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), msgPositionRankInvalid) {
		t.Fatalf("invalid update status = %d, want 400 with message", rec.Code)
	}
	rec = update("1")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("valid update status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	positions, err = h.store.Positions(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) < 2 || positions[0].ID != director.ID ||
		positions[0].Name != "Генеральный директор" || positions[0].Rank != 1 {
		t.Fatalf("positions after update = %+v", positions)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/management/positions", nil)
	listReq = addTestUser(listReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.positionsList(rec, listReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	body := rec.Body.String()
	directorPos := strings.Index(body, "Генеральный директор")
	internPos := strings.Index(body, "Стажёр")
	if directorPos == -1 || internPos == -1 || directorPos > internPos {
		t.Errorf("positions list must be ordered by rank: director=%d intern=%d", directorPos, internPos)
	}
}
