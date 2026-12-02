package settings

import (
	"fmt"
	"reflect"
	"strings"
)

// registeredField is one field of a struct passed to Register.
type registeredField struct {
	name    string // Go field name; the key Cast reads from a section map
	flatKey string // normalized DOMAIN.<yaml/json tag> key
	nameKey string // normalized DOMAIN.<field name> key
}

// registeredDomain is a struct passed to Register as (domain, &struct).
type registeredDomain struct {
	fields []registeredField
}

// hasField reports whether a field's lowercased name is norm.
func (d registeredDomain) hasField(norm string) bool {
	for _, f := range d.fields {
		if strings.ToLower(f.name) == norm {
			return true
		}
	}
	return false
}

var (
	// registry holds struct sections by normalized domain.
	registry = map[string]registeredDomain{}
	// registryFlat holds default values by normalized key.
	registryFlat = map[string]any{}
)

// Register declares default values. Loaded values (config file, env, args,
// database) always win; a default only fills a key that is missing. Defaults
// are kept and applied again after every Reload, so Register works before or
// after Init.
//
// It accepts two shapes, in any mix:
//
//	settings.Register("HTTP", &httpConfig)  // struct: each field's `default` tag
//	settings.Register(settings.Setting{Domain: "NATS", Name: "RANDOMIZE", Value: "true"})
//
// For a struct the key is DOMAIN.<yaml tag> (then json tag, then field name).
// The DOMAIN section map is also filled, so settings.Get(domain).Cast(&cfg)
// sees every field even when the config file sets only some of them.
// A Setting with an empty Value and SettingDomain entries set no default.
func Register(items ...any) error {
	var err error
	for i := 0; i < len(items); i++ {
		switch v := items[i].(type) {
		case Setting:
			registerSetting(v)
		case *Setting:
			if v != nil {
				registerSetting(*v)
			}
		case string:
			if i+1 >= len(items) || !registerStruct(v, items[i+1]) {
				err = fmt.Errorf("settings.Register: domain %q must be followed by a struct", v)
				continue
			}
			i++
		}
	}
	mu.Lock()
	applyDefaultsLocked()
	mu.Unlock()
	return err
}

func registerSetting(s Setting) {
	if s.Value == "" {
		return
	}
	mu.Lock()
	registryFlat[normalizeKey(s.Domain+"."+s.Name)] = s.Value
	mu.Unlock()
}

func registerStruct(domain string, v any) bool {
	t := reflect.TypeOf(v)
	for t != nil && t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return false
	}
	var d registeredDomain
	mu.Lock()
	defer mu.Unlock()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		key := f.Name
		for _, tag := range []string{"yaml", "json"} {
			if name, _, _ := strings.Cut(f.Tag.Get(tag), ","); name != "" && name != "-" {
				key = name
				break
			}
		}
		rf := registeredField{
			name:    f.Name,
			flatKey: normalizeKey(domain + "." + key),
			nameKey: normalizeKey(domain + "." + f.Name),
		}
		if def, ok := f.Tag.Lookup("default"); ok && def != "" {
			registryFlat[rf.flatKey] = def
		}
		d.fields = append(d.fields, rf)
	}
	registry[normalizeKey(domain)] = d
	return true
}

// applyDefaultsLocked sets every registered default whose key is missing, then
// fills the missing fields of each registered section map. mu must be held.
func applyDefaultsLocked() {
	for k, v := range registryFlat {
		if _, ok := data[k]; !ok {
			data[k] = v
		}
	}
	for domain, d := range registry {
		cur, exists := data[domain]
		old, isMap := cur.(map[string]any)
		if exists && cur != nil && !isMap {
			continue // not a section; leave it alone
		}
		section := make(map[string]any, len(old)+len(d.fields))
		present := map[string]bool{}
		for k, v := range old {
			// Cast matches a map key to a field ignoring case and underscores.
			norm := strings.ReplaceAll(strings.ToLower(k), "_", "")
			if !d.hasField(norm) {
				// Cast fails on a key it can't map to a field. A tag-style key
				// (e.g. max-open-connections) comes back below through its flat
				// key; an unknown key stays readable as a flat key.
				continue
			}
			section[k] = v
			present[norm] = true
		}
		for _, f := range d.fields {
			if present[strings.ToLower(f.name)] {
				continue
			}
			if v, ok := data[f.nameKey]; ok {
				section[f.name] = v
			} else if v, ok := data[f.flatKey]; ok {
				section[f.name] = v
			}
		}
		data[domain] = section
	}
}
