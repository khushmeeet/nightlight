package api

import (
	"net/http"
	"net/netip"
	"strings"
)

// cloudflareRanges are the addresses Cloudflare's proxy connects from, as
// published at https://www.cloudflare.com/ips/ (last changed Sep 28,
// 2023). If Cloudflare adds a range, requests through it are limited by
// the Cloudflare address until it is listed here, as before this check.
var cloudflareRanges = mustPrefixes(
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
	"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
	"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
	"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
	"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
)

func mustPrefixes(cidrs ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(cidrs))
	for i, c := range cidrs {
		out[i] = netip.MustParsePrefix(c)
	}
	return out
}

// fromCloudflare reports whether addr is one of Cloudflare's proxies.
func fromCloudflare(addr string) bool {
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	for _, p := range cloudflareRanges {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// cloudflareClient returns the visitor's address that Cloudflare's proxy
// put in CF-Connecting-IP, or "" if the header is missing or isn't one
// address. Only call it once the request is known to come from Cloudflare:
// anyone else can send the header too.
func cloudflareClient(h http.Header) string {
	ip, err := netip.ParseAddr(strings.TrimSpace(h.Get("CF-Connecting-IP")))
	if err != nil {
		return ""
	}
	return ip.Unmap().String()
}
