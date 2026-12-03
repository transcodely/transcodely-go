package transcodely

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// Apps is the Stripe-style namespace for application scopes within an org.
type Apps struct {
	client transcodelyv1connect.AppServiceClient
}

func newApps(c transcodelyv1connect.AppServiceClient) *Apps {
	return &Apps{client: c}
}

// Create registers a new app.
func (a *Apps) Create(ctx context.Context, params *AppCreateParams) (*App, error) {
	if params == nil {
		params = &AppCreateParams{}
	}
	resp, err := a.client.Create(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetApp(), nil
}

// Get fetches an app by ID (`app_*`).
func (a *Apps) Get(ctx context.Context, id string) (*App, error) {
	resp, err := a.client.Get(ctx, connect.NewRequest(&v1.GetAppRequest{Id: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetApp(), nil
}

// GetEffectiveLimits returns what a new job or video on an app (`app_*`) may
// ask for right now: the limits of the app's plan, or the free tier's while
// its organization has no usable payment method or an unpaid invoice. When
// FreeTier is true, a hosted video longer than MaxOutputDurationSeconds is
// processed up to that length and carries Video.Truncation, while a
// [Jobs.Create] job that long is refused with output_duration_limit_exceeded.
// Resolved on every call, so it changes as soon as the account does. Nil
// (and no error) when the API could not read the limits.
func (a *Apps) GetEffectiveLimits(ctx context.Context, id string) (*AppEffectiveLimits, error) {
	resp, err := a.client.Get(ctx, connect.NewRequest(&v1.GetAppRequest{Id: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetEffectiveLimits(), nil
}

// Update mutates app metadata.
func (a *Apps) Update(ctx context.Context, params *AppUpdateParams) (*App, error) {
	if params == nil {
		params = &AppUpdateParams{}
	}
	resp, err := a.client.Update(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetApp(), nil
}

// List returns an iterator over apps the caller can see.
func (a *Apps) List(ctx context.Context, params *AppListParams) *Iter[*App] {
	if params == nil {
		params = &AppListParams{}
	}
	return newIter(ctx, func(ctx context.Context, cursor string) ([]*App, string, error) {
		req := proto.Clone(params).(*AppListParams)
		if req.Pagination == nil {
			req.Pagination = &PaginationRequest{}
		}
		// The first page keeps a caller-supplied starting cursor; every later
		// page carries the server's next_cursor verbatim.
		if cursor != "" {
			req.Pagination.Cursor = cursor
		}
		resp, err := a.client.List(ctx, connect.NewRequest(req))
		if err != nil {
			return nil, "", fromConnectError(err)
		}
		return resp.Msg.GetApps(), resp.Msg.GetPagination().GetNextCursor(), nil
	})
}

// Archive soft-deletes an app.
func (a *Apps) Archive(ctx context.Context, id string) error {
	_, err := a.client.Archive(ctx, connect.NewRequest(&v1.ArchiveAppRequest{Id: id}))
	if err != nil {
		return fromConnectError(err)
	}
	return nil
}

// EnableHosting turns on the managed hosting experience for an app.
func (a *Apps) EnableHosting(ctx context.Context, id string) (*App, error) {
	resp, err := a.client.EnableHosting(ctx, connect.NewRequest(&v1.EnableHostingRequest{Id: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetApp(), nil
}

// UpdateHostingConfig mutates the managed-hosting configuration of an app.
func (a *Apps) UpdateHostingConfig(ctx context.Context, params *AppUpdateHostingConfigParams) (*App, error) {
	if params == nil {
		params = &AppUpdateHostingConfigParams{}
	}
	resp, err := a.client.UpdateHostingConfig(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetApp(), nil
}

// UpdatePlayerConfig merges fields into the app's hosted-player configuration
// (currently caption rendering: colors, opacity, text-size multiplier).
// Unset fields keep their stored value; an empty color string clears back to
// the player default. Works before hosting is enabled.
func (a *Apps) UpdatePlayerConfig(ctx context.Context, params *AppUpdatePlayerConfigParams) (*App, error) {
	if params == nil {
		params = &AppUpdatePlayerConfigParams{}
	}
	resp, err := a.client.UpdatePlayerConfig(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetApp(), nil
}

// UpdateSpendLimit sets or clears an app's monthly transcoding spend cap from an
// explicit params struct. Set Params.MonthlySpendLimitEur (via proto.Float64) to
// a value greater than 0 to set the cap, or leave it nil to clear it and return
// the app to unlimited. SetSpendLimit and ClearSpendLimit are the ergonomic
// shorthands for the two cases.
func (a *Apps) UpdateSpendLimit(ctx context.Context, params *AppUpdateSpendLimitParams) (*App, error) {
	if params == nil {
		params = &AppUpdateSpendLimitParams{}
	}
	resp, err := a.client.UpdateSpendLimit(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetApp(), nil
}

// SetSpendLimit sets the app's monthly transcoding spend cap in EUR (must be
// greater than 0). Once recorded spend for the current billing period reaches
// the cap, new jobs are rejected with the "limit_exceeded" error code; in-flight
// jobs are never stopped. Use ClearSpendLimit to return the app to unlimited.
func (a *Apps) SetSpendLimit(ctx context.Context, id string, limitEUR float64) (*App, error) {
	return a.UpdateSpendLimit(ctx, &AppUpdateSpendLimitParams{
		AppId:                id,
		MonthlySpendLimitEur: proto.Float64(limitEUR),
	})
}

// ClearSpendLimit removes the app's monthly spend cap, returning it to unlimited
// (the default). It omits the optional limit field, which the server treats as
// "clear any existing cap".
func (a *Apps) ClearSpendLimit(ctx context.Context, id string) (*App, error) {
	// MonthlySpendLimitEur left nil (absent) = clear the cap.
	return a.UpdateSpendLimit(ctx, &AppUpdateSpendLimitParams{AppId: id})
}

// GetSpend returns the app's current-period transcoding spend against its limit:
// the billing-period bounds, the EUR spent so far, the cap (if set), and whether
// the 80% warning and 100% breach events have fired this period.
func (a *Apps) GetSpend(ctx context.Context, id string) (*AppSpend, error) {
	resp, err := a.client.GetSpend(ctx, connect.NewRequest(&v1.GetSpendRequest{AppId: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// GetPricing returns the prices an app pays: every chargeable item with its
// effective EUR rate, whether the account has a custom rate for it, and the
// public list price. Pass an empty id to price the API key's own app (or, for
// dashboard callers, the organization's first active app). Prices are fixed when
// work is quoted, so a price change applies to jobs created after it.
func (a *Apps) GetPricing(ctx context.Context, id string) (*AppPricing, error) {
	req := &v1.GetPricingRequest{}
	if id != "" {
		req.AppId = proto.String(id)
	}
	resp, err := a.client.GetPricing(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}
