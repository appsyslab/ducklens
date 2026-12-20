package services

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// ValidateExternalURL validates that rawURL uses an allowed HTTP/HTTPS scheme
// and, when allowPrivate is false, does not target loopback, link-local
// (cloud metadata 169.254.0.0/16), or private RFC1918/ULA addresses.
func ValidateExternalURL(rawURL string, allowHTTP, allowPrivate bool) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return fmt.Errorf("URL is required")
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}

	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https":
	case "http":
		if !allowHTTP {
			return fmt.Errorf("only https:// URLs are allowed")
		}
	default:
		return fmt.Errorf("unsupported URL scheme %q", u.Scheme)
	}

	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return fmt.Errorf("URL must include a hostname")
	}

	if allowPrivate {
		return nil
	}

	lowerHost := strings.ToLower(host)
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") ||
		lowerHost == "metadata.google.internal" || lowerHost == "metadata" {
		return fmt.Errorf("URL host %q is not allowed", host)
	}

	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return fmt.Errorf("URL host %q targets a restricted network address", host)
		}
		return nil
	}

	ips, err := net.LookupIP(host)
	if err == nil {
		for _, ip := range ips {
			if isBlockedIP(ip) {
				return fmt.Errorf("URL host %q resolves to a restricted network address", host)
			}
		}
	}
	return nil
}

// ValidateObjectStorePrefix validates that an object-storage browse prefix uses
// an allowed object-store URI scheme (such as s3://) rather than local paths or HTTP URLs.
func ValidateObjectStorePrefix(prefix string) error {
	lower := strings.ToLower(strings.TrimSpace(prefix))
	for _, scheme := range []string{"s3://", "r2://", "gs://", "gcs://", "az://", "abfs://", "abfss://"} {
		if strings.HasPrefix(lower, scheme) {
			return nil
		}
	}
	return fmt.Errorf("prefix must use an object-store URI scheme (e.g. s3://bucket/path)")
}

func isBlockedIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}
