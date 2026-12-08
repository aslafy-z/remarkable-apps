package main

import (
	"context"

	"tailscale.com/client/local"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

// daemon is the part of tailscaled's LocalAPI the app uses. The methods
// come from tailscale.com/client/local, pinned in go.mod to the version of
// the tailscaled installed on the tablet.
type daemon interface {
	Status(ctx context.Context) (*ipnstate.Status, error)
	GetPrefs(ctx context.Context) (*ipn.Prefs, error)
	EditPrefs(ctx context.Context, mp *ipn.MaskedPrefs) (*ipn.Prefs, error)
	StartLoginInteractive(ctx context.Context) error
	Logout(ctx context.Context) error
	ProfileStatus(ctx context.Context) (ipn.LoginProfile, []ipn.LoginProfile, error)
	SwitchProfile(ctx context.Context, id ipn.ProfileID) error
	SuggestExitNode(ctx context.Context) (apitype.ExitNodeSuggestionResponse, error)
	// Watch delivers bus notifications until fn returns false (then it
	// returns nil), ctx ends or the bus fails.
	Watch(ctx context.Context, mask ipn.NotifyWatchOpt, fn func(ipn.Notify) bool) error
}

// localDaemon talks to tailscaled over its Unix socket.
type localDaemon struct {
	*local.Client
}

func newLocalDaemon(socket string) localDaemon {
	return localDaemon{&local.Client{Socket: socket, UseSocketOnly: true}}
}

func (d localDaemon) Watch(ctx context.Context, mask ipn.NotifyWatchOpt, fn func(ipn.Notify) bool) error {
	w, err := d.WatchIPNBus(ctx, mask)
	if err != nil {
		return err
	}
	defer w.Close()
	for {
		n, err := w.Next()
		if err != nil {
			return err
		}
		if !fn(n) {
			return nil
		}
	}
}
