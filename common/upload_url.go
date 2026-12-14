package common

import (
	"fmt"
	"net/url"
	"strings"
)

func ParseUploadBaseURLs(config string) ([]*url.URL, error) {
	var endpoints []*url.URL
	seen := make(map[string]bool)
	for _, entry := range strings.Split(config, ",") {
		entry = strings.TrimRight(strings.TrimSpace(entry), "/")
		if entry == "" || seen[entry] {
			continue
		}
		endpoint, err := url.Parse(entry)
		if err != nil || endpoint.Hostname() == "" || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.User != nil || endpoint.ForceQuery || endpoint.RawQuery != "" || endpoint.Fragment != "" {
			return nil, fmt.Errorf("invalid upload base URL")
		}
		endpoints = append(endpoints, endpoint)
		seen[entry] = true
	}
	return endpoints, nil
}
