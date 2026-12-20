package problem_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/jamieaitken/problem"
)

var errOutOfCredit = errors.New("account: out of credit")

func ExampleNew() {
	d := problem.New(http.StatusForbidden,
		problem.WithType("https://example.com/probs/out-of-credit", "You do not have enough credit."),
		problem.WithDetail("Your current balance is 30, but that costs 50."),
		problem.WithExtension("balance", 30),
	)

	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(string(b))
	// Output:
	// {
	//   "balance": 30,
	//   "detail": "Your current balance is 30, but that costs 50.",
	//   "status": 403,
	//   "title": "You do not have enough credit.",
	//   "type": "https://example.com/probs/out-of-credit"
	// }
}

// This example translates a domain error into problem details at the HTTP
// boundary, keeping the domain error as the cause for logging.
func ExampleWrite() {
	handler := func(w http.ResponseWriter, r *http.Request) {
		err := errOutOfCredit // returned by business logic
		if errors.Is(err, errOutOfCredit) {
			d := problem.New(http.StatusForbidden, problem.WithCause(err))
			if err := problem.Write(r.Context(), w, d); err != nil {
				fmt.Println(err)
			}
		}
	}

	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodPost, "/transfer", nil))

	fmt.Println(rec.Code, rec.Header().Get("Content-Type"))
	fmt.Println(rec.Body.String())
	// Output:
	// 403 application/problem+json
	// {"status":403,"title":"Forbidden","type":"about:blank"}
}

func ExampleRead() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := problem.Write(r.Context(), w, problem.New(http.StatusNotFound)); err != nil {
			fmt.Println(err)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer resp.Body.Close()

	d, err := problem.Read(ctx, resp)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(d)
	// Output:
	// problem: 404 Not Found
}
