package ipnetblocks

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"testing"
)

// parsedCalls are the calls that return the parsed answer, each with an answer that it can parse and that has no error
// message of the API in it.
var parsedCalls = []struct {
	name   string
	answer string
	call   func(context.Context, *Client) (interface{}, *Response, error)
}{
	{"GetByIP", `{}`, func(ctx context.Context, c *Client) (interface{}, *Response, error) {
		return c.GetByIP(ctx, net.IP{192, 0, 2, 1})
	}},
	{"GetByCIDR", `{}`, func(ctx context.Context, c *Client) (interface{}, *Response, error) {
		return c.GetByCIDR(ctx, net.IPNet{IP: net.IP{192, 0, 2, 1}, Mask: net.CIDRMask(24, 32)})
	}},
	{"GetByASN", `{}`, func(ctx context.Context, c *Client) (interface{}, *Response, error) {
		return c.GetByASN(ctx, 64496)
	}},
	{"GetByOrg", `{}`, func(ctx context.Context, c *Client) (interface{}, *Response, error) {
		return c.GetByOrg(ctx, "example")
	}},
}

// An answer with an error status is a failed call, whatever its body is. Without an error the caller takes the empty
// result for the answer.
func TestErrorStatusIsAnError(t *testing.T) {
	for _, tt := range parsedCalls {
		tt := tt
		for _, status := range []int{200, 300, 401, 429, 500, 503} {
			status := status
			t.Run(tt.name+"/"+strconv.Itoa(status), func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(status)
					_, _ = io.WriteString(w, tt.answer)
				}))
				defer server.Close()
				serverURL, err := url.Parse(server.URL)
				if err != nil {
					t.Fatal(err)
				}

				got, resp, err := tt.call(context.Background(), NewClient(apiKey, ClientParams{IPNetblocksBaseURL: serverURL}))

				if resp == nil || resp.StatusCode != status || string(resp.Body) != tt.answer {
					t.Errorf("response = %v, want the server's", resp)
				}
				if status == 200 {
					if err != nil {
						t.Errorf("error = %v, want none", err)
					}
					return
				}
				var statusErr *ErrorResponse
				if !errors.As(err, &statusErr) || statusErr.Response.StatusCode != status {
					t.Errorf("error = %v, want an ErrorResponse with status %d", err, status)
				}
				if !reflect.ValueOf(got).IsZero() {
					t.Errorf("result = %v, want none", got)
				}
			})
		}
	}
}

// The answer has a field for the text of an error. The error for its status must not lose it.
func TestErrorStatusKeepsTheErrorText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"search":"example","error":"test error"}`)
	}))
	defer server.Close()
	serverURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := NewClient(apiKey, ClientParams{IPNetblocksBaseURL: serverURL})

	for _, tt := range parsedCalls {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := tt.call(context.Background(), client)
			if want := "API failed with status code: 400 (test error)"; err == nil || err.Error() != want {
				t.Errorf("error = %v, want %s", err, want)
			}
		})
	}
}
