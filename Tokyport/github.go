package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Repo struct {
	Name            string   `json:"name"`
	FullName        string   `json:"full_name"`
	Description     string   `json:"description"`
	HTMLURL         string   `json:"html_url"`
	DefaultBranch   string   `json:"default_branch"`
	Topics          []string `json:"topics"`
	StargazersCount int      `json:"stargazers_count"`
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

func githubToken() string {
	return strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
}

func doJSONGet(u string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
		}
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "tokyport")
		if tok := githubToken(); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode == 200 {
			return body, nil
		}
		if resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("GitHub API %d: %s", resp.StatusCode, truncate(string(body), 200))
			continue
		}
		return nil, fmt.Errorf("GitHub API %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	return nil, lastErr
}

func searchRepos(query string) ([]Repo, error) {
	u := fmt.Sprintf("https://api.github.com/search/repositories?q=%s&per_page=30", url.QueryEscape(query))
	body, err := doJSONGet(u)
	if err != nil {
		return nil, err
	}
	var result struct {
		Items []Repo `json:"items"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("invalid GitHub response: %w", err)
	}
	return result.Items, nil
}

func searchAll(query string) ([]Repo, error) {
	q := fmt.Sprintf("%s topic:tokyport OR %s topic:tokype OR %s topic:tokype-library", query, query, query)
	return searchRepos(q)
}

func downloadString(u string) (string, error) {
	body, err := doJSONGet(u)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func downloadFile(u, dst string) error {
	resp, err := httpClient.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d for %s", resp.StatusCode, u)
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	return out.Close()
}

func rawURL(fullName, branch, path string) string {
	return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s", fullName, branch, path)
}
