// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &endpointsDataSource{}
	_ datasource.DataSourceWithConfigure = &endpointsDataSource{}
)

// NewEndpointsDataSource returns a new endpoints data source.
func NewEndpointsDataSource() datasource.DataSource {
	return &endpointsDataSource{}
}

// endpointsDataSource fetches endpoints by uuid through the
// POST /endpoints/entities/filter endpoint.
type endpointsDataSource struct {
	client *apiClient
}

// endpointsDataSourceModel describes the data source data model.
type endpointsDataSourceModel struct {
	EndpointUUIDs []string        `tfsdk:"endpoint_uuids"`
	Endpoints     []endpointModel `tfsdk:"endpoints"`
}

// Metadata returns the full data source type name.
func (d *endpointsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_endpoints"
}

// Schema defines the data source schema.
func (d *endpointsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	originAttributes := func() map[string]schema.Attribute {
		return map[string]schema.Attribute{
			"object_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the Origin Address Object the endpoint forwards to.",
				Computed:            true,
			},
			"protocol": schema.StringAttribute{
				MarkdownDescription: "Protocol used towards the origin; null when unset. Only set on HTTP endpoints.",
				Computed:            true,
			},
			"host": schema.StringAttribute{
				MarkdownDescription: "Host header sent to the origin; null when unset. Only set on HTTP endpoints.",
				Computed:            true,
			},
			"port": schema.Int64Attribute{
				MarkdownDescription: "Port used to reach the origin; null when unset.",
				Computed:            true,
			},
			"path": schema.StringAttribute{
				MarkdownDescription: "Path prefix prepended to the forwarded request path; null when unset. Only " +
					"set on HTTP endpoints.",
				Computed: true,
			},
		}
	}

	confAttributes := func() map[string]schema.Attribute {
		return map[string]schema.Attribute{
			"client_address": schema.SingleNestedAttribute{
				MarkdownDescription: "Address clients use to reach the endpoint.",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"address": schema.ListAttribute{
						MarkdownDescription: "Client facing address.",
						Computed:            true,
						ElementType:         types.StringType,
					},
					"address_verify_statuses": schema.ListAttribute{
						MarkdownDescription: "Per-address domain ownership verification status.",
						Computed:            true,
						ElementType:         types.StringType,
					},
					"address_domain_verification_uuids": schema.ListAttribute{
						MarkdownDescription: "Per-address domain verification record uuids.",
						Computed:            true,
						ElementType:         types.StringType,
					},
				},
			},
			"listen": schema.SingleNestedAttribute{
				MarkdownDescription: "Ports the edge listens on for HTTP endpoints; null when omitted.",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"http_ports": schema.ListAttribute{
						MarkdownDescription: "HTTP listen port numbers.",
						Computed:            true,
						ElementType:         types.StringType,
					},
					"https_ports": schema.ListAttribute{
						MarkdownDescription: "HTTPS listen port numbers.",
						Computed:            true,
						ElementType:         types.StringType,
					},
				},
			},
			"origin": schema.SingleNestedAttribute{
				MarkdownDescription: "Standard origin of an HTTP endpoint; null when the endpoint uses routes.",
				Computed:            true,
				Attributes:          originAttributes(),
			},
			"routes": schema.ListNestedAttribute{
				MarkdownDescription: "Path based routing rules of an HTTP endpoint; empty when the endpoint uses a " +
					"standard origin or is a TCP endpoint.",
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"path": schema.StringAttribute{
							MarkdownDescription: "Request path pattern this rule handles.",
							Computed:            true,
						},
						"ports": schema.ListAttribute{
							MarkdownDescription: "Ports this rule forwards on.",
							Computed:            true,
							ElementType:         types.StringType,
						},
						"origin": schema.SingleNestedAttribute{
							MarkdownDescription: "Origin this rule forwards to.",
							Computed:            true,
							Attributes:          originAttributes(),
						},
					},
				},
			},
			"proxy": schema.ListNestedAttribute{
				MarkdownDescription: "Proxy rules of a TCP endpoint; empty for HTTP endpoints.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"tcp_ports": schema.ListAttribute{
							MarkdownDescription: "Client facing TCP port numbers this rule proxies.",
							Computed:            true,
							ElementType:         types.StringType,
						},
						"origin": schema.SingleNestedAttribute{
							MarkdownDescription: "Origin this rule proxies to.",
							Computed:            true,
							Attributes:          originAttributes(),
						},
					},
				},
			},
		}
	}

	endpointAttributes := func() map[string]schema.Attribute {
		return map[string]schema.Attribute{
			"uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the endpoint.",
				Computed:            true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the endpoint.",
				Computed:            true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Description of the endpoint; null when unset.",
				Computed:            true,
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "Type of the endpoint, `http` or `tcp`.",
				Computed:            true,
			},
			"conf": schema.SingleNestedAttribute{
				MarkdownDescription: "Endpoint configuration.",
				Computed:            true,
				Attributes:          confAttributes(),
			},
			"version": schema.Int64Attribute{
				MarkdownDescription: "Revision number assigned by the API.",
				Computed:            true,
			},
			"referenced_count": schema.Int64Attribute{
				MarkdownDescription: "Number of times the endpoint is referenced by other resources.",
				Computed:            true,
			},
			"cert_status": schema.StringAttribute{
				MarkdownDescription: "Certificate status of an HTTP endpoint; null for TCP endpoints.",
				Computed:            true,
			},
			"managed_by": schema.StringAttribute{
				MarkdownDescription: "Identifier of the external platform that manages this endpoint, if set.",
				Computed:            true,
			},
			"external_ref": schema.StringAttribute{
				MarkdownDescription: "UUID of the corresponding object on the managing platform, if set.",
				Computed:            true,
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Creation timestamp of the endpoint.",
				Computed:            true,
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "Last update timestamp of the endpoint.",
				Computed:            true,
			},
		}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Fetches one or more endpoints by uuid through the endpoints filter endpoint.",
		Attributes: map[string]schema.Attribute{
			"endpoint_uuids": schema.ListAttribute{
				MarkdownDescription: "UUIDs of the endpoints to fetch.",
				Required:            true,
				ElementType:         types.StringType,
			},
			"endpoints": schema.ListNestedAttribute{
				MarkdownDescription: "List of matching endpoints.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: endpointAttributes(),
				},
			},
		},
	}
}

// Configure receives the API client built by the provider.
func (d *endpointsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*apiClient)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *apiClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	d.client = client
}

// Read fetches the endpoints matching the configured uuids.
func (d *endpointsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config endpointsDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)

	if resp.Diagnostics.HasError() {
		return
	}

	entities, _, err := d.client.filterEndpoints(ctx, config.EndpointUUIDs, 1, int64(len(config.EndpointUUIDs)))

	if err != nil {
		resp.Diagnostics.AddError("Error filtering endpoints", err.Error())

		return
	}

	endpoints := make([]endpointModel, 0, len(entities))

	for i := range entities {
		var endpoint endpointModel

		endpoint.applyEntity(ctx, &entities[i])
		endpoints = append(endpoints, endpoint)
	}

	config.Endpoints = endpoints

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
