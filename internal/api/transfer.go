package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/FadhlanHawali/lajurops/internal/auth"
	"github.com/FadhlanHawali/lajurops/internal/store"
)

// Backups can be large; allow more than the default JSON body limit.
const maxBackupBytes = 25 << 20

func (a *API) exportWorkspace(w http.ResponseWriter, r *http.Request) {
	if !a.require(w, r, chi.URLParam(r, "id"), levelViewer) {
		return
	}
	doc, err := a.store.ExportWorkspaceData(r.Context(), chi.URLParam(r, "id"), auth.UserFrom(r.Context()).Username)
	if err != nil {
		respond(w, nil, err)
		return
	}
	if !auth.From(r.Context()).IsAdmin {
		// Import matches people by username; addresses are for admins.
		for i := range doc.Users {
			doc.Users[i].Email = ""
		}
	}
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		respond(w, nil, err)
		return
	}
	name := fmt.Sprintf("%s-%s.json", doc.Workspace.Key, doc.ExportedAt.Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Write(append(body, '\n'))
}

// importWorkspace restores a backup (the request body) as a new workspace.
// ?dry_run=true validates and returns what would be imported.
func (a *API) importWorkspace(w http.ResponseWriter, r *http.Request) {
	if !a.requireCreate(w, r) {
		return
	}
	var doc store.ExportDoc
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBackupBytes))
	if err := dec.Decode(&doc); err != nil {
		respond(w, nil, store.InvalidError{Msg: "could not read the backup: " + err.Error()})
		return
	}
	q := r.URL.Query()
	res, err := a.store.ImportWorkspaceData(r.Context(), doc, store.ImportOptions{
		Key:          q.Get("key"),
		Name:         q.Get("name"),
		ImporterID:   auth.UserFrom(r.Context()).ID,
		TrustAuthors: auth.From(r.Context()).IsAdmin,
		DryRun:       q.Get("dry_run") == "true",
	})
	status := http.StatusCreated
	if res.DryRun {
		status = http.StatusOK
	} else if err == nil && res.Workspace != nil {
		err = a.joinAsEditor(r, res.Workspace.ID)
	}
	respondStatus(w, status, res, err)
}

// fetchBackup downloads a backup from a URL on the server side (browsers are
// usually blocked by CORS) and returns it for preview and import.
func (a *API) fetchBackup(w http.ResponseWriter, r *http.Request) {
	// Only people who may import can make the server fetch URLs.
	if !a.requireCreate(w, r) {
		return
	}
	var in struct {
		URL string `json:"url"`
	}
	if err := decode(r, &in); err != nil {
		respond(w, nil, err)
		return
	}
	u, err := url.Parse(strings.TrimSpace(in.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		respond(w, nil, store.InvalidError{Msg: "enter an http(s) URL"})
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u.String(), nil)
	if err != nil {
		respond(w, nil, store.InvalidError{Msg: "invalid URL"})
		return
	}
	req.Header.Set("Accept", "application/json")
	res, err := backupClient(a.cfg.ImportAllowPrivateURLs).Do(req)
	if err != nil {
		// The error names resolvers and addresses inside the network: log only.
		slog.Warn("import from URL failed", "host", u.Host, "err", err)
		msg := "could not download the backup: the address doesn't exist, didn't answer in time, or refused the connection"
		if errors.Is(err, errPrivateAddress) {
			msg = "this URL points to a private or internal address, which is blocked (set IMPORT_ALLOW_PRIVATE_URLS=true to allow it)"
		}
		respond(w, nil, store.InvalidError{Msg: msg})
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		respond(w, nil, store.InvalidError{Msg: fmt.Sprintf("the URL returned HTTP %d", res.StatusCode)})
		return
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBackupBytes+1))
	if err != nil {
		slog.Warn("import from URL failed", "host", u.Host, "err", err)
		respond(w, nil, store.InvalidError{Msg: "could not download the backup: the connection was cut off"})
		return
	}
	if len(body) > maxBackupBytes {
		respond(w, nil, store.InvalidError{Msg: "the backup is larger than 25 MB"})
		return
	}
	var doc store.ExportDoc
	if err := json.Unmarshal(body, &doc); err != nil || !store.IsBackupFormat(doc.Format) {
		respond(w, nil, store.InvalidError{Msg: "the URL did not return a LajurOps workspace backup"})
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

var errPrivateAddress = errors.New("private address")

// backupClient refuses to connect to loopback, private, link-local (cloud
// metadata) and other internal addresses unless allowPrivate is set. The
// check runs on the resolved IP at connect time, so DNS tricks and
// redirects can't bypass it.
func backupClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			if allowPrivate {
				return nil
			}
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || !isPublicAddress(ip) {
				return errPrivateAddress
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: 60 * time.Second,
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New("redirect to a non-http URL")
			}
			return nil
		},
	}
}

// internalRanges are addresses that aren't on the public internet, or that
// reach an IPv4 address through a translator, beyond those netip knows about.
var internalRanges = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{
		"0.0.0.0/8",       // this network
		"100.64.0.0/10",   // carrier-grade NAT
		"192.0.0.0/24",    // protocol assignments
		"192.0.2.0/24",    // documentation
		"192.88.99.0/24",  // 6to4 relays
		"198.18.0.0/15",   // benchmarking
		"198.51.100.0/24", // documentation
		"203.0.113.0/24",  // documentation
		"240.0.0.0/4",     // reserved, broadcast
		"::/96",           // IPv4-compatible
		"64:ff9b::/96",    // NAT64
		"64:ff9b:1::/48",  // NAT64, local use
		"100::/64",        // discard
		"2001::/23",       // protocol assignments, Teredo
		"2001:db8::/32",   // documentation
		"2002::/16",       // 6to4
		"fec0::/10",       // site-local (old)
	} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

// isPublicAddress reports whether ip is an ordinary public address.
func isPublicAddress(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false // also loopback, link-local (cloud metadata), multicast
	}
	for _, p := range internalRanges {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
