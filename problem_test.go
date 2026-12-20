package problem

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

var errDatabase = errors.New("database unavailable")

// ignoreCause compares Details without the unexported cause, which tests
// check separately with errors.Is.
var ignoreCause = cmpopts.IgnoreUnexported(Details{})

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int
		opts   []Option
		want   *Details
	}{
		{
			name:   "defaults to about:blank and status text",
			status: http.StatusNotFound,
			want:   &Details{Type: DefaultType, Title: "Not Found", Status: 404},
		},
		{
			name:   "custom type replaces title",
			status: http.StatusForbidden,
			opts: []Option{
				WithType("https://example.com/probs/out-of-credit", "You do not have enough credit."),
				WithDetail("Your current balance is 30, but that costs 50."),
				WithInstance("/account/12345/msgs/abc"),
				WithExtension("balance", 30),
			},
			want: &Details{
				Type:       "https://example.com/probs/out-of-credit",
				Title:      "You do not have enough credit.",
				Status:     403,
				Detail:     "Your current balance is 30, but that costs 50.",
				Instance:   "/account/12345/msgs/abc",
				Extensions: map[string]any{"balance": 30},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := New(tt.status, tt.opts...)
			if diff := cmp.Diff(tt.want, got, ignoreCause); diff != "" {
				t.Errorf("New(%d, ...) mismatch (-want +got):\n%s", tt.status, diff)
			}
		})
	}
}

func TestError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		d    *Details
		want string
	}{
		{
			name: "title only",
			d:    New(http.StatusNotFound),
			want: "problem: 404 Not Found",
		},
		{
			name: "detail preferred over title",
			d:    New(http.StatusNotFound, WithDetail("user 42 not found")),
			want: "problem: 404 user 42 not found",
		},
		{
			name: "cause appended",
			d:    New(http.StatusServiceUnavailable, WithCause(errDatabase)),
			want: "problem: 503 Service Unavailable: database unavailable",
		},
		{
			name: "zero value",
			d:    &Details{},
			want: "problem: 0",
		},
		{
			name: "nil",
			d:    nil,
			want: "problem: <nil>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.d.Error(); got != tt.want {
				t.Errorf("(%#v).Error() = %q, want %q", tt.d, got, tt.want)
			}
		})
	}
}

func TestErrorsAsAndIs(t *testing.T) {
	t.Parallel()

	var err error = New(http.StatusServiceUnavailable, WithCause(errDatabase))

	var d *Details
	if !errors.As(err, &d) {
		t.Fatalf("errors.As(%v, *Details) = false, want true", err)
	}
	if d.Status != http.StatusServiceUnavailable {
		t.Errorf("errors.As(...).Status = %d, want %d", d.Status, http.StatusServiceUnavailable)
	}
	if !errors.Is(err, errDatabase) {
		t.Errorf("errors.Is(%v, errDatabase) = false, want true", err)
	}
}

const outOfCreditType = "https://example.com/probs/out-of-credit"

// errOutOfCredit is a sentinel problem, as a user of the package would
// declare one.
var errOutOfCredit = New(http.StatusForbidden, WithType(outOfCreditType, "You do not have enough credit."))

func TestIs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		err    error
		target error
		want   bool
	}{
		{
			name:   "same type with different detail and status",
			err:    New(http.StatusPaymentRequired, WithType(outOfCreditType, "Other title"), WithDetail("balance is 30")),
			target: errOutOfCredit,
			want:   true,
		},
		{
			name:   "different type",
			err:    New(http.StatusForbidden, WithType("https://example.com/probs/frozen", "Account frozen")),
			target: errOutOfCredit,
			want:   false,
		},
		{
			name:   "about:blank with the same status",
			err:    New(http.StatusNotFound, WithDetail("user 42 not found")),
			target: New(http.StatusNotFound),
			want:   true,
		},
		{
			name:   "about:blank with a different status",
			err:    New(http.StatusInternalServerError),
			target: New(http.StatusNotFound),
			want:   false,
		},
		{
			name:   "empty type is about:blank",
			err:    &Details{Status: http.StatusNotFound},
			target: New(http.StatusNotFound),
			want:   true,
		},
		{
			name:   "wrapped problem",
			err:    fmt.Errorf("transfer: %w", New(http.StatusForbidden, WithType(outOfCreditType, "x"))),
			target: errOutOfCredit,
			want:   true,
		},
		{
			name:   "target is not a problem",
			err:    New(http.StatusForbidden, WithType(outOfCreditType, "x")),
			target: errDatabase,
			want:   false,
		},
		{
			name:   "target is a nil problem",
			err:    New(http.StatusNotFound),
			target: (*Details)(nil),
			want:   false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := errors.Is(tt.err, tt.target); got != tt.want {
				t.Errorf("errors.Is(%v, %v) = %t, want %t", tt.err, tt.target, got, tt.want)
			}
		})
	}
}

func TestIsAfterRead(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	sent := New(http.StatusForbidden, WithType(outOfCreditType, "You do not have enough credit."), WithDetail("balance is 30"))
	if err := Write(t.Context(), rec, sent); err != nil {
		t.Fatalf("Write(%+v) error = %v", sent, err)
	}
	got, err := Read(t.Context(), rec.Result())
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if !errors.Is(got, errOutOfCredit) {
		t.Errorf("errors.Is(Read(Write(%v)), errOutOfCredit) = false, want true", sent)
	}
}

func TestMarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		d    *Details
		want map[string]any
	}{
		{
			name: "zero value gets default type only",
			d:    &Details{},
			want: map[string]any{"type": DefaultType},
		},
		{
			name: "extensions sit alongside standard members",
			d: New(http.StatusForbidden,
				WithDetail("balance too low"),
				WithExtension("balance", 30),
			),
			want: map[string]any{
				"type":    DefaultType,
				"title":   "Forbidden",
				"status":  float64(403),
				"detail":  "balance too low",
				"balance": float64(30),
			},
		},
		{
			name: "cause is never serialised",
			d:    New(http.StatusInternalServerError, WithCause(errDatabase)),
			want: map[string]any{
				"type":   DefaultType,
				"title":  "Internal Server Error",
				"status": float64(500),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, err := json.Marshal(tt.d)
			if err != nil {
				t.Fatalf("json.Marshal(%+v) error = %v", tt.d, err)
			}
			var got map[string]any
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatalf("json.Unmarshal(%s) error = %v", b, err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("json.Marshal(%+v) mismatch (-want +got):\n%s", tt.d, diff)
			}
		})
	}
}

func TestMarshalJSONReservedExtension(t *testing.T) {
	t.Parallel()

	d := New(http.StatusBadRequest, WithExtension("status", 200))
	_, err := json.Marshal(d)
	if !errors.Is(err, ErrReservedMember) {
		t.Errorf("json.Marshal(%+v) error = %v, want %v", d, err, ErrReservedMember)
	}
}

func TestUnmarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want Details
	}{
		{
			name: "missing type defaults to about:blank",
			in:   `{"status": 404, "title": "Not Found"}`,
			want: Details{Type: DefaultType, Title: "Not Found", Status: 404},
		},
		{
			name: "unknown members become extensions",
			in:   `{"type": "https://example.com/probs/x", "balance": 30, "accounts": ["/a/1"]}`,
			want: Details{
				Type: "https://example.com/probs/x",
				Extensions: map[string]any{
					"balance":  json.Number("30"),
					"accounts": []any{"/a/1"},
				},
			},
		},
		{
			name: "large integers keep their precision",
			in:   `{"order_id": 9007199254740993}`,
			want: Details{
				Type:       DefaultType,
				Extensions: map[string]any{"order_id": json.Number("9007199254740993")},
			},
		},
		{
			name: "members with the wrong type are ignored",
			in:   `{"type": 7, "title": ["x"], "status": "404", "detail": "kept"}`,
			want: Details{Type: DefaultType, Detail: "kept"},
		},
		{
			name: "non-integer status is ignored",
			in:   `{"status": 404.5}`,
			want: Details{Type: DefaultType},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got Details
			if err := json.Unmarshal([]byte(tt.in), &got); err != nil {
				t.Fatalf("json.Unmarshal(%s) error = %v", tt.in, err)
			}
			if diff := cmp.Diff(tt.want, got, ignoreCause); diff != "" {
				t.Errorf("json.Unmarshal(%s) mismatch (-want +got):\n%s", tt.in, diff)
			}
		})
	}
}

func TestUnmarshalJSONNullKeepsValue(t *testing.T) {
	t.Parallel()

	d := New(http.StatusNotFound, WithExtension("balance", 30), WithCause(errDatabase))
	want := *d
	if err := json.Unmarshal([]byte("null"), d); err != nil {
		t.Fatalf("json.Unmarshal(null) error = %v", err)
	}
	if diff := cmp.Diff(want, *d, cmp.AllowUnexported(Details{}), cmpopts.EquateErrors()); diff != "" {
		t.Errorf("json.Unmarshal(null) changed the value (-want +got):\n%s", diff)
	}
}

func TestMarshalJSONByValue(t *testing.T) {
	t.Parallel()

	type envelope struct {
		Problem Details `json:"problem"`
	}
	in := envelope{Problem: *New(http.StatusNotFound, WithExtension("balance", 30))}

	b, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("json.Marshal(%+v) error = %v", in, err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("json.Unmarshal(%s) error = %v", b, err)
	}
	want := map[string]any{"problem": map[string]any{
		"type":    DefaultType,
		"title":   "Not Found",
		"status":  float64(404),
		"balance": float64(30),
	}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("json.Marshal(%+v) mismatch (-want +got):\n%s", in, diff)
	}
}

func TestUnmarshalJSONNotObject(t *testing.T) {
	t.Parallel()

	var d Details
	if err := json.Unmarshal([]byte(`["not", "an", "object"]`), &d); err == nil {
		t.Errorf("json.Unmarshal(array) error = nil, want error")
	}
}

// internalServerError is the body Write sends in place of an about:blank
// problem whose status cannot be used.
var internalServerError = map[string]any{
	"type":   DefaultType,
	"title":  "Internal Server Error",
	"status": float64(500),
}

func TestWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		d          *Details
		wantStatus int
		wantBody   map[string]any
	}{
		{
			name:       "uses the problem status",
			d:          New(http.StatusConflict),
			wantStatus: http.StatusConflict,
			wantBody:   map[string]any{"type": DefaultType, "title": "Conflict", "status": float64(409)},
		},
		{
			name:       "missing status becomes 500",
			d:          &Details{Title: "Oops"},
			wantStatus: http.StatusInternalServerError,
			wantBody:   internalServerError,
		},
		{
			name:       "status that is not an HTTP status becomes 500",
			d:          &Details{Status: 42},
			wantStatus: http.StatusInternalServerError,
			wantBody:   internalServerError,
		},
		{
			name:       "informational status becomes 500",
			d:          New(http.StatusEarlyHints),
			wantStatus: http.StatusInternalServerError,
			wantBody:   internalServerError,
		},
		{
			name:       "no content status becomes 500",
			d:          New(http.StatusNoContent),
			wantStatus: http.StatusInternalServerError,
			wantBody:   internalServerError,
		},
		{
			name:       "reset content status becomes 500",
			d:          New(http.StatusResetContent),
			wantStatus: http.StatusInternalServerError,
			wantBody:   internalServerError,
		},
		{
			name:       "not modified status becomes 500",
			d:          New(http.StatusNotModified),
			wantStatus: http.StatusInternalServerError,
			wantBody:   internalServerError,
		},
		{
			name:       "replaced status keeps a custom type's title",
			d:          New(http.StatusNoContent, WithType("https://example.com/probs/x", "Custom")),
			wantStatus: http.StatusInternalServerError,
			wantBody: map[string]any{
				"type":   "https://example.com/probs/x",
				"title":  "Custom",
				"status": float64(500),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			before := *tt.d
			rec := httptest.NewRecorder()
			if err := Write(t.Context(), rec, tt.d); err != nil {
				t.Fatalf("Write(%+v) error = %v", tt.d, err)
			}
			if rec.Code != tt.wantStatus {
				t.Errorf("Write(%+v) status = %d, want %d", tt.d, rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Content-Type"); got != MediaType {
				t.Errorf("Write(%+v) Content-Type = %q, want %q", tt.d, got, MediaType)
			}
			var got map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("Write(%+v) body %q is not JSON: %v", tt.d, rec.Body.String(), err)
			}
			if diff := cmp.Diff(tt.wantBody, got); diff != "" {
				t.Errorf("Write(%+v) body mismatch (-want +got):\n%s", tt.d, diff)
			}
			if diff := cmp.Diff(before, *tt.d, ignoreCause); diff != "" {
				t.Errorf("Write(%+v) changed its argument (-before +after):\n%s", tt.d, diff)
			}
		})
	}
}

func TestWriteNil(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	if err := Write(t.Context(), rec, nil); !errors.Is(err, ErrNil) {
		t.Errorf("Write(nil) error = %v, want %v", err, ErrNil)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("Write(nil) wrote %q, want nothing", rec.Body.String())
	}
}

func TestWriteReservedExtension(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	d := New(http.StatusBadRequest, WithExtension("type", "x"))
	if err := Write(t.Context(), rec, d); !errors.Is(err, ErrReservedMember) {
		t.Errorf("Write(%+v) error = %v, want %v", d, err, ErrReservedMember)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("Write(%+v) wrote %q, want nothing", d, rec.Body.String())
	}
}

func TestRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		contentType string
		statusCode  int
		body        string
		want        *Details
		wantErr     error
	}{
		{
			name:        "problem document",
			contentType: MediaType,
			statusCode:  http.StatusNotFound,
			body:        `{"title": "Not Found", "status": 404}`,
			want:        &Details{Type: DefaultType, Title: "Not Found", Status: 404},
		},
		{
			name:        "media type parameters are allowed",
			contentType: MediaType + "; charset=utf-8",
			statusCode:  http.StatusNotFound,
			body:        `{"status": 404}`,
			want:        &Details{Type: DefaultType, Status: 404},
		},
		{
			name:        "missing status taken from response",
			contentType: MediaType,
			statusCode:  http.StatusTeapot,
			body:        `{"title": "Short and stout"}`,
			want:        &Details{Type: DefaultType, Title: "Short and stout", Status: 418},
		},
		{
			name:        "plain JSON is not a problem",
			contentType: "application/json",
			statusCode:  http.StatusBadRequest,
			body:        `{"error": "bad"}`,
			wantErr:     ErrNotProblem,
		},
		{
			name:        "missing content type is not a problem",
			contentType: "",
			statusCode:  http.StatusBadRequest,
			body:        `{"status": 400}`,
			wantErr:     ErrNotProblem,
		},
		{
			name:        "oversize body is rejected",
			contentType: MediaType,
			statusCode:  http.StatusBadRequest,
			body:        strings.Repeat(" ", maxBodySize) + `{}`,
			wantErr:     ErrBodyTooLarge,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp := &http.Response{
				StatusCode: tt.statusCode,
				Header:     http.Header{"Content-Type": {tt.contentType}},
				Body:       io.NopCloser(strings.NewReader(tt.body)),
			}
			got, err := Read(t.Context(), resp)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Read(%.40q) error = %v, want %v", tt.body, err, tt.wantErr)
			}
			if diff := cmp.Diff(tt.want, got, ignoreCause); diff != "" {
				t.Errorf("Read(%.40q) mismatch (-want +got):\n%s", tt.body, diff)
			}
		})
	}
}

func TestReadMalformed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{name: "null", body: `null`},
		{name: "empty", body: ``},
		{name: "array", body: `[{"status": 400}]`},
		{name: "string", body: `"bad request"`},
		{name: "truncated object", body: `{"status": 4`},
		{name: "trailing data", body: `{"status": 400} {}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp := &http.Response{
				StatusCode: http.StatusBadRequest,
				Header:     http.Header{"Content-Type": {MediaType}},
				Body:       io.NopCloser(strings.NewReader(tt.body)),
			}
			got, err := Read(t.Context(), resp)
			if err == nil {
				t.Fatalf("Read(%q) = %+v, want error", tt.body, got)
			}
			// The prefix is the documented origin of every error this
			// package returns, so it is part of the behaviour under test.
			if !strings.HasPrefix(err.Error(), "problem: ") {
				t.Errorf("Read(%q) error = %q, want prefix %q", tt.body, err, "problem: ")
			}
		})
	}
}

func TestWriteReadRoundTrip(t *testing.T) {
	t.Parallel()

	want := New(http.StatusForbidden,
		WithType("https://example.com/probs/out-of-credit", "You do not have enough credit."),
		WithDetail("Your current balance is 30, but that costs 50."),
		WithInstance("/account/12345/msgs/abc"),
		WithExtension("balance", json.Number("30")),
	)

	rec := httptest.NewRecorder()
	if err := Write(t.Context(), rec, want); err != nil {
		t.Fatalf("Write(%+v) error = %v", want, err)
	}
	got, err := Read(t.Context(), rec.Result())
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if diff := cmp.Diff(want, got, ignoreCause); diff != "" {
		t.Errorf("Read(Write(d)) mismatch (-want +got):\n%s", diff)
	}
}
