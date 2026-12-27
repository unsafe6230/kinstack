package inertia

import (
	"encoding/json"
	"io"
	"reflect"
	"time"

	"github.com/gofiber/fiber/v3"
)

var (
	marshalerType = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	timeType      = reflect.TypeOf(time.Time{})
)

// Views decorates another fiber.Views so page props never reach the browser
// with a nil slice.
//
// JSON has no nil-versus-empty distinction: a nil Go slice marshals to `null`,
// while the frontend validates props with Zod, where `z.array(...).default([])`
// only rescues `undefined`. A `null` therefore either blanks the page or turns
// a populated table into nothing at all. Normalising at the render boundary
// fixes the whole class in one place instead of in every mapper.
type Views struct {
	Inner fiber.Views
}

func (v Views) Load() error {
	if v.Inner == nil {
		return nil
	}
	return v.Inner.Load()
}

func (v Views) Render(out io.Writer, name string, binding any, layout ...string) error {
	if v.Inner == nil {
		return nil
	}
	return v.Inner.Render(out, name, NormalizeProps(binding), layout...)
}

// NormalizeProps replaces nil slices with empty slices and walks maps,
// interfaces, slices and structs so nested props are covered too. Only
// containers are rebuilt: scalars and types with their own marshaller keep
// their concrete type, so money and time keep their wire format.
func NormalizeProps(value any) any {
	return normalize(reflect.ValueOf(value)).Interface()
}

func normalize(value reflect.Value) reflect.Value {
	if !value.IsValid() {
		return reflect.ValueOf(any(nil))
	}
	switch value.Kind() {
	case reflect.Interface:
		return normalizeInterfaceValue(value)
	case reflect.Map:
		return normalizeMapValue(value)
	case reflect.Slice:
		return normalizeSliceValue(value)
	case reflect.Struct:
		return normalizeStructValue(value)
	default:
		return value
	}
}

func normalizeInterfaceValue(value reflect.Value) reflect.Value {
	if value.IsNil() {
		return value
	}
	rebuilt := reflect.New(value.Type()).Elem()
	rebuilt.Set(normalize(value.Elem()))
	return rebuilt
}

func normalizeMapValue(value reflect.Value) reflect.Value {
	if value.Type().Key().Kind() != reflect.String ||
		value.Type().Elem().Kind() != reflect.Interface {
		return value
	}
	if value.IsNil() {
		return reflect.MakeMapWithSize(value.Type(), 0)
	}
	rebuilt := reflect.MakeMapWithSize(value.Type(), value.Len())
	iter := value.MapRange()
	for iter.Next() {
		rebuilt.SetMapIndex(iter.Key(), normalize(iter.Value()))
	}
	return rebuilt
}

func normalizeSliceValue(value reflect.Value) reflect.Value {
	if value.IsNil() {
		return reflect.MakeSlice(value.Type(), 0, 0)
	}
	rebuilt := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
	for index := 0; index < value.Len(); index++ {
		rebuilt.Index(index).Set(normalize(value.Index(index)))
	}
	return rebuilt
}

func normalizeStructValue(value reflect.Value) reflect.Value {
	if ownsItsEncoding(value.Type()) {
		return value
	}
	rebuilt := reflect.New(value.Type()).Elem()
	rebuilt.Set(value)
	for index := 0; index < value.NumField(); index++ {
		if !value.Type().Field(index).IsExported() {
			continue
		}
		field := rebuilt.Field(index)
		if !field.CanSet() {
			continue
		}
		field.Set(normalize(field))
	}
	return rebuilt
}

// ownsItsEncoding reports whether a type serialises itself, in which case
// rebuilding its fields by reflection would be wrong.
func ownsItsEncoding(t reflect.Type) bool {
	return t == timeType || reflect.PointerTo(t).Implements(marshalerType)
}
