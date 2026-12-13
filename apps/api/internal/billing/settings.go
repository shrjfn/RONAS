package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/crypto"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrSettingsInvalid is a rejected settings body. It names no key and no value.
var ErrSettingsInvalid = errors.New("invalid")

// ErrSettingsStore is a database failure. It carries no cause.
var ErrSettingsStore = errors.New("settings store")

type settingKind int

const (
	kindBool settingKind = iota
	kindText
	kindSecret
)

type settingSpec struct {
	kind settingKind
	max  int
}

// specs is the closed list of keys the admin can change (roadmap section 8.1).
var specs = map[string]settingSpec{
	KeyStripeEnabled:       {kindBool, 0},
	KeyPayPalEnabled:       {kindBool, 0},
	KeyManualEnabled:       {kindBool, 0},
	KeyDefaultGateway:      {kindText, 16},
	KeyStripeSecretKey:     {kindSecret, 512},
	KeyStripeWebhookSecret: {kindSecret, 512},
	KeyPayPalClientID:      {kindText, 256},
	KeyPayPalClientSecret:  {kindSecret, 512},
	KeyPayPalWebhookID:     {kindSecret, 128},
	KeyPayPalEnv:           {kindText, 16},
	KeyManualEmail:         {kindText, 160},
	KeyManualDetails:       {kindText, 1000},
}

var plainEmail = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// SecretKeys lists the keys whose values are never returned.
func SecretKeys() []string {
	var out []string
	for key, spec := range specs {
		if spec.kind == kindSecret {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}

// OwedTotal is what the platform holds for therapists, per currency, from
// PayPal charges. Sending it is later work.
type OwedTotal struct {
	Currency string `json:"currency"`
	Cents    int64  `json:"cents"`
}

// SettingsView is GET /admin/settings. Secrets never appear: only whether one
// is set, and where it comes from.
type SettingsView struct {
	Settings     map[string]any    `json:"settings"`
	SecretSet    map[string]bool   `json:"secretSet"`
	SecretSource map[string]string `json:"secretSource"`
	Owed         []OwedTotal       `json:"owed"`
	// TestMode lists enabled gateways whose credentials are test or sandbox
	// ones: they take no real money, which is wrong on the live site.
	TestMode []string `json:"testMode"`
}

// AdminSettings reads and writes system_settings for the admin screen.
type AdminSettings struct {
	db     *gorm.DB
	store  *Store
	cipher *crypto.Cipher
	now    func() time.Time
}

// NewAdminSettings binds the database, the store that resolves effective
// values, and the cipher that protects secrets.
func NewAdminSettings(db *gorm.DB, store *Store, cipher *crypto.Cipher, now func() time.Time) *AdminSettings {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &AdminSettings{db: db, store: store, cipher: cipher, now: now}
}

// Get returns the effective non-secret settings and which secrets are set.
func (a *AdminSettings) Get(ctx context.Context) (SettingsView, error) {
	view := SettingsView{
		Settings: map[string]any{}, SecretSet: map[string]bool{}, SecretSource: map[string]string{}, Owed: []OwedTotal{},
		TestMode: []string{},
	}
	for key, spec := range specs {
		switch spec.kind {
		case kindBool:
			on, err := a.enabled(ctx, key)
			if err != nil {
				return SettingsView{}, ErrSettingsStore
			}
			view.Settings[key] = on
		case kindText:
			v, err := a.store.Text(ctx, key)
			if err != nil {
				return SettingsView{}, ErrSettingsStore
			}
			switch {
			case key == KeyDefaultGateway && v == "":
				v = GatewayStripe
			case key == KeyPayPalEnv && v == "":
				v = "sandbox"
			}
			view.Settings[key] = v
		case kindSecret:
			value, source, err := a.store.Secret(ctx, key)
			if err != nil {
				return SettingsView{}, ErrSettingsStore
			}
			view.SecretSet[key] = value != ""
			view.SecretSource[key] = string(source)
		}
	}
	if view.Settings[KeyStripeEnabled] == true {
		key, _, err := a.store.Secret(ctx, KeyStripeSecretKey)
		if err != nil {
			return SettingsView{}, ErrSettingsStore
		}
		if strings.HasPrefix(key, "sk_test_") || strings.HasPrefix(key, "rk_test_") {
			view.TestMode = append(view.TestMode, GatewayStripe)
		}
	}
	if view.Settings[KeyPayPalEnabled] == true && view.Settings[KeyPayPalEnv] != "live" {
		view.TestMode = append(view.TestMode, GatewayPayPal)
	}
	if err := a.db.WithContext(ctx).Raw(
		`SELECT currency, COALESCE(SUM(therapist_payout_cents), 0)::bigint AS cents
		 FROM bookings
		 WHERE payout_state = 'owed' AND status IN ('confirmed', 'completed')
		 GROUP BY currency ORDER BY currency`).Scan(&view.Owed).Error; err != nil {
		return SettingsView{}, ErrSettingsStore
	}
	if view.Owed == nil {
		view.Owed = []OwedTotal{}
	}
	return view, nil
}

func (a *AdminSettings) enabled(ctx context.Context, key string) (bool, error) {
	v, found, err := a.store.Bool(ctx, key)
	if err != nil {
		return false, err
	}
	if found {
		return v, nil
	}
	id := strings.TrimSuffix(strings.TrimPrefix(key, "gateways."), ".enabled")
	return enabledDefaults[id], nil
}

type change struct {
	key    string
	remove bool
	json   []byte
	secret string
}

// Put applies a partial settings object. A key that is absent is unchanged. A
// secret set to "" clears the override so the environment applies again. A
// plain string set to "" does the same. Unknown keys and wrong types are
// invalid. The audit row records key names, never values.
func (a *AdminSettings) Put(ctx context.Context, actor uuid.UUID, body []byte) error {
	var patch map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&patch); err != nil || patch == nil {
		return ErrSettingsInvalid
	}
	changes := make([]change, 0, len(patch))
	for key, raw := range patch {
		spec, ok := specs[key]
		if !ok {
			return ErrSettingsInvalid
		}
		c, err := a.parse(key, spec, raw)
		if err != nil {
			return err
		}
		changes = append(changes, c)
	}
	if len(changes) == 0 {
		return nil
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].key < changes[j].key })

	touchesDefault := false
	for _, c := range changes {
		switch c.key {
		case KeyDefaultGateway, KeyStripeEnabled, KeyPayPalEnabled, KeyManualEnabled:
			touchesDefault = true
		}
	}
	now := a.now()
	err := a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, c := range changes {
			if err := a.apply(tx, c, actor, now); err != nil {
				return err
			}
		}
		if touchesDefault {
			ok, err := a.defaultIsEnabled(tx)
			if err != nil {
				return err
			}
			if !ok {
				return ErrSettingsInvalid
			}
		}
		names := make([]string, len(changes))
		for i, c := range changes {
			names[i] = c.key
		}
		detail, _ := json.Marshal(names)
		text := string(detail)
		return tx.Create(&model.AuditLog{
			ID: uuid.New(), ActorUserID: actor, Action: "settings.update", Detail: &text, CreatedAt: now,
		}).Error
	})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrSettingsInvalid):
		return ErrSettingsInvalid
	default:
		return ErrSettingsStore
	}
}

func (a *AdminSettings) parse(key string, spec settingSpec, raw json.RawMessage) (change, error) {
	switch spec.kind {
	case kindBool:
		var v bool
		if err := json.Unmarshal(raw, &v); err != nil {
			return change{}, ErrSettingsInvalid
		}
		out, _ := json.Marshal(v)
		return change{key: key, json: out}, nil
	default:
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return change{}, ErrSettingsInvalid
		}
		v = strings.TrimSpace(v)
		if utf8.RuneCountInString(v) > spec.max {
			return change{}, ErrSettingsInvalid
		}
		if v == "" {
			return change{key: key, remove: true}, nil
		}
		switch key {
		case KeyDefaultGateway:
			if v != GatewayStripe && v != GatewayPayPal && v != GatewayManual {
				return change{}, ErrSettingsInvalid
			}
		case KeyPayPalEnv:
			if v != "sandbox" && v != "live" {
				return change{}, ErrSettingsInvalid
			}
		case KeyManualEmail:
			if !plainEmail.MatchString(v) {
				return change{}, ErrSettingsInvalid
			}
		}
		if spec.kind == kindSecret {
			return change{key: key, secret: v}, nil
		}
		out, _ := json.Marshal(v)
		return change{key: key, json: out}, nil
	}
}

func (a *AdminSettings) apply(tx *gorm.DB, c change, actor uuid.UUID, now time.Time) error {
	if c.remove {
		return tx.Where("key = ?", c.key).Delete(&model.SystemSetting{}).Error
	}
	row := model.SystemSetting{Key: c.key, UpdatedAt: now, UpdatedBy: &actor}
	if c.secret != "" {
		sealed, err := a.cipher.Encrypt(c.secret)
		if err != nil {
			return err
		}
		row.ValueEncrypted = &sealed
	} else {
		row.ValueJSON = datatypes.JSON(c.json)
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value_json", "value_encrypted", "updated_at", "updated_by"}),
	}).Create(&row).Error
}

// defaultIsEnabled reads back, inside the transaction, whether the default
// gateway is switched on after the change.
func (a *AdminSettings) defaultIsEnabled(tx *gorm.DB) (bool, error) {
	read := DBSettings{DB: tx}
	ctx := context.Background()
	def, found, err := read.String(ctx, KeyDefaultGateway)
	if err != nil {
		return false, err
	}
	if !found || def == "" {
		def = GatewayStripe
	}
	on, found, err := read.Bool(ctx, "gateways."+def+".enabled")
	if err != nil {
		return false, err
	}
	if !found {
		return enabledDefaults[def], nil
	}
	return on, nil
}
