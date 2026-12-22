package engine

import "github.com/IvanDec0/go-vips/internal/core"

// Fields returns the metadata field names present on the image.
func (i *Image) Fields() ([]string, error) {
	source, err := i.native("fields")
	if err != nil {
		return nil, err
	}
	defer source.Unref()
	return source.Fields()
}

// HasField reports whether a metadata field exists on the image.
func (i *Image) HasField(name string) bool {
	source, err := i.native("has field")
	if err != nil {
		return false
	}
	defer source.Unref()
	return source.HasField(name)
}

// StringField reads an exact string metadata field.
func (i *Image) StringField(name string) (string, bool) {
	source, err := i.native("read string field")
	if err != nil {
		return "", false
	}
	defer source.Unref()
	return source.StringField(name)
}

// IntField reads an exact integer metadata field.
func (i *Image) IntField(name string) (int, bool) {
	source, err := i.native("read int field")
	if err != nil {
		return 0, false
	}
	defer source.Unref()
	return source.IntField(name)
}

// DoubleField reads an exact double metadata field.
func (i *Image) DoubleField(name string) (float64, bool) {
	source, err := i.native("read double field")
	if err != nil {
		return 0, false
	}
	defer source.Unref()
	return source.DoubleField(name)
}

// SetStringField sets a string metadata field.
func (i *Image) SetStringField(name, value string) error {
	source, err := i.native("set string field")
	if err != nil {
		return err
	}
	defer source.Unref()
	return source.SetStringField(name, value)
}

// SetIntField sets an integer metadata field.
func (i *Image) SetIntField(name string, value int) error {
	source, err := i.native("set int field")
	if err != nil {
		return err
	}
	defer source.Unref()
	return source.SetIntField(name, value)
}

// SetDoubleField sets a double metadata field.
func (i *Image) SetDoubleField(name string, value float64) error {
	source, err := i.native("set double field")
	if err != nil {
		return err
	}
	defer source.Unref()
	return source.SetDoubleField(name, value)
}

// RemoveField removes a metadata field.
func (i *Image) RemoveField(name string) error {
	source, err := i.native("remove field")
	if err != nil {
		return err
	}
	defer source.Unref()
	if name == "" {
		return core.NewError("remove field", "field name is empty", core.ErrInvalidOption)
	}
	source.RemoveField(name)
	return nil
}
