package dot

import (
	"errors"
	"fmt"
	"github.com/getevo/evo/v2/lib/reflections"
	"github.com/getevo/evo/v2/lib/text"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

var arrayRegex = regexp.MustCompile(`\[[\"\'\x60]{0,1}(.*?)[\"\'\x60]{0,1}\]`)

func Get(obj any, prop string) (any, error) {
	// fmt.Println("getting property")
	// fmt.Println(args)

	// Get the array access
	chunks := text.SplitAny(prop, ".")
	var arr []string
	for _, item := range chunks {
		var matches = arrayRegex.FindAllStringSubmatch(item, -1)

		if len(matches) > 0 {
			if head := strings.Split(item, "[")[0]; head != "" {
				arr = append(arr, head)
			}

			for _, m := range matches {
				arr = append(arr, m[1])
			}
		} else {

			arr = append(arr, item)
		}
	}

	var err error
	// last, arr := arr[len(arr)-1], arr[:len(arr)-1]
	for _, key := range arr {

		obj, err = getProperty(obj, key)
		if err != nil {
			return nil, err
		}
		if obj == nil {
			return nil, nil
		}
	}
	return obj, nil
}

// Loop through this to get properties via dot notation.
// Nil values and missing keys/indexes yield nil without error.
func getProperty(obj any, prop string) (any, error) {
	val := reflect.ValueOf(obj)
	for val.Kind() == reflect.Ptr || val.Kind() == reflect.Interface {
		if val.IsNil() {
			return nil, nil
		}
		val = val.Elem()
	}

	switch val.Kind() {
	case reflect.Invalid:
		return nil, nil
	case reflect.Array, reflect.Slice:
		idx, err := strconv.Atoi(prop)
		if err != nil {
			return nil, fmt.Errorf("invalid index %q", prop)
		}
		if idx < 0 || idx >= val.Len() {
			return nil, nil
		}
		return val.Index(idx).Interface(), nil
	case reflect.Map:
		key, err := mapKey(val.Type().Key(), prop)
		if err != nil {
			return nil, err
		}
		valueOf := val.MapIndex(key)
		if !valueOf.IsValid() {
			return nil, nil
		}
		return valueOf.Interface(), nil
	case reflect.Struct:
		prop = cases.Title(language.English, cases.NoLower).String(prop)
		field := val.FieldByName(prop)
		if !field.IsValid() || !field.CanInterface() {
			return nil, fmt.Errorf("no such field: %s in obj", prop)
		}
		return field.Interface(), nil
	}
	return nil, fmt.Errorf("cannot get %q from %s", prop, val.Kind())
}

// mapKey converts a path segment to a map key of type kt.
func mapKey(kt reflect.Type, prop string) (reflect.Value, error) {
	switch kt.Kind() {
	case reflect.String:
		return reflect.ValueOf(prop).Convert(kt), nil
	case reflect.Interface:
		if kt.NumMethod() == 0 {
			return reflect.ValueOf(prop), nil
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(prop, 10, kt.Bits())
		if err != nil {
			return reflect.Value{}, fmt.Errorf("invalid map key %q: %w", prop, err)
		}
		k := reflect.New(kt).Elem()
		k.SetInt(n)
		return k, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		n, err := strconv.ParseUint(prop, 10, kt.Bits())
		if err != nil {
			return reflect.Value{}, fmt.Errorf("invalid map key %q: %w", prop, err)
		}
		k := reflect.New(kt).Elem()
		k.SetUint(n)
		return k, nil
	}
	return reflect.Value{}, fmt.Errorf("unsupported map key type %s", kt)
}

func Set(input any, prop string, value any) error {
	// Get the array access
	arr := strings.Split(prop, ".")
	var val = reflect.ValueOf(input)
	var obj reflect.Value
	if val.Kind() == reflect.Ptr {
		obj = val.Elem()
	} else {
		obj = val
	}
	last, arr := arr[len(arr)-1], arr[:len(arr)-1]

	for _, key := range arr {
		obj = deref(obj)
		if obj.Kind() == reflect.Struct && obj.CanAddr() {
			// Walk struct fields in place so nested values can be set.
			// getProperty would return a copy, and a copy cannot be set.
			field := obj.FieldByName(cases.Title(language.English, cases.NoLower).String(key))
			if !field.IsValid() {
				return errors.New("no such field: " + key)
			}
			obj = field
		} else if obj.Kind() == reflect.Map {
			k, err := mapKey(obj.Type().Key(), key)
			if err != nil {
				return err
			}
			if err = allocMap(obj); err != nil {
				return err
			}
			v := obj.MapIndex(k)
			if v.IsValid() {
				obj = v
			} else {
				// Create the missing intermediate map.
				elem := obj.Type().Elem()
				var m reflect.Value
				switch {
				case elem.Kind() == reflect.Map:
					m = reflect.MakeMap(elem)
				case elem.Kind() == reflect.Interface && elem.NumMethod() == 0:
					m = reflect.ValueOf(map[string]any{})
				default:
					return fmt.Errorf("cannot create %q: map value type is %s", key, elem)
				}
				obj.SetMapIndex(k, m)
				obj = m
			}

		} else {
			if !obj.IsValid() || !obj.CanInterface() {
				return fmt.Errorf("cannot get %q from nil", key)
			}
			var ref, err = getProperty(obj.Interface(), key)
			if err != nil {
				return err
			}
			obj = reflect.ValueOf(ref)

		}

	}

	obj = deref(obj)
	if obj.Kind() == reflect.Map {
		return setMapIndex(obj, last, value)
	}
	if obj.Kind() == reflect.Struct && obj.CanAddr() {
		return setProperty(obj.Addr().Interface(), last, value)
	}
	if !obj.IsValid() || !obj.CanInterface() {
		return fmt.Errorf("cannot set %q on nil", last)
	}
	return setProperty(obj.Interface(), last, value)

}

// deref follows pointers and interfaces, allocating nil pointers it can set.
func deref(v reflect.Value) reflect.Value {
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			if v.Kind() != reflect.Ptr || !v.CanSet() {
				return v
			}
			v.Set(reflect.New(v.Type().Elem()))
		}
		v = v.Elem()
	}
	return v
}

// allocMap makes a nil map usable when it can be set (e.g. a struct field).
func allocMap(m reflect.Value) error {
	if !m.IsNil() {
		return nil
	}
	if !m.CanSet() {
		return errors.New("cannot set into nil map")
	}
	m.Set(reflect.MakeMap(m.Type()))
	return nil
}

// setMapIndex sets m[prop] = val, converting prop to the map's key type.
func setMapIndex(m reflect.Value, prop string, val any) error {
	k, err := mapKey(m.Type().Key(), prop)
	if err != nil {
		return err
	}
	if err = allocMap(m); err != nil {
		return err
	}
	elem := m.Type().Elem()
	v := reflect.ValueOf(val)
	// A nil val leaves v invalid, which deletes the key (unchanged behavior).
	if v.IsValid() && !v.Type().AssignableTo(elem) {
		return fmt.Errorf("cannot use %s as %s for key %q", v.Type(), elem, prop)
	}
	m.SetMapIndex(k, v)
	return nil
}

func setProperty(obj any, prop string, val any) error {
	var ref = reflect.ValueOf(obj)
	if ref.Kind() == reflect.Map {
		return setMapIndex(ref, prop, val)
	}

	if obj == nil || reflect.TypeOf(obj).Kind() != reflect.Ptr {
		return errors.New("object must be a pointer to a struct")
	}
	prop = cases.Title(language.English, cases.NoLower).String(prop)

	return reflections.SetField(obj, prop, val)
}
