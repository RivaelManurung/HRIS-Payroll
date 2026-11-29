// Package dbconn prepares database connection strings.
package dbconn

import (
	"net/url"
	"strings"
)

const businessTimeZone = "Asia/Jakarta"

// WithBusinessTimeZone makes every pooled connection run in Asia/Jakarta, so CURRENT_DATE and date casts agree with
// the application clock whatever the server default is. An explicit timezone in the DSN is left alone.
func WithBusinessTimeZone(dsn string) string {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return dsn
		}
		q := u.Query()
		if q.Get("timezone") == "" && q.Get("TimeZone") == "" {
			q.Set("timezone", businessTimeZone)
		}
		u.RawQuery = q.Encode()
		return u.String()
	}
	if strings.Contains(strings.ToLower(dsn), "timezone=") {
		return dsn
	}
	return strings.TrimSpace(dsn) + " timezone=" + businessTimeZone
}
