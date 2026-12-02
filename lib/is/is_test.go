package is

import (
	"strings"
	"testing"
)

func check(t *testing.T, name string, fn func(string) bool, cases map[string]bool) {
	t.Helper()
	for in, want := range cases {
		if got := fn(in); got != want {
			t.Errorf("%s(%q) = %v, want %v", name, in, got, want)
		}
	}
}

func TestHexadecimal(t *testing.T) {
	check(t, "Hexadecimal", Hexadecimal, map[string]bool{
		"ff": true, "DEADbeef": true, "0": true,
		strings.Repeat("f", 40): true, // longer than int64
		"-ff":                   false, "+ff": false, "0x1f": false, "": false, "xyz": false,
	})
}

func TestUUID(t *testing.T) {
	check(t, "UUID", UUID, map[string]bool{
		"123e4567-e89b-12d3-a456-426614174000": true,
		"123E4567-E89B-12D3-A456-426614174000": true,
		"123e4567-e89b-12d3-a456-42661417400":  false,
		"123e4567xe89b-12d3-a456-426614174000": false,
		"g23e4567-e89b-12d3-a456-426614174000": false,
	})
	check(t, "UUIDv4", UUIDv4, map[string]bool{
		"9B2E4F1A-3C5D-4E6F-A7B8-C9D0E1F2A3B4": true,
		"9b2e4f1a-3c5d-4e6f-a7b8-c9d0e1f2a3b4": true,
		"9b2e4f1a-3c5d-4e6f-c7b8-c9d0e1f2a3b4": false,
	})
	check(t, "UUIDv5", UUIDv5, map[string]bool{
		"9B2E4F1A-3C5D-5E6F-B7B8-C9D0E1F2A3B4": true,
	})
}

func TestCron(t *testing.T) {
	check(t, "Cron", Cron, map[string]bool{
		"* * * * *": true, "*/5 * * * *": true, "0 9-17 * * 1-5": true,
		"0,15,30,45 * * * *": true, "0 0 1 JAN,JUL *": true, "0 0 * * SUN": true,
		"0 0 * * 7": true, "@daily": true, "@hourly": true, "1-10/2 * * * *": true,
		"60 * * * *": false, "* * * *": false, "*/0 * * * *": false, "5-1 * * * *": false,
		"* * * * 8": false, "@never": false, "a * * * *": false, "-1 * * * *": false,
	})
}

func TestRGB(t *testing.T) {
	check(t, "RGBColor", RGBColor, map[string]bool{
		"rgb(0,0,0)": true, "rgb(255, 255, 255)": true, "rgb( 1 , 2 , 3 )": true,
		"rgb(256,0,0)": false, "rgb(0,0)": false, "rgb(0,0,0,0)": false,
		"rgb(01,0,0)": false, "rgb(-1,0,0)": false, "rgb(a,0,0)": false, "rgb(,,)": false,
	})
	check(t, "RGBAColor", RGBAColor, map[string]bool{
		"rgba(0,0,0,0)": true, "rgba(255,255,255,1)": true, "rgba(1,2,3,0.5)": true,
		"rgba(1,2,3,.5)": true, "rgba(1,2,3,50%)": true, "rgba(1,2,3,100%)": true,
		"rgba(1,2,3,1.5)": false, "rgba(1,2,3,101%)": false, "rgba(1,2,3)": false,
		"rgba(1,2,3,255)": false, "rgba(256,2,3,1)": false, "rgba(1,2,3,-1)": false,
	})
}

func TestIPv4IPv6(t *testing.T) {
	check(t, "IPv4", IPv4, map[string]bool{
		"1.2.3.4": true, "::ffff:1.2.3.4": false, "::1": false, "1.2.3": false,
	})
	check(t, "IPv6", IPv6, map[string]bool{
		"::1": true, "2001:db8::1": true, "::ffff:1.2.3.4": true, "1.2.3.4": false,
	})
}

func TestDNSName(t *testing.T) {
	check(t, "DNSName", DNSName, map[string]bool{
		"example.com": true, "a.example.com": true, "localhost": true,
		"example..com": false, "example com": false, "examplexcom": true,
		"exa mple.com": false, "example.com/": false,
	})
}

func TestDataURINoComma(t *testing.T) {
	check(t, "DataURI", DataURI, map[string]bool{
		"data:image/png;base64":          false,
		"data:image/png;base64,aGVsbG8=": true,
	})
}

func TestLatLongNaN(t *testing.T) {
	check(t, "Latitude", Latitude, map[string]bool{"NaN": false, "45.5": true, "91": false})
	check(t, "Longitude", Longitude, map[string]bool{"NaN": false, "-179.9": true, "181": false})
}

func TestSafeHTMLEventHandler(t *testing.T) {
	check(t, "SafeHTML", SafeHTML, map[string]bool{
		`<img src=x onerror =alert(1)>`: false,
		`<img src=x onerror=alert(1)>`:  false,
		"content=plain text":            true,
		"monitor=1":                     true,
	})
}
