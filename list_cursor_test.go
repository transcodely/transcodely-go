package transcodely

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// listServer answers any List RPC in-process as raw Connect JSON: one item
// and a next cursor on the first call, one item and no cursor after that. It
// reads the method's response type from the proto registry to name the items
// field and pick the pagination style, and records the cursor each request
// carried.
type listServer struct {
	mu      sync.Mutex
	cursors []string
}

func (s *listServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	desc, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(parts[0]))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	method := desc.(protoreflect.ServiceDescriptor).Methods().ByName(protoreflect.Name(parts[1]))
	out := method.Output()

	var body map[string]any
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	cursor := ""
	if p, ok := body["pagination"].(map[string]any); ok {
		cursor, _ = p["cursor"].(string)
	} else {
		cursor, _ = body["page_token"].(string)
	}
	s.mu.Lock()
	s.cursors = append(s.cursors, cursor)
	first := len(s.cursors) == 1
	s.mu.Unlock()

	resp := map[string]any{}
	fields := out.Fields()
	for i := 0; i < fields.Len(); i++ {
		if f := fields.Get(i); f.IsList() && f.Message() != nil {
			resp[string(f.Name())] = []any{map[string]any{}}
			break
		}
	}
	if first {
		if fields.ByName("pagination") != nil {
			resp["pagination"] = map[string]any{"next_cursor": "server_cursor"}
		} else {
			resp["next_page_token"] = "server_cursor"
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// Every paginated List honours a caller-supplied starting cursor on the
// first request, then sends the server's cursor verbatim and stops on an
// empty one (transcodely-go #92).
func TestEveryList_HonoursStartingCursorThenServerCursor(t *testing.T) {
	const start = "saved_cursor"
	pg := func() *PaginationRequest { return &PaginationRequest{Cursor: start} }
	tok := func() *string { s := start; return &s }
	rows := map[string]func(c *Client, ctx context.Context) int{
		"APIKeys.List": func(c *Client, ctx context.Context) int {
			return drain(c.APIKeys.List(ctx, &APIKeyListParams{Pagination: pg()}))
		},
		"Apps.List": func(c *Client, ctx context.Context) int {
			return drain(c.Apps.List(ctx, &AppListParams{Pagination: pg()}))
		},
		"Billing.ListInvoices": func(c *Client, ctx context.Context) int {
			return drain(c.Billing.ListInvoices(ctx, &InvoiceListParams{Pagination: pg()}))
		},
		"Events.List": func(c *Client, ctx context.Context) int {
			return drain(c.Events.List(ctx, &EventListParams{Pagination: pg()}))
		},
		"Imports.List": func(c *Client, ctx context.Context) int {
			return drain(c.Imports.List(ctx, &ImportListParams{Pagination: pg()}))
		},
		"Imports.ListItems": func(c *Client, ctx context.Context) int {
			return drain(c.Imports.ListItems(ctx, &ImportItemListParams{Pagination: pg()}))
		},
		"IngestRules.List": func(c *Client, ctx context.Context) int {
			return drain(c.IngestRules.List(ctx, &IngestRuleListParams{Pagination: pg()}))
		},
		"IngestRules.ListEvents": func(c *Client, ctx context.Context) int {
			return drain(c.IngestRules.ListEvents(ctx, &IngestEventListParams{Pagination: pg()}))
		},
		"Jobs.List": func(c *Client, ctx context.Context) int {
			return drain(c.Jobs.List(ctx, &JobListParams{Pagination: pg()}))
		},
		"Memberships.List": func(c *Client, ctx context.Context) int {
			return drain(c.Memberships.List(ctx, &MembershipListParams{Pagination: pg()}))
		},
		"Organizations.List": func(c *Client, ctx context.Context) int {
			return drain(c.Organizations.List(ctx, &OrgListParams{Pagination: pg()}))
		},
		"Origins.List": func(c *Client, ctx context.Context) int {
			return drain(c.Origins.List(ctx, &OriginListParams{Pagination: pg()}))
		},
		"Presets.List": func(c *Client, ctx context.Context) int {
			return drain(c.Presets.List(ctx, &PresetListParams{Pagination: pg()}))
		},
		"Users.List": func(c *Client, ctx context.Context) int {
			return drain(c.Users.List(ctx, &UserListParams{Pagination: pg()}))
		},
		"WebhookEndpoints.List": func(c *Client, ctx context.Context) int {
			return drain(c.WebhookEndpoints.List(ctx, &WebhookEndpointListParams{Pagination: pg()}))
		},
		"WebhookEndpoints.ListDeliveries": func(c *Client, ctx context.Context) int {
			return drain(c.WebhookEndpoints.ListDeliveries(ctx, &WebhookDeliveryListParams{Pagination: pg()}))
		},
		"Videos.List": func(c *Client, ctx context.Context) int {
			return drain(c.Videos.List(ctx, &VideoListParams{PageToken: tok()}))
		},
		"Videos.ListViewerProgress": func(c *Client, ctx context.Context) int {
			return drain(c.Videos.ListViewerProgress(ctx, &VideoListViewerProgressParams{PageToken: tok()}))
		},
	}
	for name, list := range rows {
		t.Run(name, func(t *testing.T) {
			srv := &listServer{}
			client, err := New("ak_test", WithBaseURL("https://api.test"), WithMaxRetries(0),
				WithHTTPClient(&http.Client{Transport: handlerTransport{h: srv}}))
			if err != nil {
				t.Fatal(err)
			}
			if n := list(client, context.Background()); n != 2 {
				t.Errorf("items = %d, want 2 (one per page)", n)
			}
			if want := []string{start, "server_cursor"}; !equalStrings(srv.cursors, want) {
				t.Errorf("request cursors = %q, want %q", srv.cursors, want)
			}
		})
	}
}

// drain walks an iterator and returns how many items it produced, or -1 on
// error.
func drain[T any](it *Iter[T]) int {
	n := 0
	for it.Next() {
		n++
	}
	if it.Err() != nil {
		return -1
	}
	return n
}

type fakeVideoListClient struct {
	transcodelyv1connect.VideoServiceClient
	pageSizes []int32
}

func (f *fakeVideoListClient) List(_ context.Context, req *connect.Request[v1.ListVideosRequest]) (*connect.Response[v1.ListVideosResponse], error) {
	f.pageSizes = append(f.pageSizes, req.Msg.GetPageSize())
	return connect.NewResponse(&v1.ListVideosResponse{Videos: []*v1.Video{{Id: "vid_1"}}}), nil
}

// ListVideosRequest.page_size is validated 1 to 100, so an unset page size
// must not go out as 0.
func TestVideos_List_DefaultsAnUnsetPageSize(t *testing.T) {
	for _, tc := range []struct {
		params *VideoListParams
		want   int32
	}{{nil, 20}, {&VideoListParams{}, 20}, {&VideoListParams{PageSize: 50}, 50}} {
		f := &fakeVideoListClient{}
		it := newVideos(f, f, &config{}).List(context.Background(), tc.params)
		for it.Next() {
		}
		if err := it.Err(); err != nil {
			t.Fatal(err)
		}
		if len(f.pageSizes) != 1 || f.pageSizes[0] != tc.want {
			t.Errorf("params %v: page sizes = %v, want [%d]", tc.params, f.pageSizes, tc.want)
		}
	}
}
