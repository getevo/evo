package evo

import (
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
)

type writeRespStruct struct {
	Name string `json:"name"`
}

type ptrErr struct{}

func (e *ptrErr) Error() string { return "ptr err" }

// writeResp runs WriteResponse(args...) in a handler and returns status and body.
func writeResp(t *testing.T, args ...any) (int, string) {
	t.Helper()
	a := newTestApp()
	a.Get("/", func(ctx fiber.Ctx) error {
		Upgrade(ctx).WriteResponse(args...)
		return nil
	})
	resp, err := a.Test(httptest.NewRequest("GET", "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestWriteResponseIntKinds(t *testing.T) {
	tests := []struct {
		name string
		in   any
	}{
		{"int16", int16(7)},
		{"int32", int32(7)},
		{"int64", int64(7)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := writeResp(t, tt.in)
			if code != 200 || body != `{"success":true,"data":7}` {
				t.Fatalf("got %d %s", code, body)
			}
		})
	}
}

func TestWriteResponseNilPointer(t *testing.T) {
	tests := []struct {
		name string
		in   any
	}{
		{"nil struct pointer", (*writeRespStruct)(nil)},
		{"nil error pointer", (*ptrErr)(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := writeResp(t, tt.in)
			if code != 200 || body != `{"success":true,"data":null}` {
				t.Fatalf("got %d %s", code, body)
			}
		})
	}
}

func TestWriteResponseStructAndError(t *testing.T) {
	code, body := writeResp(t, &writeRespStruct{Name: "x"})
	if code != 200 || body != `{"success":true,"data":{"name":"x"}}` {
		t.Fatalf("struct: got %d %s", code, body)
	}
	code, body = writeResp(t, &ptrErr{})
	if code != 400 || body != `{"success":false,"errors":["ptr err"]}` {
		t.Fatalf("error: got %d %s", code, body)
	}
}
