package parser

import (
	"bytes"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/sagernet/sing-box/common/srs"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

// ParsedRuleSet represents normalized, deduplicated rule items extracted from
// Quantumult X filter lists, AdGuard DNS filters, OISD lists, or Hosts files.
type ParsedRuleSet struct {
	Domains        []string `json:"domains,omitempty"`
	DomainSuffixes []string `json:"domain_suffixes,omitempty"`
	DomainKeywords []string `json:"domain_keywords,omitempty"`
	DomainRegex    []string `json:"domain_regex,omitempty"`
	IPCIDRs        []string `json:"ip_cidrs,omitempty"`
	GeoIPs         []string `json:"geoips,omitempty"`
	Allowlist      []string `json:"allowlist,omitempty"`
	TotalCount     int      `json:"total_count"`
	SkippedLines   int      `json:"skipped_lines"`
	Warnings       []string `json:"warnings,omitempty"`
}

// ParseQuantumultXRules converts Quantumult X filter syntax into normalized sing-box rule items.
// Supported directives: HOST / DOMAIN, HOST-SUFFIX / DOMAIN-SUFFIX, HOST-KEYWORD / DOMAIN-KEYWORD,
// HOST-WILDCARD, IP-CIDR, IP6-CIDR, GEOIP.
func ParseQuantumultXRules(content string) *ParsedRuleSet {
	domains := make(map[string]struct{})
	suffixes := make(map[string]struct{})
	keywords := make(map[string]struct{})
	regexes := make(map[string]struct{})
	cidrs := make(map[string]struct{})
	geoips := make(map[string]struct{})

	res := &ParsedRuleSet{}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")

	for lineNum, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") {
			continue
		}
		// Strip inline comments
		if idx := strings.Index(line, " #"); idx > 0 {
			line = strings.TrimSpace(line[:idx])
		}
		parts := strings.Split(line, ",")
		if len(parts) < 2 {
			res.SkippedLines++
			continue
		}

		ruleType := strings.ToUpper(strings.TrimSpace(parts[0]))
		value := strings.TrimSpace(parts[1])
		if value == "" {
			res.SkippedLines++
			continue
		}

		switch ruleType {
		case "HOST", "DOMAIN":
			domains[strings.ToLower(value)] = struct{}{}
		case "HOST-SUFFIX", "DOMAIN-SUFFIX":
			suffixes[strings.ToLower(strings.TrimPrefix(value, "."))] = struct{}{}
		case "HOST-KEYWORD", "DOMAIN-KEYWORD":
			keywords[strings.ToLower(value)] = struct{}{}
		case "HOST-WILDCARD":
			re := wildcardToRegex(strings.ToLower(value))
			if _, err := regexp.Compile(re); err == nil {
				regexes[re] = struct{}{}
			} else {
				res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: invalid wildcard %q", lineNum+1, value))
				res.SkippedLines++
			}
		case "IP-CIDR", "IP6-CIDR":
			if prefix, err := netip.ParsePrefix(value); err == nil {
				cidrs[prefix.Masked().String()] = struct{}{}
			} else if addr, addrErr := netip.ParseAddr(value); addrErr == nil {
				bits := 32
				if addr.Is6() {
					bits = 128
				}
				cidrs[netip.PrefixFrom(addr, bits).String()] = struct{}{}
			} else {
				res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: invalid IP-CIDR %q", lineNum+1, value))
				res.SkippedLines++
			}
		case "GEOIP":
			geoips[strings.ToUpper(value)] = struct{}{}
		default:
			res.SkippedLines++
			res.Warnings = append(res.Warnings, fmt.Sprintf("line %d: unsupported QX directive %q", lineNum+1, ruleType))
		}
	}

	res.Domains = sortedKeys(domains)
	res.DomainSuffixes = sortedKeys(suffixes)
	res.DomainKeywords = sortedKeys(keywords)
	res.DomainRegex = sortedKeys(regexes)
	res.IPCIDRs = sortedKeys(cidrs)
	res.GeoIPs = sortedKeys(geoips)
	res.TotalCount = len(res.Domains) + len(res.DomainSuffixes) + len(res.DomainKeywords) + len(res.DomainRegex) + len(res.IPCIDRs)
	return res
}

// ParseAdBlockRules parses AdGuard DNS (`||domain.com^`), OISD (`*.domain.com`),
// EasyList domain rules, and Hosts (`0.0.0.0 domain.com`) into a ParsedRuleSet.
func ParseAdBlockRules(content string) *ParsedRuleSet {
	domains := make(map[string]struct{})
	suffixes := make(map[string]struct{})
	allow := make(map[string]struct{})
	res := &ParsedRuleSet{}

	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "!") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		// Skip cosmetic / CSS element hiding rules
		if strings.Contains(line, "##") || strings.Contains(line, "#@#") || strings.Contains(line, "#?#") {
			res.SkippedLines++
			continue
		}

		// AdGuard allowlist exception: @@||example.com^
		if strings.HasPrefix(line, "@@||") {
			dom := extractAdGuardDomain(line[4:])
			if isValidDomainToken(dom) {
				allow[dom] = struct{}{}
			}
			continue
		}

		// AdGuard / EasyList domain block rule: ||ads.example.com^ or ||ads.example.com^$important
		if strings.HasPrefix(line, "||") {
			dom := extractAdGuardDomain(line[2:])
			if isValidDomainToken(dom) {
				suffixes[dom] = struct{}{}
			} else {
				res.SkippedLines++
			}
			continue
		}

		// OISD wildcard domain syntax: *.ads.example.com
		if strings.HasPrefix(line, "*.") {
			dom := strings.ToLower(strings.TrimPrefix(line, "*."))
			if isValidDomainToken(dom) {
				suffixes[dom] = struct{}{}
			} else {
				res.SkippedLines++
			}
			continue
		}

		// Hosts format: 0.0.0.0 ad.example.com or 127.0.0.1 ad.example.com
		fields := strings.Fields(line)
		if len(fields) >= 2 && (fields[0] == "0.0.0.0" || fields[0] == "127.0.0.1" || fields[0] == "::") {
			dom := strings.ToLower(fields[1])
			if dom != "localhost" && isValidDomainToken(dom) {
				domains[dom] = struct{}{}
			}
			continue
		}

		// Plain single domain per line
		if len(fields) == 1 {
			dom := strings.ToLower(fields[0])
			if isValidDomainToken(dom) {
				suffixes[dom] = struct{}{}
				continue
			}
		}

		res.SkippedLines++
	}

	// Remove allowlisted domains from suffixes and domains
	for allowed := range allow {
		delete(domains, allowed)
		delete(suffixes, allowed)
	}

	res.Domains = sortedKeys(domains)
	res.DomainSuffixes = sortedKeys(suffixes)
	res.Allowlist = sortedKeys(allow)
	res.TotalCount = len(res.Domains) + len(res.DomainSuffixes)
	return res
}

// ToPlainRuleSet converts a ParsedRuleSet into sing-box's native PlainRuleSet.
func ToPlainRuleSet(parsed *ParsedRuleSet) option.PlainRuleSet {
	if parsed == nil || parsed.TotalCount == 0 {
		return option.PlainRuleSet{}
	}
	headless := option.DefaultHeadlessRule{
		Domain:        parsed.Domains,
		DomainSuffix:  parsed.DomainSuffixes,
		DomainKeyword: parsed.DomainKeywords,
		DomainRegex:   parsed.DomainRegex,
		IPCIDR:        parsed.IPCIDRs,
	}
	return option.PlainRuleSet{
		Rules: []option.HeadlessRule{
			{
				Type:           C.RuleTypeDefault,
				DefaultOptions: headless,
			},
		},
	}
}

// CompileToSRSBytes compiles a ParsedRuleSet directly into sing-box binary .srs format.
func CompileToSRSBytes(parsed *ParsedRuleSet) ([]byte, error) {
	plain := ToPlainRuleSet(parsed)
	var buf bytes.Buffer
	if err := srs.Write(&buf, plain, C.RuleSetVersionCurrent); err != nil {
		return nil, fmt.Errorf("compile .srs binary: %w", err)
	}
	return buf.Bytes(), nil
}

// CompileToSRSFile compiles a ParsedRuleSet and atomically writes a binary .srs file to outputPath.
func CompileToSRSFile(parsed *ParsedRuleSet, outputPath string) error {
	data, err := CompileToSRSBytes(parsed)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create .srs directory: %w", err)
	}
	tmp := outputPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write .srs temp file: %w", err)
	}
	if err := os.Rename(tmp, outputPath); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit .srs file: %w", err)
	}
	return nil
}

// ReadSRSFile reads and decodes a binary .srs file back into sing-box's PlainRuleSetCompat.
func ReadSRSFile(path string) (option.PlainRuleSetCompat, error) {
	f, err := os.Open(path)
	if err != nil {
		return option.PlainRuleSetCompat{}, err
	}
	defer f.Close()
	return srs.Read(f, true)
}

func extractAdGuardDomain(rest string) string {
	// Trim everything after '^', '$', '/', '|'
	end := strings.IndexAny(rest, "^$/|")
	if end >= 0 {
		rest = rest[:end]
	}
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(rest, ".")))
}

func isValidDomainToken(s string) bool {
	if len(s) < 3 || len(s) > 253 || !strings.Contains(s, ".") {
		return false
	}
	if strings.ContainsAny(s, "*? /\\:@#[]!$") {
		return false
	}
	if strings.HasPrefix(s, ".") || strings.HasSuffix(s, ".") {
		return false
	}
	return true
}

func wildcardToRegex(pattern string) string {
	var b strings.Builder
	b.WriteByte('^')
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteByte('.')
		default:
			b.WriteString(regexp.QuoteMeta(string(pattern[i])))
		}
	}
	b.WriteByte('$')
	return b.String()
}

func sortedKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
