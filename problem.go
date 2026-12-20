package problem

import (
	"fmt"
	"net/http"
)

// MediaType is the media type of a JSON problem details document.
const MediaType = "application/problem+json"

// DefaultType is the problem type that applies when none is given. It means
// the problem has no meaning beyond its HTTP status code (RFC 9457 §4.2.1).
const DefaultType = "about:blank"

// Details describes a single occurrence of a problem in an HTTP API.
//
// The zero value is usable: an empty Type is treated as [DefaultType].
type Details struct {
	// Type is a URI reference that identifies the problem type.
	Type string
	// Title is a short, human-readable summary of the problem type.
	Title string
	// Status is the HTTP status code for this occurrence of the problem.
	Status int
	// Detail is a human-readable explanation of this occurrence.
	Detail string
	// Instance is a URI reference that identifies this occurrence.
	Instance string
	// Extensions holds additional members defined by the problem type.
	// Their names must not clash with the standard members.
	Extensions map[string]any

	// cause is the underlying error. It is never serialised.
	cause error
}

var _ error = (*Details)(nil)

// Option configures a [Details] built by [New].
type Option func(*Details)

// New returns problem details for the given HTTP status code. Without options
// the problem has type [DefaultType] and the status text as its title, as RFC
// 9457 §4.2.1 recommends.
func New(status int, opts ...Option) *Details {
	d := &Details{
		Type:   DefaultType,
		Title:  http.StatusText(status),
		Status: status,
	}
	for _, opt := range opts {
		opt(d)
	}
	return d
}

// WithType sets the problem type URI and its title.
func WithType(uri, title string) Option {
	return func(d *Details) {
		d.Type = uri
		d.Title = title
	}
}

// WithDetail sets a human-readable explanation of this occurrence.
func WithDetail(detail string) Option {
	return func(d *Details) {
		d.Detail = detail
	}
}

// WithInstance sets the URI reference that identifies this occurrence.
func WithInstance(uri string) Option {
	return func(d *Details) {
		d.Instance = uri
	}
}

// WithExtension adds an extension member. RFC 9457 recommends names that
// start with a letter, contain only letters, digits and "_", and are at least
// three characters long.
func WithExtension(name string, value any) Option {
	return func(d *Details) {
		if d.Extensions == nil {
			d.Extensions = make(map[string]any)
		}
		d.Extensions[name] = value
	}
}

// WithCause records the underlying error. It is returned by Unwrap but is
// never sent to clients.
func WithCause(err error) Option {
	return func(d *Details) {
		d.cause = err
	}
}

// Error returns a description of the problem for logs. It includes the
// cause, so do not send it to clients.
func (d *Details) Error() string {
	if d == nil {
		return "problem: <nil>"
	}
	s := fmt.Sprintf("problem: %d", d.Status)
	if msg := d.message(); msg != "" {
		s += " " + msg
	}
	if d.cause != nil {
		s += ": " + d.cause.Error()
	}
	return s
}

// Unwrap returns the cause recorded with [WithCause], if any.
func (d *Details) Unwrap() error {
	if d == nil {
		return nil
	}
	return d.cause
}

// Is reports whether target is a *Details of the same problem type, so that
// [errors.Is] can match a problem against a sentinel declared with [New]. The
// type URI identifies a problem (RFC 9457 §3.1.1), so detail, instance and
// extensions are not compared. Problems of type [DefaultType] carry no meaning
// beyond their status, so they must also have the same status to match.
func (d *Details) Is(target error) bool {
	t, ok := target.(*Details)
	if !ok || d == nil || t == nil {
		return false
	}
	if d.typeURI() != t.typeURI() {
		return false
	}
	if d.typeURI() == DefaultType {
		return d.Status == t.Status
	}
	return true
}

// message returns the most specific human-readable text available.
func (d *Details) message() string {
	if d.Detail != "" {
		return d.Detail
	}
	return d.Title
}

// typeURI returns the problem type, applying the default.
func (d *Details) typeURI() string {
	if d.Type == "" {
		return DefaultType
	}
	return d.Type
}
