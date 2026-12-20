// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/lasse-tech/palaver/server/internal/dogan"
)

// prefixesEnv reads a comma-separated list of addresses or CIDR prefixes; unset: nil.
func prefixesEnv(name string) ([]netip.Prefix, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for part := range strings.SplitSeq(v, ",") {
		part = strings.TrimSpace(part)
		if !strings.Contains(part, "/") {
			a, err := netip.ParseAddr(part)
			if err != nil {
				return nil, fmt.Errorf("%s: %q is not an address", name, part)
			}
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			return nil, fmt.Errorf("%s: %q is not a prefix", name, part)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// doganEnv reads PALAVER_DOGAN_URL (default dogan.DefaultURL; "" for "off"),
// PALAVER_PUBLIC_URL and PALAVER_WEB_URL (same host as the public URL).
func doganEnv() (doganURL, publicURL, webURL string, err error) {
	doganURL = strings.TrimSpace(os.Getenv("PALAVER_DOGAN_URL"))
	switch strings.ToLower(doganURL) {
	case "off":
		return "", "", "", nil
	case "":
		doganURL = dogan.DefaultURL
	}
	publicURL = strings.TrimSpace(os.Getenv("PALAVER_PUBLIC_URL"))
	webURL = strings.TrimSpace(os.Getenv("PALAVER_WEB_URL"))
	hosts := map[string]string{}
	for name, v := range map[string]string{"PALAVER_DOGAN_URL": doganURL, "PALAVER_PUBLIC_URL": publicURL, "PALAVER_WEB_URL": webURL} {
		if v == "" {
			continue
		}
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return "", "", "", fmt.Errorf("%s: %q is not an http(s) URL", name, v)
		}
		hosts[name] = u.Host
	}
	if webURL != "" && (publicURL == "" || hosts["PALAVER_WEB_URL"] != hosts["PALAVER_PUBLIC_URL"]) {
		return "", "", "", fmt.Errorf("PALAVER_WEB_URL: %q must be on the host of PALAVER_PUBLIC_URL", webURL)
	}
	return doganURL, publicURL, webURL, nil
}

// httpsEnv reads an https URL; unset: "".
func httpsEnv(name string) (string, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return "", nil
	}
	if u, err := url.Parse(v); err != nil || u.Scheme != "https" || u.Host == "" {
		return "", fmt.Errorf("%s: %q is not an https URL", name, v)
	}
	return v, nil
}

// daysEnv reads a positive number of days; unset: def.
func daysEnv(name string, def int) (int, error) {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s: %q is not a positive number of days", name, v)
	}
	return n, nil
}

// boolEnv reads a boolean environment variable; unset: false.
func boolEnv(name string) (bool, error) {
	v := os.Getenv(name)
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s: %q is not a boolean", name, v)
	}
	return b, nil
}
