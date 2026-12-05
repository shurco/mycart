package waf

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/shurco/mycart/pkg/httpclient"
)

const (
	// maxListBytes caps one download; the biggest public blocklists are a few MB.
	maxListBytes = 8 << 20
	maxURLLength = 2048
)

// ErrInvalidList is returned for a download that is not an IP list.
var ErrInvalidList = errors.New("not a valid IP list")

// SourceID returns the stable short name of a source URL.
func SourceID(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return hex.EncodeToString(sum[:6])
}

// ErrInvalidURL is returned for a source URL that is not a plain http(s) URL.
var ErrInvalidURL = errors.New("invalid url")

// ValidateURL checks that a source URL is a plain http(s) URL.
func ValidateURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURLLength {
		return "", fmt.Errorf("%w: empty or too long", ErrInvalidURL)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("%w: must start with http:// or https://", ErrInvalidURL)
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", fmt.Errorf("%w: no host", ErrInvalidURL)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: must not contain credentials", ErrInvalidURL)
	}
	return u.String(), nil
}

// ParseList reads an IP list: one address or CIDR per line, with `#` and `;`
// comments and blank lines ignored, and anything after the first whitespace on
// a line (the notes some feeds append) dropped. Entries come back normalised.
//
// A list with no valid line, or with more garbage than entries, is refused as a
// whole: an HTML error page served with status 200 must not become an empty
// list that silently replaces a good one.
func ParseList(r io.Reader) ([]string, error) {
	seen := map[string]struct{}{}
	var entries []string
	invalid := 0

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		if i := strings.IndexAny(l, "#;"); i >= 0 {
			l = l[:i]
		}
		fields := strings.Fields(l)
		if len(fields) == 0 {
			continue
		}
		entry, ok := normalizeEntry(fields[0])
		if !ok {
			invalid++
			continue
		}
		if _, dup := seen[entry]; dup {
			continue
		}
		seen[entry] = struct{}{}
		entries = append(entries, entry)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidList, err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w: no entries", ErrInvalidList)
	}
	if invalid > len(entries) {
		return nil, fmt.Errorf("%w: %d invalid lines", ErrInvalidList, invalid)
	}
	sort.Strings(entries)
	return entries, nil
}

// normalizeEntry parses an address or CIDR. A /0 prefix is refused: as a block
// entry it locks everyone out and as an allow entry it switches the WAF off.
func normalizeEntry(s string) (string, bool) {
	if p, err := netip.ParsePrefix(s); err == nil {
		if p.Bits() == 0 {
			return "", false
		}
		return p.Masked().String(), true
	}
	if a, err := netip.ParseAddr(s); err == nil && a.Zone() == "" && !a.IsUnspecified() {
		return a.Unmap().String(), true
	}
	return "", false
}

// Contains reports whether ip is covered by any entry of a normalised list.
func Contains(entries []string, ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, e := range entries {
		if p, err := netip.ParsePrefix(e); err == nil {
			if p.Contains(addr) {
				return true
			}
		} else if a, err := netip.ParseAddr(e); err == nil && a == addr {
			return true
		}
	}
	return false
}

// Fetcher downloads IP lists.
type Fetcher struct {
	client *http.Client
}

// NewFetcher returns a Fetcher. Unless allowPrivate is set, it refuses to
// connect to loopback, private, link-local, CGNAT, NAT64 and other non-public
// addresses: the URL comes from the panel but the request is made by the server,
// so without the check it would be a way to reach the server's own network. The
// check is made on the address actually dialled, after DNS, and so also covers
// redirects.
func NewFetcher(allowPrivate bool) (*Fetcher, error) {
	c := httpclient.NewWithTimeout(httpclient.DefaultTimeout)
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		if !allowPrivate {
			// httpclient always returns *http.Transport; if that ever changes the
			// SSRF guard would silently do nothing, so treat it as a hard error.
			return nil, errors.New("waf: http client has unexpected transport type; SSRF guard cannot be installed")
		}
	} else {
		// A proxy would be dialled instead of the target, defeating the check.
		tr.Proxy = nil
		if !allowPrivate {
			d := &net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
				Control:   publicOnly,
			}
			tr.DialContext = d.DialContext
		}
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("too many redirects")
		}
		return nil
	}
	return &Fetcher{client: c}, nil
}

// blockedRanges are address ranges that are not reachable from the public
// internet but that the standard library's IsPrivate / IsLoopback / etc. checks
// do not cover.
var blockedRanges = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),  // CGNAT (RFC 6598) — includes e.g. Alibaba metadata 100.100.100.200
	netip.MustParsePrefix("64:ff9b::/96"),   // NAT64 well-known prefix (RFC 6052)
	netip.MustParsePrefix("64:ff9b:1::/48"), // NAT64 local-use prefix (RFC 8215)
}

// publicOnly is a net.Dialer Control hook that rejects non-public targets.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return fmt.Errorf("refusing to connect to non-public address %s", ip)
	}
	for _, r := range blockedRanges {
		if r.Contains(ip) {
			return fmt.Errorf("refusing to connect to reserved address %s", ip)
		}
	}
	return nil
}

// Fetch downloads and parses one list.
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "myCart-waf-iplist")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	body := io.LimitReader(resp.Body, maxListBytes+1)
	entries, err := ParseList(&capReader{r: body, limit: maxListBytes})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// capReader fails once more than limit bytes have been read, so an oversized
// list is an error rather than a silently truncated list.
type capReader struct {
	r     io.Reader
	n     int64
	limit int64
}

func (c *capReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.n > c.limit {
		return n, errors.New("list is too large")
	}
	return n, err
}
