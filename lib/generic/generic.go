package generic

import (
	"database/sql/driver"
	"fmt"
	"github.com/getevo/json"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/araddon/dateparse"
	"github.com/getevo/evo/v2/lib/log"
	"github.com/iancoleman/strcase"
	"gopkg.in/yaml.v3"
)

// Parse parse input
//
//	@param i
//	@return Value
func Parse(i any) Value {
	return Value{
		Input: i,
	}
}

// Type lib structure to keep input and its type
type Type struct {
	input any
	iType reflect.Type
}

// Value wraps over interface
type Value struct {
	Input any
}

// IsNil returns if the value is nil
//
//	@receiver v
//	@return bool
func (v Value) IsNil() bool {
	return !reflect.ValueOf(v.Input).IsValid()
}

func (v Value) direct() any {

	if v.Input == nil {
		return nil
	}
	ref := reflect.ValueOf(v.Input)
	if !ref.IsValid() {
		return nil
	}
	if ref.Type().Kind() == reflect.Ptr {
		if ref.IsZero() {
			return nil
		}
		ref = ref.Elem()

		return ref.Interface()
	}
	return v.Input
}

// ParseJSON parse json value into struct
//
//	@receiver v
//	@param in
//	@return error
func (v Value) ParseJSON(in any) error {
	var value = v.direct()
	return json.Unmarshal([]byte(fmt.Sprint(value)), in)
}

// String return value as string
//
//	@receiver v
//	@return string
func (v Value) String() string {
	var value = v.direct()
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

// float returns the input as float64 if it is a float32/float64 (or a pointer to one).
// Formatting floats with fmt.Sprint gives "1e+06", which strconv.ParseInt rejects.
func (v Value) float() (float64, bool) {
	switch f := v.direct().(type) {
	case float64:
		return f, true
	case float32:
		return float64(f), true
	}
	return 0, false
}

// floatToInt truncates f and clamps it to a signed integer of the given bit size,
// the same way strconv.ParseInt clamps out-of-range input.
func floatToInt(f float64, bits int) int64 {
	if math.IsNaN(f) {
		return 0
	}
	maxV := int64(1)<<(bits-1) - 1
	minV := -maxV - 1
	if f >= float64(maxV) {
		return maxV
	}
	if f <= float64(minV) {
		return minV
	}
	return int64(f)
}

// floatToUint truncates f and clamps it to an unsigned integer of the given bit size.
func floatToUint(f float64, bits int) uint64 {
	if math.IsNaN(f) || f <= 0 {
		return 0
	}
	maxV := uint64(math.MaxUint64) >> (64 - bits)
	if f >= float64(maxV) {
		return maxV
	}
	return uint64(f)
}

// Int return value as integer
//
//	@receiver v
//	@return int
func (v Value) Int() int {
	if f, ok := v.float(); ok {
		return int(floatToInt(f, strconv.IntSize))
	}
	i, _ := strconv.Atoi(v.String())
	return i
}

func (v Value) Int8() int8 {
	if f, ok := v.float(); ok {
		return int8(floatToInt(f, 8))
	}
	i, _ := strconv.ParseInt(v.String(), 10, 8)
	return int8(i)
}

func (v Value) Int16() int16 {
	if f, ok := v.float(); ok {
		return int16(floatToInt(f, 16))
	}
	i, _ := strconv.ParseInt(v.String(), 10, 16)
	return int16(i)
}

func (v Value) Int32() int32 {
	if f, ok := v.float(); ok {
		return int32(floatToInt(f, 32))
	}
	i, _ := strconv.ParseInt(v.String(), 10, 32)
	return int32(i)
}

func (v Value) Uint() uint {
	if f, ok := v.float(); ok {
		return uint(floatToUint(f, strconv.IntSize))
	}
	i, _ := strconv.ParseUint(v.String(), 10, strconv.IntSize)
	return uint(i)
}

func (v Value) Uint8() uint8 {
	if f, ok := v.float(); ok {
		return uint8(floatToUint(f, 8))
	}
	i, _ := strconv.ParseUint(v.String(), 10, 8)
	return uint8(i)
}

func (v Value) Uint16() uint16 {
	if f, ok := v.float(); ok {
		return uint16(floatToUint(f, 16))
	}
	i, _ := strconv.ParseUint(v.String(), 10, 16)
	return uint16(i)
}

func (v Value) Uint32() uint32 {
	if f, ok := v.float(); ok {
		return uint32(floatToUint(f, 32))
	}
	i, _ := strconv.ParseUint(v.String(), 10, 32)
	return uint32(i)
}

func (v Value) Float32() float32 {
	i, _ := strconv.ParseFloat(v.String(), 32)
	return float32(i)
}

func (v Value) Float64() float64 {
	return v.Float()
}

// Uint64 return value as uint64
//
//	@receiver v
//	@return uint64
func (v Value) Uint64() uint64 {
	if f, ok := v.float(); ok {
		return floatToUint(f, 64)
	}
	s := v.String()
	// Base 10 first so "08" is 8, not an octal error; base 0 keeps "0x1f" working.
	i, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		i, _ = strconv.ParseUint(s, 0, 64)
	}
	return i
}

// Int64 return value as int64
//
//	@receiver v
//	@return int64
func (v Value) Int64() int64 {
	if f, ok := v.float(); ok {
		return floatToInt(f, 64)
	}
	s := v.String()
	// Base 10 first so "08" is 8, not an octal error; base 0 keeps "0x1f" working.
	i, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		i, _ = strconv.ParseInt(s, 0, 64)
	}
	return i
}

// Float return value as float64
//
//	@receiver v
//	@return float64
func (v Value) Float() float64 {
	if float, ok := v.Input.(float64); ok {
		return float
	} else if float, ok := v.Input.(float32); ok {
		return float64(float)
	}
	i, _ := strconv.ParseFloat(v.String(), 64)
	return i
}

// Bool return value as bool
//
//	@receiver v
//	@return bool
func (v Value) Bool() bool {
	var s = strings.ToLower(v.String())
	if len(s) > 0 {
		if s == "1" || s == "true" || s == "yes" {
			return true
		}
	}
	return false
}

// Time return value as time.Time
//
//	@receiver v
//	@return time.Time
//	@return error
func (v Value) Time() (time.Time, error) {
	return dateparse.ParseAny(v.String())
}

// Duration return value as time.Duration
//
//	@receiver v
//	@return time.Duration
//	@return error
func (v Value) Duration() (time.Duration, error) {
	return time.ParseDuration(v.String())
}

// ToString cast anything to string
//
//	@param v
//	@return string
func ToString(v any) string {
	ref := reflect.ValueOf(v)
	if !ref.IsValid() {
		return ""
	}
	if ref.Type().Kind() == reflect.Ptr {
		ref = ref.Elem()
		if !ref.IsValid() { // nil pointer
			return ""
		}
	}
	switch ref.Kind() {
	case reflect.String:
		return ref.Interface().(string)
	case reflect.Struct, reflect.Slice:
		if v, ok := ref.Interface().([]byte); ok {
			return string(v)
		}
		if v, ok := ref.Interface().(Value); ok {
			return v.String()
		}
		b, _ := json.Marshal(ref.Interface())
		return string(b)
	default:
		return fmt.Sprint(ref.Interface())
	}
}

// TypeOf return type of input
//
//	@param input
//	@return *Type
func TypeOf(input any) *Type {
	var el = Type{
		input: input,
		iType: reflect.TypeOf(input),
	}
	return &el
}

// Is checks if input and given type are equal
//
//	@receiver t
//	@param input
//	@return bool
func (t *Type) Is(input any) bool {
	if t.iType == nil {
		return false
	}
	switch v := input.(type) {
	case reflect.Kind:
		return v == t.iType.Kind()
	case string:
		return t.iType.String() == v
	}
	other := reflect.TypeOf(input)
	return other != nil && other.String() == t.iType.String()
}

// Indirect get type of object considering if it is pointer
//
//	@receiver t
//	@return *Type
func (t *Type) Indirect() *Type {
	if t.Is(reflect.Ptr) {
		ref := reflect.ValueOf(t.input)
		if ref.IsNil() {
			return &Type{iType: t.iType.Elem()}
		}
		var el = Type{
			input: ref.Elem().Interface(),
		}
		el.iType = reflect.TypeOf(el.input)
		return &el
	}
	return t
}

var sizeRegex = regexp.MustCompile(`(?m)^(\d+)\s*([kmgte]{0,1}b){0,1}$`)

func (v Value) SizeInBytes() uint64 {
	var s = strings.ToLower(strings.TrimSpace(v.String()))
	var match = sizeRegex.FindAllStringSubmatch(s, 1)
	if len(match) == 1 && len(match[0]) == 3 {
		var base, _ = strconv.ParseUint(match[0][1], 10, 64)
		switch match[0][2] {
		case "kb":
			base *= 1024
		case "mb":
			base *= 1024 * 1024
		case "gb":
			base *= 1024 * 1024 * 1024
		case "tb":
			base *= 1024 * 1024 * 1024 * 1024
		case "eb":
			base *= 1024 * 1024 * 1024 * 1024 * 1024
		}

		return base
	}
	return 0
}

func (v Value) ByteCount() string {
	var b, _ = strconv.ParseUint(strings.TrimSpace(v.String()), 10, 64)
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "kMGTPE"[exp])
}

func (v *Value) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.Input)
}

func (v *Value) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &v.Input)
}

func (v *Value) MarshalYAML() ([]byte, error) {
	return yaml.Marshal(v.Input)
}

func (v *Value) UnmarshalYAML(data []byte) error {
	return yaml.Unmarshal(data, &v.Input)
}

func (v *Value) Scan(value any) error {
	switch cast := value.(type) {
	case string:
		v.Input = cast
	case []byte:
		v.Input = string(cast)
	default:
		v.Input = cast
	}
	return nil
}

// Value return drive.Value value, implement driver.Valuer interface of gorm
func (v Value) Value() (driver.Value, error) {
	return ToString(v.Input), nil
}

func (v Value) Is(s string) bool {
	var typ = reflect.TypeOf(v.Input)
	return typ != nil && typ.String() == s
}

func (v Value) SameAs(s any) bool {
	return reflect.TypeOf(v.Input) == reflect.TypeOf(s)
}

func (v Value) Prop(property string) Value {
	ref := v.Indirect()
	var val reflect.Value
	if ref.Kind() == reflect.Struct {
		val = ref.FieldByName(property)
	}
	if k, ok := stringMapKey(ref, property); ok {
		val = ref.MapIndex(k)
	}
	if !val.IsValid() || !val.CanInterface() {
		return Parse(nil)
	}
	return Parse(val.Interface())
}

// stringMapKey returns property as a key of map ref, if ref is a map with
// string keys.
func stringMapKey(ref reflect.Value, property string) (reflect.Value, bool) {
	if ref.Kind() != reflect.Map || ref.Type().Key().Kind() != reflect.String {
		return reflect.Value{}, false
	}
	return reflect.ValueOf(property).Convert(ref.Type().Key()), true
}

func (v Value) PropByTag(tagName, tagValue string) Value {
	ref := v.Indirect()
	if ref.Kind() == reflect.Struct {
		var typ = reflect.TypeOf(ref.Interface())
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if field.Tag.Get(tagName) == tagValue {
				return Parse(ref.Field(i).Interface())
			}
		}
	}

	return Parse(nil)
}

func (v Value) SetProp(property string, value any) error {
	ref := v.Indirect()
	if ref.Kind() == reflect.Invalid {
		return nil
	}

	if ref.Kind() == reflect.Struct {
		if ref.Type() == reflect.TypeOf(time.Time{}) {
			t, err := Parse(value).Time()
			if err != nil {
				return err
			}
			ref.Set(reflect.ValueOf(t))
			return nil
		}
		//var x = ref.FieldByName(property).Interface()

		var field = ref.FieldByName(property)
		if field.Kind() == reflect.Struct {
			return Parse(value).Cast(field.Addr().Interface())
		}
		if field.Kind() == reflect.Ptr {
			field = field.Elem()
		}
		var err = Parse(value).Cast(field)
		if err != nil {
			return err
		}
		//ref.FieldByName(property).Set(reflect.ValueOf(x).Convert(field.Type()))

		return nil
	}
	if ref.Kind() == reflect.Map {
		typ := v.IndirectType()
		var nv = reflect.New(typ.Elem())
		var err = Parse(value).Cast(nv)
		if err != nil {
			log.Error(err)
		}
		ref.SetMapIndex(reflect.ValueOf(property), nv.Elem())
		return nil
	}
	return fmt.Errorf("value is not struct or map")
}

func (v Value) Cast(dst any) error {
	var ref reflect.Value
	if v, ok := dst.(reflect.Value); ok {
		ref = v
	} else {
		ref = reflect.ValueOf(dst)
	}
	for ref.Kind() == reflect.Ptr {
		ref = ref.Elem()
	}
	var kind = ref.Kind()
	if kind == reflect.Struct {
		x := Parse(dst)
		var vRef = v.Indirect()
		if !vRef.IsValid() { // nil source: nothing to copy
			return nil
		}
		if vRef.Kind() != reflect.Struct && vRef.Kind() != reflect.Map {
			return fmt.Errorf("cant cast %s to %s", ref.Kind().String(), vRef.Kind().String())
		}

		for _, prop := range v.Props() {

			if vRef.Kind() == reflect.Struct {
				if x.HasProp(prop.Name) {
					err := x.SetProp(x.GetName(prop.Name), vRef.FieldByName(prop.Name).Interface())
					if err != nil {
						return err
					}
				}
			} else if vRef.Kind() == reflect.Map {

				if idx := vRef.MapIndex(reflect.ValueOf(prop.Name)); idx.IsValid() {
					err := x.SetProp(x.GetName(prop.Name), idx.Interface())
					if err != nil {
						return err
					}
					continue
				}
				if idx := vRef.MapIndex(reflect.ValueOf(strcase.ToSnake(prop.Name))); idx.IsValid() {
					err := x.SetProp(x.GetName(prop.Name), idx.Interface())
					if err != nil {
						return err
					}
				}

			} else {
				return fmt.Errorf("cant cast %s to %s", ref.Kind().String(), vRef.Kind().String())
			}

		}

		return nil
	}

	if kind == reflect.Map {
		x := Parse(dst)
		if vk := v.Indirect().Kind(); vk != reflect.Struct && vk != reflect.Map {
			return fmt.Errorf("cant cast %s to %s", vk.String(), kind.String())
		}

		for _, prop := range v.Props() {
			err := x.SetProp(prop.Name, v.Prop(prop.Name).Input)
			if err != nil {
				return err
			}
		}
		return nil
	}

	var x any
	switch kind {
	case reflect.Int:
		if sizeRegex.MatchString(v.String()) {
			x = int(v.SizeInBytes())
		} else {
			x = v.Int()
		}

	case reflect.Int8:
		if sizeRegex.MatchString(v.String()) {
			x = int8(v.SizeInBytes())
		} else {
			x = v.Int8()
		}
	case reflect.Int16:
		if sizeRegex.MatchString(v.String()) {
			x = int16(v.SizeInBytes())
		} else {
			x = v.Int16()
		}
	case reflect.Int32:
		if sizeRegex.MatchString(v.String()) {
			x = int32(v.SizeInBytes())
		} else {
			x = v.Int32()
		}
	case reflect.Int64:

		if ref.Type().String() == "time.Duration" {
			var t, err = v.Duration()
			if err != nil {
				return err
			}
			x = t
		} else {
			if sizeRegex.MatchString(v.String()) {
				x = int64(v.SizeInBytes())
			} else {
				x = v.Int64()
			}
		}
	case reflect.Uint:
		if sizeRegex.MatchString(v.String()) {
			x = uint(v.SizeInBytes())
		} else {
			x = v.Uint()
		}
	case reflect.Uint8:
		if sizeRegex.MatchString(v.String()) {
			x = uint8(v.SizeInBytes())
		} else {
			x = v.Uint8()
		}
	case reflect.Uint16:
		if sizeRegex.MatchString(v.String()) {
			x = uint16(v.SizeInBytes())
		} else {
			x = v.Uint16()
		}
	case reflect.Uint32:
		if sizeRegex.MatchString(v.String()) {
			x = uint32(v.SizeInBytes())
		} else {
			x = v.Uint32()
		}
	case reflect.Uint64:
		if sizeRegex.MatchString(v.String()) {
			x = uint64(v.SizeInBytes())
		} else {
			x = v.Uint64()
		}
	case reflect.String:
		x = v.String()
	case reflect.Bool:
		x = v.Bool()
	case reflect.Float32:
		x = v.Float32()
	case reflect.Float64:
		x = v.Float64()
	case reflect.Func, reflect.Struct, reflect.Interface:
		return nil
	default:
		return fmt.Errorf("couldnt convert to %s %s", ref.String(), v.String())
	}
	ref.Set(reflect.ValueOf(x).Convert(ref.Type()))
	return nil
}

func (v Value) Props() []reflect.StructField {
	var typ = v.IndirectType()
	if typ == nil {
		return nil
	}
	if typ.Kind() == reflect.Map {
		var ref = v.Indirect()
		if !ref.IsValid() {
			return nil
		}

		var keys []reflect.StructField
		for _, item := range ref.MapKeys() {
			keys = append(keys, reflect.StructField{
				Name:    fmt.Sprint(item),
				PkgPath: "-",
			})
		}
		return keys
	}
	return structFields(typ)
}

// structFields lists typ's fields, flattening nested struct fields. It works
// on the type alone, so nil pointers and unexported fields are safe.
func structFields(typ reflect.Type) []reflect.StructField {
	if typ.Kind() != reflect.Struct {
		return nil
	}
	var fields []reflect.StructField
	for i := 0; i < typ.NumField(); i++ {
		if typ.Field(i).Type.Kind() == reflect.Struct {
			fields = append(fields, structFields(typ.Field(i).Type)...)
		} else {
			fields = append(fields, typ.Field(i))
		}

	}
	return fields
}

func (v Value) HasProp(name string) bool {
	var typ = v.IndirectType()
	if typ == nil {
		return false
	}
	if typ.Kind() == reflect.Map {
		ref := v.Indirect()
		k, ok := stringMapKey(ref, name)
		return ok && ref.MapIndex(k).IsValid()
	}
	if typ.Kind() != reflect.Struct {
		return false
	}
	for i := 0; i < typ.NumField(); i++ {
		var field = typ.Field(i)
		if field.Name == name {
			return true
		}
	}
	return false
}

func (v Value) GetName(name string) string {
	var typ = v.IndirectType()
	if typ == nil || typ.Kind() != reflect.Struct {
		return ""
	}

	toMatch := strings.ReplaceAll(strings.ToLower(name), "_", "")

	for i := 0; i < typ.NumField(); i++ {
		var field = typ.Field(i)
		if strings.ReplaceAll(strings.ToLower(field.Name), "_", "") == toMatch {
			return field.Name
		}
	}
	return ""
}

func (v Value) Indirect() reflect.Value {
	return indirect(v.Input)
}

func indirect(input any) reflect.Value {
	var ref = reflect.ValueOf(input)
	for ref.Kind() == reflect.Ptr {
		if ref.IsNil() {
			return reflect.Value{}
		}
		ref = ref.Elem()
	}
	return ref
}

func (v Value) IndirectType() reflect.Type {
	return indirectType(v.Input)
}

func indirectType(input any) reflect.Type {
	var ref = reflect.TypeOf(input)
	for ref != nil && ref.Kind() == reflect.Ptr {
		ref = ref.Elem()
	}
	return ref
}

func (v Value) IsEmpty() bool {
	if v.Input == nil {
		return true
	}
	rv := reflect.ValueOf(v.Input)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Map, reflect.Slice, reflect.Chan, reflect.Interface, reflect.Func:
		return rv.IsNil()
	}
	return false
}

// IsZero returns true if the value is the zero value for its type.
func (v Value) IsZero() bool {
	if v.Input == nil {
		return true
	}
	return reflect.ValueOf(v.Input).IsZero()
}

func (v Value) IsAny(s ...any) bool {
	var t = v.IndirectType()
	if t == nil {
		return false
	}
	var kind = t.Kind()
	for _, item := range s {
		switch v := item.(type) {
		case reflect.Kind:
			if v == kind {
				return true
			}
		case string:
			if strings.ToLower(t.String()) == v {
				return true
			}
		default:
			if it := reflect.TypeOf(v); it != nil && it.String() == t.String() {
				return true
			}
		}
	}
	return false
}

func (v Value) New() Value {
	var typ = v.IndirectType()
	if typ == nil {
		return Value{}
	}
	return Value{Input: reflect.New(typ).Interface()}
}

func (v Value) FieldNames() []string {
	var typ = v.IndirectType()
	if typ == nil {
		return nil
	}
	var fields []string
	for _, f := range structFields(typ) {
		fields = append(fields, f.Name)
	}
	return fields
}
