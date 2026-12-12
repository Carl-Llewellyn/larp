// larp-gh-tend: the repository chores larpcity/larp runs as GitHub Actions that a fork cannot (scheduled
// workflows are off on forks; two are guarded to larpcity/larp), run from a timer on a server instead.
//
//	stale      needs-logs issues: a reminder after 5 days without activity, closed 5 days later
//	           (.github/workflows/stale-needs-logs.yml, actions/stale@v9 with its settings)
//	malware    comments, review comments and issues since the last run that carry a remote-execution
//	           dropper pattern: deleted (comments) or closed and locked (issues), with a notice
//	           (.github/workflows/anti-malware-comments.yml)
//	prgroups   each open PR's "Related open PRs" comment, kept up to date
//	           (tools/pr-groups/pr_groups.py --pr N --post, which upstream runs after each PR's CI)
//
// Standard library only; build with CGO_ENABLED=0. The token comes from $GH_TOKEN or the file in
// $GH_TOKEN_FILE (or systemd's $CREDENTIALS_DIRECTORY/token); state (the last malware scan time) lives in $STATE_DIRECTORY.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	repo   string
	dryRun bool
	token  string
	client = &http.Client{Timeout: 60 * time.Second}
)

func main() {
	flag.StringVar(&repo, "repo", "Carl-Llewellyn/larp", "owner/name")
	flag.BoolVar(&dryRun, "dry-run", false, "say what would change, change nothing")
	jobs := flag.String("jobs", "stale,malware,prgroups", "comma-separated jobs to run")
	fromJSON := flag.String("from-json", "", "prgroups: read open PRs from this file (pr_groups.py --save-json), print, post nothing")
	reportPR := flag.Int("pr", 0, "with -from-json: print this PR's related-PRs comment instead of the group report")
	flag.Parse()
	log.SetFlags(0)

	if *fromJSON != "" {
		prs, err := readPRs(*fromJSON)
		if err != nil {
			log.Fatal(err)
		}
		links := findLinks(prs, repo)
		if *reportPR != 0 {
			for _, p := range prs {
				if p.Number == *reportPR {
					if body, ok := renderNeighbours(p, prs, links); ok {
						fmt.Println(body)
					} else {
						fmt.Printf("No related open PRs for #%d.\n", *reportPR)
					}
					return
				}
			}
			fmt.Printf("#%d is not an open PR.\n", *reportPR)
			return
		}
		fmt.Println(renderReport(prs, links, findGroups(prs, links, 2)))
		return
	}

	token = strings.TrimSpace(os.Getenv("GH_TOKEN"))
	f := os.Getenv("GH_TOKEN_FILE")
	if d := os.Getenv("CREDENTIALS_DIRECTORY"); f == "" && d != "" { // systemd LoadCredential=token:...
		f = filepath.Join(d, "token")
	}
	if token == "" && f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			log.Fatalf("token file: %v", err)
		}
		token = strings.TrimSpace(string(b))
	}
	if token == "" {
		log.Fatal("no token: set GH_TOKEN or GH_TOKEN_FILE, or LoadCredential=token:...")
	}
	failed := false
	for _, j := range strings.Split(*jobs, ",") {
		var err error
		switch strings.TrimSpace(j) {
		case "stale":
			err = staleNeedsLogs()
		case "malware":
			err = malwareScan()
		case "prgroups":
			err = prGroups()
		case "":
		default:
			err = fmt.Errorf("unknown job %q", j)
		}
		if err != nil {
			log.Printf("%s: %v", j, err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}

// ---- GitHub API ----

type apiError struct {
	status int
	body   string
}

func (e *apiError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.status, e.body) }

// call sends one request; out (if not nil) gets the decoded JSON. Returns the Link header's next URL.
func call(method, url string, in, out interface{}) (string, error) {
	if !strings.HasPrefix(url, "https://") {
		url = "https://api.github.com/" + strings.TrimPrefix(url, "/")
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return "", err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "larp-gh-tend")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 300 {
		return "", &apiError{resp.StatusCode, strings.TrimSpace(string(data))}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return "", fmt.Errorf("%s %s: %v", method, url, err)
		}
	}
	return nextLink(resp.Header.Get("Link")), nil
}

var linkNextRE = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

func nextLink(h string) string {
	if m := linkNextRE.FindStringSubmatch(h); m != nil {
		return m[1]
	}
	return ""
}

// list fetches every page of a list endpoint into a slice of T.
func list[T any](url string) ([]T, error) {
	var all []T
	for url != "" {
		var page []T
		next, err := call("GET", url, nil, &page)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		url = next
	}
	return all, nil
}

// change is a write: logged always, sent unless -dry-run.
func change(what, method, url string, in interface{}) error {
	log.Printf("%s%s", map[bool]string{true: "[dry-run] ", false: ""}[dryRun], what)
	if dryRun {
		return nil
	}
	_, err := call(method, url, in, nil)
	return err
}

type user struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

type label struct {
	Name string `json:"name"`
}

type issue struct {
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	State       string          `json:"state"`
	User        user            `json:"user"`
	Assoc       string          `json:"author_association"`
	Labels      []label         `json:"labels"`
	UpdatedAt   time.Time       `json:"updated_at"`
	PullRequest json.RawMessage `json:"pull_request"`
}

func (i issue) has(name string) bool {
	for _, l := range i.Labels {
		if strings.EqualFold(l.Name, name) {
			return true
		}
	}
	return false
}

type comment struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	User      user      `json:"user"`
	Assoc     string    `json:"author_association"`
	CreatedAt time.Time `json:"created_at"`
	IssueURL  string    `json:"issue_url"`       // issue comments
	PullURL   string    `json:"pull_request_url"` // review comments
}

var me string

func login() (string, error) {
	if me != "" {
		return me, nil
	}
	var u user
	if _, err := call("GET", "user", nil, &u); err != nil {
		return "", err
	}
	me = u.Login
	return me, nil
}

// ---- stale: actions/stale@v9 as stale-needs-logs.yml configures it ----

const (
	staleLabel   = "Stale" // actions/stale's default stale-issue-label
	staleDays    = 5
	closeDays    = 5
	staleMessage = "Friendly reminder: this issue is still waiting for logs (`bin\\larp.exe zip-logs`, " +
		"`logs\\play.log`, or a `LARP_D3D12_DRED=1` log for GPU hangs). Please drag and drop " +
		"them here within 5 days or this issue will auto-close as incomplete (you can reopen " +
		"anytime once logs are attached!).\n"
	closeMessage = "Closing automatically because no logs were attached after 10 days. Feel free to " +
		"comment with `bin\\larp.exe zip-logs` attached and we will gladly reopen and investigate!\n"
)

var staleExempt = []string{"pinned", "confirmed", "in-progress"}

type event struct {
	Event     string    `json:"event"`
	Label     label     `json:"label"`
	CreatedAt time.Time `json:"created_at"`
}

func staleNeedsLogs() error {
	self, err := login()
	if err != nil {
		return err
	}
	issues, err := list[issue](fmt.Sprintf("repos/%s/issues?state=open&labels=needs-logs&per_page=100", repo))
	if err != nil {
		return err
	}
	ops := 0
	now := time.Now()
	for _, is := range issues {
		if len(is.PullRequest) > 0 && string(is.PullRequest) != "null" {
			continue
		}
		exempt := false
		for _, e := range staleExempt {
			exempt = exempt || is.has(e)
		}
		if exempt || ops >= 50 { // operations-per-run: 50
			continue
		}
		n := is.Number
		if !is.has(staleLabel) {
			if now.Sub(is.UpdatedAt) < staleDays*24*time.Hour {
				continue
			}
			ops++
			if err := change(fmt.Sprintf("#%d: stale (no activity since %s)", n, is.UpdatedAt.Format(time.RFC3339)),
				"POST", fmt.Sprintf("repos/%s/issues/%d/comments", repo, n), map[string]string{"body": staleMessage}); err != nil {
				return err
			}
			if err := change(fmt.Sprintf("#%d: label %s", n, staleLabel), "POST",
				fmt.Sprintf("repos/%s/issues/%d/labels", repo, n), map[string][]string{"labels": {staleLabel}}); err != nil {
				return err
			}
			continue
		}
		// Marked stale: when? Activity by anyone but us since then takes the mark away.
		events, err := list[event](fmt.Sprintf("repos/%s/issues/%d/events?per_page=100", repo, n))
		if err != nil {
			return err
		}
		var marked time.Time
		for _, e := range events {
			if e.Event == "labeled" && strings.EqualFold(e.Label.Name, staleLabel) && e.CreatedAt.After(marked) {
				marked = e.CreatedAt
			}
		}
		if marked.IsZero() {
			marked = is.UpdatedAt
		}
		comments, err := list[comment](fmt.Sprintf("repos/%s/issues/%d/comments?since=%s&per_page=100", repo, n, marked.Format(time.RFC3339)))
		if err != nil {
			return err
		}
		active := false
		for _, c := range comments {
			if c.CreatedAt.After(marked) && c.User.Login != self && c.User.Type != "Bot" {
				active = true
			}
		}
		ops++
		switch {
		case active:
			err = change(fmt.Sprintf("#%d: active again, %s removed", n, staleLabel), "DELETE",
				fmt.Sprintf("repos/%s/issues/%d/labels/%s", repo, n, staleLabel), nil)
		case now.Sub(marked) >= closeDays*24*time.Hour:
			if err = change(fmt.Sprintf("#%d: closed (stale since %s)", n, marked.Format(time.RFC3339)), "POST",
				fmt.Sprintf("repos/%s/issues/%d/comments", repo, n), map[string]string{"body": closeMessage}); err == nil {
				err = change(fmt.Sprintf("#%d: state closed, not planned", n), "PATCH", fmt.Sprintf("repos/%s/issues/%d", repo, n),
					map[string]string{"state": "closed", "state_reason": "not_planned"})
			}
		default:
			ops--
		}
		if err != nil {
			return err
		}
	}
	log.Printf("stale: %d open needs-logs issues, %d changed", len(issues), ops)
	return nil
}

// ---- malware: anti-malware-comments.yml ----

var malwarePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\biex\s*\(`),
	regexp.MustCompile(`(?i)\binvoke-expression\b`),
	regexp.MustCompile(`(?i)\b(irm|iwr|invoke-restmethod|invoke-webrequest)\b[\s\S]{0,120}(\||iex|invoke-expression|scriptblock)`),
	regexp.MustCompile(`(?i)\b(downloadstring|downloadfile)\s*\(`),
	regexp.MustCompile(`(?i)powershell(?:\.exe)?\s+[^\n]*(-enc\b|-encodedcommand\b)`),
	regexp.MustCompile(`(?i)\bcertutil(?:\.exe)?\s+[^\n]*-urlcache\b`),
	regexp.MustCompile(`(?i)\bbitsadmin(?:\.exe)?\s+[^\n]*/transfer\b`),
	regexp.MustCompile(`(?i)\bmshta(?:\.exe)?\s+https?:`),
	regexp.MustCompile(`(?i)\b(curl|wget)\b[^\n|]*\|\s*(ba)?sh\b`),
	regexp.MustCompile(`(?i)syscache|cache\.\{1\}bs`),
}

func malwareHit(body string) string {
	for _, re := range malwarePatterns {
		if re.MatchString(body) {
			return re.String()
		}
	}
	return ""
}

func trusted(assoc string) bool {
	return assoc == "OWNER" || assoc == "MEMBER" || assoc == "COLLABORATOR"
}

func numberFromURL(u string) int {
	n, _ := strconv.Atoi(u[strings.LastIndex(u, "/")+1:])
	return n
}

func malwareScan() error {
	stateFile := filepath.Join(stateDir(), "malware-since")
	since := time.Now().Add(-2 * time.Hour)
	if b, err := os.ReadFile(stateFile); err == nil {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b))); err == nil {
			since = t.Add(-5 * time.Minute) // overlap: an edit at the boundary is not missed
		}
	}
	started := time.Now().UTC()
	q := "since=" + since.UTC().Format(time.RFC3339) + "&per_page=100"
	hits := 0

	comments, err := list[comment](fmt.Sprintf("repos/%s/issues/comments?sort=updated&direction=asc&%s", repo, q))
	if err != nil {
		return err
	}
	for _, c := range comments {
		hit := malwareHit(c.Body)
		if hit == "" || trusted(c.Assoc) {
			continue
		}
		hits++
		n := numberFromURL(c.IssueURL)
		log.Printf("malware pattern (%s) in comment %d on #%d from @%s", hit, c.ID, n, c.User.Login)
		if err := change(fmt.Sprintf("#%d: comment %d deleted", n, c.ID), "DELETE", fmt.Sprintf("repos/%s/issues/comments/%d", repo, c.ID), nil); err != nil {
			return err
		}
		if err := change(fmt.Sprintf("#%d: notice", n), "POST", fmt.Sprintf("repos/%s/issues/%d/comments", repo, n), map[string]string{"body": fmt.Sprintf(
			"⚠️ **Automated Security Notice:** A comment from `@%s` was automatically deleted because it contained a known remote-execution / malware dropper pattern. **Never run PowerShell `iex (irm ...)` or encoded download commands posted by strangers on GitHub issues.**", c.User.Login)}); err != nil {
			return err
		}
	}

	reviews, err := list[comment](fmt.Sprintf("repos/%s/pulls/comments?sort=updated&direction=asc&%s", repo, q))
	if err != nil {
		return err
	}
	for _, c := range reviews {
		hit := malwareHit(c.Body)
		if hit == "" || trusted(c.Assoc) {
			continue
		}
		hits++
		n := numberFromURL(c.PullURL)
		log.Printf("malware pattern (%s) in review comment %d on #%d from @%s", hit, c.ID, n, c.User.Login)
		if err := change(fmt.Sprintf("#%d: review comment %d deleted", n, c.ID), "DELETE", fmt.Sprintf("repos/%s/pulls/comments/%d", repo, c.ID), nil); err != nil {
			return err
		}
		if err := change(fmt.Sprintf("#%d: notice", n), "POST", fmt.Sprintf("repos/%s/issues/%d/comments", repo, n), map[string]string{"body": fmt.Sprintf(
			"⚠️ **Automated Security Notice:** A review comment from `@%s` was automatically deleted because it contained a known remote-execution / malware dropper pattern. **Never run PowerShell `iex (irm ...)` or encoded download commands posted by strangers.**", c.User.Login)}); err != nil {
			return err
		}
	}

	issues, err := list[issue](fmt.Sprintf("repos/%s/issues?state=all&sort=updated&direction=asc&%s", repo, q))
	if err != nil {
		return err
	}
	for _, is := range issues {
		if len(is.PullRequest) > 0 && string(is.PullRequest) != "null" { // the workflow's issues event: issues only
			continue
		}
		hit := malwareHit(is.Body)
		if hit == "" || trusted(is.Assoc) || is.State == "closed" && strings.HasPrefix(is.Body, "_[Removed") {
			continue
		}
		hits++
		n := is.Number
		log.Printf("malware pattern (%s) in issue #%d from @%s", hit, n, is.User.Login)
		_ = change(fmt.Sprintf("#%d: label spam", n), "POST", fmt.Sprintf("repos/%s/issues/%d/labels", repo, n), map[string][]string{"labels": {"spam"}})
		if err := change(fmt.Sprintf("#%d: closed, body removed", n), "PATCH", fmt.Sprintf("repos/%s/issues/%d", repo, n),
			map[string]string{"state": "closed", "body": "_[Removed by automated anti-malware guard]_"}); err != nil {
			return err
		}
		_ = change(fmt.Sprintf("#%d: locked", n), "PUT", fmt.Sprintf("repos/%s/issues/%d/lock", repo, n), map[string]string{"lock_reason": "spam"})
	}

	log.Printf("malware: since %s, %d comments, %d review comments, %d issues/PRs scanned, %d hits",
		since.UTC().Format(time.RFC3339), len(comments), len(reviews), len(issues), hits)
	if !dryRun {
		return os.WriteFile(stateFile, []byte(started.Format(time.RFC3339)+"\n"), 0o600)
	}
	return nil
}

func stateDir() string {
	if d := os.Getenv("STATE_DIRECTORY"); d != "" {
		return d
	}
	return "."
}

// ---- prgroups: tools/pr-groups/pr_groups.py ----

const (
	marker          = "<!-- larp-related-prs -->"
	hubLimit        = 8
	bigPRFiles      = 40
	minGraphQL      = 100
	refLimit        = 8
	maxRows         = 15
	upstreamRepo    = "larpcity/larp"
	refWords        = `fix(?:e[sd])?|close[sd]?|resolve[sd]?|supersede[sd]?|replace[sd]?|duplicate of|follow[- ]up (?:to|of)|stacked on|depends on|based on`
	supersedesWords = `supersede[sd]?|replace[sd]?`
	prQuery         = `query($owner: String!, $name: String!, $cursor: String) {
  repository(owner: $owner, name: $name) {
    pullRequests(states: OPEN, first: 40, after: $cursor) {
      pageInfo { hasNextPage endCursor }
      nodes {
        number title body isDraft additions deletions baseRefName
        author { login }
        labels(first: 30) { nodes { name } }
        files(first: 100) { nodes { path } }
        commits(first: 100) { nodes { commit { oid } } }
      }
    }
  }
}`
)

var htmlCommentRE = regexp.MustCompile(`(?s)<!--.*?(?:-->|\z)`)

type PR struct {
	Number    int      `json:"number"`
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Author    string   `json:"author"`
	Draft     bool     `json:"draft"`
	Base      string   `json:"base"`
	Additions int      `json:"additions"`
	Deletions int      `json:"deletions"`
	Labels    []string `json:"labels"`
	Files     []string `json:"files"`
	Commits   []string `json:"commits"`
}

func readPRs(path string) ([]PR, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var prs []PR
	if err := json.Unmarshal(b, &prs); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	return uniquePRs(prs), nil
}

func fetchOpenPRs() ([]PR, error) {
	parts := strings.SplitN(repo, "/", 2)
	var prs []PR
	var cursor *string
	for {
		vars := map[string]interface{}{"owner": parts[0], "name": parts[1], "cursor": cursor}
		var resp struct {
			Data struct {
				Repository struct {
					PullRequests struct {
						PageInfo struct {
							HasNextPage bool   `json:"hasNextPage"`
							EndCursor   string `json:"endCursor"`
						} `json:"pageInfo"`
						Nodes []struct {
							Number      int    `json:"number"`
							Title       string `json:"title"`
							Body        string `json:"body"`
							IsDraft     bool   `json:"isDraft"`
							Additions   int    `json:"additions"`
							Deletions   int    `json:"deletions"`
							BaseRefName string `json:"baseRefName"`
							Author      *struct {
								Login string `json:"login"`
							} `json:"author"`
							Labels *struct {
								Nodes []*struct{ Name string } `json:"nodes"`
							} `json:"labels"`
							Files *struct {
								Nodes []*struct{ Path string } `json:"nodes"`
							} `json:"files"`
							Commits *struct {
								Nodes []*struct {
									Commit *struct{ Oid string } `json:"commit"`
								} `json:"nodes"`
							} `json:"commits"`
						} `json:"nodes"`
					} `json:"pullRequests"`
				} `json:"repository"`
			} `json:"data"`
			Errors []struct{ Message string } `json:"errors"`
		}
		if _, err := call("POST", "graphql", map[string]interface{}{"query": prQuery, "variables": vars}, &resp); err != nil {
			return nil, err
		}
		if len(resp.Errors) > 0 {
			return nil, fmt.Errorf("graphql: %s", resp.Errors[0].Message)
		}
		page := resp.Data.Repository.PullRequests
		for _, n := range page.Nodes {
			p := PR{Number: n.Number, Title: n.Title, Body: n.Body, Draft: n.IsDraft, Base: n.BaseRefName,
				Additions: n.Additions, Deletions: n.Deletions, Author: "ghost"}
			if n.Author != nil && n.Author.Login != "" {
				p.Author = n.Author.Login
			}
			if n.Labels != nil {
				for _, l := range n.Labels.Nodes {
					if l != nil && l.Name != "" {
						p.Labels = append(p.Labels, l.Name)
					}
				}
			}
			if n.Files != nil {
				for _, f := range n.Files.Nodes {
					if f != nil && f.Path != "" {
						p.Files = append(p.Files, f.Path)
					}
				}
			}
			if n.Commits != nil {
				for _, c := range n.Commits.Nodes {
					if c != nil && c.Commit != nil && c.Commit.Oid != "" {
						p.Commits = append(p.Commits, c.Commit.Oid)
					}
				}
			}
			prs = append(prs, p)
		}
		if !page.PageInfo.HasNextPage {
			return uniquePRs(prs), nil
		}
		if page.PageInfo.EndCursor == "" || (cursor != nil && *cursor == page.PageInfo.EndCursor) {
			return nil, fmt.Errorf("graphql pagination did not advance (endCursor=%q)", page.PageInfo.EndCursor)
		}
		c := page.PageInfo.EndCursor
		cursor = &c
	}
}

// uniquePRs keeps one entry per number, later entries winning, in first-seen order (as a Python dict).
func uniquePRs(prs []PR) []PR {
	idx := map[int]int{}
	var out []PR
	for _, p := range prs {
		if i, ok := idx[p.Number]; ok {
			out[i] = p
			continue
		}
		idx[p.Number] = len(out)
		out = append(out, p)
	}
	return out
}

func numberRE(words, repo string) *regexp.Regexp {
	target := `(?:#|(?:https?://github\.com/)?` + regexp.QuoteMeta(repo) + `(?:#|/(?:pull|issues)/))`
	return regexp.MustCompile(`(?i)\b(?:` + words + `)\s*:?\s*(?:PR\s*)?[` + "`" + `\[]?` + target + `(\d+)\b`)
}

func isNoise(path string) bool {
	base := path[strings.LastIndex(path, "/")+1:]
	return strings.HasPrefix(path, "docs/") || strings.HasPrefix(path, "locales/") || strings.HasSuffix(path, ".md") ||
		base == "Cargo.lock" || base == "Cargo.toml" || base == ".gitignore"
}

func prText(p PR) string { return p.Title + "\n" + htmlCommentRE.ReplaceAllString(p.Body, "") }

func numbersIn(re *regexp.Regexp, p PR) map[int]bool {
	out := map[int]bool{}
	for _, m := range re.FindAllStringSubmatch(prText(p), -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n != p.Number {
			out[n] = true
		}
	}
	return out
}

type linkInfo struct {
	Files      map[string]bool
	Refs       map[int]bool
	Stack      bool
	Supersedes bool
}

type pair struct{ A, B int }

func ownersBy[K comparable](prs []PR, keys func(PR) map[K]bool) map[K]map[int]bool {
	owners := map[K]map[int]bool{}
	for _, p := range prs {
		for k := range keys(p) {
			if owners[k] == nil {
				owners[k] = map[int]bool{}
			}
			owners[k][p.Number] = true
		}
	}
	return owners
}

func sortedInts(set map[int]bool) []int {
	out := make([]int, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

func pairsOf(set map[int]bool) []pair {
	o := sortedInts(set)
	var out []pair
	for i, a := range o {
		for _, b := range o[i+1:] {
			out = append(out, pair{a, b})
		}
	}
	return out
}

func findLinks(prs []PR, repo string) map[pair]*linkInfo {
	prs = uniquePRs(prs)
	refRE, supRE := numberRE(refWords, repo), numberRE(supersedesWords, repo)
	byNumber, base := map[int]PR{}, map[int]string{}
	for _, p := range prs {
		byNumber[p.Number], base[p.Number] = p, p.Base
	}
	links := map[pair]*linkInfo{}
	link := func(pr pair) *linkInfo {
		if links[pr] == nil {
			links[pr] = &linkInfo{Files: map[string]bool{}, Refs: map[int]bool{}}
		}
		return links[pr]
	}
	var small []PR
	for _, p := range prs {
		if len(p.Files) <= bigPRFiles {
			small = append(small, p)
		}
	}
	fileOwners := ownersBy(small, func(p PR) map[string]bool {
		s := map[string]bool{}
		for _, f := range p.Files {
			if !isNoise(f) {
				s[f] = true
			}
		}
		return s
	})
	hubCounts := ownersBy(prs, func(p PR) map[string]bool {
		s := map[string]bool{}
		for _, f := range p.Files {
			s[f] = true
		}
		return s
	})
	for path, owners := range fileOwners {
		if len(hubCounts[path]) <= hubLimit {
			for _, pr := range pairsOf(owners) {
				link(pr).Files[path] = true
			}
		}
	}
	for r, owners := range ownersBy(prs, func(p PR) map[int]bool { return numbersIn(refRE, p) }) {
		if len(owners) <= refLimit {
			set := map[int]bool{}
			for n := range owners {
				set[n] = true
			}
			if _, ok := byNumber[r]; ok {
				set[r] = true
			}
			for _, pr := range pairsOf(set) {
				link(pr).Refs[r] = true
			}
		}
	}
	for _, owners := range ownersBy(prs, func(p PR) map[string]bool {
		s := map[string]bool{}
		for _, c := range p.Commits {
			s[c] = true
		}
		return s
	}) {
		for _, pr := range pairsOf(owners) {
			link(pr).Stack = true
		}
	}
	for _, p := range prs {
		for t := range numbersIn(supRE, p) {
			if _, ok := byNumber[t]; ok {
				a, b := p.Number, t
				if a > b {
					a, b = b, a
				}
				link(pair{a, b}).Supersedes = true
			}
		}
	}
	for pr := range links {
		if base[pr.A] != base[pr.B] {
			delete(links, pr)
		}
	}
	return links
}

func isStrong(l *linkInfo, minFiles int) bool {
	return l.Stack || l.Supersedes || len(l.Refs) > 0 || len(l.Files) >= minFiles
}

func findGroups(prs []PR, links map[pair]*linkInfo, minFiles int) [][]int {
	prs = uniquePRs(prs)
	parent := map[int]int{}
	for _, p := range prs {
		parent[p.Number] = p.Number
	}
	var root func(int) int
	root = func(n int) int {
		for parent[n] != n {
			parent[n] = parent[parent[n]]
			n = parent[n]
		}
		return n
	}
	// Python walks links in insertion order; the union result (the set of groups) does not depend on it.
	for pr, l := range links {
		if isStrong(l, minFiles) {
			parent[root(pr.A)] = root(pr.B)
		}
	}
	members := map[int][]int{}
	for _, p := range prs {
		r := root(p.Number)
		members[r] = append(members[r], p.Number)
	}
	var groups [][]int
	for _, m := range members {
		if len(m) > 1 {
			sort.Ints(m)
			groups = append(groups, m)
		}
	}
	sort.Slice(groups, func(i, j int) bool {
		if len(groups[i]) != len(groups[j]) {
			return len(groups[i]) > len(groups[j])
		}
		return groups[i][0] < groups[j][0]
	})
	return groups
}

func score(l *linkInfo) int {
	s := 10*len(l.Refs) + len(l.Files)
	if l.Stack {
		s += 100
	}
	if l.Supersedes {
		s += 50
	}
	return s
}

type neighbour struct {
	N    int
	Info *linkInfo
}

func neighbours(number int, links map[pair]*linkInfo) []neighbour {
	var found []neighbour
	for pr, l := range links {
		if (pr.A == number || pr.B == number) && isStrong(l, 1) {
			other := pr.A
			if pr.A == number {
				other = pr.B
			}
			found = append(found, neighbour{other, l})
		}
	}
	// Python: stable sort by -score over insertion order; ties here go by PR number (deterministic).
	sort.SliceStable(found, func(i, j int) bool {
		if score(found[i].Info) != score(found[j].Info) {
			return score(found[i].Info) > score(found[j].Info)
		}
		return found[i].N < found[j].N
	})
	return found
}

func codeSpan(path string) string {
	r := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "`", "'")
	return "`" + r.Replace(path) + "`"
}

func sortedStrings(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func reason(l *linkInfo) string {
	var parts []string
	if l.Stack {
		parts = append(parts, "same commits (stack)")
	}
	if l.Supersedes {
		parts = append(parts, "supersedes")
	}
	if len(l.Refs) > 0 {
		var rs []string
		for _, r := range sortedInts(l.Refs) {
			rs = append(rs, "#"+strconv.Itoa(r))
		}
		parts = append(parts, "refs "+strings.Join(rs, ", "))
	}
	if len(l.Files) > 0 {
		files := sortedStrings(l.Files)
		var shown []string
		for i, f := range files {
			if i < 3 {
				shown = append(shown, codeSpan(f))
			}
		}
		s := "files " + strings.Join(shown, ", ")
		if len(files) > 3 {
			s += fmt.Sprintf(" (+%d)", len(files)-3)
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; ")
}

func cell(t string) string {
	return strings.NewReplacer("\\", "\\\\", "|", "\\|", "@", "@​", "<", "&lt;", "\r\n", " ", "\r", " ", "\n", " ").Replace(t)
}

func goal(p PR) string {
	for _, l := range p.Labels {
		if strings.HasPrefix(strings.ToLower(l), "goal:") {
			return l
		}
	}
	return "no goal"
}

func prState(p PR) string {
	var flags []string
	if p.Draft {
		flags = append(flags, "draft")
	}
	for _, l := range p.Labels {
		ll := strings.ToLower(l)
		if strings.HasPrefix(ll, "pr:") || ll == "parked" || ll == "declined" || ll == "reviewed-ready" {
			flags = append(flags, l)
		}
	}
	if len(flags) == 0 {
		return "open"
	}
	return strings.Join(flags, ", ")
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func row(p PR, extra string) string {
	return fmt.Sprintf("| #%d | %s | %s | %s | %s | +%d/-%d |%s", p.Number, cell(truncRunes(p.Title, 80)), cell(p.Author),
		cell(goal(p)), cell(prState(p)), p.Additions, p.Deletions, extra)
}

type counted struct {
	key   string
	count int
	first int
}

// mostCommon is collections.Counter.most_common: by count, ties in first-seen order.
func mostCommon(order []string, n int) []string {
	seen := map[string]*counted{}
	var list []*counted
	for i, k := range order {
		if c, ok := seen[k]; ok {
			c.count++
			continue
		}
		seen[k] = &counted{k, 1, i}
		list = append(list, seen[k])
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].count > list[j].count })
	var out []string
	for i, c := range list {
		if i < n {
			out = append(out, c.key)
		}
	}
	return out
}

func groupReason(group []int, links map[pair]*linkInfo) string {
	in := map[int]bool{}
	for _, n := range group {
		in[n] = true
	}
	// Python iterates the links dict in insertion order; here pairs go in sorted order, so Counter ties
	// (most_common's first-seen order) may list equal-count files or refs differently.
	var prs []pair
	for pr := range links {
		if in[pr.A] && in[pr.B] {
			prs = append(prs, pr)
		}
	}
	sort.Slice(prs, func(i, j int) bool { return prs[i].A < prs[j].A || prs[i].A == prs[j].A && prs[i].B < prs[j].B })
	var files, refs []string
	stack := false
	for _, pr := range prs {
		l := links[pr]
		files = append(files, sortedStrings(l.Files)...)
		for _, r := range sortedInts(l.Refs) {
			refs = append(refs, strconv.Itoa(r))
		}
		stack = stack || l.Stack
	}
	var parts []string
	if stack {
		parts = append(parts, "contains a stack")
	}
	if len(refs) > 0 {
		var rs []string
		for _, r := range mostCommon(refs, 4) {
			rs = append(rs, "#"+r)
		}
		parts = append(parts, "refs "+strings.Join(rs, ", "))
	}
	if len(files) > 0 {
		var fs []string
		for _, f := range mostCommon(files, 4) {
			fs = append(fs, codeSpan(f))
		}
		parts = append(parts, "files "+strings.Join(fs, ", "))
	}
	return strings.Join(parts, "; ")
}

func renderReport(prs []PR, links map[pair]*linkInfo, groups [][]int) string {
	byNumber := map[int]PR{}
	for _, p := range prs {
		byNumber[p.Number] = p
	}
	grouped := 0
	for _, g := range groups {
		grouped += len(g)
	}
	lines := []string{"# Open PR review groups", "",
		fmt.Sprintf("%d open PRs, %d groups covering %d PRs. Review each group together, pick one merge order, merge one PR at a time (AGENTS.md section 4).", len(prs), len(groups), grouped), ""}
	for i, g := range groups {
		var goals []string
		for _, n := range g {
			goals = append(goals, goal(byNumber[n]))
		}
		var gs []string
		for _, x := range mostCommon(goals, 3) {
			gs = append(gs, cell(x))
		}
		lines = append(lines, fmt.Sprintf("## Group %d: %d PRs (%s)", i+1, len(g), strings.Join(gs, ", ")), "",
			"Linked by: "+groupReason(g, links), "", "| PR | Title | Author | Goal | State | Size |", "|---|---|---|---|---|---|")
		ordered := append([]int(nil), g...)
		sort.SliceStable(ordered, func(i, j int) bool {
			a, b := byNumber[ordered[i]], byNumber[ordered[j]]
			if a.Draft != b.Draft {
				return !a.Draft
			}
			return a.Number < b.Number
		})
		for _, n := range ordered {
			lines = append(lines, row(byNumber[n], ""))
		}
		lines = append(lines, "")
	}
	lines = append(lines, "## Hub files", "", fmt.Sprintf("Changed by more than %d open PRs, so they don't group PRs. Check them by hand.", hubLimit), "")
	owners := ownersBy(prs, func(p PR) map[string]bool {
		s := map[string]bool{}
		for _, f := range p.Files {
			if !isNoise(f) {
				s[f] = true
			}
		}
		return s
	})
	type hub struct {
		path string
		nums []int
	}
	var hubs []hub
	for path, nums := range owners {
		if len(nums) > hubLimit {
			hubs = append(hubs, hub{path, sortedInts(nums)})
		}
	}
	sort.Slice(hubs, func(i, j int) bool {
		if len(hubs[i].nums) != len(hubs[j].nums) {
			return len(hubs[i].nums) > len(hubs[j].nums)
		}
		return hubs[i].path < hubs[j].path
	})
	for i, h := range hubs {
		if i >= 15 {
			break
		}
		var ns []string
		for _, n := range h.nums {
			ns = append(ns, "#"+strconv.Itoa(n))
		}
		lines = append(lines, fmt.Sprintf("- %s (%d): %s", codeSpan(h.path), len(h.nums), strings.Join(ns, " ")))
	}
	return strings.Join(lines, "\n")
}

func renderNeighbours(p PR, prs []PR, links map[pair]*linkInfo) (string, bool) {
	byNumber := map[int]PR{}
	for _, q := range prs {
		byNumber[q.Number] = q
	}
	found := neighbours(p.Number, links)
	if len(found) > maxRows {
		found = found[:maxRows]
	}
	if len(found) == 0 {
		return "", false
	}
	lines := []string{marker, "### Related open PRs",
		"Review these together with this PR, pick one merge order, and park or decline duplicates. Merge one PR at a time (`AGENTS.md` section 4).",
		"", "| PR | Title | Author | Goal | State | Size | Overlap |", "|---|---|---|---|---|---|---|"}
	for _, nb := range found {
		lines = append(lines, row(byNumber[nb.N], " "+cell(reason(nb.Info))+" |"))
	}
	lines = append(lines, "", fmt.Sprintf("<sub>Generated by `tools/pr-groups`. Hub files touched by more than %d open PRs are ignored.</sub>", hubLimit))
	return strings.Join(lines, "\n"), true
}

func prGroups() error {
	var rl struct {
		Resources struct {
			GraphQL struct {
				Remaining int `json:"remaining"`
			} `json:"graphql"`
		} `json:"resources"`
	}
	if _, err := call("GET", "rate_limit", nil, &rl); err != nil {
		return err
	}
	if rl.Resources.GraphQL.Remaining < minGraphQL {
		log.Printf("prgroups: skipped, GraphQL rate limit nearly used up (%d left)", rl.Resources.GraphQL.Remaining)
		return nil
	}
	prs, err := fetchOpenPRs()
	if err != nil {
		return err
	}
	links := findLinks(prs, repo)
	changed := 0
	for _, p := range prs {
		body, ok := renderNeighbours(p, prs, links)
		comments, err := list[comment](fmt.Sprintf("repos/%s/issues/%d/comments?per_page=100", repo, p.Number))
		if err != nil {
			return err
		}
		var existing *comment
		for i := range comments {
			if strings.Contains(comments[i].Body, marker) {
				existing = &comments[i]
				break
			}
		}
		if !ok {
			if existing == nil {
				continue
			}
			body = marker + "\n### Related open PRs\nNo related open PRs found."
		}
		if existing != nil {
			if existing.Body == body {
				continue
			}
			changed++
			err = change(fmt.Sprintf("#%d: related-PRs comment updated", p.Number), "PATCH",
				fmt.Sprintf("repos/%s/issues/comments/%d", repo, existing.ID), map[string]string{"body": body})
		} else {
			changed++
			err = change(fmt.Sprintf("#%d: related-PRs comment created", p.Number), "POST",
				fmt.Sprintf("repos/%s/issues/%d/comments", repo, p.Number), map[string]string{"body": body})
		}
		if err != nil {
			return err
		}
	}
	log.Printf("prgroups: %d open PRs, %d comments changed", len(prs), changed)
	return nil
}

var _ = errors.New
