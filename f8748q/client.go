// Package f8748q is a client for the web interface of the ZTE F8748Q router.
//
// The router has no documented API: this package sends the same requests as
// its web pages do. Logging in ends any other admin session, so keep sessions
// short and group related work into one.
package f8748q

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/williamokano/zte_F8748Q_cli/internal/dial"
)

// Config is the router address and its web login.
type Config struct {
	Host     string
	Username string
	Password string
	// Logger receives logs, which never contain secrets. Nil means no logs.
	Logger *slog.Logger
}

// Client is one logged-in session. It is not safe for concurrent use.
type Client struct {
	base         string
	http         *http.Client
	key          *rsa.PublicKey
	pollInterval time.Duration
	log          *slog.Logger
}

// Login opens a session. Call Close when done.
func Login(ctx context.Context, cfg Config) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	c := &Client{
		base: "https://" + cfg.Host + "/",
		http: &http.Client{
			Jar:     jar,
			Timeout: 30 * time.Second,
			// The router's certificate is self-signed.
			Transport: &http.Transport{DialContext: dial.Context, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		},
		pollInterval: 2 * time.Second,
		log:          cfg.Logger,
	}
	if c.log == nil {
		c.log = slog.New(slog.DiscardHandler)
	}
	c.log.Debug("logging in", "host", cfg.Host, "username", cfg.Username)
	if err := c.login(ctx, cfg); err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	c.log.Debug("logged in")
	return c, nil
}

func (c *Client) login(ctx context.Context, cfg Config) error {
	page, err := c.request(ctx, http.MethodGet, nil, "", nil)
	if err != nil {
		return err
	}
	// The signing key differs per firmware, so take it from the page.
	if c.key, err = findPublicKey(page); err != nil {
		return err
	}
	c.log.Debug("found signing key", "bits", c.key.N.BitLen())
	state, err := c.loginState(ctx)
	if err != nil {
		return err
	}
	if state.LockingTime > 0 {
		return fmt.Errorf("locked by the router for %d seconds", state.LockingTime)
	}
	challenge, err := c.get(ctx, "loginData", "login_token")
	if err != nil {
		return err
	}
	root, err := parseXML(challenge)
	if err != nil {
		return err
	}
	if root.Text == "" {
		return errors.New("router returned an empty login token")
	}
	digest := sha256.Sum256([]byte(cfg.Password + root.Text))
	body := encodeForm([]field{
		{"action", "login"},
		{"Username", cfg.Username},
		{"Password", hex.EncodeToString(digest[:])},
		{"_sessionTOKEN", state.Token},
	})
	reply, err := c.request(ctx, http.MethodPost, query("loginData", "login_entry"), body, nil)
	if err != nil {
		return err
	}
	var result struct {
		NeedRefresh any    `json:"login_need_refresh"`
		LoginError  string `json:"loginErrMsg"`
		Prompt      string `json:"promptMsg"`
	}
	if err := json.Unmarshal([]byte(reply), &result); err != nil {
		return fmt.Errorf("unexpected reply: %w", err)
	}
	switch result.NeedRefresh {
	case nil, false, "", 0.0:
		for _, message := range []string{result.LoginError, result.Prompt} {
			if message != "" {
				return errors.New(message)
			}
		}
		return errors.New("rejected by the router")
	}
	return nil
}

// Close logs out. It works even if the context used for the session is done.
func (c *Client) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	state, err := c.loginState(ctx)
	if err != nil {
		return fmt.Errorf("logout: %w", err)
	}
	body := encodeForm([]field{{"IF_LogOff", "1"}, {"_sessionTOKEN", state.Token}})
	if _, err := c.request(ctx, http.MethodPost, query("loginData", "logout_entry"), body, nil); err != nil {
		return fmt.Errorf("logout: %w", err)
	}
	c.log.Debug("logged out")
	return nil
}

type loginState struct {
	LockingTime int    `json:"lockingTime"`
	Token       string `json:"sess_token"`
}

func (c *Client) loginState(ctx context.Context) (loginState, error) {
	var state loginState
	reply, err := c.request(ctx, http.MethodGet, query("loginData", "login_entry"), "", nil)
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal([]byte(reply), &state); err != nil {
		return state, fmt.Errorf("unexpected login state: %w", err)
	}
	return state, nil
}

var tokenPattern = regexp.MustCompile(`_sessionTmpToken\s*=\s*"((?:\\x[0-9a-fA-F]{2})+)"`)

// openPage opens a page, which makes the router serve that page's data, and
// returns the token that signs writes and encrypts secrets.
func (c *Client) openPage(ctx context.Context, view string) (string, error) {
	page, err := c.get(ctx, "menuView", view, field{"Menu3Location", "0"})
	if err != nil {
		return "", err
	}
	match := tokenPattern.FindStringSubmatch(page)
	if match == nil {
		return "", fmt.Errorf("page %s has no session token (was the session ended by another login?)", view)
	}
	c.log.Debug("opened page", "page", view)
	token, err := hex.DecodeString(strings.ReplaceAll(match[1], `\x`, ""))
	return string(token), err
}

// read returns the objects of a data endpoint. Its page must be open. Fields
// that the router encrypts stay encrypted, see readPage.
func (c *Client) read(ctx context.Context, tag string, extra ...field) (objects, error) {
	reply, err := c.get(ctx, "menuData", tag, extra...)
	if err != nil {
		return nil, err
	}
	objs, err := parseObjects(reply)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", tag, err)
	}
	for name, instances := range objs {
		c.log.Debug("read object", "endpoint", tag, "object", name, "instances", len(instances))
	}
	return objs, nil
}

// readPage opens a page and returns the objects of one of its endpoints, with
// the fields decrypted that the reply says are encrypted.
func (c *Client) readPage(ctx context.Context, view, tag string) (objects, error) {
	objs, _, err := c.readEncrypted(ctx, view, tag)
	return objs, err
}

// readEncrypted is like readPage, but also returns the names of the encrypted
// fields of each object. A change must encrypt the same ones.
func (c *Client) readEncrypted(ctx context.Context, view, tag string) (objects, map[string][]string, error) {
	token, err := c.openPage(ctx, view)
	if err != nil {
		return nil, nil, err
	}
	reply, err := c.get(ctx, "menuData", tag)
	if err != nil {
		return nil, nil, err
	}
	objs, encrypted, err := parseReply(reply)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", tag, err)
	}
	for object, names := range encrypted {
		c.log.Debug("decrypting", "endpoint", tag, "object", object, "fields", names)
		for _, instance := range objs[object] {
			for _, name := range names {
				if instance[name] == "" {
					continue
				}
				if instance[name], err = decryptSecret(instance[name], token); err != nil {
					return nil, nil, fmt.Errorf("read %s, field %s: %w", tag, name, err)
				}
			}
		}
	}
	return objs, encrypted, nil
}

// apply submits a change to a data endpoint.
func (c *Client) apply(ctx context.Context, view, tag string, fields []field) error {
	return c.submit(ctx, view, tag, "Apply", fields)
}

// submit sends a form to a data endpoint. The action is what the page's button
// sends, such as Apply or Delete.
func (c *Client) submit(ctx context.Context, view, tag, action string, fields []field) error {
	token, err := c.openPage(ctx, view)
	if err != nil {
		return err
	}
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.name
	}
	c.log.Debug("sending change", "endpoint", tag, "action", action, "fields", names) // names only: values may be secret
	form := append([]field{{"IF_ACTION", action}}, fields...)
	body := encodeForm(append(form, field{"_sessionTOKEN", token}))
	digest := sha256.Sum256([]byte(body))
	check, err := encryptRSA(c.key, hex.EncodeToString(digest[:]))
	if err != nil {
		return err
	}
	reply, err := c.request(ctx, http.MethodPost, query("menuData", tag), body, http.Header{"Check": {check}})
	if err != nil {
		return fmt.Errorf("no clear reply, so the change may have been made: %w", err)
	}
	if _, err := parseObjects(reply); err != nil {
		return fmt.Errorf("%s %s: %w", strings.ToLower(action), tag, err)
	}
	c.log.Debug("router accepted change", "endpoint", tag)
	return nil
}

// confirm repeats check until it reports that a change is visible, because the
// router can accept a change without applying it.
func (c *Client) confirm(ctx context.Context, id string, check func() (bool, error)) error {
	const attempts = 5
	for i := 1; ; i++ {
		done, err := check()
		if err == nil && done {
			return nil
		}
		c.log.Debug("change not visible yet", "id", id, "attempt", i, "of", attempts, "error", err)
		if i == attempts {
			if err != nil {
				return fmt.Errorf("change sent, but reading it back failed: %w", err)
			}
			return errNotApplied
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.pollInterval):
		}
	}
}

var errNotApplied = errors.New("router accepted the change but did not apply it")

func (c *Client) get(ctx context.Context, kind, tag string, extra ...field) (string, error) {
	now := field{"_", strconv.FormatInt(time.Now().UnixMilli(), 10)}
	return c.request(ctx, http.MethodGet, append(query(kind, tag), append(extra, now)...), "", nil)
}

func (c *Client) request(ctx context.Context, method string, params []field, body string, header http.Header) (string, error) {
	target := c.base
	if len(params) > 0 {
		target += "?" + encodeForm(params)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
	if err != nil {
		return "", err
	}
	for name, values := range header {
		req.Header[name] = values
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	}
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	c.log.Debug("request", "method", method, "type", req.URL.Query().Get("_type"), "tag", req.URL.Query().Get("_tag"),
		"status", resp.StatusCode, "bytes", len(data), "duration", time.Since(start).Round(time.Millisecond))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("router answered %s", resp.Status)
	}
	return string(data), nil
}

// field is a form or query field. Order matters to the router's web pages, so
// forms are slices rather than maps.
type field struct{ name, value string }

func query(kind, tag string) []field {
	return []field{{"_type", kind}, {"_tag", tag}}
}

// encodeForm escapes spaces as %20, as the web pages do, rather than as "+".
func encodeForm(fields []field) string {
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = f.name + "=" + strings.ReplaceAll(url.QueryEscape(f.value), "+", "%20")
	}
	return strings.Join(parts, "&")
}
