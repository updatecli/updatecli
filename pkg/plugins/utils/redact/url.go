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
// url.Parse rejects. Credentials may contain unescaped "/", "#" or "@", so it
// redacts up to the last "@": it may hide more than the userinfo, never less.
func redactInvalidURL(input string) string {
	start := 0
	if i := strings.Index(input, "://"); i >= 0 {
		start = i + len("://")
	}

	if at := strings.LastIndex(input[start:], "@"); at >= 0 {
		input = input[:start] + mask + ":" + mask + input[start+at:]
	}

	before, query, found := strings.Cut(input, "?")
	if !found {
		return input
	}
	query, fragment, hasFragment := strings.Cut(query, "#")
	output := before + "?" + maskQuery(query)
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
