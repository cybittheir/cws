package config

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"
)

const defaultServerPort = 8080

// ListenAddresses returns the TCP addresses the HTTP server must bind.
// The first address is the main server.address listener; the rest are
// additional admin listener addresses derived from server.admin_hosts.
//
// server.address may be a bare IP/hostname (the port is taken from
// server.public_port) or a host:port pair. Binding a specific interface does
// not accept connections on loopback, so admin_hosts IP addresses are bound as
// separate listeners on the same port. A wildcard primary address already
// covers every interface and needs no extra listeners.
func (c Config) ListenAddresses() (string, []string) {
	host, port := splitServerAddress(c.Server.Address, c.Server.PublicPort)
	primary := net.JoinHostPort(host, port)

	if isWildcardHost(host) {
		return primary, nil
	}

	seen := map[string]bool{}
	if ip := net.ParseIP(host); ip != nil {
		seen[ip.String()] = true
	}

	hosts := c.Server.AdminHosts
	if len(hosts) == 0 {
		hosts = []string{"localhost", "127.0.0.1", "::1"}
	}

	extras := make([]string, 0, len(hosts))

	for _, raw := range hosts {
		for _, ip := range resolveBindHost(raw) {
			if ip == nil || ip.IsUnspecified() {
				continue
			}

			key := ip.String()
			if seen[key] {
				continue
			}

			seen[key] = true
			extras = append(extras, net.JoinHostPort(key, port))
		}
	}

	return primary, extras
}

func splitServerAddress(raw string, publicPort int) (string, string) {
	port := publicPort
	if port <= 0 || port > 65535 {
		port = defaultServerPort
	}

	portText := strconv.Itoa(port)
	raw = strings.TrimSpace(raw)

	if raw == "" {
		return "", portText
	}

	if host, p, err := net.SplitHostPort(raw); err == nil {
		host = strings.Trim(host, "[]")
		if p == "" {
			p = portText
		}

		return host, p
	}

	host := strings.Trim(raw, "[]")
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}

	return host, portText
}

func isWildcardHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsUnspecified()
}

// resolveBindHost turns an admin_hosts entry into local IP addresses to bind.
// Hostnames are resolved with a short timeout; entries that cannot be resolved
// are skipped rather than preventing the application from starting.
func resolveBindHost(raw string) []net.IP {
	name := strings.TrimSpace(raw)
	if name == "" {
		return nil
	}

	name = strings.Trim(name, "[]")
	if host, _, err := net.SplitHostPort(name); err == nil {
		name = strings.Trim(host, "[]")
	}

	if name == "" {
		return nil
	}

	if strings.EqualFold(name, "localhost") {
		return []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	}

	if ip := net.ParseIP(name); ip != nil {
		return []net.IP{ip}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, name)
	if err != nil {
		return nil
	}

	ips := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		ips = append(ips, addr.IP)
	}

	return ips
}
