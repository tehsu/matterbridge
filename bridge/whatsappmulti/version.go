//go:build whatsappmulti
// +build whatsappmulti

package bwhatsapp

import (
	"context"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
)

// versionFetchTimeout bounds the lookup of the current WhatsApp web version so a slow or
// unreachable web.whatsapp.com cannot hold up the connection.
const versionFetchTimeout = 10 * time.Second

// fetchLatestWAVersion is a variable so tests can replace the network lookup.
var fetchLatestWAVersion = func(ctx context.Context) (*store.WAVersionContainer, error) {
	return whatsmeow.GetLatestVersion(ctx, nil)
}

// refreshWAVersion raises the WhatsApp web version announced by the client to the one currently
// served by web.whatsapp.com.
//
// whatsmeow compiles in a fixed version number, and WhatsApp's servers reject versions that have
// become too old with a "Client outdated (405)" connect failure. Without this, every binary
// stops being able to connect some weeks after it was built.
//
// It never lowers the version, and a failed lookup only logs: the compiled-in version is used.
func (b *Bwhatsapp) refreshWAVersion() {
	ctx, cancel := context.WithTimeout(context.Background(), versionFetchTimeout)
	defer cancel()

	current := store.GetWAVersion()

	latest, err := fetchLatestWAVersion(ctx)
	if err != nil {
		b.Log.Warnf("Could not look up the latest WhatsApp web version, keeping %s: %s", current, err)
		return
	}

	if latest == nil || !current.LessThan(*latest) {
		return
	}

	b.Log.Infof("Updating WhatsApp web version from %s to %s", current, latest)
	store.SetWAVersion(*latest)
}
