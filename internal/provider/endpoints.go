// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &endpointResource{}
	_ resource.ResourceWithConfigure   = &endpointResource{}
	_ resource.ResourceWithImportState = &endpointResource{}
)

// NewEndpointResource returns a new endpoint resource.
func NewEndpointResource() resource.Resource {
	return &endpointResource{}
}

// endpointResource manages an endpoint entity. HTTP endpoints forward domain
// traffic either through a standard origin or through path based routes; TCP
// endpoints proxy port traffic. Origin addresses reference an Origin Address
// Object (axisnow_origin_object): the platform resolves direct IP addresses
// into such objects, so referencing them directly is the drift-free form.
type endpointResource struct {
	client *apiClient
}

// endpointClientAddressModel describes the client facing address block.
type endpointClientAddressModel struct {
	Address           []string   `tfsdk:"address"`
	VerifyStatuses    types.List `tfsdk:"address_verify_statuses"`
	VerificationUUIDs types.List `tfsdk:"address_domain_verification_uuids"`
}

// endpointListenModel describes the edge listen ports of an HTTP endpoint.
type endpointListenModel struct {
	HTTPPorts  []string `tfsdk:"http_ports"`
	HTTPSPorts []string `tfsdk:"https_ports"`
}

// endpointOriginModel describes an upstream target. TCP endpoints only use
// ObjectUUID and Port.
type endpointOriginModel struct {
	ObjectUUID string       `tfsdk:"object_uuid"`
	Protocol   types.String `tfsdk:"protocol"`
	Host       types.String `tfsdk:"host"`
	Port       types.Int64  `tfsdk:"port"`
	Path       types.String `tfsdk:"path"`
}

// endpointRouteModel describes one path routing rule of an HTTP endpoint.
type endpointRouteModel struct {
	Path   string               `tfsdk:"path"`
	Ports  []string             `tfsdk:"ports"`
	Origin *endpointOriginModel `tfsdk:"origin"`
}

// endpointProxyItemModel describes one proxy rule of a TCP endpoint.
type endpointProxyItemModel struct {
	TCPPorts []string             `tfsdk:"tcp_ports"`
	Origin   *endpointOriginModel `tfsdk:"origin"`
}

// endpointModel describes the endpoint data model, shared by the resource and
// the endpoints data source. Computed attributes use types package values
// because they are unknown in the plan during creation.
type endpointModel struct {
	UUID            types.String       `tfsdk:"uuid"`
	Name            types.String       `tfsdk:"name"`
	Description     types.String       `tfsdk:"description"`
	Type            string             `tfsdk:"type"`
	Conf            *endpointConfModel `tfsdk:"conf"`
	Version         types.Int64        `tfsdk:"version"`
	ReferencedCount types.Int64        `tfsdk:"referenced_count"`
	CertStatus      types.String       `tfsdk:"cert_status"`
	ManagedBy       types.String       `tfsdk:"managed_by"`
	ExternalRef     types.String       `tfsdk:"external_ref"`
	CreatedAt       types.String       `tfsdk:"created_at"`
	UpdatedAt       types.String       `tfsdk:"updated_at"`
}

// endpointListenAttrTypes describes the object type of the listen block.
var endpointListenAttrTypes = map[string]attr.Type{
	"http_ports":  types.ListType{ElemType: types.StringType},
	"https_ports": types.ListType{ElemType: types.StringType},
}

// endpointListenAttrs carries the listen object attribute values.
type endpointListenAttrs struct {
	HTTPPorts  types.List `tfsdk:"http_ports"`
	HTTPSPorts types.List `tfsdk:"https_ports"`
}

// endpointConfModel describes the endpoint configuration block.
type endpointConfModel struct {
	ClientAddress *endpointClientAddressModel `tfsdk:"client_address"`
	Listen        types.Object                `tfsdk:"listen"`
	Origin        *endpointOriginModel        `tfsdk:"origin"`
	Routes        []endpointRouteModel        `tfsdk:"routes"`
	Proxy         []endpointProxyItemModel    `tfsdk:"proxy"`
}

// Metadata returns the full resource type name.
func (r *endpointResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_endpoint"
}

// Schema defines the resource schema.
func (r *endpointResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	originAttributes := func() map[string]schema.Attribute {
		return map[string]schema.Attribute{
			"object_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the Origin Address Object to forward to, for example from " +
					"`axisnow_origin_object`. Direct IP addresses are resolved into such objects by the " +
					"platform, so referencing them directly is the drift-free form.",
				Required: true,
			},
			"protocol": schema.StringAttribute{
				MarkdownDescription: "Protocol to use towards the origin, one of `http`, `https` or `follow`. " +
					"Setting an empty string clears the value; removing the attribute keeps the current value. " +
					"Only used by HTTP endpoints.",
				Optional: true,
			},
			"host": schema.StringAttribute{
				MarkdownDescription: "Host header to send to the origin. Setting an empty string clears the value; " +
					"removing the attribute keeps the current value. Only used by HTTP endpoints.",
				Optional: true,
			},
			"port": schema.Int64Attribute{
				MarkdownDescription: "Port to reach the origin on. `0` means follow the protocol default. Only " +
					"used by TCP endpoints.",
				Optional: true,
			},
			"path": schema.StringAttribute{
				MarkdownDescription: "Path prefix to prepend to the forwarded request path. Setting an empty " +
					"string clears the value; removing the attribute keeps the current value. Only used by HTTP " +
					"endpoints.",
				Optional: true,
			},
		}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an endpoint: the client facing entry point of a service. HTTP endpoints " +
			"serve a domain and forward traffic through a standard origin or path based routes; TCP endpoints " +
			"proxy one or more ports. Origin addresses reference an Origin Address Object managed by " +
			"`axisnow_origin_object`. Updates replace the whole configuration; disabling or enabling the endpoint " +
			"is toggled separately and changing the type replaces the endpoint.",
		Attributes: map[string]schema.Attribute{
			"uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the endpoint.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the endpoint, up to 50 characters. The server derives a name when " +
					"omitted.",
				Optional: true,
				Computed: true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Description of the endpoint, up to 255 characters. Setting an empty string " +
					"clears the value; removing the attribute keeps the current value.",
				Optional: true,
				Computed: true,
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "Type of the endpoint, `http` or `tcp`. Changing the type replaces the endpoint.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"conf": schema.SingleNestedAttribute{
				MarkdownDescription: "Endpoint configuration. HTTP endpoints require exactly one of `origin` or " +
					"`routes`; TCP endpoints require `proxy`.",
				Required: true,
				Attributes: map[string]schema.Attribute{
					"client_address": schema.SingleNestedAttribute{
						MarkdownDescription: "Address clients use to reach the endpoint: an FQDN, wildcard domain, " +
							"IPv4/IPv6 address or CIDR for HTTP endpoints; an FQDN or IP address for TCP endpoints. " +
							"At most one entry.",
						Required: true,
						Attributes: map[string]schema.Attribute{
							"address": schema.ListAttribute{
								MarkdownDescription: "Client facing address, at most one entry.",
								Required:            true,
								ElementType:         types.StringType,
							},
							"address_verify_statuses": schema.ListAttribute{
								MarkdownDescription: "Per-address domain ownership verification status, index-aligned " +
									"with `address`.",
								Computed:    true,
								ElementType: types.StringType,
							},
							"address_domain_verification_uuids": schema.ListAttribute{
								MarkdownDescription: "Per-address domain verification record uuids, index-aligned with " +
									"`address`.",
								Computed:    true,
								ElementType: types.StringType,
							},
						},
					},
					"listen": schema.SingleNestedAttribute{
						MarkdownDescription: "Ports the edge listens on for HTTP endpoints. Defaults to HTTP 80 and " +
							"HTTPS 443; the defaults are stored in state. Removing the attribute keeps the current " +
							"ports, set them explicitly to reset to the defaults.",
						Optional: true,
						Computed: true,
						Attributes: map[string]schema.Attribute{
							"http_ports": schema.ListAttribute{
								MarkdownDescription: "HTTP listen port numbers, e.g. `[\"80\"]`.",
								Optional:            true,
								Computed:            true,
								ElementType:         types.StringType,
							},
							"https_ports": schema.ListAttribute{
								MarkdownDescription: "HTTPS listen port numbers, e.g. `[\"443\"]`.",
								Optional:            true,
								Computed:            true,
								ElementType:         types.StringType,
							},
						},
					},
					"origin": schema.SingleNestedAttribute{
						MarkdownDescription: "Standard origin of an HTTP endpoint: all traffic is forwarded to it. " +
							"Conflicts with `routes`; removing the attribute clears the standard origin.",
						Optional:   true,
						Attributes: originAttributes(),
					},
					"routes": schema.ListNestedAttribute{
						MarkdownDescription: "Path based routing rules of an HTTP endpoint. Each path matches one " +
							"rule; the rules are evaluated in order. Conflicts with `origin`; removing the attribute " +
							"clears the routes.",
						Optional: true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"path": schema.StringAttribute{
									MarkdownDescription: "Request path pattern this rule handles, e.g. `/api/*`.",
									Required:            true,
								},
								"ports": schema.ListAttribute{
									MarkdownDescription: "Ports this rule forwards on, which must be within the " +
										"listen ports.",
									Optional:    true,
									ElementType: types.StringType,
								},
								"origin": schema.SingleNestedAttribute{
									MarkdownDescription: "Origin this rule forwards to.",
									Required:            true,
									Attributes:          originAttributes(),
								},
							},
						},
					},
					"proxy": schema.ListNestedAttribute{
						MarkdownDescription: "Proxy rules of a TCP endpoint, one per forwarded port group.",
						Optional:            true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"tcp_ports": schema.ListAttribute{
									MarkdownDescription: "Client facing TCP port numbers this rule proxies, e.g. " +
										"`[\"16666\"]`.",
									Required:    true,
									ElementType: types.StringType,
								},
								"origin": schema.SingleNestedAttribute{
									MarkdownDescription: "Origin this rule proxies to; only `object_uuid` and `port` " +
										"apply.",
									Required:   true,
									Attributes: originAttributes(),
								},
							},
						},
					},
				},
			},
			"version": schema.Int64Attribute{
				MarkdownDescription: "Revision number assigned by the API. Absent from filter results.",
				Computed:            true,
			},
			"referenced_count": schema.Int64Attribute{
				MarkdownDescription: "Number of times the endpoint is referenced by other resources.",
				Computed:            true,
			},
			"cert_status": schema.StringAttribute{
				MarkdownDescription: "Certificate status of an HTTP endpoint, such as `awaiting_issuance`, " +
					"`issued` or `failed`; null for TCP endpoints and when the endpoint uses an alias object.",
				Computed: true,
			},
			"managed_by": schema.StringAttribute{
				MarkdownDescription: "Identifier of the external platform that manages this endpoint. Setting an " +
					"empty string clears the value; removing the attribute keeps the current value.",
				Optional: true,
				Computed: true,
			},
			"external_ref": schema.StringAttribute{
				MarkdownDescription: "UUID of the corresponding object on the managing platform, lowercase. Setting " +
					"an empty string clears the value; removing the attribute keeps the current value.",
				Optional: true,
				Computed: true,
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Creation timestamp of the endpoint.",
				Computed:            true,
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "Last update timestamp of the endpoint.",
				Computed:            true,
			},
		},
	}
}

// Configure receives the API client built by the provider.
func (r *endpointResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// Create creates the endpoint and reads it back for canonical state.
func (r *endpointResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan endpointModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	request, invalid := endpointRequestFromModel(ctx, &plan)

	if invalid {
		resp.Diagnostics.AddError(
			"Invalid endpoint configuration",
			"HTTP endpoints require exactly one of conf.origin or conf.routes; TCP endpoints require conf.proxy.",
		)

		return
	}

	entity, err := r.client.createEndpoint(ctx, *request)

	if err != nil {
		resp.Diagnostics.AddError("Error creating endpoint", err.Error())

		return
	}

	// The create response omits several computed fields, so read the endpoint
	// back for canonical state. On read failure the create response is used
	// as a fallback.
	if readBack, readErr := r.client.getEndpoint(ctx, entity.UUID); readErr == nil && readBack != nil {
		entity = readBack
	}

	plan.applyEntity(ctx, entity)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read refreshes the state from the API. A missing endpoint is removed from
// state.
func (r *endpointResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state endpointModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	entity, err := r.client.getEndpoint(ctx, state.UUID.ValueString())

	if err != nil {
		resp.Diagnostics.AddError("Error reading endpoint", err.Error())

		return
	}

	if entity == nil {
		resp.State.RemoveResource(ctx)

		return
	}

	state.applyEntity(ctx, entity)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update replaces the configuration through PUT and toggles the status
// through PATCH. Omitted optional attributes keep their current values.
func (r *endpointResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan endpointModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	var state endpointModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	request, invalid := endpointRequestFromModel(ctx, &plan)

	if invalid {
		resp.Diagnostics.AddError(
			"Invalid endpoint configuration",
			"HTTP endpoints require exactly one of conf.origin or conf.routes; TCP endpoints require conf.proxy.",
		)

		return
	}

	entity, err := r.client.updateEndpoint(ctx, state.UUID.ValueString(), *request)

	if err != nil {
		resp.Diagnostics.AddError("Error updating endpoint", err.Error())

		return
	}

	if readBack, readErr := r.client.getEndpoint(ctx, entity.UUID); readErr == nil && readBack != nil {
		entity = readBack
	}

	plan.applyEntity(ctx, entity)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete removes the endpoint.
func (r *endpointResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state endpointModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.deleteEndpoint(ctx, state.UUID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting endpoint", err.Error())
	}
}

// ImportState imports an endpoint by its uuid.
func (r *endpointResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("uuid"), req, resp)
}

// endpointRequestFromModel builds the create and update request body from the
// model and validates the type specific configuration. Only the HTTP origin
// and route origins carry protocol, host and path; TCP origins carry a port.
func endpointRequestFromModel(ctx context.Context, m *endpointModel) (*endpointCreateRequest, bool) {
	if m.Conf == nil {
		return nil, true
	}

	conf := endpointConf{
		ClientAddress: endpointClientAddress{
			Type:    "address",
			Address: m.Conf.ClientAddress.Address,
		},
	}

	if !m.Conf.Listen.IsNull() && !m.Conf.Listen.IsUnknown() {
		var attrs endpointListenAttrs

		if diags := m.Conf.Listen.As(ctx, &attrs, basetypes.ObjectAsOptions{}); !diags.HasError() {
			var httpPorts, httpsPorts []string

			if !attrs.HTTPPorts.IsNull() && !attrs.HTTPPorts.IsUnknown() {
				_ = attrs.HTTPPorts.ElementsAs(ctx, &httpPorts, false)
			}

			if !attrs.HTTPSPorts.IsNull() && !attrs.HTTPSPorts.IsUnknown() {
				_ = attrs.HTTPSPorts.ElementsAs(ctx, &httpsPorts, false)
			}

			conf.Listen = &endpointListen{
				HTTPPorts:  httpPorts,
				HTTPSPorts: httpsPorts,
			}
		}
	}

	switch m.Type {
	case "http":
		hasOrigin := m.Conf.Origin != nil
		hasRoutes := len(m.Conf.Routes) > 0

		if hasOrigin == hasRoutes {
			return nil, true
		}

		conf.Proxy = []endpointProxyItem{}

		if hasOrigin {
			conf.Origin = endpointRequestOrigin(m.Conf.Origin)
		}

		for i := range m.Conf.Routes {
			route := m.Conf.Routes[i]
			conf.Routes = append(conf.Routes, endpointRoute{
				Path:   route.Path,
				Ports:  route.Ports,
				Origin: *endpointRequestOrigin(route.Origin),
			})
		}
	case "tcp":
		if len(m.Conf.Proxy) == 0 || m.Conf.Origin != nil || len(m.Conf.Routes) > 0 {
			return nil, true
		}

		conf.Routes = []endpointRoute{}

		for i := range m.Conf.Proxy {
			item := m.Conf.Proxy[i]
			conf.Proxy = append(conf.Proxy, endpointProxyItem{
				TCPPorts: item.TCPPorts,
				Origin:   *endpointRequestOrigin(item.Origin),
			})
		}
	default:
		return nil, true
	}

	request := &endpointCreateRequest{
		Type:        m.Type,
		Name:        stringPtrFromModel(m.Name),
		Conf:        conf,
		ManagedBy:   stringPtrFromModel(m.ManagedBy),
		ExternalRef: stringPtrFromModel(m.ExternalRef),
	}

	if !m.Description.IsNull() {
		request.Description = m.Description.ValueStringPointer()
	}

	return request, false
}

// endpointRequestOrigin converts the model origin into the request origin.
func endpointRequestOrigin(m *endpointOriginModel) *endpointOrigin {
	return &endpointOrigin{
		Address: endpointOriginAddress{
			Type:       "object",
			ObjectUUID: m.ObjectUUID,
		},
		Protocol: stringPtrFromModel(m.Protocol),
		Host:     stringPtrFromModel(m.Host),
		Port:     int64PtrFromModel(m.Port),
		Path:     stringPtrFromModel(m.Path),
	}
}

// applyEntity copies the API entity into the model. Name, description, conf,
// managed_by and external_ref follow the configuration semantics described in
// the schema; computed attributes are refreshed.
func (m *endpointModel) applyEntity(ctx context.Context, entity *endpointEntity) {
	m.UUID = types.StringValue(entity.UUID)
	m.Description = ownershipOrNull(stringPtr(entity.Description), m.Description)
	m.ReferencedCount = types.Int64Value(entity.ReferencedCount)
	m.Version = int64OrNull(entity.Version)
	m.ManagedBy = ownershipOrNull(entity.ManagedBy, m.ManagedBy)
	m.ExternalRef = ownershipOrNull(entity.ExternalRef, m.ExternalRef)
	m.CertStatus = types.StringNull()

	if entity.Cert != nil {
		m.CertStatus = stringOrNull(entity.Cert.Status)
	}

	if entity.Name != "" {
		m.Name = types.StringValue(entity.Name)
	}

	m.CreatedAt = stringOrNull(entity.CreatedAt)
	m.UpdatedAt = stringOrNull(entity.UpdatedAt)

	m.applyConf(ctx, entity)
}

// applyConf copies the conf block into the model, preserving the computed
// client_address verification lists and null for absent sections.
func (m *endpointModel) applyConf(ctx context.Context, entity *endpointEntity) {
	if entity.Conf == nil {
		return
	}

	if m.Conf == nil {
		m.Conf = &endpointConfModel{}
	}

	conf := m.Conf

	client := &endpointClientAddressModel{
		VerifyStatuses:    stringListOrNull(ctx, entity.Conf.ClientAddress.VerifyStatuses),
		VerificationUUIDs: stringListOrNull(ctx, entity.Conf.ClientAddress.VerificationUUIDs),
	}

	if len(entity.Conf.ClientAddress.Address) > 0 {
		client.Address = entity.Conf.ClientAddress.Address
	} else if len(conf.ClientAddress.Address) > 0 {
		client.Address = conf.ClientAddress.Address
	}

	conf.ClientAddress = client

	conf.Listen = types.ObjectNull(endpointListenAttrTypes)

	if entity.Conf.Listen != nil {
		var httpPorts, httpsPorts types.List

		if len(entity.Conf.Listen.HTTPPorts) > 0 {
			httpPorts = stringListOrNull(ctx, entity.Conf.Listen.HTTPPorts)
		} else {
			httpPorts = types.ListNull(types.StringType)
		}

		if len(entity.Conf.Listen.HTTPSPorts) > 0 {
			httpsPorts = stringListOrNull(ctx, entity.Conf.Listen.HTTPSPorts)
		} else {
			httpsPorts = types.ListNull(types.StringType)
		}

		listen, diags := types.ObjectValueFrom(ctx, endpointListenAttrTypes, &endpointListenAttrs{
			HTTPPorts:  httpPorts,
			HTTPSPorts: httpsPorts,
		})

		if !diags.HasError() {
			conf.Listen = listen
		}
	}

	conf.Origin = nil

	if entity.Conf.Origin != nil {
		conf.Origin = originModel(entity.Conf.Origin)
	}

	conf.Routes = nil

	if len(entity.Conf.Routes) > 0 {
		routes := make([]endpointRouteModel, 0, len(entity.Conf.Routes))

		for i := range entity.Conf.Routes {
			route := entity.Conf.Routes[i]
			var ports []string

			if len(route.Ports) > 0 {
				ports = route.Ports
			}

			routes = append(routes, endpointRouteModel{
				Path:   route.Path,
				Ports:  ports,
				Origin: originModel(&route.Origin),
			})
		}

		conf.Routes = routes
	}

	conf.Proxy = nil

	if len(entity.Conf.Proxy) > 0 {
		proxy := make([]endpointProxyItemModel, 0, len(entity.Conf.Proxy))

		for i := range entity.Conf.Proxy {
			proxy = append(proxy, endpointProxyItemModel{
				TCPPorts: entity.Conf.Proxy[i].TCPPorts,
				Origin:   originModel(&entity.Conf.Proxy[i].Origin),
			})
		}

		conf.Proxy = proxy
	}
}

// originModel converts the API origin into the model origin.
func originModel(origin *endpointOrigin) *endpointOriginModel {
	return &endpointOriginModel{
		ObjectUUID: origin.Address.ObjectUUID,
		Protocol:   stringPtrOrNull(origin.Protocol),
		Host:       stringPtrOrNull(origin.Host),
		Port:       int64OrNull(origin.Port),
		Path:       stringPtrOrNull(origin.Path),
	}
}

// stringPtr wraps a plain string into a pointer.
func stringPtr(value string) *string {
	return &value
}

// int64PtrFromModel maps a null or unknown model integer to a nil pointer and
// every other value to a pointer of its value.
func int64PtrFromModel(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	valueInt := value.ValueInt64()

	return &valueInt
}

// stringListOrNull converts a string slice into a list value or a null list.
func stringListOrNull(ctx context.Context, values []string) types.List {
	if len(values) == 0 {
		return types.ListNull(types.StringType)
	}

	list, diags := types.ListValueFrom(ctx, types.StringType, values)

	if diags.HasError() {
		return types.ListNull(types.StringType)
	}

	return list
}
