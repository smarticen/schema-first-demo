package agent

import "testing"

func TestToolEndpoint(t *testing.T) {
	for _, base := range []string{"https://wiki.example/path", "http://127.0.0.1:9000", "http://[::1]", "http://localhost"} {
		if err := checkEndpoint(base); err != nil {
			t.Errorf("endpoint %q rejected: %v", base, err)
		}
	}
	for _, base := range []string{"", "/wiki", "https://", "http://wiki.example", "https://user@wiki.example",
		"http://localhost.example", "ftp://localhost", "https://wiki.example?x=y", "https://wiki.example?",
		"https://wiki.example#anchor", "https://wiki.example#", "%"} {
		if err := checkEndpoint(base); err == nil {
			t.Errorf("endpoint %q accepted", base)
		}
	}
}
