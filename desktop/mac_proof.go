package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const macKeyFile = "mac-p256.der"

var (
	errMacOnce   = errors.New("session-only IP approval")
	errMacDenied = errors.New(msg("The phone declined this Mac.", "휴대전화에서 이 Mac의 연결을 거절했습니다."))
	errMacProof  = errors.New(msg("Could not verify this Mac.", "이 Mac을 확인할 수 없습니다."))
	errMacKey    = errors.New(msg("Check this Mac’s private device key.", "이 Mac의 기기 키를 확인하세요."))
)

// A complete private key is published once, without replacing a concurrent
// install. Never silently replace an unreadable key or follow a key symlink.
func installMacKey(path string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".mac-key-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(der)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Link(tmp.Name(), path); err != nil && !os.IsExist(err) {
		return err
	}
	return nil
}

func macIdentity(dir string) (*ecdsa.PrivateKey, string, error) {
	if !filepath.IsAbs(dir) || os.MkdirAll(dir, 0700) != nil {
		return nil, "", errMacKey
	}
	d, err := os.Lstat(dir)
	if err != nil || !d.IsDir() || (runtime.GOOS != "windows" && d.Mode().Perm()&0022 != 0) {
		return nil, "", errMacKey
	}
	path := filepath.Join(dir, macKeyFile)
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		if installMacKey(path) != nil {
			return nil, "", errMacKey
		}
		st, err = os.Lstat(path)
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > 512 {
		return nil, "", errMacKey
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", errMacKey
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !os.SameFile(st, current) || (runtime.GOOS != "windows" && current.Mode().Perm()&0077 != 0) {
		return nil, "", errMacKey
	}
	der, err := io.ReadAll(io.LimitReader(f, 513))
	if err != nil || len(der) > 512 {
		return nil, "", errMacKey
	}
	key, err := x509.ParseECPrivateKey(der)
	if err != nil || key.Curve != elliptic.P256() {
		return nil, "", errMacKey
	}
	code, err := macDeviceCode(key)
	if err != nil {
		return nil, "", errMacKey
	}
	return key, code, nil
}

// macDeviceCode is also used by the ephemeral key for a manual full-session
// client. That key is kept in memory and disappears when Connect exits.
func macDeviceCode(key *ecdsa.PrivateKey) (string, error) {
	if key == nil || key.Curve != elliptic.P256() {
		return "", errMacKey
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", errMacKey
	}
	sum := sha256.Sum256(pub)
	return fmt.Sprintf("%X-%X-%X", sum[:2], sum[2:4], sum[4:6]), nil
}

// The caller has pinned the signed phone identity and registered this IP.
// Check that the original local link is still present before each request.
func requestMacTrust(ctx context.Context, p phone, key *ecdsa.PrivateKey) (bool, error) {
	return exchangeMacProof(ctx, p, key, func() bool { return networks().contains(p) })
}

func exchangeMacProof(ctx context.Context, p phone, key *ecdsa.PrivateKey, onLink func() bool) (bool, error) {
	ip, host := net.ParseIP(p.link.address), net.ParseIP(p.host)
	if host.To4() == nil || host.String() != p.host ||
		!p.full || !hex32(p.session) || ip.To4() == nil || ip.String() != p.link.address ||
		p.port < 1024 || p.port > 65535 || p.port == discoveryPort || key == nil || key.Curve != elliptic.P256() {
		return false, errMacProof
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	client := http.Client{Transport: localTransport(ip), Timeout: 1500 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// Do not return a raw transport error: it can contain a local address or
	// fragments of an untrusted response.
	send := func(method, path, proof string) (string, error) {
		if ctx.Err() != nil || !onLink() {
			return "", errMacProof
		}
		req, err := http.NewRequestWithContext(ctx, method, p.origin()+path, nil)
		if err != nil {
			return "", errMacProof
		}
		if proof != "" {
			req.Header.Set("X-ZRelay-Login", proof)
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", errMacProof
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden {
			return "", errMacDenied
		}
		if resp.StatusCode != http.StatusOK || resp.ContentLength > 32 {
			return "", errMacProof
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 33))
		if err != nil || len(body) > 32 {
			return "", errMacProof
		}
		return string(body), nil
	}
	nonce, err := send(http.MethodGet, "mac-challenge", "")
	if err != nil {
		return false, err
	}
	if !hex32(nonce) {
		return false, errMacProof
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return false, errMacProof
	}
	digest := sha256.Sum256([]byte("zRelay-Mac-1 " + nonce + " " + p.session + " " + p.link.address))
	sig, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		return false, errMacProof
	}
	header := nonce + "." + base64.StdEncoding.EncodeToString(pub) + "." + base64.StdEncoding.EncodeToString(sig)
	status, err := send(http.MethodPost, "mac-login", header)
	if err != nil {
		return false, err
	}
	switch status {
	case "approved":
		return true, nil
	case "once":
		return false, errMacOnce
	case "pending":
		return false, nil
	default:
		return false, errMacProof
	}
}
