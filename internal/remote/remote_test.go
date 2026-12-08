package remote

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestListKeepsOrgErrors(t *testing.T) {
	defer func(f func(context.Context, ...string) ([]byte, error)) { ghRun = f }(ghRun)
	ghRun = func(_ context.Context, args ...string) ([]byte, error) {
		switch args[2] {
		case "Good":
			return []byte(`[{"name":"G-PSU-100-TLS-1-1-myls-1","sshUrl":"git@github.com:Good/x.git","url":"https://github.com/Good/x","createdAt":"2026-10-01T00:00:00Z"}]`), nil
		case "Big":
			out := "[" + strings.Repeat(`{"name":"dotfiles"},`, repoLimit-1) + `{"name":"dotfiles"}]`
			return []byte(out), nil
		}
		return nil, errors.New("gh repo: HTTP 403")
	}
	cases := []struct {
		orgs    []string
		repos   int
		errHas  []string
		wantErr bool
	}{
		{[]string{"Good"}, 1, nil, false},
		{[]string{"Bad", "Good"}, 1, []string{"Bad: gh repo: HTTP 403"}, true},
		{[]string{"Bad"}, 0, []string{"Bad:"}, true},
		{[]string{"Big", "Good"}, 1, []string{"Big: only the 500"}, true},
	}
	for _, c := range cases {
		repos, err := List(context.Background(), c.orgs)
		if len(repos) != c.repos || (err != nil) != c.wantErr {
			t.Errorf("List(%v) = %d repos, err %v; want %d repos, err %v", c.orgs, len(repos), err, c.repos, c.wantErr)
			continue
		}
		for _, s := range c.errHas {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("List(%v) error %q lacks %q", c.orgs, err, s)
			}
		}
	}
}

func TestOrgsPaginates(t *testing.T) {
	defer func(f func(context.Context, ...string) ([]byte, error)) { ghRun = f }(ghRun)
	var got []string
	ghRun = func(_ context.Context, args ...string) ([]byte, error) {
		got = args
		return []byte("EpitechPromo2030\nsomeclub\n"), nil
	}
	orgs := Orgs(context.Background(), []string{"Extra"})
	if strings.Join(orgs, ",") != "EpitechPromo2030,Extra" {
		t.Fatalf("Orgs = %v", orgs)
	}
	if !strings.Contains(strings.Join(got, " "), "--paginate") {
		t.Fatalf("user/orgs is not paginated: %v", got)
	}
}
