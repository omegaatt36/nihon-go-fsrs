package webapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInvalidInitData = errors.New("invalid init data")
	ErrExpiredInitData = errors.New("expired init data")
	ErrMissingHash     = errors.New("missing hash in init data")
)

// TelegramInitData is the parsed, HMAC-verified Telegram WebApp init data.
type TelegramInitData struct {
	UserID       int64
	Username     string
	FirstName    string
	LastName     string
	LanguageCode string
	AuthDate     time.Time
	Hash         string
}

// ValidateTelegramInitData follows Telegram's five-step "Checking authorization": build data_check_string,
// then verify its HMAC-SHA256 (https://core.telegram.org/widgets/login). maxAge bounds staleness. Pass 0 to skip it.
func ValidateTelegramInitData(initData, botToken string, maxAge time.Duration) (*TelegramInitData, error) {
	if initData == "" || botToken == "" {
		return nil, ErrInvalidInitData
	}

	values, err := url.ParseQuery(initData)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to parse query string", ErrInvalidInitData)
	}

	hash := values.Get("hash")
	if hash == "" {
		return nil, ErrMissingHash
	}
	values.Del("hash")

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", key, values.Get(key)))
	}
	dataCheckString := strings.Join(parts, "\n")

	secretHMAC := hmac.New(sha256.New, []byte("WebAppData"))
	secretHMAC.Write([]byte(botToken))
	secretKey := secretHMAC.Sum(nil)

	expectedHMAC := hmac.New(sha256.New, secretKey)
	expectedHMAC.Write([]byte(dataCheckString))
	expectedHash := hex.EncodeToString(expectedHMAC.Sum(nil))

	if !hmac.Equal([]byte(hash), []byte(expectedHash)) {
		return nil, ErrInvalidInitData
	}

	authDateUnix, err := strconv.ParseInt(values.Get("auth_date"), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid auth_date", ErrInvalidInitData)
	}
	authDate := time.Unix(authDateUnix, 0)
	if maxAge > 0 && time.Since(authDate) > maxAge {
		return nil, ErrExpiredInitData
	}

	result := &TelegramInitData{
		AuthDate: authDate,
		Hash:     hash,
	}

	if userJSON := values.Get("user"); userJSON != "" {
		if err := parseUserJSON(userJSON, result); err != nil {
			return nil, fmt.Errorf("%w: failed to parse user data", ErrInvalidInitData)
		}
	}

	return result, nil
}

type telegramUser struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	LanguageCode string `json:"language_code"`
}

func parseUserJSON(userJSON string, data *TelegramInitData) error {
	var user telegramUser
	if err := json.Unmarshal([]byte(userJSON), &user); err != nil {
		return err
	}
	data.UserID = user.ID
	data.Username = user.Username
	data.FirstName = user.FirstName
	data.LastName = user.LastName
	data.LanguageCode = user.LanguageCode
	return nil
}
