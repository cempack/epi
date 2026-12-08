// Package remote lists Epitech repos on GitHub through the gh CLI, so epi
// reuses your existing gh login instead of handling tokens itself.
package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cempack/epi/internal/epitech"
)

type Repo struct {
	epitech.Repo
	SSHURL    string    `json:"sshUrl"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"createdAt"`
}

// ghRun is swapped out in tests.
var ghRun = gh

func gh(ctx context.Context, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, "gh", args...).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("gh %s: %s", args[0], strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("gh not available: %w", err)
	}
	return out, nil
}

// Orgs returns Epitech-looking orgs you belong to, plus any extra owners
// (taken from local remotes), so a new school year's org is found on its own.
func Orgs(ctx context.Context, extra []string) []string {
	set := map[string]bool{}
	for _, o := range extra {
		if o != "" {
			set[o] = true
		}
	}
	if out, err := ghRun(ctx, "api", "user/orgs", "--paginate", "--jq", ".[].login"); err == nil {
		for _, o := range strings.Fields(string(out)) {
			if strings.Contains(strings.ToLower(o), "epitech") {
				set[o] = true
			}
		}
	}
	var orgs []string
	for o := range set {
		orgs = append(orgs, o)
	}
	sort.Strings(orgs)
	return orgs
}

// repoLimit caps the repos listed per org; gh lists the most recently
// pushed first, so only old ones fall off.
const repoLimit = 500

// List fetches every Epitech-shaped repo from the orgs, newest first. When
// some orgs fail or are cut at repoLimit, it returns what it could list along
// with an error naming them.
func List(ctx context.Context, orgs []string) ([]Repo, error) {
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		all  []Repo
		errs []error
	)
	for _, org := range orgs {
		wg.Add(1)
		go func(org string) {
			defer wg.Done()
			out, err := ghRun(ctx, "repo", "list", org, "--limit", strconv.Itoa(repoLimit), "--json", "name,sshUrl,url,createdAt")
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", org, err))
				return
			}
			var raw []struct {
				Name      string    `json:"name"`
				SSHURL    string    `json:"sshUrl"`
				URL       string    `json:"url"`
				CreatedAt time.Time `json:"createdAt"`
			}
			if err := json.Unmarshal(out, &raw); err != nil {
				errs = append(errs, fmt.Errorf("%s: bad gh output: %w", org, err))
				return
			}
			if len(raw) >= repoLimit {
				errs = append(errs, fmt.Errorf("%s: only the %d most recently pushed repos were listed", org, repoLimit))
			}
			for _, r := range raw {
				parsed, err := epitech.Parse(org + "/" + r.Name)
				if err != nil {
					continue // not a project repo
				}
				all = append(all, Repo{Repo: parsed, SSHURL: r.SSHURL, URL: r.URL, CreatedAt: r.CreatedAt})
			}
		}(org)
	}
	wg.Wait()
	sort.Slice(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	if len(errs) == 0 {
		return all, nil
	}
	msgs := make([]string, len(errs))
	for i, e := range errs {
		msgs[i] = e.Error()
	}
	sort.Strings(msgs)
	return all, errors.New(strings.Join(msgs, "; "))
}

// CloneURL matches whatever protocol your existing clones use, so SSH users
// keep SSH and nobody gets surprise password prompts.
func (r Repo) CloneURL(preferSSH bool) string {
	if preferSSH && r.SSHURL != "" {
		return r.SSHURL
	}
	return r.URL + ".git"
}
