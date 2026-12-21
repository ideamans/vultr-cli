package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vultr/govultr/v3"
)

// newAPICommand returns `vultr api`, the escape hatch for what govultr does not
// model yet. Every other command is generated from govultr's types, so a field
// the API accepts but govultr lacks (Block Storage's `tier`, for one) cannot be
// sent through them: their bodies reject unknown fields. This sends the request
// as written, through the same client — same key, same -4, same retries.
func newAPICommand() *cobra.Command {
	return &cobra.Command{
		Use:   "api <METHOD> <path> [json-body]",
		Short: "call any Vultr API endpoint directly (for fields and endpoints govultr lacks)",
		Long: "Send one request to the Vultr API exactly as given and print the JSON response.\n\n" +
			"Use it only when the generated commands cannot express the call: a body field govultr\n" +
			"does not have (e.g. `tier` when creating Block Storage) or an endpoint it does not wrap\n" +
			"(e.g. GET /v2/blocks/tiers). The path is relative to https://api.vultr.com/ and must\n" +
			"start with /v2/. The body takes inline JSON, @file.json, or - for stdin, and is sent\n" +
			"verbatim — nothing checks its fields.\n\n" +
			"Examples:\n" +
			"  vultr api GET /v2/blocks/tiers\n" +
			"  vultr api POST /v2/blocks '{\"region\":\"nrt\",\"size_gb\":80,\"tier\":\"performance\"}'",
		Args:                  cobra.RangeArgs(2, 3),
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			var body string
			if len(args) == 3 {
				body = args[2]
			}
			client, err := newClient()
			if err != nil {
				return err
			}
			return callAPI(cmd.Context(), client, args[0], args[1], body, cmd.OutOrStdout())
		},
	}
}

func callAPI(ctx context.Context, client *govultr.Client, method, path, body string, out io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	method = strings.ToUpper(method)
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return fmt.Errorf("unsupported method %q: use GET, POST, PUT, PATCH or DELETE", method)
	}
	if !strings.HasPrefix(path, "/v2/") {
		return fmt.Errorf("path must start with /v2/, got %q", path)
	}

	var payload any
	if body != "" {
		data, err := resolveData(body)
		if err != nil {
			return err
		}
		if !json.Valid(data) {
			return errors.New("body is not valid JSON")
		}
		payload = json.RawMessage(data)
	}

	req, err := client.NewRequest(ctx, method, path, payload)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	resp, err := client.DoWithContext(ctx, req, nil)
	if err != nil {
		return err
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil // 204 and friends: nothing to print, exit 0 like the generated commands
	}
	raw = b
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		_, werr := out.Write(b)
		return werr
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
