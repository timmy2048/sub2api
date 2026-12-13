package service

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

const settingKeyMuseIntegration = "muse_integration"

// MuseSettings is the admin-editable engine and R2 configuration.
// Secrets are never returned in plaintext.
type MuseSettings struct {
	BaseURL            string `json:"base_url"`
	APIKey             string `json:"api_key,omitempty"`
	APIKeyConfigured   bool   `json:"api_key_configured"`
	R2Endpoint         string `json:"r2_endpoint"`
	R2Bucket           string `json:"r2_bucket"`
	R2PublicBaseURL    string `json:"r2_public_base_url"`
	R2AccessKeyID      string `json:"r2_access_key_id"`
	R2SecretAccessKey  string `json:"r2_secret_access_key,omitempty"`
	R2SecretConfigured bool   `json:"r2_secret_configured"`
	R2RetentionHours   int    `json:"r2_retention_hours"`
	R2Region           string `json:"r2_region"`
	R2ForcePathStyle   bool   `json:"r2_force_path_style"`
}

// MuseRuntimeConfig is the decrypted configuration used by workers.
type MuseRuntimeConfig struct {
	BaseURL          string
	APIKey           string
	R2Endpoint       string
	R2Region         string
	R2Bucket         string
	R2PublicBaseURL  string
	R2AccessKeyID    string
	R2Secret         string
	R2RetentionHours int
	R2ForcePathStyle bool
}

// MuseObjectStore stores generated media and can delete it after retention.
type MuseObjectStore interface {
	Put(ctx context.Context, key, contentType string, data []byte) (publicURL string, err error)
	Delete(ctx context.Context, key string) error
	Test(ctx context.Context) error
}

// MuseObjectStoreFactory builds a store from the current runtime config.
type MuseObjectStoreFactory func(ctx context.Context, cfg MuseRuntimeConfig) (MuseObjectStore, error)

// MuseSettingsService reads admin settings with environment and config fallbacks.
type MuseSettingsService struct {
	repo      SettingRepository
	encryptor SecretEncryptor
	fallback  config.MuseConfig
	factory   MuseObjectStoreFactory

	mu     sync.Mutex
	cached *MuseRuntimeConfig
}

func NewMuseSettingsService(repo SettingRepository, encryptor SecretEncryptor, fallback config.MuseConfig, factory MuseObjectStoreFactory) *MuseSettingsService {
	return &MuseSettingsService{repo: repo, encryptor: encryptor, fallback: fallback, factory: factory}
}

func (s *MuseSettingsService) Get(ctx context.Context) (*MuseSettings, error) {
	stored, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	view := s.publicView(stored)
	return &view, nil
}

func (s *MuseSettingsService) Update(ctx context.Context, in MuseSettings) (*MuseSettings, error) {
	normalizeMuseSettings(&in)
	current, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.APIKey) == "" {
		in.APIKey = current.APIKey
	} else if err := s.encryptSecret(&in.APIKey); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.R2SecretAccessKey) == "" {
		in.R2SecretAccessKey = current.R2SecretAccessKey
	} else if err := s.encryptSecret(&in.R2SecretAccessKey); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	if s.repo == nil {
		return nil, errSettingRepoMissing
	}
	if err := s.repo.Set(ctx, settingKeyMuseIntegration, string(raw)); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cached = nil
	s.mu.Unlock()
	view := s.publicView(in)
	return &view, nil
}

var errSettingRepoMissing = errString("settings repository is not configured")

type errString string

func (e errString) Error() string { return string(e) }

func (s *MuseSettingsService) encryptSecret(value *string) error {
	if s == nil || s.encryptor == nil || value == nil || *value == "" || strings.HasPrefix(*value, "enc:") {
		return nil
	}
	encrypted, err := s.encryptor.Encrypt(*value)
	if err != nil {
		return err
	}
	*value = "enc:" + encrypted
	return nil
}

func (s *MuseSettingsService) decryptSecret(value string) string {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "enc:") {
		return value
	}
	if s == nil || s.encryptor == nil {
		return ""
	}
	plain, err := s.encryptor.Decrypt(strings.TrimPrefix(value, "enc:"))
	if err != nil {
		return ""
	}
	return plain
}

func (s *MuseSettingsService) Runtime(ctx context.Context) MuseRuntimeConfig {
	s.mu.Lock()
	if s.cached != nil {
		cfg := *s.cached
		s.mu.Unlock()
		return cfg
	}
	s.mu.Unlock()

	stored, _ := s.load(ctx)
	cfg := MuseRuntimeConfig{
		BaseURL:          museFirstNonEmpty(stored.BaseURL, os.Getenv("MUSE_ENGINE_BASE_URL"), os.Getenv("MUSE2API_BASE_URL"), s.fallback.BaseURL, "http://127.0.0.1:18610"),
		APIKey:           museFirstNonEmpty(s.decryptSecret(stored.APIKey), s.fallback.APIKey, os.Getenv("MUSE_ENGINE_API_KEY"), os.Getenv("MUSE2API_KEY")),
		R2Endpoint:       museFirstNonEmpty(stored.R2Endpoint, s.fallback.R2Endpoint, os.Getenv("MUSE_R2_ENDPOINT")),
		R2Region:         museFirstNonEmpty(stored.R2Region, s.fallback.R2Region, "auto"),
		R2Bucket:         museFirstNonEmpty(stored.R2Bucket, s.fallback.R2Bucket, os.Getenv("MUSE_R2_BUCKET")),
		R2PublicBaseURL:  strings.TrimRight(museFirstNonEmpty(stored.R2PublicBaseURL, s.fallback.R2PublicBaseURL, os.Getenv("MUSE_R2_PUBLIC_BASE_URL")), "/"),
		R2AccessKeyID:    museFirstNonEmpty(stored.R2AccessKeyID, s.fallback.R2AccessKeyID, os.Getenv("MUSE_R2_ACCESS_KEY_ID")),
		R2Secret:         museFirstNonEmpty(s.decryptSecret(stored.R2SecretAccessKey), s.fallback.R2SecretAccessKey, os.Getenv("MUSE_R2_SECRET_ACCESS_KEY")),
		R2RetentionHours: firstPositive(stored.R2RetentionHours, s.fallback.R2RetentionHours, 12),
		R2ForcePathStyle: stored.R2ForcePathStyle || s.fallback.R2ForcePathStyle,
	}
	s.mu.Lock()
	s.cached = &cfg
	s.mu.Unlock()
	return cfg
}

func (s *MuseSettingsService) Client(ctx context.Context) *MuseEngineClient {
	cfg := s.Runtime(ctx)
	return &MuseEngineClient{BaseURL: cfg.BaseURL, APIKey: cfg.APIKey}
}

func (s *MuseSettingsService) OpenStore(ctx context.Context) (MuseObjectStore, error) {
	if s == nil || s.factory == nil {
		return nil, errString("media storage is not configured")
	}
	return s.factory(ctx, s.Runtime(ctx))
}

func (s *MuseSettingsService) TestEngine(ctx context.Context, in MuseSettings) error {
	cfg := s.Runtime(ctx)
	if strings.TrimSpace(in.BaseURL) != "" {
		cfg.BaseURL = strings.TrimSpace(in.BaseURL)
	}
	if strings.TrimSpace(in.APIKey) != "" {
		cfg.APIKey = strings.TrimSpace(in.APIKey)
	}
	return (&MuseEngineClient{BaseURL: cfg.BaseURL, APIKey: cfg.APIKey}).Health(ctx)
}

func (s *MuseSettingsService) TestR2(ctx context.Context, in MuseSettings) error {
	cfg := s.Runtime(ctx)
	if strings.TrimSpace(in.R2Endpoint) != "" {
		cfg.R2Endpoint = strings.TrimSpace(in.R2Endpoint)
	}
	if strings.TrimSpace(in.R2Bucket) != "" {
		cfg.R2Bucket = strings.TrimSpace(in.R2Bucket)
	}
	if strings.TrimSpace(in.R2AccessKeyID) != "" {
		cfg.R2AccessKeyID = strings.TrimSpace(in.R2AccessKeyID)
	}
	if strings.TrimSpace(in.R2SecretAccessKey) != "" {
		cfg.R2Secret = strings.TrimSpace(in.R2SecretAccessKey)
	}
	if strings.TrimSpace(in.R2PublicBaseURL) != "" {
		cfg.R2PublicBaseURL = strings.TrimRight(strings.TrimSpace(in.R2PublicBaseURL), "/")
	}
	store, err := s.factory(ctx, cfg)
	if err != nil {
		return err
	}
	return store.Test(ctx)
}

func (s *MuseSettingsService) load(ctx context.Context) (MuseSettings, error) {
	if s == nil || s.repo == nil {
		return MuseSettings{R2RetentionHours: 12}, nil
	}
	raw, err := s.repo.GetValue(ctx, settingKeyMuseIntegration)
	if err != nil || strings.TrimSpace(raw) == "" {
		return MuseSettings{R2RetentionHours: 12}, nil
	}
	var stored MuseSettings
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return MuseSettings{R2RetentionHours: 12}, nil
	}
	normalizeMuseSettings(&stored)
	return stored, nil
}

func (s *MuseSettingsService) publicView(stored MuseSettings) MuseSettings {
	stored.APIKeyConfigured = strings.TrimSpace(stored.APIKey) != "" || strings.TrimSpace(s.fallback.APIKey) != "" || os.Getenv("MUSE_ENGINE_API_KEY") != "" || os.Getenv("MUSE2API_KEY") != ""
	stored.R2SecretConfigured = strings.TrimSpace(stored.R2SecretAccessKey) != "" || strings.TrimSpace(s.fallback.R2SecretAccessKey) != "" || os.Getenv("MUSE_R2_SECRET_ACCESS_KEY") != ""
	stored.APIKey = ""
	stored.R2SecretAccessKey = ""
	if stored.BaseURL == "" {
		stored.BaseURL = museFirstNonEmpty(os.Getenv("MUSE_ENGINE_BASE_URL"), os.Getenv("MUSE2API_BASE_URL"), s.fallback.BaseURL, "http://127.0.0.1:18610")
	}
	if stored.R2RetentionHours <= 0 {
		stored.R2RetentionHours = firstPositive(s.fallback.R2RetentionHours, 12)
	}
	return stored
}

func normalizeMuseSettings(in *MuseSettings) {
	if in == nil {
		return
	}
	in.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	in.R2Endpoint = strings.TrimRight(strings.TrimSpace(in.R2Endpoint), "/")
	in.R2PublicBaseURL = strings.TrimRight(strings.TrimSpace(in.R2PublicBaseURL), "/")
	in.R2Bucket = strings.TrimSpace(in.R2Bucket)
	in.R2AccessKeyID = strings.TrimSpace(in.R2AccessKeyID)
	in.R2Region = strings.TrimSpace(in.R2Region)
	if in.R2RetentionHours <= 0 {
		in.R2RetentionHours = 12
	}
	if in.R2RetentionHours > 24*30 {
		in.R2RetentionHours = 24 * 30
	}
}

func museFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func firstPositive(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}
