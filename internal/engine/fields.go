package engine

import (
	"sort"

	"github.com/IvanDec0/go-vips/internal/codec"
	"github.com/IvanDec0/go-vips/internal/core"
)

// Fields returns the metadata field names present on the image.
func (i *Image) Fields() ([]string, error) {
	if i == nil {
		return nil, core.NewError("fields", "", core.ErrClosed)
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.img == nil {
		return nil, core.NewError("fields", "", core.ErrClosed)
	}
	names := make([]string, 0, len(i.fields))
	for name := range i.fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// HasField reports whether a metadata field exists on the image.
func (i *Image) HasField(name string) bool {
	if i == nil || name == "" {
		return false
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.img == nil {
		return false
	}
	_, ok := i.fields[name]
	return ok
}

// StringField reads a string metadata field.
func (i *Image) StringField(name string) (string, bool) {
	if i == nil || name == "" {
		return "", false
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.img == nil {
		return "", false
	}
	field, ok := i.fields[name]
	if !ok || field.Kind != codec.FieldString {
		return "", false
	}
	return field.String, true
}

// IntField reads an integer metadata field.
func (i *Image) IntField(name string) (int, bool) {
	if i == nil || name == "" {
		return 0, false
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.img == nil {
		return 0, false
	}
	field, ok := i.fields[name]
	if !ok || field.Kind != codec.FieldInt {
		return 0, false
	}
	return field.Int, true
}

// DoubleField reads a double metadata field.
func (i *Image) DoubleField(name string) (float64, bool) {
	if i == nil || name == "" {
		return 0, false
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.img == nil {
		return 0, false
	}
	field, ok := i.fields[name]
	if !ok || field.Kind != codec.FieldDouble {
		return 0, false
	}
	return field.Double, true
}

// SetStringField sets a string metadata field.
func (i *Image) SetStringField(name, value string) error {
	if i == nil {
		return core.NewError("set string field", "", core.ErrClosed)
	}
	if name == "" {
		return core.NewError("set string field", "field name is empty", core.ErrInvalidOption)
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.img == nil {
		return core.NewError("set string field", "", core.ErrClosed)
	}
	i.fields[name] = codec.Field{Kind: codec.FieldString, String: value}
	return nil
}

// SetIntField sets an integer metadata field.
func (i *Image) SetIntField(name string, value int) error {
	if i == nil {
		return core.NewError("set int field", "", core.ErrClosed)
	}
	if name == "" {
		return core.NewError("set int field", "field name is empty", core.ErrInvalidOption)
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.img == nil {
		return core.NewError("set int field", "", core.ErrClosed)
	}
	i.fields[name] = codec.Field{Kind: codec.FieldInt, Int: value}
	return nil
}

// SetDoubleField sets a double metadata field.
func (i *Image) SetDoubleField(name string, value float64) error {
	if i == nil {
		return core.NewError("set double field", "", core.ErrClosed)
	}
	if name == "" {
		return core.NewError("set double field", "field name is empty", core.ErrInvalidOption)
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.img == nil {
		return core.NewError("set double field", "", core.ErrClosed)
	}
	i.fields[name] = codec.Field{Kind: codec.FieldDouble, Double: value}
	return nil
}

// RemoveField removes a metadata field.
func (i *Image) RemoveField(name string) error {
	if i == nil {
		return core.NewError("remove field", "", core.ErrClosed)
	}
	if name == "" {
		return core.NewError("remove field", "field name is empty", core.ErrInvalidOption)
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.img == nil {
		return core.NewError("remove field", "", core.ErrClosed)
	}
	delete(i.fields, name)
	return nil
}
