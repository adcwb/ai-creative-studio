// Package netguard prevents outbound HTTP/MCP probes from reaching cloud metadata or link-local endpoints.
package netguard

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

var (
	ErrInvalidEndpoint = errors.New("outbound endpoint must use http or https with a valid host")
	ErrBlockedEndpoint = errors.New("outbound endpoint targets a blocked link-local or cloud metadata address")
)

var blockedCIDRs = func() []*net.IPNet {
	raw := []string{
		"169.254.0.0/16", // IPv4 link-local & AWS/GCP/Azure/Alibaba metadata
		"fe80::/10",      // IPv6 link-local
		"fd00:ec2::254/128",
	}
	var out []*net.IPNet
	for _, cidr := range raw {
		_, netBlock, err := net.ParseCIDR(cidr)
		if err == nil {
			out = append(out, netBlock)
		}
	}
	return out
}()

var blockedHosts = map[string]bool{
	"metadata.google.internal": true,
	"metadata.goog":            true,
	"instance-data":            true,
	"169.254.169.254":          true,
	"100.100.100.200":          true, // Alibaba Cloud ECS metadata
}

// ValidateOutboundEndpoint checks that rawURL is http/https and does not target cloud metadata or link-local ranges.
func ValidateOutboundEndpoint(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return ErrInvalidEndpoint
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if blockedHosts[host] {
		return ErrBlockedEndpoint
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return ErrBlockedEndpoint
		}
		for _, cidr := range blockedCIDRs {
			if cidr.Contains(ip) {
				return ErrBlockedEndpoint
			}
		}
	}
	return nil
}
