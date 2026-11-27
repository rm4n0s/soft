package app

import (
	"context"
)

// KeyStatus says whether a Claude API key is stored in the keyring, without reading it
// (docs/SPEC.md §7.6).
func (a *App) KeyStatus(ctx context.Context) (bool, error) {
	return a.keyring.Status(ctx)
}

// SetKey stores the Claude API key in the keyring, replacing the one before. The key is logged
// nowhere: the log says only that a key was stored.
func (a *App) SetKey(ctx context.Context, key string) error {
	if err := a.keyring.Set(ctx, key); err != nil {
		return err
	}
	a.log.Info("an API key was stored in the keyring")
	return nil
}

// RemoveKey removes the Claude API key from the keyring and says whether there was one.
func (a *App) RemoveKey(ctx context.Context) (bool, error) {
	removed, err := a.keyring.Remove(ctx)
	if err != nil {
		return false, err
	}
	if removed {
		a.log.Info("the API key was removed from the keyring")
	}
	return removed, nil
}
