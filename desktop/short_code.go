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
	"strings"
	"time"
)

var (
	errPhoneBudget         = errors.New(msg("The phone's data limit was reached. Increase the limit and retry.", "휴대폰의 공유 한도를 소진했습니다. 한도를 늘린 뒤 다시 시도하세요."))
	errApprovalUnavailable = errors.New(msg("Phone approval is unavailable. Restart sharing with All apps on.", "휴대폰의 승인을 시작할 수 없습니다. 모든 앱을 켜고 공유를 다시 여세요."))
	errMacUpdate           = errors.New(msg("Update zRelay on the phone to approve this Mac securely.", "이 Mac을 승인하려면 휴대폰의 zRelay를 업데이트하세요."))
	errShortCodeInvalid    = errors.New(msg("Code expired, already used or incorrect. Show a new code on the phone.", "코드가 만료됐거나 이미 사용했거나 일치하지 않습니다. 휴대폰에서 새 코드를 열어 주세요."))
	errShortCodeLimited    = errors.New(msg("Too many code requests. Try again in one minute.", "코드 요청이 너무 많습니다. 1분 뒤 다시 시도하세요."))
)

// errNoAnswer is an errMacProof without an HTTP answer. The phone may still
// allow this laptop.
var errNoAnswer = fmt.Errorf("%w", errMacProof)

func approvalFailure(status int) error {
	switch status {
	case http.StatusNotFound, http.StatusBadRequest:
		return errMacUpdate
	case http.StatusForbidden:
		return errMacDenied
	case http.StatusGone:
		return errShortCodeInvalid
	case http.StatusTooManyRequests:
		return errShortCodeLimited
	case http.StatusInsufficientStorage:
		return errPhoneBudget
	case http.StatusServiceUnavailable:
		return errApprovalUnavailable
	default:
		return errMacProof
	}
}

// Limit proof exchanges to the verified local endpoint. Do not include the
// value of a response, URL or credential in an error passed to the UI.
func approvalRequest(ctx context.Context, p phone, onLink func() bool, path, header string) (string, error) {
	ip, host := net.ParseIP(p.link.address), net.ParseIP(p.host)
	if !p.full || p.liveness || ip.To4() == nil || ip.String() != p.link.address || host.To4() == nil || host.String() != p.host ||
		p.port < 1024 || p.port > 65535 || p.port == discoveryPort || !validPhonePin(p.pin) || !hex32(p.session) || ctx.Err() != nil || !onLink() {
		return "", errMacProof
	}
	method := http.MethodPost
	if header == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, p.origin()+path, nil)
	if err != nil {
		return "", errMacProof
	}
	if header != "" {
		req.Header.Set("X-ZRelay-Login", header)
	}
	client := http.Client{Timeout: 1500 * time.Millisecond, Transport: localTransport(ip), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", errNoAnswer
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", approvalFailure(res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 513))
	if err != nil || ctx.Err() != nil {
		return "", errNoAnswer
	}
	if len(raw) > 512 || !onLink() {
		return "", errMacProof
	}
	return string(raw), nil
}

func grantSignature(pin, public, signature, statement string) bool {
	encoding := base64.StdEncoding.Strict()
	der, err := encoding.DecodeString(public)
	if err != nil || len(der) != 91 || encoding.EncodeToString(der) != public || fmt.Sprintf("%X", sha256.Sum256(der)) != pin {
		return false
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	key, ok := parsed.(*ecdsa.PublicKey)
	if err != nil || !ok || key.Curve != elliptic.P256() {
		return false
	}
	sig, err := encoding.DecodeString(signature)
	digest := sha256.Sum256([]byte(statement))
	return err == nil && encoding.EncodeToString(sig) == signature && ecdsa.VerifyASN1(key, digest[:], sig)
}

func requestMacApproval(ctx context.Context, p phone, key *ecdsa.PrivateKey) (bool, error) {
	return exchangeApproval(ctx, p, key, func() bool { return networks().contains(p) })
}

// A manual client’s process key can receive only a one-time grant. Its signed
// statement is distinct so the phone cannot treat it as a remembered Mac.
func requestConnectApproval(ctx context.Context, p phone, key *ecdsa.PrivateKey) (bool, error) {
	return exchangeDeviceApproval(ctx, p, key, func() bool { return networks().contains(p) }, true)
}

func exchangeApproval(ctx context.Context, p phone, key *ecdsa.PrivateKey, onLink func() bool) (bool, error) {
	return exchangeDeviceApproval(ctx, p, key, onLink, false)
}

func exchangeDeviceApproval(ctx context.Context, p phone, key *ecdsa.PrivateKey, onLink func() bool, temporary bool) (bool, error) {
	path, prefix := "mac-approve", "zRelay-Mac-2"
	if temporary {
		path, prefix = "connect-approve", "zRelay-Connect-2"
	}
	if key == nil || key.Curve != elliptic.P256() {
		return false, errMacKey
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	nonce, err := approvalRequest(ctx, p, onLink, "mac-challenge", "")
	if err != nil {
		return false, err
	}
	if !hex32(nonce) {
		return false, errMacProof
	}
	request, err := challengeNonce()
	if err != nil {
		return false, errMacProof
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return false, errMacKey
	}
	digest := sha256.Sum256([]byte(strings.Join([]string{prefix, nonce, p.session, p.link.address, request, p.pin}, " ")))
	signature, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		return false, errMacKey
	}
	header := strings.Join([]string{nonce, request, base64.StdEncoding.EncodeToString(pub), base64.StdEncoding.EncodeToString(signature)}, ".")
	raw, err := approvalRequest(ctx, p, onLink, path, header)
	if err != nil {
		return false, err
	}
	fields := strings.Split(raw, ".")
	if len(fields) != 3 {
		return false, errMacProof
	}
	// Both nonces and the desktop public key bind this decision to the
	// initiating app, even if this IP was granted browser access earlier.
	state := fields[0]
	statement := strings.Join([]string{"zRelay-Grant-2", state, nonce, request, p.session, p.link.address, fmt.Sprintf("%x", sha256.Sum256(pub))}, " ")
	if !grantSignature(p.pin, fields[1], fields[2], statement) {
		return false, errMacProof
	}
	switch state {
	case "approved":
		if temporary {
			return false, errMacProof
		}
		return true, nil
	case "once":
		return true, nil
	case "pending":
		return false, nil
	default:
		return false, errMacProof
	}
}

func verifyShortCode(ctx context.Context, p phone, code string) error {
	return exchangeShortCode(ctx, p, code, func() bool { return networks().contains(p) })
}

// A code selects a nearby phone. It cannot authorize traffic. Only request
// a receipt for a displayed code whose phone signature matched locally.
func exchangeShortCode(ctx context.Context, p phone, code string, onLink func() bool) error {
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return errShortCodeInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	nonce, err := challengeNonce()
	if err != nil {
		return errMacProof
	}
	raw, err := approvalRequest(ctx, p, onLink, "pair-code", nonce)
	if err != nil {
		return err
	}
	parts := strings.Split(raw, ".")
	if (len(parts) != 3 && len(parts) != 4) || parts[0] != "code" {
		return errMacProof
	}
	contextText := strings.Join([]string{nonce, p.session, p.link.address, code}, " ")
	for _, sig := range parts[2:] {
		if !grantSignature(p.pin, parts[1], sig, "zRelay-Code-1 "+contextText) {
			continue
		}
		receipt := fmt.Sprintf("%x", sha256.Sum256([]byte("zRelay-Use-1 "+contextText)))
		result, err := approvalRequest(ctx, p, onLink, "pair-finish", nonce+"."+receipt)
		if err != nil {
			return err
		}
		final := strings.Split(result, ".")
		if len(final) != 3 || final[0] != "used" || !grantSignature(p.pin, final[1], final[2], "zRelay-Used-1 "+contextText) {
			return errMacProof
		}
		return nil
	}
	return errShortCodeInvalid
}
