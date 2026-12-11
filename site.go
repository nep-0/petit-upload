package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const shopURL = "https://xbgd.sanha2333.cn/trade/shop"
const shopAPI = "https://xbgd.sanha2333.cn/api/shop/shop/items"

var errUnconfirmed = problem("publication not confirmed; check the site before submitting again")

type shopRejection struct {
	Status       shopStatus
	Message      string
	UnknownItems []string
}

func (e *shopRejection) Error() string {
	if e.Message == "" {
		if e.Status == 0 {
			return "publication rejected"
		}
		return e.Status.Error()
	}
	return e.Message
}

type shopListing struct {
	Name         string    `json:"item_name"`
	Nickname     string    `json:"author_name"`
	UID          string    `json:"author_uid"`
	StarCode     string    `json:"star_code"`
	CatalogPrice *int      `json:"catalog_price"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

type shopPage struct {
	Listings   []shopListing `json:"items"`
	NextCursor string        `json:"nextCursor"`
}

type shopClient struct{ client *http.Client }

func newShopClient() shopClient {
	return shopClient{client: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func shopDay(now time.Time) time.Time {
	local := now.In(time.FixedZone("UTC+8", 8*60*60)).Add(-6 * time.Hour)
	return time.Date(local.Year(), local.Month(), local.Day(), 6, 0, 0, 0, local.Location())
}

func (s shopClient) search(ctx context.Context, query, cursor string) (shopPage, error) {
	params := url.Values{"limit": {"25"}, "page": {"1"}}
	if query != "" {
		params.Set("search", query)
	}
	if cursor != "" {
		params.Set("cursor", cursor)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, shopAPI+"?"+params.Encode(), nil)
	if err != nil {
		return shopPage{}, err
	}
	var response struct {
		Success bool     `json:"success"`
		Data    shopPage `json:"data"`
	}
	if err := s.send(req, &response); err != nil {
		return shopPage{}, err
	}
	if !response.Success {
		return shopPage{}, problem("site did not return listings")
	}
	day := shopDay(time.Now())
	rows := response.Data.Listings[:0]
	for _, row := range response.Data.Listings {
		if row.Status == "active" && !row.CreatedAt.Before(day) {
			rows = append(rows, row)
		}
	}
	response.Data.Listings = rows
	return response.Data, nil
}

func (s shopClient) publish(ctx context.Context, owner player, token string, names []string) error {
	body, err := json.Marshal(struct {
		UID      string   `json:"authorUid"`
		StarCode string   `json:"starCode"`
		Nickname string   `json:"authorName"`
		Names    []string `json:"itemNames"`
		Token    string   `json:"authorClientToken"`
	}{owner.UID, owner.StarCode, owner.Nickname, names, token})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, shopAPI+"/batch", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	var response struct {
		Success      *bool    `json:"success"`
		Message      string   `json:"message"`
		UnknownItems []string `json:"unknownItems"`
	}
	if err := s.send(req, &response); err != nil {
		var rejection *shopRejection
		if errors.As(err, &rejection) {
			return rejection
		}
		return errors.Join(errUnconfirmed, err)
	}
	if response.Success == nil {
		return errUnconfirmed
	}
	if !*response.Success {
		return &shopRejection{Message: strings.TrimSpace(response.Message), UnknownItems: response.UnknownItems}
	}
	return nil
}

type shopStatus int

func (s shopStatus) Error() string { return fmt.Sprintf("shop returned HTTP %d", s) }

func (s shopClient) send(req *http.Request, out any) error {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "PetitUpload/0.1")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	status := shopStatus(resp.StatusCode)
	rejected := req.Method == http.MethodPost && status >= 400 && status < 500
	if !rejected && (status < 200 || status >= 300) {
		return status
	}
	const maxBody = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if rejected {
		rejection := &shopRejection{Status: status}
		if err == nil && len(data) <= maxBody {
			var detail struct {
				Message      string   `json:"message"`
				UnknownItems []string `json:"unknownItems"`
			}
			if json.Unmarshal(data, &detail) == nil {
				rejection.Message = strings.TrimSpace(detail.Message)
				rejection.UnknownItems = detail.UnknownItems
			}
		}
		return rejection
	}
	if err != nil {
		return err
	}
	if len(data) > maxBody {
		return problem("shop response exceeded %d bytes", maxBody)
	}
	return json.Unmarshal(data, out)
}
