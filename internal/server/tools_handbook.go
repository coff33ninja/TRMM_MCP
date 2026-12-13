package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/coff33ninja/trmm-mcp/docs/handbook"
)

type handbookInput struct {
	Section  string `json:"section,omitempty" jsonschema:"handbook section: index (default), tool-map or upstream-api"`
	MaxChars int    `json:"max_chars,omitempty" jsonschema:"maximum characters to return (default 12000, maximum 20000)"`
}

const handbookIndexURI = "trmm://handbook/index"
const handbookToolMapURI = "trmm://handbook/tool-map"
const handbookUpstreamAPIURI = "trmm://handbook/upstream-api"

func (s *Server) registerHandbookTools(srv *mcp.Server) {
	addReadTool(srv, "trmm_handbook",
		"Read the offline Tactical RMM handbook embedded in this binary. Use section=index for the overview, section=tool-map for the exact tools and permission boundaries, or section=upstream-api for official API guidance and documented future capabilities. This is generic product guidance, not live instance data.",
		s.toolHandbook)

	registerHandbookResource(srv, handbookIndexURI, "Tactical RMM handbook index", "Overview, source references and core operating principles.", "index")
	registerHandbookResource(srv, handbookToolMapURI, "Tactical RMM tool map", "Current trmm-mcp Tactical tools, API operations, read/write boundaries and known capability gaps.", "tool-map")
	registerHandbookResource(srv, handbookUpstreamAPIURI, "Tactical RMM upstream API guide", "Curated official API documentation, authentication model, Swagger caveats and documented but not yet exposed API capabilities.", "upstream-api")
}

func registerHandbookResource(srv *mcp.Server, uri, name, description, section string) {
	srv.AddResource(&mcp.Resource{
		URI:         uri,
		Name:        name,
		Title:       name,
		Description: description,
		MIMEType:    "text/markdown",
	}, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		text, err := handbook.Read(section)
		if err != nil {
			return nil, err
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      uri,
				MIMEType: "text/markdown",
				Text:     text,
			}},
		}, nil
	})
}

func (s *Server) toolHandbook(_ context.Context, _ *mcp.CallToolRequest, in handbookInput) (*mcp.CallToolResult, any, error) {
	section := strings.TrimSpace(in.Section)
	if section == "" {
		section = "index"
	}
	text, err := handbook.Read(section)
	if err != nil {
		return nil, nil, err
	}

	limit := in.MaxChars
	if limit <= 0 {
		limit = 12000
	}
	if limit > 20000 {
		limit = 20000
	}
	if limit > s.cfg.Tactical.MaxOutputBytes {
		limit = s.cfg.Tactical.MaxOutputBytes
	}
	if limit < 1 {
		return nil, nil, fmt.Errorf("configured output limit must be positive")
	}
	if len(text) > limit {
		text = truncate(text, limit) + "\n\n[Handbook section truncated. Request a smaller section or a larger max_chars value within the server limit.]"
	}
	return s.respond(text)
}
