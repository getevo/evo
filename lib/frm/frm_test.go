package frm

import (
	"errors"
	"net/url"
	"testing"
)

type item struct {
	Name string
}

type form struct {
	Items  []string
	Arr    [3]string
	Nested []item
	secret string
	hidden string `form:"hid"`
}

func TestDecodeBadIndexNoPanic(t *testing.T) {
	keys := []string{
		"Items[-1]",
		"Arr[-1]",
		"Arr[5]",
		"Items[x]",
		"Items[99999999999999999999]",
		"Items[9223372036854775807]",
		"Items[20000]",
		"Nested[-1].Name",
		"Nested[9223372036854775807].Name",
	}
	for _, k := range keys {
		t.Run(k, func(t *testing.T) {
			var f form
			var err error
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("panic: %v", r)
					}
				}()
				err = Decode(url.Values{k: {"x"}}, &f)
			}()
			var fe *Error
			if !errors.As(err, &fe) {
				t.Fatalf("want *Error, got %v", err)
			}
		})
	}
}

func TestDecodeArrayTooManyValues(t *testing.T) {
	var f form
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panic: %v", r)
			}
		}()
		err = Decode(url.Values{"Arr": {"a", "b", "c", "d"}}, &f)
	}()
	var fe *Error
	if !errors.As(err, &fe) || fe.Code() != ErrCodeArraySize {
		t.Fatalf("want ErrCodeArraySize, got %v", err)
	}
}

func TestDecodeEmptyValuesNoPanic(t *testing.T) {
	var f form
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic: %v", r)
		}
	}()
	if err := Decode(url.Values{"Items[0]": {}}, &f); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeUnexportedField(t *testing.T) {
	// "secret" matches by field name, "hid" by tag name.
	for _, k := range []string{"secret", "hid"} {
		t.Run(k, func(t *testing.T) {
			var f form
			var err error
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("panic: %v", r)
					}
				}()
				err = NewDecoder(&DecoderOptions{TagName: "form"}).Decode(url.Values{k: {"x"}}, &f)
			}()
			var fe *Error
			if !errors.As(err, &fe) || fe.Code() != ErrCodeUnknownField {
				t.Fatalf("want ErrCodeUnknownField, got %v", err)
			}
			if f.secret != "" || f.hidden != "" {
				t.Fatal("unexported field was set")
			}

			dec := NewDecoder(&DecoderOptions{TagName: "form", IgnoreUnknownKeys: true})
			if err := dec.Decode(url.Values{k: {"x"}, "Items[0]": {"a"}}, &f); err != nil {
				t.Fatal(err)
			}
			if f.secret != "" || f.hidden != "" || len(f.Items) != 1 || f.Items[0] != "a" {
				t.Fatalf("unexpected result: %+v", f)
			}
		})
	}
}

func TestDecodeValid(t *testing.T) {
	var f form
	err := Decode(url.Values{
		"Items[1]":       {"b"},
		"Items[0]":       {"a"},
		"Arr[2]":         {"z"},
		"Nested[0].Name": {"n"},
	}, &f)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Items) != 2 || f.Items[0] != "a" || f.Items[1] != "b" || f.Arr[2] != "z" || f.Nested[0].Name != "n" {
		t.Fatalf("unexpected result: %+v", f)
	}

	dec := NewDecoder(&DecoderOptions{MaxSize: 2})
	err = dec.Decode(url.Values{"Items[2]": {"x"}}, &f)
	var fe *Error
	if !errors.As(err, &fe) || fe.Code() != ErrCodeArraySize {
		t.Fatalf("want ErrCodeArraySize, got %v", err)
	}
}
