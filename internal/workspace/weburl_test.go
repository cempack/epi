package workspace

import "testing"

func TestWebURL(t *testing.T) {
	for remote, want := range map[string]string{
		"git@github.com:EpitechPGEPromo2030/B-PSU-100-PAR-1-1-mysudo-elliot.git": "https://github.com/EpitechPGEPromo2030/B-PSU-100-PAR-1-1-mysudo-elliot",
		"https://github.com/cempack/epi.git":                                     "https://github.com/cempack/epi",
		"https://user:tok@gitlab.com/a/b.git":                                    "https://gitlab.com/a/b",
		"ssh://git@gitlab.example.com:2222/a/b.git":                              "https://gitlab.example.com/a/b",
		"/home/me/bare/repo.git":                                                 "",
		"../repo":                                                                "",
	} {
		if got := WebURL(remote); got != want {
			t.Errorf("WebURL(%q) = %q, want %q", remote, got, want)
		}
	}
}
