package problem

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
)

// maxBodySize limits how much of a response body [Read] decodes.
const maxBodySize = 1 << 20

// ErrNotProblem is returned by [Read] when a response is not a problem
// details document.
var ErrNotProblem = errors.New("problem: response is not " + MediaType)

// ErrBodyTooLarge is returned by [Read] when a response body is larger than
// 1 MiB.
var ErrBodyTooLarge = errors.New("problem: response body too large")

// ErrNil is returned by [Write] when given a nil *Details.
var ErrNil = errors.New("problem: nil details")

// Write sends d as the response, setting the Content-Type header and the
// status code. RFC 9457 §3.1.2 requires the response status to match the
// status member, so both come from d.Status.
//
// A status that cannot carry a problem body (missing, outside 200–599, or
// 204, 205 or 304) is sent as 500 Internal Server Error in both the status
// line and the body; for an about:blank problem the title becomes the
// matching status text. d itself is not changed.
//
// ctx is accepted for consistency with other I/O; Write does not use it yet.
func Write(ctx context.Context, w http.ResponseWriter, d *Details) error {
	if d == nil {
		return ErrNil
	}
	out := *d
	if !sendable(out.Status) {
		out.Status = http.StatusInternalServerError
		if out.typeURI() == DefaultType {
			out.Title = http.StatusText(out.Status)
		}
	}

	// Encode before writing the header, so an encoding error can still be
	// reported to the caller instead of sending a half-written response.
	body, err := json.Marshal(out)
	if err != nil {
		return fmt.Errorf("problem: encode: %w", err)
	}

	w.Header().Set("Content-Type", MediaType)
	w.WriteHeader(out.Status)
	if _, err := w.Write(body); err != nil {
		return fmt.Errorf("problem: write: %w", err)
	}
	return nil
}

// Read decodes the problem details in resp. It returns [ErrNotProblem] if the
// response's Content-Type is not [MediaType], [ErrBodyTooLarge] if the body
// is over 1 MiB, and an error if the body is not a JSON object. If the
// document has no status member, the response's status code is used. Read
// does not close resp.Body.
//
// ctx is accepted for consistency with other I/O; the body read is bound to
// the context of the request that produced resp.
func Read(ctx context.Context, resp *http.Response) (*Details, error) {
	mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || mediaType != MediaType {
		return nil, ErrNotProblem
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize+1))
	if err != nil {
		return nil, fmt.Errorf("problem: read body: %w", err)
	}
	if len(body) > maxBodySize {
		return nil, ErrBodyTooLarge
	}
	if !bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")) {
		return nil, errors.New("problem: decode: body is not a JSON object")
	}

	// Call UnmarshalJSON directly rather than json.Unmarshal: it validates
	// the body itself and its errors already carry the package prefix.
	var d Details
	if err := d.UnmarshalJSON(body); err != nil {
		return nil, err
	}
	if d.Status == 0 {
		d.Status = resp.StatusCode
	}
	return &d, nil
}

// sendable reports whether status can be sent with a problem details body.
func sendable(status int) bool {
	switch status {
	case http.StatusNoContent, http.StatusResetContent, http.StatusNotModified:
		return false
	}
	return status >= 200 && status <= 599
}
