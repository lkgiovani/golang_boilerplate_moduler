package middleware

import (
	"fmt"
	"net"
	"strings"

	"github.com/gofiber/fiber/v2"
)

const clientIPLocalsKey = "clientIP"

// ParseTrustedProxies turns the TRUSTED_PROXIES entries (IP or CIDR) into
// networks.
func ParseTrustedProxies(entries []string) ([]*net.IPNet, error) {
	networks := make([]*net.IPNet, 0, len(entries))
	for _, entry := range entries {
		if strings.Contains(entry, "/") {
			_, network, err := net.ParseCIDR(entry)
			if err != nil {
				return nil, fmt.Errorf("trusted proxy %q is not a valid CIDR", entry)
			}
			networks = append(networks, network)
			continue
		}
		ip := net.ParseIP(entry)
		if ip == nil {
			return nil, fmt.Errorf("trusted proxy %q is not a valid IP address", entry)
		}
		bits := 8 * net.IPv6len
		if v4 := ip.To4(); v4 != nil {
			ip, bits = v4, 8*net.IPv4len
		}
		networks = append(networks, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	return networks, nil
}

// ResolveClientIP stores the address of the client in the request.
//
// X-Forwarded-For is written by whoever sends the request, so it is only
// read when the socket peer is a trusted proxy. Even then the left-most
// entry is not trusted: a proxy that appends to the header leaves there
// whatever the client sent. The chain is walked from the right and the
// first address that is not one of our proxies is the client.
func ResolveClientIP(trusted []*net.IPNet) fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Locals(clientIPLocalsKey, resolveClientIP(c, trusted))
		return c.Next()
	}
}

// ClientIP returns the address resolved by ResolveClientIP, or the socket
// peer when that middleware did not run.
func ClientIP(c *fiber.Ctx) string {
	if ip, ok := c.Locals(clientIPLocalsKey).(string); ok && ip != "" {
		return ip
	}
	return c.Context().RemoteIP().String()
}

func resolveClientIP(c *fiber.Ctx, trusted []*net.IPNet) string {
	peer := c.Context().RemoteIP()
	if len(trusted) == 0 || !isTrusted(peer, trusted) {
		return peer.String()
	}

	hops := strings.Split(c.Get(fiber.HeaderXForwardedFor), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := net.ParseIP(strings.TrimSpace(hops[i]))
		if hop == nil {
			// A malformed hop ends the part of the chain we can vouch for.
			break
		}
		if !isTrusted(hop, trusted) {
			return hop.String()
		}
	}
	return peer.String()
}

func isTrusted(ip net.IP, trusted []*net.IPNet) bool {
	for _, network := range trusted {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
