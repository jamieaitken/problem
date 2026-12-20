# problem

RFC 9457 Problem Details for HTTP APIs, for Go.

`problem.Details` is both a [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457.html)
problem details object and a Go `error`.

```go
// Server: translate a domain error at the HTTP boundary.
d := problem.New(http.StatusForbidden,
	problem.WithType("https://example.com/probs/out-of-credit", "You do not have enough credit."),
	problem.WithDetail("Your current balance is 30, but that costs 50."),
	problem.WithExtension("balance", 30),
	problem.WithCause(err), // for logs only; never serialised
)
if err := problem.Write(ctx, w, d); err != nil {
	// handle
}
```

That sends this response (the body is shown formatted; `Write` sends it on
one line):

```http
HTTP/1.1 403 Forbidden
Content-Type: application/problem+json

{
  "balance": 30,
  "detail": "Your current balance is 30, but that costs 50.",
  "status": 403,
  "title": "You do not have enough credit.",
  "type": "https://example.com/probs/out-of-credit"
}
```

The cause is not in the body. On the client, turn the response back into an
error:

```go
d, err := problem.Read(ctx, resp)
if err != nil {
	// not a problem+json response, or the body could not be decoded
	return err
}
fmt.Println(d.Extensions["balance"]) // 30 (a json.Number)
```

Declare problem types once and match them with `errors.Is`, on the server or
on a problem returned by `Read`:

```go
var ErrOutOfCredit = problem.New(http.StatusForbidden,
	problem.WithType("https://example.com/probs/out-of-credit", "You do not have enough credit."))

if errors.Is(err, ErrOutOfCredit) {
	// any problem of that type, whatever its detail
}
```

Two problems match when they have the same `type`. Problems of type
`about:blank` must also have the same `status`, so a 404 does not match a 500.

Behaviour follows the RFC:

- A missing `type` means `about:blank`, and `problem.New` uses the status text
  as the title in that case (§3.1.1, §4.2.1).
- Standard members with the wrong JSON type are ignored when decoding (§3.1).
- `Write` always sends the same status code in the status line and the
  `status` member (§3.1.2). A status that cannot carry a problem body (missing,
  outside 200–599, or 204, 205 or 304) is sent as 500 in both; for an
  `about:blank` problem the title becomes "Internal Server Error".
- Extension members are encoded alongside the standard members, and may not
  reuse their names. Names are case-sensitive, so `Type` is an extension.

Other behaviour worth knowing:

- A `Details` encodes correctly whether it is held by pointer or by value,
  for example as a struct field.
- Numbers in extension members decode as `json.Number`, so large integer IDs
  keep their precision. Convert with `Int64()` or `Float64()`.
- `Read` rejects bodies over 1 MiB (`ErrBodyTooLarge`) and bodies that are not
  a JSON object, including `null`.
- Return `error` rather than `*Details` from functions that may fail: a nil
  `*Details` stored in an `error` is not equal to `nil`.

Not supported:

- The XML format, `application/problem+xml` (RFC 9457 Appendix B).
- A `status` written as a decimal, such as `404.0`; it is ignored like any
  other wrongly typed member, and `Read` falls back to the response status.
- Checking extension member names against the RFC's naming advice.
