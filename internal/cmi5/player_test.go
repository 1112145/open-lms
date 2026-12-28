package cmi5

import (
	"os"
	"strconv"
	"testing"

	"github.com/1112145/open-lms/internal/config"
	"github.com/google/uuid"
)

// Optional integration with an isolated player, a test LRS and a pre-imported
// course whose first AU launches an absolute HTTPS URL.
func TestCatapult(t *testing.T) {
	endpoint := os.Getenv("TEST_CATAPULT")
	if endpoint == "" {
		t.Skip("set TEST_CATAPULT for a local CATAPULT server")
	}
	tenant, err := strconv.ParseInt(os.Getenv("CMI5_TENANT"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Connect(t.Context(), config.Catapult{URL: endpoint, User: os.Getenv("CMI5_KEY"), Password: os.Getenv("CMI5_SECRET"), Tenant: tenant})
	if err != nil {
		t.Fatal(err)
	}
	reg := uuid.NewString()
	if _, err := p.Launch(t.Context(), os.Getenv("TEST_UNIT"), 0, reg, "https://lms.example.org", "student"); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Satisfied(t.Context(), reg); err != nil {
		t.Fatal(err)
	}
}
