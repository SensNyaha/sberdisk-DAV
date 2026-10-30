package auth

import (
	"testing"

	"github.com/chromedp/cdproto/target"
)

func TestAllowedSSOPageExactHosts(t *testing.T) {
	allowed := []string{
		"https://id.sber.ru/",
		"https://id.sber.ru/account",
		"https://online.sberbank.ru/account/confirm?request=fixture",
	}
	for _, address := range allowed {
		if !isAllowedSSOPage(address) {
			t.Fatalf("known trusted SSO site rejected: %q", address)
		}
	}
	rejected := []string{
		"", "http://id.sber.ru/", "https://id.sber.ru.evil.example/",
		"https://evil.example/id.sber.ru/",
		"https://id.sber.ru:8443/",
		"https://someone@id.sber.ru/",
		"https://files.sberdisk.ru/auth/login",
		"https://sber.ru/", "javascript:alert(1)",
	}
	for _, address := range rejected {
		if isAllowedSSOPage(address) {
			t.Fatalf("untrusted SSO site accepted: %q", address)
		}
	}
}

func TestKnownAccountTargetMustBeUniqueAndTopLevel(t *testing.T) {
	first := &target.Info{
		TargetID: target.ID("id-tab"), Type: "page",
		URL: "https://id.sber.ru/confirm",
	}
	second := &target.Info{
		TargetID: target.ID("another-tab"), Type: "page",
		URL: "https://online.sberbank.ru/confirm",
	}
	cases := []struct {
		name string
		tabs []*target.Info
		want target.ID
	}{
		{name: "one SSO page", tabs: []*target.Info{first}, want: target.ID("id-tab")},
		{name: "multiple approvals ambiguous", tabs: []*target.Info{first, second}, want: ""},
		{name: "wrong type", tabs: []*target.Info{{TargetID: "worker", Type: "service_worker", URL: first.URL}}, want: ""},
		{name: "untrusted host", tabs: []*target.Info{{TargetID: "evil", Type: "page", URL: "https://id.sber.ru.evil.example/"}}, want: ""},
		{name: "unrelated tab", tabs: []*target.Info{{TargetID: "news", Type: "page", URL: "https://example.com/"}, first}, want: target.ID("id-tab")},
		{name: "empty", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := findOneKnownAccountPage(tc.tabs); got != tc.want {
				t.Fatalf("target = %q; want %q", got, tc.want)
			}
		})
	}
}
