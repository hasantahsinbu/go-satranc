package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go-satranc/internal/rating"
	"go-satranc/internal/storage"
)

func TestRatingServicePersistsPerUserAndVariant(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	accounts := NewAccountService(store, NewSessionManager(store))
	alice, _, err := accounts.Register("alice", "password123", "")
	if err != nil {
		t.Fatal(err)
	}
	bob, _, err := accounts.Register("bob", "password123", "")
	if err != nil {
		t.Fatal(err)
	}
	svc := NewRatingService(store)
	before := svc.Get(alice.ID, "standard")
	if before.Rating != 1500 || before.Deviation != 350 {
		t.Fatalf("bad provisional rating: %+v", before)
	}
	svc.Record(alice.ID, "standard", rating.Outcome{Opponent: before, Score: 1})
	svc.Record(alice.ID, "atomic", rating.Outcome{Opponent: before, Score: 0})
	standard := svc.Get(alice.ID, "standard")
	atomic := svc.Get(alice.ID, "atomic")
	if standard.Rating <= 1500 || atomic.Rating >= 1500 {
		t.Fatalf("variant ratings not independent: standard=%+v atomic=%+v", standard, atomic)
	}
	if got := svc.Get(bob.ID, "standard"); got.Rating != 1500 {
		t.Fatalf("rating leaked across users: %+v", got)
	}
	store.Close()

	reopened, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restored := NewRatingService(reopened).Get(alice.ID, "standard")
	if restored.Rating != standard.Rating || restored.Deviation != standard.Deviation {
		t.Fatalf("rating not persisted: got %+v want %+v", restored, standard)
	}
}

func TestRatingsAPIExposure(t *testing.T) {
	srv, mgr, store := authServer(t, t.TempDir())
	defer srv.Close()
	defer store.Close()

	reg := authRequest(t, srv.Config.Handler, "/api/auth/register", `{"username":"carol","password":"password123"}`)
	var auth AuthResponse
	if err := json.Unmarshal(reg.Body.Bytes(), &auth); err != nil {
		t.Fatal(err)
	}
	token := authToken(t, reg)
	mgr.Ratings().Record(auth.User.ID, "chess960", rating.Outcome{Opponent: rating.New(), Score: 1})

	me := authRequest(t, srv.Config.Handler, "/api/ratings/me", `{"token":"`+token+`"}`)
	if me.Code != http.StatusOK {
		t.Fatalf("me ratings status %d: %s", me.Code, me.Body.String())
	}
	var own RatingsResponse
	if err := json.Unmarshal(me.Body.Bytes(), &own); err != nil {
		t.Fatal(err)
	}
	if !own.OK || len(own.Ratings) != 7 || own.UserID != auth.User.ID || own.Username != "carol" {
		t.Fatalf("bad own ratings: %+v", own)
	}
	seen := map[string]bool{}
	for _, r := range own.Ratings {
		seen[r.Variant] = true
		if r.Rating < 1 || r.Deviation < 1 {
			t.Fatalf("bad rating row: %+v", r)
		}
	}
	for _, v := range []string{"standard", "chess960", "threecheck", "koth", "atomic", "crazyhouse", "antichess"} {
		if !seen[v] {
			t.Fatalf("missing variant %s in %+v", v, own.Ratings)
		}
	}
	for _, secret := range []string{"password", "email", "hash"} {
		if containsFold(me.Body.String(), secret) {
			t.Fatalf("ratings response leaked %q: %s", secret, me.Body.String())
		}
	}

	pubReq, err := http.NewRequest(http.MethodGet, srv.URL+"/api/ratings?userId="+auth.User.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	pubResp, err := http.DefaultClient.Do(pubReq)
	if err != nil {
		t.Fatal(err)
	}
	defer pubResp.Body.Close()
	var pub RatingsResponse
	if err := json.NewDecoder(pubResp.Body).Decode(&pub); err != nil {
		t.Fatal(err)
	}
	if pubResp.StatusCode != http.StatusOK || !pub.OK || len(pub.Ratings) != 7 {
		t.Fatalf("bad public ratings: %d %+v", pubResp.StatusCode, pub)
	}
	missing := authRequest(t, srv.Config.Handler, "/api/ratings/me", `{"token":""}`)
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous ratings status %d", missing.Code)
	}
}

func containsFold(s, sub string) bool {
	s, sub = strings.ToLower(s), strings.ToLower(sub)
	return len(sub) > 0 && strings.Contains(s, sub)
}
