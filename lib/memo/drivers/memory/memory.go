package memory

import (
	"fmt"
	"github.com/getevo/evo/v2/lib/settings"
	"sync"
	"time"

	"github.com/getevo/evo/v2/lib/log"
	"github.com/getevo/evo/v2/lib/memo/kv"
	"github.com/getevo/evo/v2/lib/serializer"
)

var Driver = driver{}

type driver struct{}

// _serializer defaults to JSON, the same default as the Redis and NATS drivers.
var _serializer = serializer.JSON

// prefix is prepended to every key. Guarded by prefixMu.
var (
	prefix   string
	prefixMu sync.RWMutex
)

// counterMu makes Increment and Decrement read-modify-write atomic.
var counterMu sync.Mutex

const defaultJanitorInterval = time.Minute

func (d driver) SetPrefix(p string) {
	prefixMu.Lock()
	prefix = p
	prefixMu.Unlock()
}

// fullKey builds the stored key: prefix + optional "bucket." + key.
func fullKey(key string, p kv.Params) string {
	if p.Bucket != "" {
		key = p.Bucket + "." + key
	}
	prefixMu.RLock()
	defer prefixMu.RUnlock()
	return prefix + key
}

var items sync.Map

func (driver) Register() error {
	items.Clear()

	settings.Register(
		settings.SettingDomain{
			Title:       "Cache",
			Domain:      "CACHE",
			Description: "system cache configurations",
			ReadOnly:    false,
			Visible:     true,
		},
		settings.Setting{
			Domain:      "CACHE",
			Name:        "MEMORY_JANITOR_INTERVAL",
			Title:       "IN-Memory cache janitor interval",
			Description: "The interval which janitor start to clean the memory for evicted items.",
			Type:        "duration",
			Value:       "1m",
			ReadOnly:    false,
			Visible:     true,
		})
	var sleep = janitorInterval(settings.Get("CACHE.MEMORY_JANITOR_INTERVAL").String())
	go func() {
		for {
			time.Sleep(sleep)
			var now = time.Now().Unix()
			items.Range(func(key, value any) bool {
				if value.(item).expired(now) {
					items.Delete(key)
				}
				return true
			})
		}
	}()
	return nil
}

// janitorInterval parses the setting. Empty means "not set" and silently
// uses the default; a set but invalid value logs a warning.
func janitorInterval(v string) time.Duration {
	if v == "" {
		return defaultJanitorInterval
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < time.Second {
		log.Warning("Invalid CACHE.MEMORY_JANITOR_INTERVAL, using default", "value", v, "default", defaultJanitorInterval)
		return defaultJanitorInterval
	}
	return d
}

// An item represents arbitrary data with expiration time.
// expires is a unix timestamp; 0 means the item never expires.
type item struct {
	data    []byte
	expires int64
}

func (i item) expired(now int64) bool {
	return i.expires != 0 && i.expires < now
}

// expiresAt turns a duration into an expires value. A duration <= 0
// (memo.PERMANENT, or no duration) means no expiry.
func expiresAt(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return time.Now().Add(d).Unix()
}

// expirationTime returns the zero time for items with no expiry.
func (i item) expirationTime() time.Time {
	if i.expires == 0 {
		return time.Time{}
	}
	return time.Unix(i.expires, 0)
}

func (driver) Name() string {
	return "memory"
}

// Set add an item to the cache, replacing any existing item. If the duration is 0
func (driver) Set(key string, value any, params ...any) error {
	var p = kv.Parse(params)
	key = fullKey(key, p)
	b, err := _serializer.Marshal(value)
	if err != nil {
		return err
	}
	items.Store(key, item{
		data:    b,
		expires: expiresAt(p.Duration),
	})
	return nil

}

// SetRaw add an item to the cache, replacing any existing item. If the duration is 0
func (driver) SetRaw(key string, value []byte, params ...any) error {
	var p = kv.Parse(params)
	key = fullKey(key, p)
	items.Store(key, item{
		data:    value,
		expires: expiresAt(p.Duration),
	})
	return nil
}

// Replace set a new value for the cache key only if it already exists, and the existing
// item hasn't expired. Returns an error otherwise.
func (d driver) Replace(key string, value any, params ...any) bool {
	var p = kv.Parse(params)
	key = fullKey(key, p)
	loaded, ok := items.Load(key)
	if !ok || loaded.(item).expired(time.Now().Unix()) {
		return false
	}
	b, err := _serializer.Marshal(value)
	if err != nil {
		return false
	}
	// Without a duration the item keeps its current expiry (like Redis KEEPTTL).
	var expires = loaded.(item).expires
	if p.Duration > 0 {
		expires = expiresAt(p.Duration)
	}
	items.Store(key, item{data: b, expires: expires})
	return true
}

// Get an item from the cache. Returns a bool indicating whether the key was found.
func (driver) Get(key string, out any, params ...any) bool {
	var p = kv.Parse(params)
	key = fullKey(key, p)
	v, ok := items.Load(key)
	if !ok {
		return false
	}
	if v.(item).expired(time.Now().Unix()) {
		return false
	}
	var err = _serializer.Unmarshal(v.(item).data, out)
	if err != nil {
		log.Error("unable to unmarshal message", "error", err)
		return false
	}
	return true
}

// GetRaw get an item from the cache. Returns cache content in []byte and a bool indicating whether the key was found.
func (driver) GetRaw(key string, params ...any) ([]byte, bool) {
	var p = kv.Parse(params)
	key = fullKey(key, p)
	v, ok := items.Load(key)
	if !ok {
		return nil, false
	}
	if v.(item).expired(time.Now().Unix()) {
		return nil, false
	}
	return v.(item).data, true
}

// GetWithExpiration returns an item and its expiration time from the cache.
// It returns the item exported to out, the expiration time if one is set (if the item
// never expires a zero value for time.Time is returned), and a bool indicating
// whether the key was found.
func (d driver) GetWithExpiration(key string, out any, params ...any) (time.Time, bool) {
	var p = kv.Parse(params)
	key = fullKey(key, p)
	v, ok := items.Load(key)
	if !ok {
		return time.Time{}, false
	}
	if v.(item).expired(time.Now().Unix()) {
		return time.Time{}, false
	}
	var err = _serializer.Unmarshal(v.(item).data, out)
	if err != nil {
		log.Error("unable to unmarshal message", "error", err)
		return time.Time{}, false
	}
	return v.(item).expirationTime(), true
}

// GetRawWithExpiration returns an item and its expiration time from the cache.
// It returns the content in []byte, the expiration time if one is set (if the item
// never expires a zero value for time.Time is returned), and a bool indicating
// whether the key was found.
func (driver) GetRawWithExpiration(key string, params ...any) ([]byte, time.Time, bool) {
	var p = kv.Parse(params)
	key = fullKey(key, p)
	v, ok := items.Load(key)
	if !ok {
		return nil, time.Time{}, false
	}
	if v.(item).expired(time.Now().Unix()) {
		return nil, time.Time{}, false
	}
	return v.(item).data, v.(item).expirationTime(), true
}

// Increment an item of type int, int8, int16, int32, int64, uintptr, uint,
// uint8, uint32, or uint64, float32 or float64 by n. Returns an error if the
// item's value is not an integer. A missing key starts at 0 with no expiry.
func (d driver) Increment(key string, n any, params ...any) (int64, error) {
	return add(fullKey(key, kv.Parse(params)), toInt64(n))
}

// Decrement an item of type int, int8, int16, int32, int64, uintptr, uint,
// uint8, uint32, or uint64, float32 or float64 by n. Returns an error if the
// item's value is not an integer. A missing key starts at 0 with no expiry.
func (driver) Decrement(key string, n any, params ...any) (int64, error) {
	return add(fullKey(key, kv.Parse(params)), -toInt64(n))
}

// add adds n to the int64 stored at key. A missing or expired key starts at 0
// with no expiry; an existing key keeps its expiry. Returns the new value.
func add(key string, n int64) (int64, error) {
	counterMu.Lock()
	defer counterMu.Unlock()
	var v int64
	var i item
	if loaded, ok := items.Load(key); ok && !loaded.(item).expired(time.Now().Unix()) {
		i = loaded.(item)
		if err := _serializer.Unmarshal(i.data, &v); err != nil {
			return 0, err
		}
	}
	v += n
	b, err := _serializer.Marshal(v)
	if err != nil {
		return 0, err
	}
	i.data = b
	items.Store(key, i)
	return v, nil
}

// Delete an item from the cache. Does nothing if the key is not in the cache.
func (driver) Delete(key string, params ...any) error {
	var p = kv.Parse(params)
	key = fullKey(key, p)
	items.Delete(key)
	return nil
}

// Expire re-set expiration duration for a key
func (driver) Expire(key string, t time.Time, params ...any) error {
	var p = kv.Parse(params)
	key = fullKey(key, p)
	loaded, ok := items.Load(key)
	if !ok {
		return fmt.Errorf("key not found")
	}
	var i = loaded.(item)
	i.expires = t.Unix()
	items.Store(key, i)
	return nil
}

// ItemCount Returns the number of items in the cache. This may include items that have
// expired, but have not yet been cleaned up.
func (driver) ItemCount() int64 {
	var n int64
	items.Range(func(_, _ any) bool {
		n++
		return true
	})
	return n
}

// Flush delete all items from the cache.
func (driver) Flush() error {
	items.Clear()
	return nil
}

func toInt64(n any) int64 {
	switch v := n.(type) {
	case int:
		return int64(v)
	case int8:
		return int64(v)
	case int16:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case uint:
		return int64(v)
	case uint8:
		return int64(v)
	case uint16:
		return int64(v)
	case uint32:
		return int64(v)
	case uint64:
		return int64(v)
	}
	return 0
}

func (driver) SetSerializer(v serializer.Interface) {
	_serializer = v
}
func (driver) Serializer() serializer.Interface {
	return _serializer
}

func (driver) Marshal(data any) ([]byte, error) {
	return _serializer.Marshal(data)
}

func (driver) Unmarshal(data []byte, v any) error {
	return _serializer.Unmarshal(data, v)
}
