package test

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Fixed to the endpoints published by the OpenAI issuer's OIDC discovery document.
const (
	chatGPTIssuer    = "https://auth.openai.com"
	chatGPTOAuthBase = chatGPTIssuer + "/api/accounts"
	chatGPTResource  = "https://api.openai.com/v1"
	chatGPTPlanScope = "chatgpt.tokens.use.direct"
)

type chatGPTTokenSet struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	Scope        string    `json:"scope"`
	Expires      time.Time `json:"expires"`
}

type chatGPTTokenResponse struct {
	chatGPTTokenSet
	IDToken string `json:"id_token"`
	Type    string `json:"token_type"`
	Seconds int64  `json:"expires_in"`
}

func chatGPTExchange(ctx context.Context, client *http.Client, form url.Values) (chatGPTTokenResponse, error) {
	var tok chatGPTTokenResponse
	resp, err := chatGPTOAuthPost(ctx, client, "/oauth/token", form)
	if err != nil {
		return tok, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var failure struct{ Error string }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&failure)
		if failure.Error == "invalid_grant" {
			return tok, errChatGPTGrant
		}
		return tok, errors.New("ChatGPT could not exchange the authorization. Try signing in again")
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&tok)
	if err != nil || tok.AccessToken == "" || !strings.EqualFold(tok.Type, "Bearer") || tok.Seconds <= 0 || tok.Seconds > 86400 {
		return tok, errors.New("ChatGPT returned an incomplete credential. Sign in again")
	}
	tok.Expires = time.Now().Add(time.Duration(tok.Seconds) * time.Second)
	return tok, nil
}

var errChatGPTGrant = errors.New("The ChatGPT authorization expired or was revoked. Sign in again")

func chatGPTOAuthPost(ctx context.Context, client *http.Client, path string, form url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, chatGPTOAuthBase+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("Could not reach ChatGPT. Check the connection and try again")
	}
	return resp, nil
}

type chatGPTClaims struct {
	Subject         string          `json:"sub"`
	Email           string          `json:"email"`
	Issuer          string          `json:"iss"`
	Audience        json.RawMessage `json:"aud"`
	AuthorizedParty string          `json:"azp"`
	Expires         int64           `json:"exp"`
	NotBefore       int64           `json:"nbf"`
	Nonce           string          `json:"nonce"`
}

func verifyChatGPTIdentity(ctx context.Context, client *http.Client, token, audience, nonce string) (chatGPTClaims, error) {
	var claims chatGPTClaims
	fail := errors.New("ChatGPT account verification did not complete. Sign in again")
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(token) > 64<<10 {
		return claims, fail
	}
	decodePart := func(part string, v any) bool {
		b, err := base64.RawURLEncoding.DecodeString(part)
		return err == nil && json.Unmarshal(b, v) == nil
	}
	var header struct{ Alg, Kid string }
	if !decodePart(parts[0], &header) || header.Alg != "RS256" || header.Kid == "" {
		return claims, fail
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return claims, fail
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, chatGPTIssuer+"/.well-known/jwks.json", nil)
	if err != nil {
		return claims, fail
	}
	resp, err := client.Do(req)
	if err != nil {
		return claims, fail
	}
	defer resp.Body.Close()
	var keys struct {
		Keys []struct{ Kty, Kid, Use, Alg, N, E string }
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&keys) != nil {
		return claims, fail
	}
	hash := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	valid := false
	for _, k := range keys.Keys {
		if k.Kid != header.Kid || k.Kty != "RSA" || (k.Alg != "" && k.Alg != "RS256") || (k.Use != "" && k.Use != "sig") {
			continue
		}
		mod, err1 := base64.RawURLEncoding.DecodeString(k.N)
		exp, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(exp) == 0 || len(exp) > 4 || len(mod) < 256 || len(mod) > 1024 {
			continue
		}
		e := new(big.Int).SetBytes(exp).Int64()
		if e < 3 || e > 1<<31-1 || e%2 == 0 {
			continue
		}
		pub := rsa.PublicKey{N: new(big.Int).SetBytes(mod), E: int(e)}
		if rsa.VerifyPKCS1v15(&pub, crypto.SHA256, hash[:], signature) == nil {
			valid = true
			break
		}
	}
	if !valid || !decodePart(parts[1], &claims) {
		return chatGPTClaims{}, fail
	}
	now := time.Now().Unix()
	if claims.Subject == "" || claims.Issuer != chatGPTIssuer || claims.Expires <= now || claims.NotBefore > now+30 || claims.Nonce != nonce {
		return chatGPTClaims{}, fail
	}
	var audiences []string
	if json.Unmarshal(claims.Audience, &audiences) != nil {
		var one string
		if json.Unmarshal(claims.Audience, &one) != nil {
			return chatGPTClaims{}, fail
		}
		audiences = []string{one}
	}
	if !slices.Contains(audiences, audience) || (len(audiences) > 1 || claims.AuthorizedParty != "") && claims.AuthorizedParty != audience {
		return chatGPTClaims{}, fail
	}
	return claims, nil
}
