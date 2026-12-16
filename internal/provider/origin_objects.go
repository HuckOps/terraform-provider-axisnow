// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &originObjectResource{}
	_ resource.ResourceWithConfigure   = &originObjectResource{}
	_ resource.ResourceWithImportState = &originObjectResource{}
)

// NewOriginObjectResource returns a new origin object resource.
func NewOriginObjectResource() resource.Resource {
	return &originObjectResource{}
}

// originObjectResource manages an origin object, a named load balancing
// cluster of origin servers. The API applies full replacement semantics on
// update: optional fields omitted from the request are reset to defaults.
type originObjectResource struct {
	client *apiClient
}

// originServerModel describes a single server of a cluster.
type originServerModel struct {
	IP     string `tfsdk:"ip"`
	Weight int64  `tfsdk:"weight"`
}

// originPassiveCheckModel describes the passive health check.
type originPassiveCheckModel struct {
	Window   types.Int64 `tfsdk:"window"`
	MaxFails types.Int64 `tfsdk:"max_fails"`
}

// originActiveCheckModel describes the active health check.
type originActiveCheckModel struct {
	Protocol string      `tfsdk:"protocol"`
	Port     types.Int64 `tfsdk:"port"`
	Timeout  types.Int64 `tfsdk:"timeout"`
	Interval types.Int64 `tfsdk:"interval"`
	Fall     types.Int64 `tfsdk:"fall"`
	Rise     types.Int64 `tfsdk:"rise"`
}

// originHealthCheckModel describes the health check configuration.
type originHealthCheckModel struct {
	DownTime types.Int64              `tfsdk:"down_time"`
	Passive  *originPassiveCheckModel `tfsdk:"passive"`
	Active   *originActiveCheckModel  `tfsdk:"active"`
}

// originObjectModel describes the origin object data model, shared by the
// resource and the origin objects data source.
type originObjectModel struct {
	UUID               types.String            `tfsdk:"uuid"`
	Name               string                  `tfsdk:"name"`
	Description        types.String            `tfsdk:"description"`
	Version            types.Int64             `tfsdk:"version"`
	ReferencedCount    types.Int64             `tfsdk:"referenced_count"`
	Algorithm          string                  `tfsdk:"algorithm"`
	ManagedBy          types.String            `tfsdk:"managed_by"`
	ExternalRef        types.String            `tfsdk:"external_ref"`
	DNSResolverMode    types.String            `tfsdk:"dns_resolver_mode"`
	DNSResolverServers []string                `tfsdk:"dns_resolver_servers"`
	PrimaryCluster     []originServerModel     `tfsdk:"primary_cluster"`
	BackupCluster      []originServerModel     `tfsdk:"backup_cluster"`
	HealthCheck        *originHealthCheckModel `tfsdk:"health_check"`
	CreatedAt          types.String            `tfsdk:"created_at"`
	UpdatedAt          types.String            `tfsdk:"updated_at"`
}

// Metadata returns the full resource type name.
func (r *originObjectResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_origin_object"
}

// Schema defines the resource schema.
func (r *originObjectResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	clusterAttributes := func() map[string]schema.Attribute {
		return map[string]schema.Attribute{
			"ip": schema.StringAttribute{
				MarkdownDescription: "IPv4, IPv6 address or domain of the origin server.",
				Required:            true,
			},
			"weight": schema.Int64Attribute{
				MarkdownDescription: "Weight of the server in the cluster, between 1 and 100. The API rejects requests without an explicit weight despite documenting a default of 1.",
				Required:            true,
			},
		}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Defines an origin object: a load balancing cluster of origin servers " +
			"with optional DNS resolution, health checks and ownership metadata. Updates apply the full " +
			"configuration, and optional sections that are removed from the configuration are reset to " +
			"their defaults on the API side.",
		Attributes: map[string]schema.Attribute{
			"uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the origin object.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the origin object, up to 50 characters.",
				Required:            true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Description of the origin object, up to 255 characters.",
				Optional:            true,
			},
			"version": schema.Int64Attribute{
				MarkdownDescription: "Revision number assigned by the API. Absent from filter results.",
				Computed:            true,
			},
			"referenced_count": schema.Int64Attribute{
				MarkdownDescription: "Number of times the origin object is referenced by other resources.",
				Computed:            true,
			},
			"algorithm": schema.StringAttribute{
				MarkdownDescription: "Load balancing algorithm, one of `ip_hash`, `weight_round_robin`, `weight_least_connections` or `ewma`.",
				Required:            true,
			},
			"managed_by": schema.StringAttribute{
				MarkdownDescription: "Identifier of the external platform that manages this origin object. Setting an empty string clears the value; removing the attribute keeps the current value.",
				Optional:            true,
			},
			"external_ref": schema.StringAttribute{
				MarkdownDescription: "UUID of the corresponding object on the managing platform, lowercase. Setting an empty string clears the value; removing the attribute keeps the current value.",
				Optional:            true,
			},
			"dns_resolver_mode": schema.StringAttribute{
				MarkdownDescription: "DNS resolver mode, one of `system` (default), `gateway` or `customized`. Removing the attribute resets the resolver to `system`.",
				Optional:            true,
			},
			"dns_resolver_servers": schema.ListAttribute{
				MarkdownDescription: "DNS server addresses in `udp://host:port` format. Required when `dns_resolver_mode` is `customized`.",
				Optional:            true,
				ElementType:         types.StringType,
			},
			"primary_cluster": schema.ListNestedAttribute{
				MarkdownDescription: "Primary cluster of origin servers, at least one server.",
				Required:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: clusterAttributes(),
				},
			},
			"backup_cluster": schema.ListNestedAttribute{
				MarkdownDescription: "Backup cluster of origin servers. Removing the attribute clears the backup cluster.",
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: clusterAttributes(),
				},
			},
			"health_check": schema.SingleNestedAttribute{
				MarkdownDescription: "Health check configuration. Removing the attribute disables both active and passive checks.",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"down_time": schema.Int64Attribute{
						MarkdownDescription: "Seconds an unhealthy server stays out of the pool, between 1 and 3600.",
						Optional:            true,
					},
					"passive": schema.SingleNestedAttribute{
						MarkdownDescription: "Passive health check. Presenting the block enables it.",
						Optional:            true,
						Attributes: map[string]schema.Attribute{
							"window": schema.Int64Attribute{
								MarkdownDescription: "Failure counting window in seconds, between 1 and 3600, default 120.",
								Optional:            true,
							},
							"max_fails": schema.Int64Attribute{
								MarkdownDescription: "Failed requests within the window before a server is marked unhealthy, between 1 and 1000, default 10.",
								Optional:            true,
							},
						},
					},
					"active": schema.SingleNestedAttribute{
						MarkdownDescription: "Active health check. Presenting the block enables it.",
						Optional:            true,
						Attributes: map[string]schema.Attribute{
							"protocol": schema.StringAttribute{
								MarkdownDescription: "Probe protocol. Only `tcp` is supported.",
								Required:            true,
							},
							"port": schema.Int64Attribute{
								MarkdownDescription: "Port to probe, between 1 and 65535.",
								Required:            true,
							},
							"timeout": schema.Int64Attribute{
								MarkdownDescription: "Seconds a single probe may take, between 1 and 60, default 10.",
								Optional:            true,
							},
							"interval": schema.Int64Attribute{
								MarkdownDescription: "Seconds between probes, between 5 and 30, default 10.",
								Optional:            true,
							},
							"fall": schema.Int64Attribute{
								MarkdownDescription: "Successive failures before marking a server down, between 1 and 100, default 3.",
								Optional:            true,
							},
							"rise": schema.Int64Attribute{
								MarkdownDescription: "Successive successes before marking a server up, between 1 and 100, default 3.",
								Optional:            true,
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
	}
}

// Configure receives the API client built by the provider.
func (r *originObjectResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*apiClient)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *apiClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client
}

// Create creates the origin object.
func (r *originObjectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan originObjectModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	entity, err := r.client.createOriginObject(ctx, plan.toRequest())

	if err != nil {
		resp.Diagnostics.AddError("Error creating origin object", err.Error())

		return
	}

	// The create response echoes unrelated addresses into
	// dns_resolver.servers, so read the object back for canonical state.
	// On read failure the create response is used as a fallback.
	if readBack, readErr := r.client.getOriginObject(ctx, entity.UUID); readErr == nil && readBack != nil {
		entity = readBack
	}

	planned := plan

	plan.applyEntity(entity)
	plan.preservePlanned(&planned)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read refreshes the state from the API. A missing object is removed from
// state.
func (r *originObjectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state originObjectModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	entity, err := r.client.getOriginObject(ctx, state.UUID.ValueString())

	if err != nil {
		resp.Diagnostics.AddError("Error reading origin object", err.Error())

		return
	}

	if entity == nil {
		resp.State.RemoveResource(ctx)

		return
	}

	previous := state

	state.applyEntity(entity)
	state.preserveConfigured(&previous)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update replaces the origin object with the desired configuration.
func (r *originObjectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan originObjectModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	var state originObjectModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	entity, err := r.client.updateOriginObject(ctx, state.UUID.ValueString(), plan.toRequest())

	if err != nil {
		resp.Diagnostics.AddError("Error updating origin object", err.Error())

		return
	}

	// The update response can lag the stored version number behind the
	// value returned by reads, so refresh for canonical state. On read
	// failure the update response is used as a fallback.
	if readBack, readErr := r.client.getOriginObject(ctx, entity.UUID); readErr == nil && readBack != nil {
		entity = readBack
	}

	planned := plan

	plan.applyEntity(entity)
	plan.preservePlanned(&planned)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete removes the origin object.
func (r *originObjectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state originObjectModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.deleteOriginObject(ctx, state.UUID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting origin object", err.Error())
	}
}

// ImportState imports an origin object by its uuid.
func (r *originObjectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("uuid"), req, resp)
}

// toRequest builds the API request body from the model. Null attributes are
// omitted, which resets them on the API side; null managed_by and external_ref
// keep their current values.
func (m *originObjectModel) toRequest() originObjectRequest {
	request := originObjectRequest{
		Name:      m.Name,
		Algorithm: originAlgorithm{Name: m.Algorithm},
	}

	for _, server := range m.PrimaryCluster {
		request.PrimaryCluster = append(request.PrimaryCluster, originServer(server))
	}

	for _, server := range m.BackupCluster {
		request.BackupCluster = append(request.BackupCluster, originServer(server))
	}

	if !m.Description.IsNull() {
		description := m.Description.ValueString()
		request.Description = &description
	}

	if !m.DNSResolverMode.IsNull() {
		resolver := &originDNSResolver{Mode: m.DNSResolverMode.ValueString()}

		if resolver.Mode == "customized" {
			resolver.Servers = m.DNSResolverServers
		}

		request.DNSResolver = resolver
	}

	if m.HealthCheck != nil {
		healthCheck := &originHealthCheck{}

		if !m.HealthCheck.DownTime.IsNull() {
			downTime := m.HealthCheck.DownTime.ValueInt64()
			healthCheck.DownTime = &downTime
		}

		if m.HealthCheck.Passive != nil {
			passive := &originPassiveCheck{Enable: true}

			if !m.HealthCheck.Passive.Window.IsNull() {
				window := m.HealthCheck.Passive.Window.ValueInt64()
				passive.Window = &window
			}

			if !m.HealthCheck.Passive.MaxFails.IsNull() {
				maxFails := m.HealthCheck.Passive.MaxFails.ValueInt64()
				passive.MaxFails = &maxFails
			}

			healthCheck.Passive = passive
		}

		if m.HealthCheck.Active != nil {
			active := &originActiveCheck{
				Enable:   true,
				Protocol: m.HealthCheck.Active.Protocol,
			}

			if !m.HealthCheck.Active.Port.IsNull() {
				port := m.HealthCheck.Active.Port.ValueInt64()
				active.Port = &port
			}

			if !m.HealthCheck.Active.Timeout.IsNull() {
				timeout := m.HealthCheck.Active.Timeout.ValueInt64()
				active.Timeout = &timeout
			}

			if !m.HealthCheck.Active.Interval.IsNull() {
				interval := m.HealthCheck.Active.Interval.ValueInt64()
				active.Interval = &interval
			}

			if !m.HealthCheck.Active.Fall.IsNull() {
				fall := m.HealthCheck.Active.Fall.ValueInt64()
				active.Fall = &fall
			}

			if !m.HealthCheck.Active.Rise.IsNull() {
				rise := m.HealthCheck.Active.Rise.ValueInt64()
				active.Rise = &rise
			}

			healthCheck.Active = active
		}

		request.HealthCheck = healthCheck
	}

	if !m.ManagedBy.IsNull() {
		managedBy := m.ManagedBy.ValueString()
		request.ManagedBy = &managedBy
	}

	if !m.ExternalRef.IsNull() {
		externalRef := m.ExternalRef.ValueString()
		request.ExternalRef = &externalRef
	}

	return request
}

// applyEntity copies the API entity into the model.
func (m *originObjectModel) applyEntity(entity *originObjectEntity) {
	m.UUID = types.StringValue(entity.UUID)
	m.Name = entity.Name
	m.Description = stringOrNull(entity.Description)
	m.Version = int64OrNull(entity.Version)
	m.ReferencedCount = types.Int64Value(entity.ReferencedCount)
	m.Algorithm = entity.Algorithm.Name
	m.ManagedBy = stringPtrOrNull(entity.ManagedBy)
	m.ExternalRef = stringPtrOrNull(entity.ExternalRef)

	m.DNSResolverMode = types.StringNull()
	m.DNSResolverServers = nil

	if entity.DNSResolver != nil {
		m.DNSResolverMode = stringOrNull(entity.DNSResolver.Mode)

		if entity.DNSResolver.Mode == "customized" && len(entity.DNSResolver.Servers) > 0 {
			m.DNSResolverServers = entity.DNSResolver.Servers
		}
	}

	m.PrimaryCluster = serversFromEntity(entity.PrimaryCluster)
	m.BackupCluster = serversFromEntity(entity.BackupCluster)
	m.HealthCheck = healthCheckFromEntity(entity.HealthCheck)
	m.CreatedAt = stringOrNull(entity.CreatedAt)
	m.UpdatedAt = stringOrNull(entity.UpdatedAt)
}

// serversFromEntity converts an API server list into model structs. An empty
// list becomes nil so that unset clusters surface as null attributes.
func serversFromEntity(servers []originServer) []originServerModel {
	if len(servers) == 0 {
		return nil
	}

	models := make([]originServerModel, 0, len(servers))

	for _, server := range servers {
		models = append(models, originServerModel(server))
	}

	return models
}

// preserveConfigured restores values the API failed to echo back on read, so
// that a server dropping or reordering optional fields does not surface as a
// permanent in-place update on every plan. Lists are put back into the
// configured order, with servers added outside of Terraform appended at the
// end. Values the API genuinely changed keep the API values.
func (m *originObjectModel) preserveConfigured(previous *originObjectModel) {
	if m.Description.IsNull() && !previous.Description.IsNull() {
		m.Description = previous.Description
	}

	// The API echoes back its "system" default for objects where the
	// resolver mode is unset, which would otherwise surface as a
	// permanent in-place update on every plan. Keep null when the
	// attribute is not configured.
	if previous.DNSResolverMode.IsNull() {
		m.DNSResolverMode = types.StringNull()
	} else if m.DNSResolverMode.IsNull() {
		m.DNSResolverMode = previous.DNSResolverMode
	}

	if !previous.DNSResolverMode.IsNull() && previous.DNSResolverMode.ValueString() == "customized" {
		m.DNSResolverServers = reorderStrings(m.DNSResolverServers, previous.DNSResolverServers)
	}

	m.PrimaryCluster = reorderServers(m.PrimaryCluster, previous.PrimaryCluster)
	m.BackupCluster = reorderServers(m.BackupCluster, previous.BackupCluster)

	if m.HealthCheck == nil && previous.HealthCheck != nil {
		m.HealthCheck = previous.HealthCheck
	} else if m.HealthCheck != nil && previous.HealthCheck != nil {
		m.HealthCheck.preserveConfigured(previous.HealthCheck)
	}
}

// preservePlanned restores the planned values of every optional attribute, so
// the new state matches the plan exactly after apply. Terraform requires an
// optional attribute without a computed value to stay identical to the plan:
// an attribute the user left out stays null even when the API echoes back a
// default such as dns_resolver_mode "system". Lists are put back into the
// planned order; a genuine API-side change surfaces on the next plan.
func (m *originObjectModel) preservePlanned(planned *originObjectModel) {
	m.Description = planned.Description
	m.ManagedBy = planned.ManagedBy
	m.ExternalRef = planned.ExternalRef
	m.DNSResolverMode = planned.DNSResolverMode

	if planned.DNSResolverMode.IsNull() || planned.DNSResolverMode.ValueString() != "customized" {
		m.DNSResolverServers = planned.DNSResolverServers
	} else {
		m.DNSResolverServers = reorderStrings(m.DNSResolverServers, planned.DNSResolverServers)
	}

	m.PrimaryCluster = reorderServers(m.PrimaryCluster, planned.PrimaryCluster)

	if len(planned.BackupCluster) == 0 {
		m.BackupCluster = nil
	} else {
		m.BackupCluster = reorderServers(m.BackupCluster, planned.BackupCluster)
	}

	m.HealthCheck = planned.HealthCheck
}

// preserveConfigured restores health check fields on refresh. Sub fields the
// user left out stay null even when the API echoes back its defaults, so
// unconfigured settings do not drift on every plan; fields the API dropped
// keep the configured values.
func (m *originHealthCheckModel) preserveConfigured(previous *originHealthCheckModel) {
	if previous.DownTime.IsNull() {
		m.DownTime = types.Int64Null()
	} else if m.DownTime.IsNull() {
		m.DownTime = previous.DownTime
	}

	if previous.Passive == nil {
		m.Passive = nil
	} else if m.Passive == nil {
		m.Passive = previous.Passive
	} else {
		if previous.Passive.Window.IsNull() {
			m.Passive.Window = types.Int64Null()
		} else if m.Passive.Window.IsNull() {
			m.Passive.Window = previous.Passive.Window
		}

		if previous.Passive.MaxFails.IsNull() {
			m.Passive.MaxFails = types.Int64Null()
		} else if m.Passive.MaxFails.IsNull() {
			m.Passive.MaxFails = previous.Passive.MaxFails
		}
	}

	if previous.Active == nil {
		m.Active = nil
	} else if m.Active == nil {
		m.Active = previous.Active
	} else {
		if previous.Active.Timeout.IsNull() {
			m.Active.Timeout = types.Int64Null()
		} else if m.Active.Timeout.IsNull() {
			m.Active.Timeout = previous.Active.Timeout
		}

		if previous.Active.Interval.IsNull() {
			m.Active.Interval = types.Int64Null()
		} else if m.Active.Interval.IsNull() {
			m.Active.Interval = previous.Active.Interval
		}

		if previous.Active.Fall.IsNull() {
			m.Active.Fall = types.Int64Null()
		} else if m.Active.Fall.IsNull() {
			m.Active.Fall = previous.Active.Fall
		}

		if previous.Active.Rise.IsNull() {
			m.Active.Rise = types.Int64Null()
		} else if m.Active.Rise.IsNull() {
			m.Active.Rise = previous.Active.Rise
		}
	}
}

// reorderServers puts servers back into the configured order so that a server
// list reordered by the API does not drift on every plan. Servers already
// known keep their configured positions; servers added outside of Terraform
// are appended at the end. Current values win over configured ones, so weight
// changes made outside of Terraform still show up.
func reorderServers(current, configured []originServerModel) []originServerModel {
	if len(current) == 0 || len(configured) == 0 {
		return current
	}

	known := make(map[string]struct{}, len(configured))

	for _, server := range configured {
		known[server.IP] = struct{}{}
	}

	byIP := make(map[string]originServerModel, len(current))

	for _, server := range current {
		byIP[server.IP] = server
	}

	ordered := make([]originServerModel, 0, len(current))

	for _, server := range configured {
		if fresh, ok := byIP[server.IP]; ok {
			ordered = append(ordered, fresh)
		}
	}

	for _, server := range current {
		if _, ok := known[server.IP]; !ok {
			ordered = append(ordered, server)
		}
	}

	return ordered
}

// reorderStrings puts string lists back into the configured order, appending
// entries added outside of Terraform at the end.
func reorderStrings(current, configured []string) []string {
	if len(current) == 0 || len(configured) == 0 {
		return current
	}

	known := make(map[string]struct{}, len(configured))

	for _, value := range configured {
		known[value] = struct{}{}
	}

	index := make(map[string]int, len(current))

	for i, value := range current {
		index[value] = i
	}

	ordered := make([]string, 0, len(current))

	for _, value := range configured {
		if _, ok := index[value]; ok {
			ordered = append(ordered, value)
		}
	}

	for _, value := range current {
		if _, ok := known[value]; !ok {
			ordered = append(ordered, value)
		}
	}

	return ordered
}

// healthCheckFromEntity converts the API health check into the model. Disabled
// sections and an entirely absent health check surface as null blocks.
func healthCheckFromEntity(healthCheck *originHealthCheck) *originHealthCheckModel {
	if healthCheck == nil {
		return nil
	}

	model := &originHealthCheckModel{}

	if healthCheck.DownTime != nil {
		model.DownTime = types.Int64Value(*healthCheck.DownTime)
	}

	if healthCheck.Passive != nil && healthCheck.Passive.Enable {
		passive := &originPassiveCheckModel{
			Window:   int64OrNull(healthCheck.Passive.Window),
			MaxFails: int64OrNull(healthCheck.Passive.MaxFails),
		}

		model.Passive = passive
	}

	if healthCheck.Active != nil && healthCheck.Active.Enable {
		active := &originActiveCheckModel{
			Protocol: healthCheck.Active.Protocol,
			Port:     int64OrNull(healthCheck.Active.Port),
			Timeout:  int64OrNull(healthCheck.Active.Timeout),
			Interval: int64OrNull(healthCheck.Active.Interval),
			Fall:     int64OrNull(healthCheck.Active.Fall),
			Rise:     int64OrNull(healthCheck.Active.Rise),
		}

		model.Active = active
	}

	return model
}

// stringPtrOrNull maps an absent API string to a null string value.
func stringPtrOrNull(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}

	return types.StringValue(*value)
}
