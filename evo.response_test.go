package evo

import (
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/getevo/evo/v2/lib/outcome"
	"github.com/gofiber/fiber/v3"
)

// runHandler runs fn in a handler and returns the response and body.
func runHandler(t *testing.T, fn func(r *Request)) (*nethttp.Response, string) {
	t.Helper()
	a := newTestApp()
	a.Get("/", func(ctx fiber.Ctx) error {
		fn(Upgrade(ctx))
		return nil
	})
	resp, err := a.Test(httptest.NewRequest("GET", "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestOnResponseModifiesBody(t *testing.T) {
	_, body := runHandler(t, func(r *Request) {
		r.OnResponse(func(b []byte) []byte { return append([]byte("X"), b...) })
		r.Write("hello")
	})
	if body != "Xhello" {
		t.Fatalf("hook result ignored: got %q", body)
	}
}

func TestOutcomeRedirectKeepsHeaders(t *testing.T) {
	resp, _ := runHandler(t, func(r *Request) {
		r.WriteResponse(outcome.Redirect("/next").Header("X-Test", "1"))
	})
	if resp.StatusCode != 307 || resp.Header.Get("Location") != "/next" {
		t.Fatalf("got %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp.Header.Get("X-Test") != "1" {
		t.Fatalf("header lost on redirect")
	}
}

func TestOutcomeRedirectDefaultStatus(t *testing.T) {
	resp, _ := runHandler(t, func(r *Request) {
		r.WriteResponse(&outcome.Response{RedirectURL: "/next"})
	})
	if resp.StatusCode != 307 || resp.Header.Get("Location") != "/next" {
		t.Fatalf("got %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestOutcomeErrorKeepsExplicitStatus(t *testing.T) {
	resp, body := runHandler(t, func(r *Request) {
		r.WriteResponse(new(outcome.Response).Error("bad", 422))
	})
	if resp.StatusCode != 422 || body != "bad" {
		t.Fatalf("got %d %q", resp.StatusCode, body)
	}
	resp, _ = runHandler(t, func(r *Request) {
		r.WriteResponse(&outcome.Response{Errors: []string{"x"}})
	})
	if resp.StatusCode != 400 {
		t.Fatalf("no status: want 400, got %d", resp.StatusCode)
	}
}

func TestOutcomeStructDataIsJSON(t *testing.T) {
	_, body := runHandler(t, func(r *Request) {
		r.WriteResponse(&outcome.Response{Data: map[string]int{"a": 1}})
	})
	if body != `{"a":1}` {
		t.Fatalf("got %q", body)
	}
}

func TestRequestErrorSetsSuccessFalse(t *testing.T) {
	resp, body := runHandler(t, func(r *Request) {
		r.Error("boom")
	})
	if resp.StatusCode != 400 || body != `{"success":false,"errors":["boom"]}` {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
}

func TestOnResponseNilKeepsBody(t *testing.T) {
	_, body := runHandler(t, func(r *Request) {
		r.OnResponse(func(b []byte) []byte { return nil })
		r.Write("hello")
	})
	if body != "hello" {
		t.Fatalf("nil hook result should keep body: got %q", body)
	}
}
