package calendar

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/liftedkilt/openchore/internal/netguard"
)

const (
	maxFeedBytes = 5 << 20
	fetchTimeout = 20 * time.Second
	maxURL       = 2048
)

var errBlocked = errors.New("address not allowed")

// CleanURL checks a feed address a parent typed. webcal:// is https. The
// errors never repeat the address: it is a secret.
func CleanURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 9 && strings.EqualFold(raw[:9], "webcal://") {
		raw = "https://" + raw[9:]
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || len(raw) > maxURL {
		return "", errors.New("the calendar address must start with https:// or webcal://")
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && !netguard.PublicIP(ip) {
		return "", errors.New("the calendar address must be on the public internet")
	}
	return raw, nil
}

// guardedClient only connects to public addresses, checked after the name is
// resolved, and only follows https redirects.
func guardedClient() *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second}
	d.Control = func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return errBlocked
		}
		if ip := net.ParseIP(host); ip == nil || !netguard.PublicIP(ip) {
			return errBlocked
		}
		return nil
	}
	return &http.Client{
		Timeout:       fetchTimeout,
		Transport:     &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 10 * time.Second, MaxIdleConns: 4, IdleConnTimeout: time.Minute},
		CheckRedirect: checkRedirect,
	}
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || req.URL.Scheme != "https" {
		return errBlocked
	}
	// The address is a secret: don't hand it on as the referrer.
	req.Header.Del("Referer")
	return nil
}

// fetch reads a feed. Its errors are safe to show and log: none carries the
// address (net/http's own errors do, so they are never passed on).
func fetch(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("the address is not valid")
	}
	req.Header.Set("Accept", "text/calendar")
	req.Header.Set("User-Agent", "OpenChore")
	res, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errBlocked) {
			return nil, errors.New("the address is not allowed (it must be https on the public internet)")
		}
		return nil, errors.New("could not reach the calendar")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the calendar answered with status %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxFeedBytes+1))
	if err != nil {
		return nil, errors.New("the calendar stopped answering")
	}
	if len(body) > maxFeedBytes {
		return nil, errors.New("the calendar file is too large")
	}
	return body, nil
}
