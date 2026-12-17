// package redact provides function utilities to redact sensitive information.
package redact

import (
	"net/url"
	"slices"
	"strings"
)

const (
	// mask replaces redacted values.
	mask = "****"
)

var (
	// secretQueryParameters lists query parameters, in lower case, whose
	// values usually hold credentials or signatures.
	secretQueryParameters = []string{
		"access_token",
		"api_key",
		"apikey",
		"client_secret",
		"key",
		"password",
		"private_token",
		"secret",
		"sig",
		"signature",
		"token",
		"x-amz-credential",
		"x-amz-security-token",
		"x-amz-signature",
	}
)

// URL redacts the user and password from a URL, and the values of query
// parameters that usually hold secrets, such as access_token.
// If the URL is invalid, everything between the scheme and the last "@" is
// redacted, so credentials don't leak through a URL that fails to parse.
func URL(input string) string {
	u, err := url.Parse(input)
	if err != nil {
		return redactInvalidURL(input)
	}

	if u.User == nil {
		u.RawQuery = maskQuery(u.RawQuery)
		return u.String()
	}

	return u.Scheme + "://" + mask + ":" + mask + "@" + u.Host + u.Path
}

// redactInvalidURL hides the userinfo and secret query values of a URL that
// url.Parse rejects. Credentials may contain unescaped "/", "?", "#" or "@",
// so it redacts up to the last "@": it may hide more than the userinfo, never
// less.
func redactInvalidURL(input string) string {
	start := schemeEnd(input)

	if at := strings.LastIndex(input[start:], "@"); at >= 0 {
		at += start
		redacted := input[:start] + mask + ":" + mask + "@"
		rest := input[at+len("@"):]
		// A "?" before the "@" means the "@" may sit in query data: what
		// follows it is then the end of the query, still to be masked.
		if strings.Contains(input[start:at], "?") {
			return redacted + maskQueryAndFragment(rest)
		}
		input = redacted + rest
	}

	before, query, found := strings.Cut(input, "?")
	if !found {
		return input
	}
	return before + "?" + maskQueryAndFragment(query)
}

// schemeEnd returns the index right after the "://" that follows a scheme at
// the beginning of input, or 0 when input doesn't start with a scheme, so a
// "://" in the path or query is ignored.
func schemeEnd(input string) int {
	i := strings.Index(input, "://")
	if i <= 0 {
		return 0
	}
	for j, c := range input[:i] {
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z':
		case j > 0 && ('0' <= c && c <= '9' || c == '+' || c == '-' || c == '.'):
		default:
			return 0
		}
	}
	return i + len("://")
}

// maskQueryAndFragment masks the secret values of a raw query that may be
// followed by a "#" fragment, and keeps the fragment.
func maskQueryAndFragment(rawQuery string) string {
	query, fragment, hasFragment := strings.Cut(rawQuery, "#")
	output := maskQuery(query)
	if hasFragment {
		output += "#" + fragment
	}
	return output
}

// maskQuery replaces the values of secret query parameters in a raw query,
// keeping the order and encoding of every other parameter.
func maskQuery(rawQuery string) string {
	if rawQuery == "" {
		return rawQuery
	}

	parameters := strings.Split(rawQuery, "&")
	for i, parameter := range parameters {
		rawKey, _, _ := strings.Cut(parameter, "=")
		key, err := url.QueryUnescape(rawKey)
		if err != nil {
			key = rawKey
		}
		if isSecretQueryParameter(key) {
			parameters[i] = rawKey + "=" + mask
		}
	}
	return strings.Join(parameters, "&")
}

// isSecretQueryParameter reports whether a query parameter usually holds a secret.
func isSecretQueryParameter(key string) bool {
	return slices.Contains(secretQueryParameters, strings.ToLower(key))
}
