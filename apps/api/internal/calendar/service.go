// Package calendar is the personal ICS feed and Google and Outlook calendar
// sync. OAuth tokens are stored as v1 ciphertext (the same cipher as client
// content). A pushed event carries the neutral title "RONAS session" and the
// time and nothing else. All sync is best-effort: a calendar failure never
// fails a booking, and no token, code, or event detail is logged.
package calendar

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/crypto"
	"gorm.io/gorm"
)

// Provider names.
const (
	Google  = "google"
	Outlook = "outlook"
)

var (
	// ErrUnknownProvider is a provider other than google or outlook.
	ErrUnknownProvider = errors.New("unknown provider")
	// ErrNotConfigured means the provider has no client id and secret.
	ErrNotConfigured = errors.New("not_configured")
	// ErrUnauthorized means the user does not exist.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrExchange means the vendor refused the code.
	ErrExchange = errors.New("exchange failed")
	// ErrStore is a database or cipher failure. It carries no cause.
	ErrStore = errors.New("calendar store")
)

// Provider is one calendar vendor's OAuth client and endpoints.
type Provider struct {
	ID           string
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
	// EventsURL is the collection a new event is posted to and a deleted one is
	// addressed under.
	EventsURL string
	Scope     string
}

// Configured is true when both the client id and the secret are set.
func (p Provider) Configured() bool { return p.ClientID != "" && p.ClientSecret != "" }

// DefaultProviders is Google and Outlook with their real endpoints. Empty
// credentials leave a provider unconfigured.
func DefaultProviders(googleID, googleSecret, microsoftID, microsoftSecret string) map[string]Provider {
	return map[string]Provider{
		Google: {
			ID: Google, ClientID: googleID, ClientSecret: googleSecret,
			AuthURL:   "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL:  "https://oauth2.googleapis.com/token",
			EventsURL: "https://www.googleapis.com/calendar/v3/calendars/primary/events",
			Scope:     "https://www.googleapis.com/auth/calendar.events",
		},
		Outlook: {
			ID: Outlook, ClientID: microsoftID, ClientSecret: microsoftSecret,
			AuthURL:   "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
			TokenURL:  "https://login.microsoftonline.com/common/oauth2/v2.0/token",
			EventsURL: "https://graph.microsoft.com/v1.0/me/events",
			Scope:     "offline_access Calendars.ReadWrite",
		},
	}
}

// Pusher keeps connected calendars in step with bookings. Every method is
// best-effort and returns nothing: a failure is swallowed.
type Pusher interface {
	// Sync pushes a confirmed booking into every connected calendar of both
	// participants. It skips connections that already have the event.
	Sync(ctx context.Context, bookingID uuid.UUID)
	// Remove deletes a booking's events from every synced calendar.
	Remove(ctx context.Context, bookingID uuid.UUID)
	// Resync is Remove then Sync, for a reschedule.
	Resync(ctx context.Context, bookingID uuid.UUID)
}

// None is a Pusher that does nothing.
type None struct{}

// Sync does nothing.
func (None) Sync(context.Context, uuid.UUID) {}

// Remove does nothing.
func (None) Remove(context.Context, uuid.UUID) {}

// Resync does nothing.
func (None) Resync(context.Context, uuid.UUID) {}

// Options wires the service.
type Options struct {
	DB     *gorm.DB
	Cipher *crypto.Cipher
	// Providers is keyed by provider id. See DefaultProviders.
	Providers map[string]Provider
	// BaseURL is the public web origin, for the OAuth redirect uri.
	BaseURL string
	// HTTP replaces the client for vendor calls. Nil means one with a timeout.
	HTTP *http.Client
	Log  *slog.Logger
	// Now is the clock. Nil means the wall clock.
	Now func() time.Time
}

// Service holds the calendar use cases.
type Service struct {
	db        *gorm.DB
	cipher    *crypto.Cipher
	providers map[string]Provider
	baseURL   string
	http      *http.Client
	log       *slog.Logger
	now       func() time.Time
}

// NewService binds the database, cipher, and providers.
func NewService(opts Options) (*Service, error) {
	if opts.DB == nil || opts.Cipher == nil {
		return nil, errors.New("calendar needs a database and a cipher")
	}
	s := &Service{db: opts.DB, cipher: opts.Cipher, providers: opts.Providers, http: opts.HTTP, log: opts.Log, now: opts.Now}
	if s.providers == nil {
		s.providers = map[string]Provider{}
	}
	if s.http == nil {
		s.http = &http.Client{Timeout: 10 * time.Second}
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.now == nil {
		s.now = func() time.Time { return time.Now().UTC() }
	}
	s.baseURL = strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if s.baseURL == "" {
		s.baseURL = "http://localhost:3000"
	}
	return s, nil
}

// BaseURL is the public origin the service redirects back to.
func (s *Service) BaseURL() string { return s.baseURL }

func (s *Service) store(code string, err error) error {
	_ = err // the cause can echo values; only the stable code is logged
	s.log.Error("calendar", slog.String("code", code))
	return ErrStore
}

// Known is true for google and outlook.
func Known(provider string) bool { return provider == Google || provider == Outlook }

// Available is the providers with a client id and secret, sorted.
func (s *Service) Available() []string {
	out := []string{}
	for id, p := range s.providers {
		if Known(id) && p.Configured() {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// Connected is the providers this user has connected, sorted. No tokens.
func (s *Service) Connected(ctx context.Context, userID uuid.UUID) ([]string, error) {
	var ids []string
	if err := s.db.WithContext(ctx).Model(&model.CalendarConnection{}).Where("user_id = ?", userID).
		Order("provider").Pluck("provider", &ids).Error; err != nil {
		return nil, s.store("connections_list", err)
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, nil
}

// Disconnect deletes this user's row for the provider. The synced event rows
// cascade. It succeeds when there was no row.
func (s *Service) Disconnect(ctx context.Context, userID uuid.UUID, provider string) error {
	if !Known(provider) {
		return ErrUnknownProvider
	}
	if err := s.db.WithContext(ctx).Where("user_id = ? AND provider = ?", userID, provider).
		Delete(&model.CalendarConnection{}).Error; err != nil {
		return s.store("disconnect", err)
	}
	return nil
}

// FeedHash is how a feed token is stored and looked up: SHA-256, hex.
func FeedHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// NewFeedToken makes a new private feed token for the user and returns it. Only
// its hash is kept, so this is the one time it can be shown; any earlier token
// stops working (audit J-09). The token is 32 random bytes as hex.
func (s *Service) NewFeedToken(ctx context.Context, userID uuid.UUID) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", s.store("feed_token_rand", err)
	}
	token := hex.EncodeToString(raw)
	res := s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).
		Updates(map[string]any{"calendar_token_hash": FeedHash(token), "calendar_token": nil, "updated_at": s.now()})
	if res.Error != nil {
		return "", s.store("feed_token_write", res.Error)
	}
	if res.RowsAffected == 0 {
		return "", ErrUnauthorized
	}
	return token, nil
}

// FeedActive reports whether the user has a working feed token.
func (s *Service) FeedActive(ctx context.Context, userID uuid.UUID) (bool, error) {
	var n int64
	if err := s.db.WithContext(ctx).Model(&model.User{}).
		Where("id = ? AND calendar_token_hash IS NOT NULL", userID).Count(&n).Error; err != nil {
		return false, s.store("feed_token_read", err)
	}
	return n > 0, nil
}

// RevokeFeedToken turns the feed off: the old address answers 404.
func (s *Service) RevokeFeedToken(ctx context.Context, userID uuid.UUID) error {
	if err := s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).
		Updates(map[string]any{"calendar_token_hash": nil, "calendar_token": nil, "updated_at": s.now()}).Error; err != nil {
		return s.store("feed_token_revoke", err)
	}
	return nil
}

// minTokenLen is the shortest feed token the route will look up.
const minTokenLen = 32

// Feed returns the confirmed or completed sessions of the token's owner, from
// seven days ago on, as a client or as a therapist. The bool is false for a
// token that is short or unknown.
func (s *Service) Feed(ctx context.Context, token string) (string, bool, error) {
	if len(token) < minTokenLen {
		return "", false, nil
	}
	var owner model.User
	err := s.db.WithContext(ctx).Select("id", "role").Where("calendar_token_hash = ?", FeedHash(token)).Take(&owner).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, s.store("feed_owner", err)
	}
	now := s.now()
	since := now.Add(-7 * 24 * time.Hour)

	column, table := "client_id", "client_profiles"
	if owner.Role == "therapist" {
		column, table = "therapist_id", "therapist_profiles"
	}
	var rows []struct {
		ID          uuid.UUID
		StartsAt    time.Time
		DurationMin int
	}
	err = s.db.WithContext(ctx).Table("bookings AS b").
		Select("b.id AS id, b.starts_at AS starts_at, b.duration_min AS duration_min").
		Joins("JOIN "+table+" p ON p.id = b."+column).
		Where("p.user_id = ? AND b.status IN ? AND b.starts_at >= ?", owner.ID, []string{"confirmed", "completed"}, since).
		Order("b.starts_at, b.id").Scan(&rows).Error
	if err != nil {
		return "", false, s.store("feed_rows", err)
	}
	items := make([]FeedItem, len(rows))
	for i, r := range rows {
		items[i] = FeedItem{ID: r.ID, StartsAt: r.StartsAt, DurationMin: r.DurationMin}
	}
	return BuildFeed(items, now), true, nil
}

func (s *Service) redirectURI(provider string) string {
	return s.baseURL + "/api/calendar-sync/" + provider + "/callback"
}

// AuthURL is the vendor consent URL. state must be checked in the callback.
// An unconfigured provider is ErrNotConfigured, and nothing redirects.
func (s *Service) AuthURL(provider, state string) (string, error) {
	if !Known(provider) {
		return "", ErrUnknownProvider
	}
	p, ok := s.providers[provider]
	if !ok || !p.Configured() {
		return "", ErrNotConfigured
	}
	q := url.Values{
		"client_id":     {p.ClientID},
		"redirect_uri":  {s.redirectURI(provider)},
		"response_type": {"code"},
		"scope":         {p.Scope},
		"state":         {state},
	}
	if provider == Google {
		q.Set("access_type", "offline")
		q.Set("prompt", "consent")
	}
	return p.AuthURL + "?" + q.Encode(), nil
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

func (s *Service) tokenRequest(ctx context.Context, p Provider, grant url.Values) (tokenResponse, bool) {
	if !p.Configured() {
		return tokenResponse{}, false
	}
	grant.Set("client_id", p.ClientID)
	grant.Set("client_secret", p.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(grant.Encode()))
	if err != nil {
		return tokenResponse{}, false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := s.http.Do(req)
	if err != nil {
		return tokenResponse{}, false
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return tokenResponse{}, false
	}
	var out tokenResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil || out.AccessToken == "" {
		return tokenResponse{}, false
	}
	if out.ExpiresIn <= 0 {
		out.ExpiresIn = 3600
	}
	return out, true
}

// Connect exchanges the OAuth code and stores the connection with both tokens
// encrypted. A second connect for the same provider replaces the access token
// and keeps the old refresh token when the vendor does not send a new one.
func (s *Service) Connect(ctx context.Context, userID uuid.UUID, provider, code string) error {
	if !Known(provider) {
		return ErrUnknownProvider
	}
	p, ok := s.providers[provider]
	if !ok || !p.Configured() {
		return ErrNotConfigured
	}
	tok, ok := s.tokenRequest(ctx, p, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {s.redirectURI(provider)},
	})
	if !ok {
		return ErrExchange
	}
	access, err := s.cipher.Encrypt(tok.AccessToken)
	if err != nil {
		return s.store("encrypt_access", err)
	}
	var refresh *string
	if tok.RefreshToken != "" {
		enc, err := s.cipher.Encrypt(tok.RefreshToken)
		if err != nil {
			return s.store("encrypt_refresh", err)
		}
		refresh = &enc
	}
	now := s.now()
	expires := now.Add(time.Duration(tok.ExpiresIn) * time.Second)
	// One row per (user, provider). COALESCE keeps the old refresh token.
	err = s.db.WithContext(ctx).Exec(`INSERT INTO calendar_connections
		(id, user_id, provider, access_token_encrypted, refresh_token_encrypted, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, provider) DO UPDATE SET
			access_token_encrypted = EXCLUDED.access_token_encrypted,
			refresh_token_encrypted = COALESCE(EXCLUDED.refresh_token_encrypted, calendar_connections.refresh_token_encrypted),
			expires_at = EXCLUDED.expires_at`,
		uuid.New(), userID, provider, access, refresh, expires, now).Error
	if err != nil {
		return s.store("connection_upsert", err)
	}
	return nil
}

// accessToken is a valid access token for a connection, refreshing and saving
// when it is within a minute of expiry. It returns "" when none can be had.
func (s *Service) accessToken(ctx context.Context, c model.CalendarConnection) string {
	if c.ExpiresAt.After(s.now().Add(time.Minute)) {
		plain, err := s.cipher.Decrypt(c.AccessTokenEncrypted)
		if err != nil {
			return ""
		}
		return plain
	}
	if c.RefreshTokenEncrypted == nil {
		return ""
	}
	refresh, err := s.cipher.Decrypt(*c.RefreshTokenEncrypted)
	if err != nil {
		return ""
	}
	p, ok := s.providers[c.Provider]
	if !ok {
		return ""
	}
	tok, ok := s.tokenRequest(ctx, p, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	if !ok {
		return ""
	}
	access, err := s.cipher.Encrypt(tok.AccessToken)
	if err != nil {
		return ""
	}
	updates := map[string]any{
		"access_token_encrypted": access,
		"expires_at":             s.now().Add(time.Duration(tok.ExpiresIn) * time.Second),
	}
	if tok.RefreshToken != "" {
		if enc, err := s.cipher.Encrypt(tok.RefreshToken); err == nil {
			updates["refresh_token_encrypted"] = enc
		}
	}
	if err := s.db.WithContext(ctx).Model(&model.CalendarConnection{}).Where("id = ?", c.ID).Updates(updates).Error; err != nil {
		_ = s.store("token_refresh_store", err)
	}
	return tok.AccessToken
}

func (s *Service) createEvent(ctx context.Context, c model.CalendarConnection, start, end time.Time) (string, bool) {
	token := s.accessToken(ctx, c)
	if token == "" {
		return "", false
	}
	p, ok := s.providers[c.Provider]
	if !ok {
		return "", false
	}
	var body map[string]any
	if c.Provider == Google {
		body = map[string]any{
			"summary": EventSummary,
			"start":   map[string]any{"dateTime": start.UTC().Format(time.RFC3339)},
			"end":     map[string]any{"dateTime": end.UTC().Format(time.RFC3339)},
		}
	} else {
		body = map[string]any{
			"subject": EventSummary,
			"start":   map[string]any{"dateTime": start.UTC().Format(time.RFC3339), "timeZone": "UTC"},
			"end":     map[string]any{"dateTime": end.UTC().Format(time.RFC3339), "timeZone": "UTC"},
		}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.EventsURL, strings.NewReader(string(raw)))
	if err != nil {
		return "", false
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := s.http.Do(req)
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		return "", false
	}
	var event struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&event); err != nil || event.ID == "" {
		return "", false
	}
	return event.ID, true
}

func (s *Service) deleteEvent(ctx context.Context, c model.CalendarConnection, externalID string) {
	token := s.accessToken(ctx, c)
	p, ok := s.providers[c.Provider]
	if token == "" || !ok {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, p.EventsURL+"/"+url.PathEscape(externalID), nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := s.http.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	_ = res.Body.Close()
}

// syncBudget bounds one push so a slow vendor cannot hold a booking request.
const syncBudget = 30 * time.Second

// Sync implements Pusher.
func (s *Service) Sync(ctx context.Context, bookingID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), syncBudget)
	defer cancel()

	var b model.Booking
	if err := s.db.WithContext(ctx).Where("id = ?", bookingID).Take(&b).Error; err != nil || b.Status != "confirmed" {
		return
	}
	var users []uuid.UUID
	if err := s.db.WithContext(ctx).Raw(`SELECT user_id FROM client_profiles WHERE id = ?
		UNION SELECT user_id FROM therapist_profiles WHERE id = ?`, b.ClientID, b.TherapistID).Scan(&users).Error; err != nil || len(users) == 0 {
		return
	}
	var conns []model.CalendarConnection
	if err := s.db.WithContext(ctx).Where("user_id IN ?", users).Find(&conns).Error; err != nil || len(conns) == 0 {
		return
	}
	var done []uuid.UUID
	if err := s.db.WithContext(ctx).Model(&model.SyncedCalendarEvent{}).Where("booking_id = ?", b.ID).
		Pluck("connection_id", &done).Error; err != nil {
		return
	}
	synced := map[uuid.UUID]bool{}
	for _, id := range done {
		synced[id] = true
	}
	end := b.StartsAt.Add(time.Duration(b.DurationMin) * time.Minute)
	for _, c := range conns {
		if synced[c.ID] {
			continue
		}
		external, ok := s.createEvent(ctx, c, b.StartsAt, end)
		if !ok {
			continue
		}
		if err := s.db.WithContext(ctx).Create(&model.SyncedCalendarEvent{
			ID: uuid.New(), BookingID: b.ID, ConnectionID: c.ID, ExternalEventID: external, CreatedAt: s.now(),
		}).Error; err != nil {
			_ = s.store("synced_event_store", err)
		}
	}
}

// Remove implements Pusher.
func (s *Service) Remove(ctx context.Context, bookingID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), syncBudget)
	defer cancel()

	var events []model.SyncedCalendarEvent
	if err := s.db.WithContext(ctx).Where("booking_id = ?", bookingID).Find(&events).Error; err != nil {
		return
	}
	for _, e := range events {
		var c model.CalendarConnection
		if err := s.db.WithContext(ctx).Where("id = ?", e.ConnectionID).Take(&c).Error; err == nil {
			s.deleteEvent(ctx, c, e.ExternalEventID)
		}
		// An orphaned external event is acceptable; the row is removed regardless.
		_ = s.db.WithContext(ctx).Where("id = ?", e.ID).Delete(&model.SyncedCalendarEvent{}).Error
	}
}

// Resync implements Pusher.
func (s *Service) Resync(ctx context.Context, bookingID uuid.UUID) {
	s.Remove(ctx, bookingID)
	s.Sync(ctx, bookingID)
}

var _ Pusher = (*Service)(nil)
