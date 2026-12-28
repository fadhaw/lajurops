package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
)

// signingAlgs is what Keycloak realms sign tokens with by default.
var signingAlgs = []string{oidc.RS256}

const (
	// keysEvery is the shortest time between two fetches of the signing keys.
	keysEvery   = 5 * time.Second
	keysTimeout = 10 * time.Second
)

// keySet is the realm's signing keys, fetched when a token names a key it
// doesn't have. go-oidc's own key set fetches them again for every token
// whose signature doesn't match, so anyone could make the server flood
// Keycloak with forged tokens; this one fetches at most every keysEvery.
type keySet struct {
	url string
	hc  *http.Client

	mu   sync.RWMutex
	keys []jose.JSONWebKey

	fetchMu sync.Mutex // one fetch at a time; guards the fields below
	fetched time.Time
	err     error // of the last fetch
}

// VerifySignature implements oidc.KeySet.
func (k *keySet) VerifySignature(_ context.Context, token string) ([]byte, error) {
	algs := make([]jose.SignatureAlgorithm, len(signingAlgs))
	for i, a := range signingAlgs {
		algs[i] = jose.SignatureAlgorithm(a)
	}
	jws, err := jose.ParseSigned(token, algs)
	if err != nil {
		return nil, fmt.Errorf("malformed jwt: %w", err)
	}
	if len(jws.Signatures) != 1 {
		return nil, errors.New("malformed jwt: expected one signature")
	}
	kid := jws.Signatures[0].Header.KeyID
	if payload, ok := k.verify(jws, kid); ok {
		return payload, nil
	}
	if err := k.refresh(); err != nil {
		return nil, fmt.Errorf("fetching keys %w", err)
	}
	if payload, ok := k.verify(jws, kid); ok {
		return payload, nil
	}
	return nil, errors.New("failed to verify id token signature")
}

func (k *keySet) verify(jws *jose.JSONWebSignature, kid string) ([]byte, bool) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	for i := range k.keys {
		if kid != "" && k.keys[i].KeyID != kid {
			continue
		}
		if payload, err := jws.Verify(&k.keys[i]); err == nil {
			return payload, true
		}
	}
	return nil, false
}

// refresh fetches the keys unless that was just done. It doesn't use the
// request's context: others wait for the same fetch.
func (k *keySet) refresh() error {
	k.fetchMu.Lock()
	defer k.fetchMu.Unlock()
	if time.Since(k.fetched) < keysEvery {
		return k.err
	}
	keys, err := k.fetch()
	k.fetched, k.err = time.Now(), err
	if err != nil {
		return err
	}
	k.mu.Lock()
	k.keys = keys
	k.mu.Unlock()
	return nil
}

func (k *keySet) fetch() ([]jose.JSONWebKey, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keysTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.url, nil)
	if err != nil {
		return nil, err
	}
	res, err := k.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get keys: %s returned %s", k.url, res.Status)
	}
	var set jose.JSONWebKeySet
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("get keys: %s did not return a key set: %w", k.url, err)
	}
	var keys []jose.JSONWebKey
	for _, key := range set.Keys {
		if key.Use == "" || key.Use == "sig" {
			keys = append(keys, key)
		}
	}
	return keys, nil
}
