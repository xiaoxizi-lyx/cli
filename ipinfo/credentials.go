package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

// Where the CLI keeps the API tokens.
//
// A stored IPinfo token goes to the system keychain when one is available, and
// to the config file in plain text otherwise. The config file records when the
// keychain holds the token, so users who never stored a token there never have
// the keychain touched.

const (
	tokenEnvVar     = "IPINFO_TOKEN"
	ipinfoKeyEnvVar = "IPINFO_KEY"
	iplarkKeyEnvVar = "IPLARK_KEY"

	iplarkBaseURLEnvVar = "IPLARK_API_URL"
	liteBaseURLEnvVar   = "IPINFO_LITE_URL"

	keyringService = "ipinfo-cli"
	keyringUser    = "api_token"

	// Generous, since the OS may ask the user to unlock the keychain before
	// answering.
	keyringTimeout = 60 * time.Second
)

// tokenSource tells where a token came from.
type tokenSource string

const (
	tokenSourceNone      tokenSource = ""
	tokenSourceFlag      tokenSource = "--token flag"
	tokenSourceEnv       tokenSource = tokenEnvVar
	tokenSourceIPInfoKey tokenSource = ipinfoKeyEnvVar
	tokenSourceIPLarkKey tokenSource = iplarkKeyEnvVar
	tokenSourceConfig    tokenSource = "config file"
	tokenSourceKeyring   tokenSource = "system keychain"
)

var errKeyringTimeout = errors.New("timed out waiting for the system keychain")

// resolveToken returns the IPinfo Lite API token to use and where it came from.
//
// The order is: the flag token, IPINFO_KEY, IPINFO_TOKEN, a token stored in
// plain text in the config file, then the system keychain. An empty token with
// no error means there is no token anywhere.
func resolveToken(flagToken string) (string, tokenSource, error) {
	if flagToken != "" {
		return flagToken, tokenSourceFlag, nil
	}

	if tok := strings.TrimSpace(os.Getenv(ipinfoKeyEnvVar)); tok != "" {
		return tok, tokenSourceIPInfoKey, nil
	}

	if tok := strings.TrimSpace(os.Getenv(tokenEnvVar)); tok != "" {
		return tok, tokenSourceEnv, nil
	}

	if gConfig.Token != "" {
		return gConfig.Token, tokenSourceConfig, nil
	}

	if !gConfig.TokenInKeyring {
		return "", tokenSourceNone, nil
	}

	tok, err := keyringGet()
	if errors.Is(err, keyring.ErrNotFound) {
		return "", tokenSourceNone, nil
	}
	if err != nil {
		return "", tokenSourceNone, fmt.Errorf(
			"could not read the API token from the system keychain: %w; "+
				"set %s or %s",
			err, ipinfoKeyEnvVar, tokenEnvVar,
		)
	}

	return tok, tokenSourceKeyring, nil
}

// resolveIPLarkToken returns the iplark API token and its source.
//
// The order is: the flag token, IPLARK_KEY, then iplark_token in config.json.
func resolveIPLarkToken(flagToken string) (string, tokenSource) {
	if flagToken != "" {
		return flagToken, tokenSourceFlag
	}
	if tok := strings.TrimSpace(os.Getenv(iplarkKeyEnvVar)); tok != "" {
		return tok, tokenSourceIPLarkKey
	}
	if gConfig.IPLarkToken != "" {
		return gConfig.IPLarkToken, tokenSourceConfig
	}
	return "", tokenSourceNone
}

func resolveIPLarkBaseURL() string {
	if u := strings.TrimSpace(os.Getenv(iplarkBaseURLEnvVar)); u != "" {
		return strings.TrimRight(u, "/")
	}
	if u := strings.TrimSpace(gConfig.IPLarkBaseURL); u != "" {
		return strings.TrimRight(u, "/")
	}
	return defaultIPLarkBaseURL
}

func resolveLiteBaseURL() string {
	if u := strings.TrimSpace(os.Getenv(liteBaseURLEnvVar)); u != "" {
		return strings.TrimRight(u, "/")
	}
	if u := strings.TrimSpace(gConfig.IPInfoLiteBaseURL); u != "" {
		return strings.TrimRight(u, "/")
	}
	return defaultLiteBaseURL
}

// storeToken saves tok as the logged in IPinfo API token.
//
// It goes to the system keychain unless insecure is set. When the keychain
// can't be used, the token is stored in plain text in the config file
// instead, and keyringErr says why, so the caller can warn about it.
func storeToken(tok string, insecure bool) (stored tokenSource, keyringErr error, err error) {
	if !insecure {
		keyringErr = keyringSet(tok)
		if keyringErr == nil {
			gConfig.Token = ""
			gConfig.TokenInKeyring = true
			if err := SaveConfig(gConfig); err != nil {
				return tokenSourceNone, nil, err
			}
			return tokenSourceKeyring, nil, nil
		}
	}

	// Don't leave a previously stored keychain token behind.
	if gConfig.TokenInKeyring {
		_ = keyringDelete()
	}

	gConfig.Token = tok
	gConfig.TokenInKeyring = false
	if err := SaveConfig(gConfig); err != nil {
		return tokenSourceNone, keyringErr, err
	}

	return tokenSourceConfig, keyringErr, nil
}

// storedTokenSource tells where the logged in IPinfo token is stored, without
// reading it, or tokenSourceNone when there is no stored token.
func storedTokenSource() tokenSource {
	switch {
	case gConfig.Token != "":
		return tokenSourceConfig
	case gConfig.TokenInKeyring:
		return tokenSourceKeyring
	default:
		return tokenSourceNone
	}
}

// deleteToken removes the stored API tokens from the config file and the
// system keychain.
func deleteToken() error {
	if gConfig.TokenInKeyring {
		if err := keyringDelete(); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return fmt.Errorf("could not remove the API token from the system keychain: %w", err)
		}
	}

	gConfig.Token = ""
	gConfig.TokenInKeyring = false
	gConfig.IPLarkToken = ""

	return SaveConfig(gConfig)
}

// keyringGet, keyringSet and keyringDelete wrap the keychain with a timeout,
// so a keychain that never answers can't hang the CLI.

func keyringGet() (string, error) {
	type result struct {
		tok string
		err error
	}

	ch := make(chan result, 1)
	go func() {
		tok, err := keyring.Get(keyringService, keyringUser)
		ch <- result{tok, err}
	}()

	select {
	case res := <-ch:
		return res.tok, res.err
	case <-time.After(keyringTimeout):
		return "", errKeyringTimeout
	}
}

func keyringSet(tok string) error {
	return withKeyringTimeout(func() error {
		return keyring.Set(keyringService, keyringUser, tok)
	})
}

func keyringDelete() error {
	return withKeyringTimeout(func() error {
		return keyring.Delete(keyringService, keyringUser)
	})
}

func withKeyringTimeout(fn func() error) error {
	ch := make(chan error, 1)
	go func() {
		ch <- fn()
	}()

	select {
	case err := <-ch:
		return err
	case <-time.After(keyringTimeout):
		return errKeyringTimeout
	}
}
