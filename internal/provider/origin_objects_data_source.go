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
	_ datasource.DataSource              = &originObjectsDataSource{}
	_ datasource.DataSourceWithConfigure = &originObjectsDataSource{}
)

// NewOriginObjectsDataSource returns a new origin objects data source.
func NewOriginObjectsDataSource() datasource.DataSource {
	return &originObjectsDataSource{}
}

// originObjectsDataSource fetches origin objects by uuid through the
// POST /endpoints/origin_objects/filter endpoint.
type originObjectsDataSource struct {
	client *apiClient
}

// originObjectsDataSourceModel describes the data source data model.
type originObjectsDataSourceModel struct {
	ObjectUUIDs   []types.String      `tfsdk:"object_uuids"`
	OriginObjects []originObjectModel `tfsdk:"origin_objects"`
}

// Metadata returns the full data source type name.
func (d *originObjectsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_origin_objects"
}

// Schema defines the data source schema.
func (d *originObjectsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	clusterAttributes := func() map[string]schema.Attribute {
		return map[string]schema.Attribute{
			"ip": schema.StringAttribute{
				MarkdownDescription: "IPv4, IPv6 address or domain of the origin server.",
				Computed:            true,
			},
			"weight": schema.Int64Attribute{
				MarkdownDescription: "Weight of the server in the cluster.",
				Computed:            true,
			},
		}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Fetches one or more origin objects by uuid through the origin objects filter endpoint.",
		Attributes: map[string]schema.Attribute{
			"object_uuids": schema.ListAttribute{
				MarkdownDescription: "UUIDs of the origin objects to fetch.",
				Required:            true,
				ElementType:         types.StringType,
			},
			"origin_objects": schema.ListNestedAttribute{
				MarkdownDescription: "List of matching origin objects.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"uuid": schema.StringAttribute{
							MarkdownDescription: "UUID of the origin object.",
							Computed:            true,
						},
						"name": schema.StringAttribute{
							MarkdownDescription: "Name of the origin object.",
							Computed:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: "Description of the origin object.",
							Computed:            true,
						},
						"version": schema.Int64Attribute{
							MarkdownDescription: "Revision number assigned by the API. Null in filter results.",
							Computed:            true,
						},
						"referenced_count": schema.Int64Attribute{
							MarkdownDescription: "Number of times the origin object is referenced by other resources.",
							Computed:            true,
						},
						"algorithm": schema.StringAttribute{
							MarkdownDescription: "Load balancing algorithm.",
							Computed:            true,
						},
						"managed_by": schema.StringAttribute{
							MarkdownDescription: "Identifier of the external platform that manages this origin object, if set.",
							Computed:            true,
						},
						"external_ref": schema.StringAttribute{
							MarkdownDescription: "UUID of the corresponding object on the managing platform, if set.",
							Computed:            true,
						},
						"dns_resolver_mode": schema.StringAttribute{
							MarkdownDescription: "DNS resolver mode, one of `system`, `gateway` or `customized`.",
							Computed:            true,
						},
						"dns_resolver_servers": schema.ListAttribute{
							MarkdownDescription: "DNS server addresses in `udp://host:port` format, only for the `customized` mode.",
							Computed:            true,
							ElementType:         types.StringType,
						},
						"primary_cluster": schema.ListNestedAttribute{
							MarkdownDescription: "Primary cluster of origin servers.",
							Computed:            true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: clusterAttributes(),
							},
						},
						"backup_cluster": schema.ListNestedAttribute{
							MarkdownDescription: "Backup cluster of origin servers.",
							Computed:            true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: clusterAttributes(),
							},
						},
						"health_check": schema.SingleNestedAttribute{
							MarkdownDescription: "Health check configuration. Null when neither active nor passive checks are enabled.",
							Computed:            true,
							Attributes: map[string]schema.Attribute{
								"down_time": schema.Int64Attribute{
									MarkdownDescription: "Seconds an unhealthy server stays out of the pool.",
									Computed:            true,
								},
								"passive": schema.SingleNestedAttribute{
									MarkdownDescription: "Passive health check. Null when disabled.",
									Computed:            true,
									Attributes: map[string]schema.Attribute{
										"window": schema.Int64Attribute{
											MarkdownDescription: "Failure counting window in seconds.",
											Computed:            true,
										},
										"max_fails": schema.Int64Attribute{
											MarkdownDescription: "Failed requests within the window before a server is marked unhealthy.",
											Computed:            true,
										},
									},
								},
								"active": schema.SingleNestedAttribute{
									MarkdownDescription: "Active health check. Null when disabled.",
									Computed:            true,
									Attributes: map[string]schema.Attribute{
										"protocol": schema.StringAttribute{
											MarkdownDescription: "Probe protocol.",
											Computed:            true,
										},
										"port": schema.Int64Attribute{
											MarkdownDescription: "Port to probe.",
											Computed:            true,
										},
										"timeout": schema.Int64Attribute{
											MarkdownDescription: "Seconds a single probe may take.",
											Computed:            true,
										},
										"interval": schema.Int64Attribute{
											MarkdownDescription: "Seconds between probes.",
											Computed:            true,
										},
										"fall": schema.Int64Attribute{
											MarkdownDescription: "Successive failures before marking a server down.",
											Computed:            true,
										},
										"rise": schema.Int64Attribute{
											MarkdownDescription: "Successive successes before marking a server up.",
											Computed:            true,
										},
									},
								},
							},
						},
						"created_at": schema.StringAttribute{
							MarkdownDescription: "Creation timestamp of the origin object.",
							Computed:            true,
						},
						"updated_at": schema.StringAttribute{
							MarkdownDescription: "Last update timestamp of the origin object.",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

// Configure receives the API client built by the provider.
func (d *originObjectsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

// Read fetches the origin objects matching the configured uuids.
func (d *originObjectsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config originObjectsDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)

	if resp.Diagnostics.HasError() {
		return
	}

	uuids := make([]string, 0, len(config.ObjectUUIDs))

	for _, uuid := range config.ObjectUUIDs {
		uuids = append(uuids, uuid.ValueString())
	}

	entities, err := d.client.filterOriginObjects(ctx, uuids)

	if err != nil {
		resp.Diagnostics.AddError("Error filtering origin objects", err.Error())

		return
	}

	objects := make([]originObjectModel, 0, len(entities))

	for i := range entities {
		var object originObjectModel

		object.applyEntity(&entities[i])
		objects = append(objects, object)
	}

	config.OriginObjects = objects

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
