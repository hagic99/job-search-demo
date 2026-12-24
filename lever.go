package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const leverEndpoint = "https://api.lever.co/v0/postings"

var boardSlug = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$`)

type job struct {
	ID, Title, Company, Location, Workplace, URL, Description string
	Reviewed                                                  bool
}

type batch struct {
	Jobs    []job
	Limited bool
}

type leverPosting struct {
	ID               string `json:"id"`
	Text             string `json:"text"`
	DescriptionPlain string `json:"descriptionPlain"`
	HostedURL        string `json:"hostedUrl"`
	WorkplaceType    string `json:"workplaceType"`
	Categories       struct {
		Location string `json:"location"`
	} `json:"categories"`
}

func collectLever(ctx context.Context, client *http.Client, endpoint, board string) (batch, error) {
	if !boardSlug.MatchString(board) {
		return batch{}, errors.New("enter a Lever board slug, such as the final part of its careers URL")
	}
	const pageSize = 50
	const maxPages = 10
	var result batch
	for page := 0; page < maxPages; page++ {
		query := url.Values{"mode": {"json"}, "limit": {strconv.Itoa(pageSize)}, "skip": {strconv.Itoa(page * pageSize)}}
		postings, err := leverPage(ctx, client, endpoint+"/"+url.PathEscape(board)+"?"+query.Encode())
		if err != nil {
			return batch{}, err
		}
		if len(postings) > pageSize {
			return batch{}, errors.New("Lever returned more postings than the requested page size")
		}
		for _, posting := range postings {
			title := strings.TrimSpace(posting.Text)
			if strings.TrimSpace(posting.ID) == "" || title == "" {
				return batch{}, errors.New("Lever returned a posting without an ID or title")
			}
			description := trimRunes(strings.TrimSpace(posting.DescriptionPlain), 12000)
			result.Jobs = append(result.Jobs, job{
				ID: posting.ID, Title: title, Company: board, Location: posting.Categories.Location,
				Workplace: posting.WorkplaceType, URL: leverListingURL(posting.HostedURL, board), Description: description,
			})
		}
		if len(postings) < pageSize {
			return result, nil
		}
	}
	result.Limited = true
	return result, nil
}

func leverPage(ctx context.Context, client *http.Client, address string) ([]leverPosting, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "job-search-demo (public job postings)")
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("read published Lever postings: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New("Lever is rate limiting this request; wait before running it again")
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Lever returned HTTP %d", res.StatusCode)
	}
	const maxBytes = 8 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("Lever response was larger than the demo's page limit")
	}
	var postings []leverPosting
	if err := json.Unmarshal(data, &postings); err != nil {
		return nil, fmt.Errorf("decode Lever postings: %w", err)
	}
	if postings == nil {
		return nil, errors.New("Lever returned an unexpected null response")
	}
	return postings, nil
}

func leverListingURL(raw, board string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" ||
		(u.Hostname() != "jobs.lever.co" && u.Hostname() != "jobs.eu.lever.co") ||
		!strings.HasPrefix(u.Path, "/"+board+"/") || u.Path == "/"+board+"/" {
		return ""
	}
	u.RawQuery, u.Fragment = "", ""
	return u.String()
}

func trimRunes(text string, limit int) string {
	runes := []rune(text)
	return string(runes[:min(limit, len(runes))])
}
