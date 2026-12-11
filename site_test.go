package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type shopTransport func(*http.Request) (*http.Response, error)

func (f shopTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestShopPublish(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		body         string
		transportErr error
		unconfirmed  bool
		rejected     bool
		unknown      []string
	}{
		{name: "success", status: 200, body: `{"success":true}`},
		{name: "unknown items", status: 400, body: `{"success":false,"message":"这些物品名不在商品库里","unknownItems":["无效测试物品"]}`, rejected: true, unknown: []string{"无效测试物品"}},
		{name: "other validation", status: 400, body: `{"success":false,"message":"请填写星空码"}`, rejected: true},
		{name: "malformed rejection", status: 400, body: `{"unknownItems":["wrong"],"message":2}`, rejected: true},
		{name: "explicit rejection", status: 200, body: `{"success":false}`, rejected: true},
		{name: "missing confirmation", status: 200, body: `{}`, unconfirmed: true},
		{name: "server failure", status: 500, body: `{"unknownItems":["wrong"]}`, unconfirmed: true},
		{name: "timeout", transportErr: context.DeadlineExceeded, unconfirmed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := shopClient{client: &http.Client{Transport: shopTransport(func(*http.Request) (*http.Response, error) {
				if tc.transportErr != nil {
					return nil, tc.transportErr
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}}
			err := client.publish(t.Context(), player{}, "test", []string{"无效测试物品"})
			rejection, rejected := errors.AsType[*shopRejection](err)
			if rejected != tc.rejected || errors.Is(err, errUnconfirmed) != tc.unconfirmed || (err == nil) != (!tc.rejected && !tc.unconfirmed) {
				t.Fatalf("publish returned %v, want rejected=%t unconfirmed=%t", err, tc.rejected, tc.unconfirmed)
			}
			if rejected && !slices.Equal(rejection.UnknownItems, tc.unknown) {
				t.Errorf("unknown items = %v, want %v", rejection.UnknownItems, tc.unknown)
			}
		})
	}
}
