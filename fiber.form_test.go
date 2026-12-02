package evo

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

// TestFormMalformedMultipart sends multipart requests with a bad or missing
// boundary. Form() and BodyParser() must return an error, not panic.
func TestFormMalformedMultipart(t *testing.T) {
	a := newTestApp()
	a.Post("/form", func(c fiber.Ctx) error {
		if _, err := Upgrade(c).Form(); err != nil {
			return c.SendStatus(fiber.StatusBadRequest)
		}
		return c.SendStatus(fiber.StatusOK)
	})
	a.Post("/parse", func(c fiber.Ctx) error {
		var out struct {
			Name string `json:"name"`
		}
		if err := Upgrade(c).BodyParser(&out); err != nil {
			return c.SendStatus(fiber.StatusBadRequest)
		}
		return c.SendStatus(fiber.StatusOK)
	})

	for _, path := range []string{"/form", "/parse"} {
		for _, ct := range []string{
			"multipart/form-data",            // missing boundary
			"multipart/form-data; boundary=", // empty boundary
		} {
			req := httptest.NewRequest("POST", path, strings.NewReader("this is not multipart"))
			req.Header.Set("Content-Type", ct)
			resp, err := a.Test(req)
			if err != nil {
				t.Fatalf("%s %q: %v", path, ct, err)
			}
			if resp.StatusCode != fiber.StatusBadRequest {
				t.Errorf("%s %q: want 400, got %d", path, ct, resp.StatusCode)
			}
		}
	}
}
