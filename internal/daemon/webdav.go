package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/backup"
	"github.com/chenhg5/linker/internal/secretstore"
	"github.com/chenhg5/linker/internal/webdav"
)

// Backups to WebDAV: after each scheduled backup (and on request) a copy
// is uploaded to a WebDAV folder. Without credentials by default (the
// public export); with them only encrypted with a passphrase. The
// password and the passphrase live in the secret store, never in
// state.json, the API, the log or a diagnostics report.

// Secret names in the store.
const (
	secretWebDAVPassword = "webdav-password"
	secretPassphrase     = "backup-passphrase"
)

// webdavState is the WebDAV setting and what it last did, in state.json.
type webdavState struct {
	Enabled        bool      `json:"enabled,omitempty"`
	URL            string    `json:"url,omitempty"`
	Username       string    `json:"username,omitempty"`
	PasswordSet    bool      `json:"password_set,omitempty"`
	IncludeSecrets bool      `json:"include_secrets,omitempty"`
	PassphraseSet  bool      `json:"passphrase_set,omitempty"`
	Keep           int       `json:"keep,omitempty"`
	ViaProxy       bool      `json:"via_proxy,omitempty"`
	Device         string    `json:"device,omitempty"`
	LastUpload     time.Time `json:"last_upload,omitzero"`
	LastFile       string    `json:"last_file,omitempty"`
	LastError      string    `json:"last_error,omitempty"`
	Failures       int       `json:"failures,omitempty"`
	Notified       bool      `json:"notified,omitempty"`
}

func (w webdavState) keep() int {
	if w.Keep < 1 || w.Keep > api.WebDAVMaxKeep {
		return api.WebDAVDefaultKeep
	}
	return w.Keep
}

func (w webdavState) device() string {
	if w.Device != "" {
		return w.Device
	}
	return defaultDevice()
}

var deviceChars = regexp.MustCompile(`[^a-z0-9-]+`)

// cleanDevice makes a device label of s: a-z, 0-9 and -, at most 32.
func cleanDevice(s string) string {
	s = deviceChars.ReplaceAllString(strings.ToLower(s), "-")
	s = strings.Trim(s, "-")
	if len(s) > 32 {
		s = strings.Trim(s[:32], "-")
	}
	return s
}

func defaultDevice() string {
	h, _ := os.Hostname()
	if i := strings.IndexByte(h, '.'); i > 0 {
		h = h[:i]
	}
	if d := cleanDevice(h); d != "" {
		return d
	}
	return "linker"
}

// secretsStore is the store for the password and passphrase.
func (s *Service) secretsStore() secretstore.Store {
	s.secretsOnce.Do(func() {
		if s.secrets != nil {
			return
		}
		if os.Getenv("LINKER_SECRETS") == "file" {
			s.secrets = secretstore.NewFileStore(filepath.Join(s.home, "secrets"))
			return
		}
		s.secrets = secretstore.Open(s.home)
	})
	return s.secrets
}

// rememberSecret masks v in the log from now on. Callers hold s.mu.
func (s *Service) rememberSecretLocked(v string) {
	if v == "" || slices.Contains(s.extraSecrets, v) {
		return
	}
	s.extraSecrets = append(s.extraSecrets, v)
	s.updateLogSecrets()
}

// checkWebDAVURL accepts an https folder, or http on this computer or the
// local network (a private address, or a .local, .lan, .home.arpa or
// .internal name). It says whether it is plain http.
func checkWebDAVURL(raw string) (*url.URL, bool, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, false, errorf(api.CodeBadRequest, "e.g. https://dav.example.com/backups/linker", "the WebDAV address must be an https URL")
	}
	if u.User != nil {
		return nil, false, errorf(api.CodeBadRequest, "put the user name in username and the password in password", "the WebDAV address must not hold a user or password")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, false, errorf(api.CodeBadRequest, "give the folder's address only", "the WebDAV address must not have a query or fragment")
	}
	if u.Scheme == "https" {
		return u, false, nil
	}
	if !localHost(u.Hostname()) {
		return nil, false, errorf(api.CodeBadRequest, "use https; plain http is allowed only on this computer or the local network", "plain http to %s would send the password in the clear", u.Hostname())
	}
	return u, true, nil
}

func localHost(h string) bool {
	h = strings.ToLower(strings.TrimSuffix(h, "."))
	if h == "localhost" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	for _, suffix := range []string{".local", ".lan", ".home.arpa", ".internal"} {
		if strings.HasSuffix(h, suffix) {
			return true
		}
	}
	return false
}

// sameServer: scheme, host and port are the same.
func sameServer(a, b string) bool {
	ua, err1 := url.Parse(a)
	ub, err2 := url.Parse(b)
	return err1 == nil && err2 == nil && strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host)
}

// WebDAV answers GET /v1/backups/webdav.
func (s *Service) WebDAV() api.WebDAV {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.webdavViewLocked(s.st.WebDAV)
}

func (s *Service) webdavViewLocked(w webdavState) api.WebDAV {
	if !s.autoBackupSupported() {
		return api.WebDAV{}
	}
	info := s.secretsStore().Info()
	out := api.WebDAV{Supported: true, Enabled: w.Enabled, URL: w.URL, Username: w.Username, PasswordSet: w.PasswordSet,
		IncludeSecrets: w.IncludeSecrets, PassphraseSet: w.PassphraseSet, Keep: w.keep(), ViaProxy: w.ViaProxy, Device: w.device(),
		SecretStore: api.SecretStoreInfo{Kind: info.Kind, Note: info.Note}, LastFile: w.LastFile, LastError: w.LastError, Failures: w.Failures}
	if u, err := url.Parse(w.URL); err == nil && u.Scheme == "http" {
		out.PlainHTTP = true
	}
	if !w.LastUpload.IsZero() {
		t := w.LastUpload
		out.LastUpload = &t
	}
	return out
}

// SetWebDAV answers PATCH /v1/backups/webdav.
func (s *Service) SetWebDAV(p api.WebDAVPatch) (api.WebDAV, error) {
	if !s.autoBackupSupported() {
		return api.WebDAV{}, errorf(api.CodeUnsupported, "", "backups are not synced here")
	}
	if p.Password != nil && len(*p.Password) > secretstore.MaxValue || p.Passphrase != nil && len(*p.Passphrase) > secretstore.MaxValue {
		return api.WebDAV{}, errorf(api.CodeBadRequest, "", "too long")
	}
	if p.Passphrase != nil && *p.Passphrase != "" && len(*p.Passphrase) < backup.MinPassphrase {
		return api.WebDAV{}, errorf(api.CodeBadRequest, "use at least 8 characters", "the passphrase is too short")
	}
	if p.Keep != nil && (*p.Keep < 1 || *p.Keep > api.WebDAVMaxKeep) {
		return api.WebDAV{}, errorf(api.CodeBadRequest, "keep 1 to 100 backups", "keep %d", *p.Keep)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.st.WebDAV
	forgetPassword := p.ClearPassword
	if p.URL != nil {
		v := strings.TrimSpace(*p.URL)
		if v != "" {
			u, _, err := checkWebDAVURL(v)
			if err != nil {
				return api.WebDAV{}, err
			}
			v = u.String()
		}
		// A password goes only to the server it was given for.
		if w.URL != "" && !sameServer(w.URL, v) && p.Password == nil {
			forgetPassword = true
		}
		w.URL = v
	}
	if p.Username != nil {
		w.Username = strings.TrimSpace(*p.Username)
	}
	if p.Device != nil {
		d := cleanDevice(*p.Device)
		if *p.Device != "" && d == "" {
			return api.WebDAV{}, errorf(api.CodeBadRequest, "use letters, digits and -", "device name %q", *p.Device)
		}
		w.Device = d
	}
	if p.Keep != nil {
		w.Keep = *p.Keep
	}
	if p.ViaProxy != nil {
		w.ViaProxy = *p.ViaProxy
	}
	if p.IncludeSecrets != nil {
		w.IncludeSecrets = *p.IncludeSecrets
	}
	if p.Enabled != nil {
		w.Enabled = *p.Enabled
	}
	passwordSet := w.PasswordSet && !forgetPassword
	if p.Password != nil {
		passwordSet = *p.Password != ""
	}
	passphraseSet := w.PassphraseSet && !p.ClearPassphrase
	if p.Passphrase != nil {
		passphraseSet = *p.Passphrase != ""
	}
	if w.IncludeSecrets && !passphraseSet {
		return api.WebDAV{}, errorf(api.CodeBadRequest, "set a passphrase: uploads with credentials are encrypted with it", "credentials are uploaded only encrypted")
	}
	if w.Enabled && w.URL == "" {
		return api.WebDAV{}, errorf(api.CodeBadRequest, "give the folder's address", "WebDAV needs an address")
	}
	w.PasswordSet, w.PassphraseSet = passwordSet, passphraseSet
	if p.DryRun {
		return s.webdavViewLocked(w), nil
	}
	store := s.secretsStore()
	switch {
	case p.Password != nil && *p.Password != "":
		if err := store.Set(secretWebDAVPassword, *p.Password); err != nil {
			return api.WebDAV{}, errorf(api.CodeInternal, "", "%v", err)
		}
		s.rememberSecretLocked(*p.Password)
	case !passwordSet:
		if err := store.Delete(secretWebDAVPassword); err != nil {
			return api.WebDAV{}, errorf(api.CodeInternal, "", "%v", err)
		}
	}
	switch {
	case p.Passphrase != nil && *p.Passphrase != "":
		if err := store.Set(secretPassphrase, *p.Passphrase); err != nil {
			return api.WebDAV{}, errorf(api.CodeInternal, "", "%v", err)
		}
		s.rememberSecretLocked(*p.Passphrase)
	case !passphraseSet:
		if err := store.Delete(secretPassphrase); err != nil {
			return api.WebDAV{}, errorf(api.CodeInternal, "", "%v", err)
		}
	}
	s.st.WebDAV = w
	s.saveState()
	return s.webdavViewLocked(w), nil
}

// webdavClient makes the client from the setting, reading the password.
// Callers hold s.mu.
func (s *Service) webdavClientLocked(w webdavState) (*webdav.Client, error) {
	if w.URL == "" {
		return nil, errorf(api.CodeBadRequest, "linker webdav set --url …", "WebDAV is not set up")
	}
	u, _, err := checkWebDAVURL(w.URL)
	if err != nil {
		return nil, err
	}
	c := &webdav.Client{Base: u, Username: w.Username}
	if w.PasswordSet {
		pw, ok, err := s.secretsStore().Get(secretWebDAVPassword)
		if err != nil {
			return nil, errorf(api.CodeInternal, "set the WebDAV password again", "%v", err)
		}
		if !ok {
			return nil, errorf(api.CodeBadRequest, "set the WebDAV password again", "the WebDAV password is missing")
		}
		c.Password = pw
		s.rememberSecretLocked(pw)
	}
	tr := &http.Transport{Proxy: nil, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second}
	if w.ViaProxy {
		if !s.core.Running() {
			return nil, errorf(api.CodeUnavailable, "turn Linker on, or upload directly (via_proxy off)", "uploading through Linker needs Linker on")
		}
		proxy := &url.URL{Scheme: "http", Host: s.prof.Listen}
		tr.Proxy = http.ProxyURL(proxy)
	}
	c.HTTP = &http.Client{Transport: tr, Timeout: 60 * time.Second}
	return c, nil
}

// TestWebDAV answers POST /v1/backups/webdav/test: make (or find) the
// folder, write a probe file, list it and remove it.
func (s *Service) TestWebDAV(ctx context.Context) (api.WebDAVTest, error) {
	s.mu.Lock()
	c, err := s.webdavClientLocked(s.st.WebDAV)
	s.mu.Unlock()
	if err != nil {
		return api.WebDAVTest{}, err
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	probe := ".linker-probe-" + hex.EncodeToString(b)
	if err := c.Mkdir(ctx); err != nil {
		return api.WebDAVTest{}, webdavError(err)
	}
	if err := c.Put(ctx, probe, []byte("linker")); err != nil {
		return api.WebDAVTest{}, webdavError(err)
	}
	files, err := c.List(ctx)
	_ = c.Delete(ctx, probe)
	if err != nil {
		return api.WebDAVTest{}, webdavError(err)
	}
	if !slices.ContainsFunc(files, func(f webdav.File) bool { return f.Name == probe }) {
		return api.WebDAVTest{}, errorf(api.CodeUnavailable, "check the folder's address", "the server took a file but did not list it")
	}
	return api.WebDAVTest{OK: true, Files: len(files) - 1}, nil
}

// webdavError is a WebDAV failure as an API error.
func webdavError(err error) error {
	if webdav.Unauthorized(err) {
		return errorf(api.CodeUnauthorized, "check the user name and password", "%v", err)
	}
	var e *webdav.Error
	if errors.As(err, &e) && e.Status == 0 {
		return &api.Error{Code: api.CodeUnavailable, Message: err.Error(), Suggestion: "check the address and the network", Retryable: true}
	}
	return errorf(api.CodeUnavailable, "check the folder's address", "%v", err)
}

// webdavName is this device's file name for a backup made at t.
func webdavName(device string, t time.Time, encrypted bool) string {
	ext := "json"
	if encrypted {
		ext = "enc"
	}
	return fmt.Sprintf("linker-%s-%s.linker-backup.%s", device, t.UTC().Format("20060102-150405"), ext)
}

// ownFile matches this device's backup files, and only those.
func ownFile(device string) *regexp.Regexp {
	return regexp.MustCompile(`^linker-` + regexp.QuoteMeta(device) + `-\d{8}-\d{6}\.linker-backup\.(json|enc)$`)
}

// UploadWebDAV answers POST /v1/backups/webdav/upload: upload the current
// configuration, then remove this device's oldest files past Keep.
func (s *Service) UploadWebDAV(ctx context.Context, req api.WebDAVUploadRequest) (api.WebDAVUpload, error) {
	if !s.autoBackupSupported() {
		return api.WebDAVUpload{}, errorf(api.CodeUnsupported, "", "backups are not synced here")
	}
	s.mu.Lock()
	w := s.st.WebDAV
	c, err := s.webdavClientLocked(w)
	if err != nil {
		s.mu.Unlock()
		return api.WebDAVUpload{}, err
	}
	d, err := backup.Export(s.prof, s.personalSelectionsLocked(), s.backupModulesLocked(), w.IncludeSecrets)
	var data []byte
	if err == nil {
		data, err = backup.Encode(d)
	}
	if err == nil && w.IncludeSecrets {
		pass, ok, perr := s.secretsStore().Get(secretPassphrase)
		switch {
		case perr != nil:
			err = perr
		case !ok:
			err = errors.New("the passphrase is missing; set it again")
		default:
			s.rememberSecretLocked(pass)
			data, err = backup.Encrypt(data, pass)
		}
	}
	now := s.now()
	s.mu.Unlock()
	if err != nil {
		return api.WebDAVUpload{}, s.uploadFailed(errorf(api.CodeInternal, "", "cannot make the backup: %v", err))
	}
	device := w.device()
	out := api.WebDAVUpload{DryRun: req.DryRun, File: webdavName(device, now, w.IncludeSecrets), Size: len(data), Encrypted: w.IncludeSecrets, Removed: []string{}}
	if req.DryRun {
		return out, nil
	}
	if err := c.Mkdir(ctx); err != nil {
		return api.WebDAVUpload{}, s.uploadFailed(webdavError(err))
	}
	if err := c.Put(ctx, out.File, data); err != nil {
		return api.WebDAVUpload{}, s.uploadFailed(webdavError(err))
	}
	// Retention: only this device's backups, newest first by name (the
	// time in it), past Keep go. Other devices' and other files stay.
	if files, err := c.List(ctx); err == nil {
		own := ownFile(device)
		var mine []string
		for _, f := range files {
			if own.MatchString(f.Name) {
				mine = append(mine, f.Name)
			}
		}
		slices.Sort(mine)
		slices.Reverse(mine)
		for i, name := range mine {
			if i < w.keep() || name == out.File {
				continue
			}
			if err := c.Delete(ctx, name); err == nil {
				out.Removed = append(out.Removed, name)
			}
		}
	}
	s.mu.Lock()
	st := &s.st.WebDAV
	st.LastUpload, st.LastFile, st.LastError, st.Failures, st.Notified = now, out.File, "", 0, false
	s.saveState()
	s.mu.Unlock()
	return out, nil
}

// uploadFailed records a failed upload, tells it once after a few in a
// row, and returns err.
func (s *Service) uploadFailed(err error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &s.st.WebDAV
	st.LastError = err.Error()
	st.Failures++
	if st.Failures >= autoBackupNotifyAfter && !st.Notified {
		st.Notified = true
		s.eventCode("backup", sum(api.EvUploadFailed, "%d WebDAV uploads in a row failed", "count", st.Failures))
	}
	s.saveState()
	return err
}

// webdavAfterBackup uploads after a scheduled backup when WebDAV is on:
// after a new backup, or to retry a failed upload.
func (s *Service) webdavAfterBackup(ctx context.Context, saved bool) (*api.WebDAVUpload, error) {
	s.mu.Lock()
	w := s.st.WebDAV
	s.mu.Unlock()
	if !w.Enabled || w.URL == "" || (!saved && w.LastError == "") {
		return nil, nil
	}
	up, err := s.UploadWebDAV(ctx, api.WebDAVUploadRequest{})
	if err != nil {
		return nil, err
	}
	return &up, nil
}

// backupFile matches any Linker backup in the folder: device and time.
var backupFile = regexp.MustCompile(`^linker-([a-z0-9-]+)-(\d{8}-\d{6})\.linker-backup\.(json|enc)$`)

// WebDAVFiles answers GET /v1/backups/webdav/files.
func (s *Service) WebDAVFiles(ctx context.Context) (api.WebDAVFiles, error) {
	s.mu.Lock()
	w := s.st.WebDAV
	c, err := s.webdavClientLocked(w)
	s.mu.Unlock()
	if err != nil {
		return api.WebDAVFiles{}, err
	}
	files, err := c.List(ctx)
	if err != nil {
		return api.WebDAVFiles{}, webdavError(err)
	}
	out := api.WebDAVFiles{Files: []api.WebDAVFile{}}
	for _, f := range files {
		m := backupFile.FindStringSubmatch(f.Name)
		if m == nil {
			continue
		}
		at, err := time.Parse("20060102-150405", m[2])
		if err != nil {
			continue
		}
		out.Files = append(out.Files, api.WebDAVFile{Name: f.Name, Device: m[1], CreatedAt: at.UTC(), Size: f.Size, Encrypted: m[3] == "enc", ThisDevice: m[1] == w.device()})
	}
	slices.SortStableFunc(out.Files, func(a, b api.WebDAVFile) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

// webdavBackupData downloads a backup from the folder and opens it with
// passphrase (or the saved one). A wrong passphrase and a damaged file
// are different errors (unauthorized, invalid).
func (s *Service) webdavBackupData(ctx context.Context, name, passphrase string) (string, error) {
	if !backupFile.MatchString(name) {
		return "", errorf(api.CodeBadRequest, "choose a file from GET /v1/backups/webdav/files", "not a Linker backup: %q", name)
	}
	s.mu.Lock()
	w := s.st.WebDAV
	c, err := s.webdavClientLocked(w)
	if err == nil && passphrase == "" && strings.HasSuffix(name, ".enc") && w.PassphraseSet {
		var ok bool
		passphrase, ok, err = s.secretsStore().Get(secretPassphrase)
		if err == nil && !ok {
			passphrase = ""
		}
	}
	if passphrase != "" {
		s.rememberSecretLocked(passphrase)
	}
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	b, err := c.Get(ctx, name)
	if err != nil {
		return "", webdavError(err)
	}
	if !backup.IsEncrypted(b) {
		if strings.HasSuffix(name, ".enc") {
			return "", errorf(api.CodeInvalid, "choose another backup", "the encrypted backup is damaged")
		}
		return string(b), nil
	}
	if passphrase == "" {
		return "", errorf(api.CodeUnauthorized, "give the passphrase it was encrypted with", "this backup is encrypted")
	}
	plain, err := backup.Decrypt(b, passphrase)
	switch {
	case errors.Is(err, backup.ErrPassphrase):
		return "", errorf(api.CodeUnauthorized, "give the passphrase it was encrypted with", "wrong passphrase")
	case err != nil:
		return "", errorf(api.CodeInvalid, "choose another backup", "the encrypted backup is damaged")
	}
	return string(plain), nil
}
