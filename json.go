package problem

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrReservedMember is returned when an extension member uses the name of a
// standard member.
var ErrReservedMember = errors.New("problem: extension uses a reserved member name")

// reserved holds the names of the standard members.
var reserved = map[string]bool{
	"type":     true,
	"title":    true,
	"status":   true,
	"detail":   true,
	"instance": true,
}

var (
	_ json.Marshaler   = Details{}
	_ json.Marshaler   = (*Details)(nil)
	_ json.Unmarshaler = (*Details)(nil)
)

// MarshalJSON encodes the problem with its extension members alongside the
// standard members, as RFC 9457 requires. Empty standard members other than
// type are left out.
//
// MarshalJSON has a value receiver, unlike the other methods, so that a
// Details held by value (in a struct field, slice or map) is still encoded
// as a problem details object.
func (d Details) MarshalJSON() ([]byte, error) {
	members := make(map[string]any, len(d.Extensions)+len(reserved))
	for name, v := range d.Extensions {
		if reserved[name] {
			return nil, fmt.Errorf("%w: %q", ErrReservedMember, name)
		}
		members[name] = v
	}
	members["type"] = d.typeURI()
	setString(members, "title", d.Title)
	setString(members, "detail", d.Detail)
	setString(members, "instance", d.Instance)
	if d.Status != 0 {
		members["status"] = d.Status
	}
	return json.Marshal(members)
}

// UnmarshalJSON decodes a problem details object. Following RFC 9457 §3.1, a
// standard member whose value has the wrong JSON type is ignored, and a
// missing type is treated as [DefaultType]. Unknown members are kept in
// Extensions, with numbers decoded as [json.Number] so large integers keep
// their precision. Decoding JSON null leaves d unchanged.
func (d *Details) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, []byte("null")) {
		return nil
	}

	var members map[string]json.RawMessage
	if err := json.Unmarshal(b, &members); err != nil {
		return fmt.Errorf("problem: decode: %w", err)
	}

	*d = Details{}
	standard := map[string]any{
		"type":     &d.Type,
		"title":    &d.Title,
		"status":   &d.Status,
		"detail":   &d.Detail,
		"instance": &d.Instance,
	}
	for name, raw := range members {
		if dst, ok := standard[name]; ok {
			decodeMember(raw, dst)
			continue
		}
		if err := d.decodeExtension(name, raw); err != nil {
			return err
		}
	}
	if d.Type == "" {
		d.Type = DefaultType
	}
	return nil
}

// decodeMember decodes a standard member into dst. A decoding error is
// deliberately ignored: RFC 9457 §3.1 says a member whose value has the wrong
// type MUST be ignored, which leaves dst at its zero value.
func decodeMember(raw json.RawMessage, dst any) {
	if err := json.Unmarshal(raw, dst); err != nil {
		return
	}
}

// decodeExtension decodes an extension member into d.Extensions.
func (d *Details) decodeExtension(name string, raw json.RawMessage) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return fmt.Errorf("problem: decode extension %q: %w", name, err)
	}
	if d.Extensions == nil {
		d.Extensions = make(map[string]any)
	}
	d.Extensions[name] = v
	return nil
}

// setString sets members[name] to s unless s is empty.
func setString(members map[string]any, name, s string) {
	if s == "" {
		return
	}
	members[name] = s
}
