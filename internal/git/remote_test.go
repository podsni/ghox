package git

import "testing"

func TestParseRepoFromURL(t *testing.T) {
	tests := []struct {
		url         string
		owner, repo string
		wantErr     bool
	}{
		{"git@github.com:podsni/ghox.git", "podsni", "ghox", false},
		{"git@github.com:podsni/ghox", "podsni", "ghox", false},
		{"https://github.com/podsni/ghox.git", "podsni", "ghox", false},
		{"https://github.com/podsni/ghox", "podsni", "ghox", false},
		{"https://github.com/podsni/ghox/", "podsni", "ghox", false},
		{"https://github.com/podsni/ghox.git?foo=bar#frag", "podsni", "ghox", false},
		{"https://user:token@github.com/podsni/ghox.git", "podsni", "ghox", false},
		{"ssh://git@gitea.example.com:2222/team/proj.git", "team", "proj", false},
		{"gitea@git.example.com:team/proj.git", "team", "proj", false},
		{"git@gitlab.com:group/sub/repo.git", "group", "repo", false},
		{"", "", "", true},
		{"not a url", "", "", true},
		{"https://github.com/onlyowner", "", "", true},
		{"git@github.com:onlyowner", "", "", true},
	}
	for _, tt := range tests {
		owner, repo, err := ParseRepoFromURL(tt.url)
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseRepoFromURL(%q) error = %v, wantErr %v", tt.url, err, tt.wantErr)
			continue
		}
		if owner != tt.owner || repo != tt.repo {
			t.Errorf("ParseRepoFromURL(%q) = %q/%q, want %q/%q", tt.url, owner, repo, tt.owner, tt.repo)
		}
	}
}

func TestRepoPathFromURLKeepsSubgroups(t *testing.T) {
	for url, want := range map[string]string{
		"git@gitlab.com:group/sub/repo.git":          "group/sub/repo",
		"https://gitlab.com/group/sub/deep/repo.git": "group/sub/deep/repo",
		"https://github.com/podsni/ghox":             "podsni/ghox",
		"ssh://git@gitlab.com/group/sub/repo":        "group/sub/repo",
	} {
		got, err := RepoPathFromURL(url)
		if err != nil || got != want {
			t.Errorf("RepoPathFromURL(%q) = %q, %v; want %q", url, got, err, want)
		}
	}
}

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		isSSH   bool
		wantErr bool
	}{
		{"https://github.com/o/r", "https://github.com/o/r.git", false, false},
		{"https://github.com/o/r/", "https://github.com/o/r.git", false, false},
		{"https://github.com/o/r.git", "https://github.com/o/r.git", false, false},
		{"git@github.com:o/r", "git@github.com:o/r.git", true, false},
		{"ssh://git@host/o/r", "ssh://git@host/o/r.git", true, false},
		{"  https://github.com/o/r  ", "https://github.com/o/r.git", false, false},
		{"", "", false, true},
		{"ftp://example.com/o/r", "", false, true},
		{"--upload-pack=evil", "", false, true},
	}
	for _, tt := range tests {
		got, isSSH, err := NormalizeURL(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("NormalizeURL(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			continue
		}
		if got != tt.want || isSSH != tt.isSSH {
			t.Errorf("NormalizeURL(%q) = %q, %v; want %q, %v", tt.in, got, isSSH, tt.want, tt.isSSH)
		}
	}
}

func TestParseURLHostAndPlatform(t *testing.T) {
	tests := []struct {
		url, host, platform string
	}{
		{"git@github.com:o/r.git", "github.com", "github"},
		{"https://gitlab.com/o/r", "gitlab.com", "gitlab"},
		{"ssh://git@codeberg.org:22/o/r.git", "codeberg.org", "codeberg"},
		{"https://bitbucket.org/o/r.git", "bitbucket.org", "bitbucket"},
		{"https://git.example.com/o/r.git", "git.example.com", "other"},
	}
	for _, tt := range tests {
		info, err := ParseURL(tt.url)
		if err != nil {
			t.Errorf("ParseURL(%q) error = %v", tt.url, err)
			continue
		}
		if info.Host != tt.host || info.Platform != tt.platform {
			t.Errorf("ParseURL(%q) = host %q platform %q; want %q %q", tt.url, info.Host, info.Platform, tt.host, tt.platform)
		}
	}
}

func TestGetPlatformSSHHost(t *testing.T) {
	tests := []struct{ platform, domain, want string }{
		{"github", "", "github.com"},
		{"gitlab", "", "gitlab.com"},
		{"bitbucket", "", "bitbucket.org"},
		{"codeberg", "", "codeberg.org"}, // used to fall through to github.com
		{"gitea", "git.example.com", "git.example.com"},
		{"gitea", "", "github.com"},
		{"github", "ghe.corp.example", "ghe.corp.example"},
	}
	for _, tt := range tests {
		if got := GetPlatformSSHHost(tt.platform, tt.domain); got != tt.want {
			t.Errorf("GetPlatformSSHHost(%q, %q) = %q, want %q", tt.platform, tt.domain, got, tt.want)
		}
	}
}

func TestBuildRemoteURL(t *testing.T) {
	if got := BuildRemoteURL("gitlab", "", "group/sub/repo", true); got != "git@gitlab.com:group/sub/repo.git" {
		t.Errorf("ssh url = %q", got)
	}
	if got := BuildRemoteURL("codeberg", "", "o/r", false); got != "https://codeberg.org/o/r.git" {
		t.Errorf("https url = %q", got)
	}
	if got := BuildRemoteURL("gitea", "git.example.com", "o/r.git", true); got != "git@git.example.com:o/r.git" {
		t.Errorf("custom domain url = %q", got)
	}
}
