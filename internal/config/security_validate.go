package config

import (
	"fmt"
	"regexp"
)

// validateRedactionRules compiles every policy.redaction_rules entry, so a
// rule that cannot work is refused when the config is loaded rather than
// dropped where it is used. Redaction that silently does nothing is worse
// than none: the owner believes sensitive text is being removed.
//
// The usual cause is a pattern written for another engine. Go's regexp (RE2)
// has no lookahead or lookbehind, which secret-matching patterns copied from
// elsewhere often use; the message says so, because the compile error alone
// ("invalid or unsupported Perl syntax") does not point there.
func validateRedactionRules(p Profile) error {
	for i, rule := range p.Policy.RedactionRules {
		if _, err := regexp.Compile(rule); err != nil {
			// The rule is shown as written, not %q-escaped: an escaped pattern
			// (\\w for \w) is harder to find in the config file.
			return fmt.Errorf("policy.redaction_rules[%d] `%s` is not a valid pattern: %v "+
				"(AXON uses Go regular expressions, which do not support lookahead or lookbehind)", i, rule, err)
		}
	}
	return nil
}

// loopbackHosts are the only values dashboard.host may take. They are exactly
// the names the dashboard's Host-header guard accepts (internal/dashboard
// guardHost): a host outside this set would either expose the dashboard or
// bind somewhere its own guard then refuses to answer.
var loopbackHosts = map[string]bool{"127.0.0.1": true, "localhost": true, "::1": true}

// validateDashboardHost refuses a dashboard bound anywhere but this machine.
// The dashboard has no login; what protects search over the vault, the Ask
// endpoint and the review and capture actions is that nothing else can reach
// it. The Host-header guard does not help against a LAN client, which can
// send "Host: localhost" to whatever address the server is listening on.
func validateDashboardHost(d DashboardConfig) error {
	if !loopbackHosts[d.Host] {
		return fmt.Errorf("dashboard.host %q is not allowed: the dashboard has no login and must only listen on this machine "+
			"(use 127.0.0.1, localhost or ::1)", d.Host)
	}
	return nil
}
