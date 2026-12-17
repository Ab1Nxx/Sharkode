package main

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

func vpnRules(domain string, adapters []net.Interface) string {
	lines := []string{"DOMAIN," + domain + ",DIRECT"}
	networks := map[string]bool{}
	for _, adapter := range adapters {
		if adapter.Flags&net.FlagUp == 0 {
			continue
		}
		addresses, _ := adapter.Addrs()
		for _, address := range addresses {
			ip, network, err := net.ParseCIDR(address.String())
			if err == nil && ip.To4() != nil {
				if prefix, _ := network.Mask.Size(); prefix > 0 {
					networks["IP-CIDR,"+network.String()+",DIRECT,no-resolve"] = true
				}
			}
		}
	}
	for rule := range networks {
		lines = append(lines, rule)
	}
	sort.Strings(lines[1:])
	return strings.Join(lines, "\n")
}

func vpnHealth(ctx context.Context, endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(endpoint, "/")+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := accountHTTP.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 204
}

func (h *host) recordVideoPath(path string) {
	h.pathMu.Lock()
	defer h.pathMu.Unlock()
	h.videoPath = path
	h.videoSeen = time.Now()
}
func (h *host) recentVideoPath() string {
	h.pathMu.Lock()
	defer h.pathMu.Unlock()
	if time.Since(h.videoSeen) < 15*time.Second {
		return h.videoPath
	}
	return "尚未观察到画面传输"
}
