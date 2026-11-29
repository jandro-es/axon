package config

import (
	"strings"
	"testing"
)

func configWith(mutate func(*Profile)) *Config {
	p := validProfile()
	mutate(&p)
	return &Config{
		Version: 1, ProjectName: "axon", ActiveProfile: "personal",
		Profiles: map[string]Profile{"personal": p},
	}
}

// A redaction rule that does not compile used to be dropped where it was
// used: the token chokepoint skipped it, and the session hook and
// session-distill switched redaction off altogether. Nothing told the owner
// that text they had marked as sensitive was going out unredacted. Go's
// regexp has no lookahead, so a secret-matching pattern pasted from another
// tool is exactly the kind that fails.
func TestValidateRejectsARedactionRuleThatDoesNotCompile(t *testing.T) {
	for _, bad := range []string{`(?=secret)\w+`, `sk-[a-z`, `(?<!x)token`, `*oops`} {
		cfg := configWith(func(p *Profile) {
			p.Policy.RedactionRules = []string{`sk-ant-[A-Za-z0-9-]+`, bad}
		})
		err := cfg.Validate()
		if err == nil {
			t.Errorf("rule %q was accepted", bad)
			continue
		}
		for _, want := range []string{"redaction_rules", bad, "personal"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("rule %q: error %q does not mention %q", bad, err, want)
			}
		}
	}
}

func TestValidateAcceptsWorkingRedactionRules(t *testing.T) {
	for _, rules := range [][]string{
		nil,
		{},
		{`sk-ant-[A-Za-z0-9-]+`, `(?i)password\s*[:=]\s*\S+`, `\b\d{4}[ -]?\d{4}[ -]?\d{4}[ -]?\d{4}\b`},
	} {
		cfg := configWith(func(p *Profile) { p.Policy.RedactionRules = rules })
		if err := cfg.Validate(); err != nil {
			t.Errorf("rules %q rejected: %v", rules, err)
		}
	}
}

// The dashboard has no login: its protection is that only this machine can
// reach it. Bound to 0.0.0.0 or a LAN address, anyone on the network who
// sends "Host: localhost" gets search over the vault, the Ask endpoint, and
// the review and capture actions.
func TestValidateRejectsANonLoopbackDashboardHost(t *testing.T) {
	for _, host := range []string{"0.0.0.0", "::", "192.168.1.10", "10.0.0.5", "my-mac.local", "example.com", "127.0.0.1.evil.example", "127.0.0.2"} {
		cfg := configWith(func(p *Profile) { p.Dashboard.Host = host })
		err := cfg.Validate()
		if err == nil {
			t.Errorf("dashboard.host %q was accepted", host)
			continue
		}
		if !strings.Contains(err.Error(), "dashboard.host") || !strings.Contains(err.Error(), host) {
			t.Errorf("host %q: error %q should name the setting and the value", host, err)
		}
	}
}

func TestValidateAcceptsLoopbackDashboardHosts(t *testing.T) {
	// Exactly the names the dashboard's own Host-header guard accepts.
	for _, host := range []string{"127.0.0.1", "localhost", "::1"} {
		cfg := configWith(func(p *Profile) { p.Dashboard.Host = host })
		if err := cfg.Validate(); err != nil {
			t.Errorf("dashboard.host %q rejected: %v", host, err)
		}
	}
}
