package validation

import (
	"context"
	"fmt"
	"github.com/getevo/evo/v2/lib/db"
	scm "github.com/getevo/evo/v2/lib/db/schema"
	"github.com/getevo/evo/v2/lib/generic"
	"github.com/getevo/evo/v2/lib/is"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"math"
	"net"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var DBValidators = map[*regexp.Regexp]func(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error{
	regexp.MustCompile("^unique$"):                uniqueValidator,
	regexp.MustCompile("^unique:(.+)$"):           uniqueColumnsValidator,
	regexp.MustCompile("^fk$"):                    foreignKeyValidator,
	regexp.MustCompile("^enum$"):                  enumValidator,
	regexp.MustCompile(`^before\((\w+)\)$`):       beforeValidator,
	regexp.MustCompile(`^after\((\w+)\)$`):        afterValidator,
	regexp.MustCompile(`^confirmed$`):             confirmedValidator,
	regexp.MustCompile(`^same\((\w+)\)$`):         sameValidator,
	regexp.MustCompile(`^different\((\w+)\)$`):    differentValidator,
	regexp.MustCompile(`^gt[-_]?field\((\w+)\)$`): gtFieldValidator,
	regexp.MustCompile(`^gte[-_]?field\((\w+)\)$`): gteFieldValidator,
	regexp.MustCompile(`^lt[-_]?field\((\w+)\)$`):  ltFieldValidator,
	regexp.MustCompile(`^lte[-_]?field\((\w+)\)$`): lteFieldValidator,
}

func uniqueColumnsValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	var columns = strings.Split(match[1], "|")
	var model = db.Table(stmt.Table)
	var columnDbName []string
	for _, item := range stmt.Schema.Fields {
		for _, column := range columns {
			if item.DBName == column || item.Name == column {
				dst, zero := item.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))
				if zero {
					return nil
				}
				model = model.Where("`"+item.DBName+"` = ?", dst)
				columnDbName = append(columnDbName, item.DBName)
			}
		}
	}
	of, zero := stmt.Schema.PrioritizedPrimaryField.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))
	if !zero {
		model = model.Where(stmt.Schema.PrioritizedPrimaryField.DBName+" != ?", of)
	}
	var c int64
	model.Count(&c)
	if c > 0 {
		return fmt.Errorf("duplicate value for %s", strings.Join(columnDbName, ","))
	}
	return nil
}

var Validators = map[*regexp.Regexp]func(match []string, value *generic.Value) error{
	regexp.MustCompile("(?i)^text$"):                              textValidator,
	regexp.MustCompile("(?i)^slug$"):                              slugValidator,
	regexp.MustCompile("(?i)^name$"):                              nameValidator,
	regexp.MustCompile("(?i)^alpha$"):                             alphaValidator,
	regexp.MustCompile("(?i)^latin$"):                             latinValidator,
	regexp.MustCompile("(?i)^name$"):                              nameValidator,
	regexp.MustCompile("(?i)^digit$"):                             digitValidator,
	regexp.MustCompile("(?i)^alphanumeric$"):                      alphaNumericValidator,
	regexp.MustCompile("(?i)^required$"):                          requiredValidator,
	regexp.MustCompile("(?i)^email$"):                             emailValidator,
	regexp.MustCompile(`(?i)^regex\((.*)\)$`):                     regexValidator,
	regexp.MustCompile(`(?i)^len(>|<|<=|>=|==|!=|<>|=)(\d+)$`):    lenValidator,
	regexp.MustCompile(`(?i)^(>|<|<=|>=|==|!=|<>|=)([+\-]?\d+)$`): numericalValidator,
	regexp.MustCompile(`(?i)^([+\-]?)int$`):                       intValidator,
	regexp.MustCompile(`(?i)^([+\-]?)float$`):                     floatValidator,
	regexp.MustCompile(`(?i)^password\((.*)\)$`):                  passwordValidator,
	regexp.MustCompile(`(?i)^domain$`):                            domainValidator,
	regexp.MustCompile(`(?i)^url$`):                               urlValidator,
	regexp.MustCompile(`(?i)^ip(v?4)?$`):                          ip4Validator,
	regexp.MustCompile(`(?i)^ipv?6$`):                             ip6Validator,
	regexp.MustCompile(`(?i)^cidr$`):                              cidrValidator,
	regexp.MustCompile(`(?i)^mac$`):                               macValidator,
	regexp.MustCompile(`(?i)^date$`):                              dateValidator,
	regexp.MustCompile(`(?i)^longitude`):                          longitudeValidator,
	regexp.MustCompile(`(?i)^latitude`):                           latitudeValidator,
	regexp.MustCompile(`(?i)^port$`):                              portValidator,
	regexp.MustCompile(`(?i)^json$`):                              jsonValidator,
	regexp.MustCompile(`(?i)^ISBN$`):                              isbnValidator,
	regexp.MustCompile(`(?i)^ISBN10$`):                            isbn10Validator,
	regexp.MustCompile(`(?i)^ISBN13$`):                            isbn13Validator,
	regexp.MustCompile(`(?i)^credit[-_]?card$`):                   creditCardValidator,
	regexp.MustCompile(`(?i)^uuid$`):                              uuidValidator,
	regexp.MustCompile(`(?i)^upperCase$`):                         upperCaseValidator,
	regexp.MustCompile(`(?i)^lowerCase$`):                         lowerCaseValidator,
	regexp.MustCompile(`(?i)^rgb[-_]?color$`):                     _RGBColorValidator,
	regexp.MustCompile(`(?i)^rgba[-_]?color$`):                    _RGBAColorValidator,
	regexp.MustCompile(`(?i)^hex[-_]?color$`):                     _HEXColorValidator,
	regexp.MustCompile(`(?i)^hex$`):                               _HEXValidator,
	regexp.MustCompile(`(?i)^country[-_]?alpha[-_]?2$`):           _CountryAlpha2Validator,
	regexp.MustCompile(`(?i)^country[-_]?alpha[-_]?3`):            _CountryAlpha3Validator,
	regexp.MustCompile(`(?i)^btc[-_]?address`):                    _BTCAddressValidator,
	regexp.MustCompile(`(?i)^eth[-_]?address`):                    _ETHAddressValidator,
	regexp.MustCompile(`(?i)^cron`):                               cronValidator,
	regexp.MustCompile(`(?i)^duration`):                           durationValidator,
	regexp.MustCompile(`(?i)^time$`):                              timestampValidator,
	regexp.MustCompile(`(?i)^(unix[-_]?timestamp|unix[-_]?ts)$`):  unixTimestampValidator,
	regexp.MustCompile(`(?i)^timezone$`):                          timezoneValidator,
	regexp.MustCompile(`(?i)^e164$`):                              e164Validator,
	regexp.MustCompile(`(?i)^safe[-_]?html`):                      safeHTMLValidator,
	regexp.MustCompile(`(?i)^no[-_]?html$`):                       noHTMLValidator,
	regexp.MustCompile(`(?i)^phone$`):                             phoneValidator,
	regexp.MustCompile(`(?i)^in\((.+)\)$`):                       inValidator,
	regexp.MustCompile(`(?i)^not[-_]?in\((.+)\)$`):               notInValidator,
	regexp.MustCompile(`(?i)^contains\((.+)\)$`):                 containsValidator,
	regexp.MustCompile(`(?i)^not[-_]?contains\((.+)\)$`):         notContainsValidator,
	regexp.MustCompile(`(?i)^starts[-_]?with\((.+)\)$`):          startsWithValidator,
	regexp.MustCompile(`(?i)^ends[-_]?with\((.+)\)$`):            endsWithValidator,
	regexp.MustCompile(`(?i)^min[-_]?items\((\d+)\)$`):           minItemsValidator,
	regexp.MustCompile(`(?i)^max[-_]?items\((\d+)\)$`):           maxItemsValidator,
	regexp.MustCompile(`(?i)^unique[-_]?items$`):                 uniqueItemsValidator,
	regexp.MustCompile(`(?i)^ascii$`):                            asciiValidator,
	regexp.MustCompile(`(?i)^printable$`):                        printableValidator,
	regexp.MustCompile(`(?i)^before[-_]?now$`):                   beforeNowValidator,
	regexp.MustCompile(`(?i)^after[-_]?now$`):                    afterNowValidator,
	regexp.MustCompile(`(?i)^date[-_]?format\((.+)\)$`):          dateFormatValidator,
	regexp.MustCompile(`(?i)^iban$`):                             ibanValidator,
}

// Constant patterns compiled once at package init.
var (
	slugRegex       = regexp.MustCompile(`^[a-z0-9_-]{1,200}$`)
	macRegex        = regexp.MustCompile(`(?i)^([0-9A-F]{2}:){5}[0-9A-F]{2}$`)
	e164Regex       = regexp.MustCompile(`^\+[1-9]\d{1,14}$`)
	btcAddressRegex = regexp.MustCompile(`^(bc1|[13])[a-zA-HJ-NP-Z0-9]{25,39}$`)
	ethAddressRegex = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
	hexRegex        = regexp.MustCompile(`^[0-9a-fA-F]+$`)
	uuidRegex       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	latinRegex      = regexp.MustCompile(`^\p{L}*$`)
	textRegex       = regexp.MustCompile(`(?m)</?(\w).*\\?>`)
	digitRegex      = regexp.MustCompile(`^[0-9]+$`)
	domainRegex     = regexp.MustCompile(`(?i)^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$`)
	nameRegex       = regexp.MustCompile(`^[\p{L} .'\-]+$`)
	ibanRegex       = regexp.MustCompile(`^[A-Z]{2}\d{2}[A-Z0-9]{1,30}$`)
	alphaRegex      = regexp.MustCompile(`^\d*\.?\d+$`)
	intRegexes      = map[string]*regexp.Regexp{
		"":  regexp.MustCompile(`^[+-]?[0-9]+$`),
		"+": regexp.MustCompile(`^\+?[0-9]+$`),
		"-": regexp.MustCompile(`^-[0-9]+$`),
	}
	floatRegexes = map[string]*regexp.Regexp{
		"":  regexp.MustCompile(`^[+-]?([0-9]*[.])?[0-9]+$`),
		"+": regexp.MustCompile(`^\+?([0-9]*[.])?[0-9]+$`),
		"-": regexp.MustCompile(`^-([0-9]*[.])?[0-9]+$`),
	}
)

func slugValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !slugRegex.MatchString(v) {
		return fmt.Errorf("slug can contain only lowercase letters, numbers, hyphens, underscores, and must be between 1 and 200 characters long")
	}
	return nil
}

func macValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !macRegex.MatchString(v) {
		return fmt.Errorf("value must be valid MAC address")
	}
	return nil
}

func cidrValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	_, _, err := net.ParseCIDR(v)
	if err != nil {
		return fmt.Errorf("value must be valid CIDR notation")
	}
	return nil
}

func ip6Validator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	// net.ParseIP returns 16 bytes for IPv4 too, so the textual form decides:
	// IPv6 always contains ':' and IPv4 never does.
	if net.ParseIP(v) == nil || !strings.Contains(v, ":") {
		return fmt.Errorf("value must be valid IPv6 address")
	}
	return nil
}

func ip4Validator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	// Reject IPv6 forms, including IPv4-mapped ones like ::ffff:1.2.3.4.
	if net.ParseIP(v) == nil || strings.Contains(v, ":") {
		return fmt.Errorf("value must be valid IPv4 address")
	}
	return nil
}

func phoneValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.PhoneNumber(v) {
		return fmt.Errorf("value must be valid phone number")
	}
	return nil
}

func noHTMLValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.NoHTMLTags(v) {
		return fmt.Errorf("value must not contain any html tags")
	}
	return nil
}

func safeHTMLValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.SafeHTML(v) {
		return fmt.Errorf("value must not contain any possible XSS tokens")
	}
	return nil
}

func e164Validator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !e164Regex.MatchString(v) {
		return fmt.Errorf("value must be a valid E164 phone number")
	}
	return nil
}

func timezoneValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	_, err := time.LoadLocation(v)
	if err != nil {
		return fmt.Errorf("value must be a valid timezone")
	}
	return nil
}

func unixTimestampValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	_, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fmt.Errorf("value must be a valid unix timestamp")
	}

	return nil
}

func timestampValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	_, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return fmt.Errorf("value must be a valid RFC3339 timestamp")
	}
	return nil
}

func durationValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	_, err := time.ParseDuration(v)
	if err != nil {
		return fmt.Errorf("value must be a valid duration format")
	}
	return nil
}

func cronValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !isCron(v) {
		return fmt.Errorf("value must be a valid CRON format")
	}
	return nil
}

type cronField struct {
	min, max int
	names    map[string]int
}

var cronMacros = map[string]bool{
	"@yearly": true, "@annually": true, "@monthly": true, "@weekly": true,
	"@daily": true, "@midnight": true, "@hourly": true,
}

var cronFields = []cronField{
	{0, 59, nil}, // minute
	{0, 23, nil}, // hour
	{1, 31, nil}, // day of month
	{1, 12, map[string]int{"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
		"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12}}, // month
	{0, 7, map[string]int{"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6}}, // day of week (0 and 7 = Sunday)
}

// isCron validates a standard 5-field cron expression: each field is a comma
// list of "*", N or N-M, optionally followed by /STEP; month and weekday names
// are accepted. The common @-descriptors (@daily, ...) are accepted too.
func isCron(s string) bool {
	s = strings.TrimSpace(s)
	if cronMacros[strings.ToLower(s)] {
		return true
	}
	parts := strings.Fields(s)
	if len(parts) != len(cronFields) {
		return false
	}
	for i, part := range parts {
		for _, item := range strings.Split(part, ",") {
			if !cronItem(item, cronFields[i]) {
				return false
			}
		}
	}
	return true
}

func cronItem(item string, f cronField) bool {
	rng, step, hasStep := strings.Cut(item, "/")
	if hasStep {
		n, err := strconv.Atoi(step)
		if err != nil || n < 1 {
			return false
		}
	}
	if rng == "*" {
		return true
	}
	lo, hi, isRange := strings.Cut(rng, "-")
	a, ok := cronValue(lo, f)
	if !ok {
		return false
	}
	if !isRange {
		return true
	}
	b, ok := cronValue(hi, f)
	return ok && a <= b
}

func cronValue(s string, f cronField) (int, bool) {
	if n, ok := f.names[strings.ToUpper(s)]; ok {
		return n, true
	}
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= f.min && n <= f.max
}

func _BTCAddressValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !btcAddressRegex.MatchString(v) {
		return fmt.Errorf("value must be a valid Bitcoin address")
	}
	return nil
}

func _ETHAddressValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !ethAddressRegex.MatchString(v) {
		return fmt.Errorf("value must be a valid ETH address")
	}
	return nil
}

func _CountryAlpha3Validator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.ISO3166Alpha3(v) {
		return fmt.Errorf("value must be a valid ISO3166 Alpha 3 Format")
	}
	return nil
}

func _CountryAlpha2Validator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.ISO3166Alpha2(v) {
		return fmt.Errorf("value must be a valid ISO3166 Alpha 2 Format")
	}
	return nil
}

func _HEXValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	// is.Hexadecimal uses ParseInt, which overflows on long strings and accepts a sign.
	if !hexRegex.MatchString(v) {
		return fmt.Errorf("value must be a valid HEX string")
	}
	return nil
}

func _HEXColorValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.HexColor(v) {
		return fmt.Errorf("value must be HEX color")
	}
	return nil
}

func _RGBColorValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	parts, ok := colorArgs(v, "rgb", 3)
	if !ok || !rgbChannels(parts) {
		return fmt.Errorf("value must be RGB color")
	}
	return nil
}

// colorArgs splits "fn(a, b, c)" into its n trimmed arguments.
func colorArgs(s, fn string, n int) ([]string, bool) {
	if !strings.HasPrefix(s, fn+"(") || !strings.HasSuffix(s, ")") {
		return nil, false
	}
	parts := strings.Split(s[len(fn)+1:len(s)-1], ",")
	if len(parts) != n {
		return nil, false
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts, true
}

// rgbChannels checks that each part is an integer 0-255 without leading zeros.
func rgbChannels(parts []string) bool {
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" || (len(p) > 1 && p[0] == '0') {
			return false
		}
		if i, err := strconv.Atoi(p); err != nil || i > 255 {
			return false
		}
	}
	return true
}

// rgbAlpha checks an alpha value: a number 0-1 or a percentage 0%-100%.
func rgbAlpha(p string) bool {
	limit := 1.0
	if strings.HasSuffix(p, "%") {
		p, limit = p[:len(p)-1], 100
	}
	if !alphaRegex.MatchString(p) {
		return false
	}
	f, err := strconv.ParseFloat(p, 64)
	return err == nil && f <= limit
}

func _RGBAColorValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	parts, ok := colorArgs(v, "rgba", 4)
	if !ok || !rgbChannels(parts[:3]) || !rgbAlpha(parts[3]) {
		return fmt.Errorf("value must be RGBA color")
	}
	return nil
}

func lowerCaseValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.LowerCase(v) {
		return fmt.Errorf("value must be in lower case")
	}
	return nil
}

func upperCaseValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.UpperCase(v) {
		return fmt.Errorf("value must be in upper case")
	}
	return nil
}

func uuidValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	// is.UUID only accepts lowercase hex; UUIDs are case-insensitive (RFC 9562).
	if !uuidRegex.MatchString(v) {
		return fmt.Errorf("value must be valid uuid")
	}
	return nil
}

func creditCardValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.CreditCard(v) {
		return fmt.Errorf("value must be credit card number")
	}
	return nil
}

func isbn13Validator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.ISBN13(v) {
		return fmt.Errorf("value must be ISBN-13 format")
	}
	return nil
}

func isbn10Validator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.ISBN10(v) {
		return fmt.Errorf("value must be ISBN-10 format")
	}
	return nil
}

func isbnValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.ISBN10(v) && !is.ISBN13(v) {
		return fmt.Errorf("value must be ISBN-10 format")
	}
	return nil
}

func jsonValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !is.JSON(v) {
		return fmt.Errorf("value must be valid JSON format")
	}
	return nil
}

func portValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	port, err := strconv.Atoi(v)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("value must be valid port number (1-65535)")
	}
	return nil
}

func latitudeValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	lat, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(lat) || lat < -90 || lat > 90 {
		return fmt.Errorf("value must be valid latitude (-90 to 90)")
	}
	return nil
}

func longitudeValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	lng, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(lng) || lng < -180 || lng > 180 {
		return fmt.Errorf("value must be valid longitude (-180 to 180)")
	}
	return nil
}

func latinValidator(match []string, value *generic.Value) error {
	matchString := latinRegex.MatchString(value.String())
	if !matchString {
		return fmt.Errorf("is not latin")
	}
	return nil
}

var enumRegex = regexp.MustCompile(`(?m)enum\(([^)]+)\)`)
var enumBodyRegex = regexp.MustCompile(`(?m)'([^']*)'`)

func enumValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	var v = value.String()
	if field.StructField.Type.Kind() == reflect.Ptr && (v == "<nil>" || v == "") {
		return nil
	}
	var tag = field.Tag.Get("gorm")
	var expected = ""
	if tag != "" {
		var enumMatch = enumRegex.FindAllStringSubmatch(tag, 1)
		if len(enumMatch) == 1 {
			var values = enumBodyRegex.FindAllStringSubmatch(enumMatch[0][1], -1)
			for _, item := range values {
				expected += "," + item[1]
				if item[1] == v {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("invalid value, expected values are: %s", strings.TrimLeft(expected, ","))
}

func afterValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	var t = value.String()
	if t == "" || strings.HasPrefix(t, "0000-00-00") {
		return nil
	}
	var srcVal, err = value.Time()
	if err != nil {
		return fmt.Errorf("invalid date, date expected be in RFC3339 format")
	}
	var f, ok = stmt.Schema.FieldsByName[match[1]]
	if !ok {
		return fmt.Errorf("field %s not found", match[1])
	}
	dst, zero := f.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))
	v := reflect.ValueOf(dst)
	for v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if !zero {
		if dstVal, ok := v.Interface().(time.Time); ok {
			if !srcVal.After(dstVal) {
				return fmt.Errorf("%s must be before %s", field.Name, match[1])
			}
		}
	}
	return nil
}

func beforeValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	var t = value.String()
	if t == "" || strings.HasPrefix(t, "0000-00-00") {
		return nil
	}
	var srcVal, err = value.Time()
	if err != nil {
		return fmt.Errorf("invalid date, date expected be in RFC3339 format")
	}
	var f, ok = stmt.Schema.FieldsByName[match[1]]
	if !ok {
		return fmt.Errorf("field %s not found", match[1])
	}
	dst, zero := f.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))
	v := reflect.ValueOf(dst)
	for v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if !zero {
		if dstVal, ok := v.Interface().(time.Time); ok {
			if !srcVal.Before(dstVal) {
				return fmt.Errorf("%s must be before %s", field.Name, match[1])
			}
		}
	}

	return nil
}

func uniqueValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	if field.StructField.Type.Kind() == reflect.Ptr && (value.String() == "<nil>" || value.String() == "") {
		return nil
	}
	if !field.Unique && value.String() == "" {
		return nil
	}
	of, zero := stmt.Schema.PrioritizedPrimaryField.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))
	var c int64
	//TODO: check for unique index
	var model = db.Table(stmt.Table).Where(field.DBName+" = ?", value.Input)
	if !zero {
		model = model.Where(stmt.Schema.PrioritizedPrimaryField.DBName+" != ?", of)
	}
	model.Count(&c)
	if c > 0 {
		return fmt.Errorf("duplicate entry")
	}
	return nil
}

func foreignKeyValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	if field.StructField.Type.Kind() == reflect.Ptr && (value.String() == "" || value.String() == "<nil>") {
		return nil
	}
	var c int64
	if foreignTable, ok := field.TagSettings["FK"]; ok {
		if foreignModel := scm.Find(foreignTable); foreignModel != nil {
			db.Where(foreignModel.PrimaryKey[0]+" = ?", value.Input).Table(foreignTable).Count(&c)
			if c == 0 {
				return fmt.Errorf("value does not match foreign key")
			}
		}
	}
	return nil
}

func textValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if textRegex.MatchString(v) {
		return fmt.Errorf("the text cannot contains html fields")
	}
	return nil
}

func digitValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}

	if !digitRegex.MatchString(v) {
		return fmt.Errorf("invalid digit value")
	}

	return nil
}

func urlValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" {
		return nil
	}
	_, err := url.ParseRequestURI(v)
	if err != nil {
		return err
	}
	return nil
}

func domainValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" {
		return nil
	}
	if !domainRegex.MatchString(v) {
		return fmt.Errorf("invalid domain")
	}
	return nil
}

func passwordValidator(match []string, value *generic.Value) error {
	var v = value.String()
	var digit = false
	var letter = false
	var upper = false
	var symbol = false
	for _, c := range v {
		if unicode.IsDigit(c) {
			digit = true
		} else if unicode.IsLower(c) {
			letter = true
		} else if unicode.IsUpper(c) {
			upper = true
		} else if unicode.IsSymbol(c) || unicode.IsPunct(c) {
			symbol = true
		}
	}
	var complexity = 0
	if digit {
		complexity += 1
	}
	if upper {
		complexity += 1
	}
	if symbol {
		complexity += 1
	}
	if letter {
		complexity += 1
	}
	switch match[1] {
	case "none", "":
		return nil
	case "easy":
		if len(v) < 6 {
			return fmt.Errorf("password must be at least 6 characters long")
		}
	case "medium":
		if len(v) < 8 {
			return fmt.Errorf("password must be at least 8 characters long")
		}
		if complexity < 3 {
			return fmt.Errorf("password must contain at least 3 of: uppercase, lowercase, digits, symbols")
		}
	case "hard":
		if len(v) < 12 {
			return fmt.Errorf("password must be at least 12 characters long")
		}
		if complexity < 4 {
			return fmt.Errorf("password must contain uppercase, lowercase, digits, and symbols")
		}
	}
	return nil
}

func floatValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" {
		return nil
	}
	if !floatRegexes[match[1]].MatchString(v) {
		return fmt.Errorf("invalid integer")
	}
	return nil
}

func intValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" {
		return nil
	}
	if !intRegexes[match[1]].MatchString(v) {
		return fmt.Errorf("invalid integer")
	}
	return nil
}

func numericalValidator(match []string, value *generic.Value) error {
	var s = value.String()
	if s == "" || s == "<nil>" {
		return nil
	}
	// value.Float64() silently returns 0 for non-numeric input, so parse explicitly.
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) {
		return fmt.Errorf("is not a number")
	}
	limit, _ := strconv.ParseFloat(match[2], 64)

	switch match[1] {
	case "<":
		if v >= limit {
			return fmt.Errorf("is bigger than %s", match[2])
		}
	case ">":
		if v <= limit {
			return fmt.Errorf("is smaller than %s", match[2])
		}
	case "<=":
		if v > limit {
			return fmt.Errorf("is bigger than or equal to %s", match[2])
		}
	case ">=":
		if v < limit {
			return fmt.Errorf("is smaller than or equal to %s", match[2])
		}
	case "==", "=":
		if v != limit {
			return fmt.Errorf("is not equal to %f", limit)
		}
	case "!=", "<>":
		if v == limit {
			return fmt.Errorf("is equal to %f", limit)
		}
	}
	return nil
}

func lenValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	var size = utf8.RuneCountInString(v)
	length, _ := strconv.Atoi(match[2])
	switch match[1] {
	case "<":
		if size >= length {
			return fmt.Errorf("is too long")
		}
	case ">":
		if size <= length {
			return fmt.Errorf("is too short")
		}
	case "<=":
		if size > length {
			return fmt.Errorf("is too long")
		}
	case ">=":
		if size < length {
			return fmt.Errorf("is too short")
		}
	case "==", "=":
		if size != length {
			return fmt.Errorf("is not equal to %d", length)
		}
	case "!=", "<>":
		if size == length {
			return fmt.Errorf("is  equal to %d", length)
		}
	}
	return nil
}

func nameValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if !nameRegex.MatchString(v) {
		return fmt.Errorf("is not valid name")
	}

	return nil
}

func alphaValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	for _, r := range v {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == ' ') {
			return fmt.Errorf("is not alpha")
		}
	}
	return nil
}

func alphaNumericValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	for _, r := range v {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == ' ') {
			return fmt.Errorf("is not alpha")
		}
	}
	return nil
}

// emailRegex: WHATWG (HTML5) local part, plus a dotted hostname with a final
// label of 2+ chars. net/mail is not used because it also accepts display
// names, comments, quoted local parts and dotless domains.
var emailRegex = regexp.MustCompile(`(?i)^[a-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$`)

func emailValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if strings.TrimSpace(v) == "" {
		return nil
	}
	if emailRegex.MatchString(v) {
		return nil
	}
	return fmt.Errorf("invalid email")
}

func requiredValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if strings.TrimSpace(v) == "" || v == "<nil>" {
		return fmt.Errorf("is required")
	}
	return nil
}

func regexValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if value.Input == nil || v == "" || v == "<nil>" {
		return nil
	}
	if !regexp.MustCompile(match[1]).MatchString(v) {
		return fmt.Errorf("format is not valid")
	}
	return nil
}

func dateValidator(match []string, value *generic.Value) error {
	var t = value.String()
	if t == "" || strings.HasPrefix(t, "0000-00-00") {
		return nil
	}
	_, err := value.Time()
	if err != nil {
		return fmt.Errorf("invalid date, date expected be in RFC3339 format")
	}
	return nil
}

// New String Validators

func inValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	values := strings.Split(match[1], ",")
	for _, val := range values {
		if strings.TrimSpace(val) == v {
			return nil
		}
	}
	return fmt.Errorf("value must be one of: %s", match[1])
}

func notInValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	values := strings.Split(match[1], ",")
	for _, val := range values {
		if strings.TrimSpace(val) == v {
			return fmt.Errorf("value must not be one of: %s", match[1])
		}
	}
	return nil
}

func containsValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !strings.Contains(v, match[1]) {
		return fmt.Errorf("value must contain '%s'", match[1])
	}
	return nil
}

func notContainsValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if strings.Contains(v, match[1]) {
		return fmt.Errorf("value must not contain '%s'", match[1])
	}
	return nil
}

func startsWithValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !strings.HasPrefix(v, match[1]) {
		return fmt.Errorf("value must start with '%s'", match[1])
	}
	return nil
}

func endsWithValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	if !strings.HasSuffix(v, match[1]) {
		return fmt.Errorf("value must end with '%s'", match[1])
	}
	return nil
}

func asciiValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	for _, r := range v {
		if r > unicode.MaxASCII {
			return fmt.Errorf("value must contain only ASCII characters")
		}
	}
	return nil
}

func printableValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	for _, r := range v {
		if !unicode.IsPrint(r) {
			return fmt.Errorf("value must contain only printable characters")
		}
	}
	return nil
}

// Array/Slice Validators

func minItemsValidator(match []string, value *generic.Value) error {
	val := reflect.ValueOf(value.Input)
	if val.Kind() != reflect.Slice && val.Kind() != reflect.Array {
		return nil
	}
	min, _ := strconv.Atoi(match[1])
	if val.Len() < min {
		return fmt.Errorf("must have at least %d items", min)
	}
	return nil
}

func maxItemsValidator(match []string, value *generic.Value) error {
	val := reflect.ValueOf(value.Input)
	if val.Kind() != reflect.Slice && val.Kind() != reflect.Array {
		return nil
	}
	max, _ := strconv.Atoi(match[1])
	if val.Len() > max {
		return fmt.Errorf("must have at most %d items", max)
	}
	return nil
}

func uniqueItemsValidator(match []string, value *generic.Value) error {
	val := reflect.ValueOf(value.Input)
	if val.Kind() != reflect.Slice && val.Kind() != reflect.Array {
		return nil
	}
	seen := make(map[interface{}]bool)
	var nonComparable []interface{} // items that cannot be map keys (slices, maps, ...)
	for i := 0; i < val.Len(); i++ {
		item := val.Index(i).Interface()
		if iv := reflect.ValueOf(item); iv.IsValid() && !iv.Comparable() {
			for _, other := range nonComparable {
				if reflect.DeepEqual(item, other) {
					return fmt.Errorf("all items must be unique")
				}
			}
			nonComparable = append(nonComparable, item)
			continue
		}
		if seen[item] {
			return fmt.Errorf("all items must be unique")
		}
		seen[item] = true
	}
	return nil
}

// Date/Time Validators

func beforeNowValidator(match []string, value *generic.Value) error {
	var t = value.String()
	if t == "" || strings.HasPrefix(t, "0000-00-00") {
		return nil
	}
	dateVal, err := value.Time()
	if err != nil {
		return fmt.Errorf("invalid date format")
	}
	if !dateVal.Before(time.Now()) {
		return fmt.Errorf("date must be in the past")
	}
	return nil
}

func afterNowValidator(match []string, value *generic.Value) error {
	var t = value.String()
	if t == "" || strings.HasPrefix(t, "0000-00-00") {
		return nil
	}
	dateVal, err := value.Time()
	if err != nil {
		return fmt.Errorf("invalid date format")
	}
	if !dateVal.After(time.Now()) {
		return fmt.Errorf("date must be in the future")
	}
	return nil
}

func dateFormatValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	_, err := time.Parse(match[1], v)
	if err != nil {
		return fmt.Errorf("date must be in format: %s", match[1])
	}
	return nil
}

// Financial Validators

func ibanValidator(match []string, value *generic.Value) error {
	var v = value.String()
	if v == "" || v == "<nil>" {
		return nil
	}
	// Basic IBAN validation (2 letter country code + 2 check digits + up to 30 alphanumeric)
	// IBAN must be uppercase
	if !ibanRegex.MatchString(v) {
		return fmt.Errorf("value must be a valid IBAN")
	}
	return nil
}

// Cross-Field Validators (DB validators with access to other fields)

func confirmedValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	// Looks for field_confirmation field
	confirmFieldName := field.Name + "Confirmation"
	confirmField, ok := stmt.Schema.FieldsByName[confirmFieldName]
	if !ok {
		return fmt.Errorf("confirmation field '%s' not found", confirmFieldName)
	}

	originalValue, _ := field.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))
	confirmValue, _ := confirmField.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))

	if originalValue != confirmValue {
		return fmt.Errorf("confirmation does not match")
	}
	return nil
}

func sameValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	otherField, ok := stmt.Schema.FieldsByName[match[1]]
	if !ok {
		return fmt.Errorf("field %s not found", match[1])
	}

	thisValue, _ := field.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))
	otherValue, _ := otherField.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))

	if thisValue != otherValue {
		return fmt.Errorf("must be same as %s", match[1])
	}
	return nil
}

func differentValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	otherField, ok := stmt.Schema.FieldsByName[match[1]]
	if !ok {
		return fmt.Errorf("field %s not found", match[1])
	}

	thisValue, _ := field.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))
	otherValue, _ := otherField.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))

	if thisValue == otherValue {
		return fmt.Errorf("must be different from %s", match[1])
	}
	return nil
}

func gtFieldValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	return compareFields(value, stmt, field, match[1], ">")
}

func gteFieldValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	return compareFields(value, stmt, field, match[1], ">=")
}

func ltFieldValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	return compareFields(value, stmt, field, match[1], "<")
}

func lteFieldValidator(match []string, value *generic.Value, stmt *gorm.Statement, field *schema.Field) error {
	return compareFields(value, stmt, field, match[1], "<=")
}

func compareFields(value *generic.Value, stmt *gorm.Statement, field *schema.Field, otherFieldName, operator string) error {
	otherField, ok := stmt.Schema.FieldsByName[otherFieldName]
	if !ok {
		return fmt.Errorf("field %s not found", otherFieldName)
	}

	thisVal := value.Float64()
	otherValue, _ := otherField.ValueOf(context.Background(), reflect.ValueOf(stmt.Model))
	otherVal := reflect.ValueOf(otherValue).Float()

	switch operator {
	case ">":
		if thisVal <= otherVal {
			return fmt.Errorf("must be greater than %s", otherFieldName)
		}
	case ">=":
		if thisVal < otherVal {
			return fmt.Errorf("must be greater than or equal to %s", otherFieldName)
		}
	case "<":
		if thisVal >= otherVal {
			return fmt.Errorf("must be less than %s", otherFieldName)
		}
	case "<=":
		if thisVal > otherVal {
			return fmt.Errorf("must be less than or equal to %s", otherFieldName)
		}
	}
	return nil
}
