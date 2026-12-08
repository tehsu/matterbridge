//go:build whatsappmulti
// +build whatsappmulti

package bwhatsapp

import (
	"context"
	"errors"
	"testing"

	"github.com/42wim/matterbridge/bridge"
	"github.com/sirupsen/logrus"
	"go.mau.fi/whatsmeow/store"
)

func TestRefreshWAVersion(t *testing.T) {
	compiled := store.GetWAVersion()
	origFetch := fetchLatestWAVersion

	t.Cleanup(func() {
		fetchLatestWAVersion = origFetch
		store.SetWAVersion(compiled)
	})

	newer := store.WAVersionContainer{compiled[0], compiled[1], compiled[2] + 1000}
	older := store.WAVersionContainer{compiled[0], compiled[1], compiled[2] - 1000}

	tests := []struct {
		name   string
		latest *store.WAVersionContainer
		err    error
		want   store.WAVersionContainer
	}{
		{"newer version is adopted", &newer, nil, newer},
		{"older version is ignored", &older, nil, compiled},
		{"lookup failure keeps compiled version", nil, errors.New("boom"), compiled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store.SetWAVersion(compiled)

			fetchLatestWAVersion = func(context.Context) (*store.WAVersionContainer, error) {
				return tt.latest, tt.err
			}

			b := &Bwhatsapp{Config: &bridge.Config{Bridge: &bridge.Bridge{Log: logrus.NewEntry(logrus.New())}}}
			b.refreshWAVersion()

			if got := store.GetWAVersion(); got != tt.want {
				t.Errorf("version = %s, want %s", got, tt.want)
			}
		})
	}
}
