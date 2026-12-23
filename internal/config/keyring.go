package config

import (
	"errors"
	"sync"

	"github.com/zalando/go-keyring"
)

const keyringService = "agentic-obs"

// ErrSecretNotFound is returned when a secret does not exist in the store.
var ErrSecretNotFound = errors.New("secret not found")

// SecretStore abstracts OS credential storage for OBS passwords and tokens.
type SecretStore interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
}

// KeyringUserForInstance returns the credential key for a named OBS instance.
func KeyringUserForInstance(instance string) string {
	return "obs:" + instance
}

// OSKeyringStore persists secrets in the native OS credential vault
// (Windows Credential Manager, macOS Keychain, Linux Secret Service).
type OSKeyringStore struct{}

// NewOSKeyring returns a SecretStore backed by the OS keyring.
func NewOSKeyring() SecretStore {
	return OSKeyringStore{}
}

func (OSKeyringStore) Get(key string) (string, error) {
	v, err := keyring.Get(keyringService, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrSecretNotFound
	}
	return v, err
}

func (OSKeyringStore) Set(key, value string) error {
	return keyring.Set(keyringService, key, value)
}

func (OSKeyringStore) Delete(key string) error {
	err := keyring.Delete(keyringService, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// MemorySecretStore is an in-memory SecretStore for deterministic unit testing.
type MemorySecretStore struct {
	mu      sync.RWMutex
	secrets map[string]string
}

// NewMemorySecretStore returns an empty in-memory SecretStore.
func NewMemorySecretStore() *MemorySecretStore {
	return &MemorySecretStore{secrets: make(map[string]string)}
}

func (m *MemorySecretStore) Get(key string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.secrets[key]
	if !ok {
		return "", ErrSecretNotFound
	}
	return v, nil
}

func (m *MemorySecretStore) Set(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secrets[key] = value
	return nil
}

func (m *MemorySecretStore) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.secrets, key)
	return nil
}
