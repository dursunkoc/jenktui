package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dursunkoc/jenktui/internal/jenkins"
)

func TestPresetCatalogAndParamsNeedAClient(t *testing.T) {
	if jobs, err := presetCatalog(nil, ""); err == nil || jobs != nil {
		t.Fatalf("nil client: %v, %v", jobs, err)
	}
	if defs, err := presetParams(nil, "a/b"); err == nil || defs != nil {
		t.Fatalf("nil client: %v, %v", defs, err)
	}
}

func TestPresetCatalogReturnsJobsOrAnErrorNeverBoth(t *testing.T) {
	f := newFixture(t)
	cl, err := jenkins.New(jenkins.Options{BaseURL: f.URL, Username: "me", Token: testToken})
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := presetCatalog(cl, "")
	if err != nil || len(jobs) == 0 {
		t.Fatalf("good catalog: %d jobs, %v", len(jobs), err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	bad, err := jenkins.New(jenkins.Options{BaseURL: srv.URL, Username: "me", Token: testToken})
	if err != nil {
		t.Fatal(err)
	}
	if jobs, err := presetCatalog(bad, ""); err == nil || jobs != nil {
		t.Fatalf("failing catalog: %v, %v", jobs, err)
	}
}
