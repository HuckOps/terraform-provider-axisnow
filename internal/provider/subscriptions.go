// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &subscriptionResource{}
	_ resource.ResourceWithConfigure   = &subscriptionResource{}
	_ resource.ResourceWithImportState = &subscriptionResource{}
)

// NewSubscriptionResource returns a new tenant subscription resource.
func NewSubscriptionResource() resource.Resource {
	return &subscriptionResource{}
}

// subscriptionResource manages a tenant subscription created from a share
// code. The API has no single-subscription read endpoint and no delete
// endpoint: reads scan the subscription filter list, and deletion is modeled
// as cancelling the subscription through a status update.
type subscriptionResource struct {
	client *apiClient
}

// domainObjectType is the object type of the subscription_domains elements.
var domainObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"uuid":                    types.StringType,
		"share_code":              types.StringType,
		"tenant_uuid":             types.StringType,
		"dns_domain_uuid":         types.StringType,
		"sharer_tenant_uuid":      types.StringType,
		"dns_provider_uuid":       types.StringType,
		"dns_provider_type":       types.StringType,
		"share_subscription_uuid": types.StringType,
		"expire_at":               types.StringType,
		"status":                  types.StringType,
		"created_at":              types.StringType,
		"updated_at":              types.StringType,
	},
}

// subscriptionResourceModel describes the resource data model.
type subscriptionResourceModel struct {
	UUID                         types.String `tfsdk:"uuid"`
	ShareCode                    types.String `tfsdk:"share_code"`
	Status                       types.String `tfsdk:"status"`
	TenantUUID                   types.String `tfsdk:"tenant_uuid"`
	SharerTenantUUID             types.String `tfsdk:"sharer_tenant_uuid"`
	ExpireAt                     types.String `tfsdk:"expire_at"`
	SubscriptionEIPsCount        types.Int64  `tfsdk:"subscription_eips_count"`
	SubscriptionCnameCount       types.Int64  `tfsdk:"subscription_cname_count"`
	SubscriptionPrivateEIPsCount types.Int64  `tfsdk:"subscription_private_eips_count"`
	QuotaMode                    types.String `tfsdk:"quota_mode"`
	EffectiveQuotaMode           types.String `tfsdk:"effective_quota_mode"`
	EffectiveQuotaMB             types.Int64  `tfsdk:"effective_quota_mb"`
	UsedBytes                    types.String `tfsdk:"used_bytes"`
	OverQuota                    types.Bool   `tfsdk:"over_quota"`
	UsageUpdatedAt               types.String `tfsdk:"usage_updated_at"`
	Transitioning                types.Bool   `tfsdk:"transitioning"`
	QuotaPeriod                  types.String `tfsdk:"quota_period"`
	PeakBandwidthMode            types.String `tfsdk:"peak_bandwidth_mode"`
	EffectivePeakBandwidthMode   types.String `tfsdk:"effective_peak_bandwidth_mode"`
	EffectivePeakBandwidthMbps   types.Int64  `tfsdk:"effective_peak_bandwidth_mbps"`
	SubscriptionDomains          types.List   `tfsdk:"subscription_domains"`
	CreatedAt                    types.String `tfsdk:"created_at"`
	UpdatedAt                    types.String `tfsdk:"updated_at"`
}

// Metadata returns the full resource type name.
func (r *subscriptionResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tenant_subscription"
}

// Schema defines the resource schema.
func (r *subscriptionResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Subscribes the tenant to a shared domain by share code. " +
			"The API does not expose a delete endpoint, so destroying this resource cancels " +
			"the subscription through a status update.",
		Attributes: map[string]schema.Attribute{
			"uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the subscription.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"share_code": schema.StringAttribute{
				MarkdownDescription: "Share code of the domain share to subscribe to. Changing this value forces replacement, as the API creates one subscription per share code.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "Desired subscription status. Only `active` can be configured and `active` is used when omitted. The API may report other states such as `disabled` or `quota_suspended`, which show up as drift.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("active"),
			},
			"tenant_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the subscribing tenant.",
				Computed:            true,
			},
			"sharer_tenant_uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the tenant sharing the domain.",
				Computed:            true,
			},
			"expire_at": schema.StringAttribute{
				MarkdownDescription: "Expiration timestamp of the subscription, if any.",
				Computed:            true,
			},
			"subscription_eips_count": schema.Int64Attribute{
				MarkdownDescription: "Number of Elastic IP addresses in the subscription.",
				Computed:            true,
			},
			"subscription_cname_count": schema.Int64Attribute{
				MarkdownDescription: "Number of CNAME records in the subscription.",
				Computed:            true,
			},
			"subscription_private_eips_count": schema.Int64Attribute{
				MarkdownDescription: "Number of private Elastic IP addresses in the subscription.",
				Computed:            true,
			},
			"quota_mode": schema.StringAttribute{
				MarkdownDescription: "Configured quota mode, one of `inherit`, `unlimited` or `fixed`.",
				Computed:            true,
			},
			"effective_quota_mode": schema.StringAttribute{
				MarkdownDescription: "Effective quota mode after inheritance, one of `unlimited` or `fixed`.",
				Computed:            true,
			},
			"effective_quota_mb": schema.Int64Attribute{
				MarkdownDescription: "Effective quota in megabytes. Null when the effective quota mode is `unlimited`.",
				Computed:            true,
			},
			"used_bytes": schema.StringAttribute{
				MarkdownDescription: "Bytes used by the subscription. Returned by the API as a string encoding of an integer.",
				Computed:            true,
			},
			"over_quota": schema.BoolAttribute{
				MarkdownDescription: "Whether the subscription is over its quota.",
				Computed:            true,
			},
			"usage_updated_at": schema.StringAttribute{
				MarkdownDescription: "Timestamp of the last usage update.",
				Computed:            true,
			},
			"transitioning": schema.BoolAttribute{
				MarkdownDescription: "Whether the subscription is transitioning. The API clears this flag within 120 seconds.",
				Computed:            true,
			},
			"quota_period": schema.StringAttribute{
				MarkdownDescription: "Quota period the usage refers to, in YYYY-MM format.",
				Computed:            true,
			},
			"peak_bandwidth_mode": schema.StringAttribute{
				MarkdownDescription: "Configured peak bandwidth mode, one of `inherit`, `unlimited` or `fixed`.",
				Computed:            true,
			},
			"effective_peak_bandwidth_mode": schema.StringAttribute{
				MarkdownDescription: "Effective peak bandwidth mode after inheritance, one of `unlimited` or `fixed`.",
				Computed:            true,
			},
			"effective_peak_bandwidth_mbps": schema.Int64Attribute{
				MarkdownDescription: "Effective peak bandwidth in Mbps. Null when the effective peak bandwidth mode is `unlimited`.",
				Computed:            true,
			},
			"subscription_domains": schema.ListNestedAttribute{
				MarkdownDescription: "Domains bound to this subscription.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"uuid": schema.StringAttribute{
							MarkdownDescription: "UUID of the subscription domain.",
							Computed:            true,
						},
						"share_code": schema.StringAttribute{
							MarkdownDescription: "Share code the domain belongs to.",
							Computed:            true,
						},
						"tenant_uuid": schema.StringAttribute{
							MarkdownDescription: "UUID of the subscribing tenant.",
							Computed:            true,
						},
						"dns_domain_uuid": schema.StringAttribute{
							MarkdownDescription: "UUID of the DNS domain.",
							Computed:            true,
						},
						"sharer_tenant_uuid": schema.StringAttribute{
							MarkdownDescription: "UUID of the tenant sharing the domain.",
							Computed:            true,
						},
						"dns_provider_uuid": schema.StringAttribute{
							MarkdownDescription: "UUID of the DNS provider, if any.",
							Computed:            true,
						},
						"dns_provider_type": schema.StringAttribute{
							MarkdownDescription: "Type of the DNS provider, if any.",
							Computed:            true,
						},
						"share_subscription_uuid": schema.StringAttribute{
							MarkdownDescription: "UUID of the share subscription this domain belongs to.",
							Computed:            true,
						},
						"expire_at": schema.StringAttribute{
							MarkdownDescription: "Expiration timestamp of the domain subscription, if any.",
							Computed:            true,
						},
						"status": schema.StringAttribute{
							MarkdownDescription: "Status of the domain subscription.",
							Computed:            true,
						},
						"created_at": schema.StringAttribute{
							MarkdownDescription: "Creation timestamp of the domain subscription.",
							Computed:            true,
						},
						"updated_at": schema.StringAttribute{
							MarkdownDescription: "Last update timestamp of the domain subscription.",
							Computed:            true,
						},
					},
				},
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Creation timestamp of the subscription.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "Last update timestamp of the subscription.",
				Computed:            true,
			},
		},
	}
}

// Configure receives the API client built by the provider.
func (r *subscriptionResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// Create subscribes the tenant to the share code and reads back the full
// subscription, as the create response only contains a subset of the fields.
func (r *subscriptionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan subscriptionResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.createSubscription(ctx, plan.ShareCode.ValueString())

	if err != nil {
		resp.Diagnostics.AddError("Error creating subscription", err.Error())

		return
	}

	// The created subscription can take a moment to appear in the
	// subscription list, so retry the lookup briefly before failing.
	var entity *subscriptionEntity

	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(2 * time.Second)
		}

		entity, err = r.client.getSubscription(ctx, result.UUID)

		if err != nil {
			resp.Diagnostics.AddError("Error reading subscription after creation", err.Error())

			return
		}

		if entity != nil {
			break
		}
	}

	if entity == nil {
		resp.Diagnostics.AddError(
			"Subscription not found after creation",
			fmt.Sprintf("Subscription %s was created but could not be found in the subscription list.", result.UUID),
		)

		return
	}

	// The create endpoint cannot set a status, so an explicit update is
	// needed when the desired status differs from the reported one.
	if !plan.Status.IsUnknown() && plan.Status.ValueString() != entity.Status {
		if err := r.client.updateSubscriptionStatus(ctx, result.UUID, plan.Status.ValueString()); err != nil {
			resp.Diagnostics.AddError("Error updating subscription status", err.Error())

			return
		}

		entity, err = r.client.getSubscription(ctx, result.UUID)

		if err != nil {
			resp.Diagnostics.AddError("Error reading subscription after status update", err.Error())

			return
		}
	}

	resp.Diagnostics.Append(plan.applyEntity(ctx, entity)...)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read refreshes the state from the subscription filter list, which is the
// only read path the API offers. A missing subscription is removed from
// state.
func (r *subscriptionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state subscriptionResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	entity, err := r.client.getSubscription(ctx, state.UUID.ValueString())

	if err != nil {
		resp.Diagnostics.AddError("Error reading subscription", err.Error())

		return
	}

	if entity == nil {
		resp.State.RemoveResource(ctx)

		return
	}

	resp.Diagnostics.Append(state.applyEntity(ctx, entity)...)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update applies the desired status when it drifted from the reported one.
// share_code changes force replacement and never reach Update.
func (r *subscriptionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan subscriptionResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	var state subscriptionResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if !plan.Status.Equal(state.Status) {
		if err := r.client.updateSubscriptionStatus(ctx, state.UUID.ValueString(), plan.Status.ValueString()); err != nil {
			resp.Diagnostics.AddError("Error updating subscription status", err.Error())

			return
		}
	}

	entity, err := r.client.getSubscription(ctx, state.UUID.ValueString())

	if err != nil {
		resp.Diagnostics.AddError("Error reading subscription after update", err.Error())

		return
	}

	if entity == nil {
		resp.Diagnostics.AddError(
			"Subscription not found after update",
			fmt.Sprintf("Subscription %s could not be found in the subscription list.", state.UUID.ValueString()),
		)

		return
	}

	resp.Diagnostics.Append(plan.applyEntity(ctx, entity)...)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete cancels the subscription, which the API treats as removal.
func (r *subscriptionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state subscriptionResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.updateSubscriptionStatus(ctx, state.UUID.ValueString(), "cancelled"); err != nil {
		resp.Diagnostics.AddError("Error cancelling subscription", err.Error())
	}
}

// ImportState imports a subscription by its uuid.
func (r *subscriptionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("uuid"), req, resp)
}

// applyEntity copies the API entity into the resource model.
func (m *subscriptionResourceModel) applyEntity(ctx context.Context, entity *subscriptionEntity) diag.Diagnostics {
	m.UUID = types.StringValue(entity.UUID)
	m.ShareCode = types.StringValue(entity.ShareCode)
	m.Status = types.StringValue(entity.Status)
	m.TenantUUID = stringOrNull(entity.TenantUUID)
	m.SharerTenantUUID = stringOrNull(entity.SharerTenantUUID)
	m.ExpireAt = stringOrNull(entity.ExpireAt)
	m.SubscriptionEIPsCount = types.Int64Value(entity.SubscriptionEIPsCount)
	m.SubscriptionCnameCount = types.Int64Value(entity.SubscriptionCnameCount)
	m.SubscriptionPrivateEIPsCount = types.Int64Value(entity.SubscriptionPrivateEIPsCount)
	m.QuotaMode = stringOrNull(entity.QuotaMode)
	m.EffectiveQuotaMode = stringOrNull(entity.EffectiveQuotaMode)
	m.EffectiveQuotaMB = int64OrNull(entity.EffectiveQuotaMB)
	m.UsedBytes = stringOrNull(entity.UsedBytes)
	m.OverQuota = types.BoolValue(entity.OverQuota)
	m.UsageUpdatedAt = stringOrNull(entity.UsageUpdatedAt)
	m.Transitioning = types.BoolValue(entity.Transitioning)
	m.QuotaPeriod = stringOrNull(entity.QuotaPeriod)
	m.PeakBandwidthMode = stringOrNull(entity.PeakBandwidthMode)
	m.EffectivePeakBandwidthMode = stringOrNull(entity.EffectivePeakBandwidthMode)
	m.EffectivePeakBandwidthMbps = int64OrNull(entity.EffectivePeakBandwidthMbps)
	m.CreatedAt = stringOrNull(entity.CreatedAt)
	m.UpdatedAt = stringOrNull(entity.UpdatedAt)

	domains, diags := domainsList(ctx, entity.SubscriptionDomains)
	m.SubscriptionDomains = domains

	return diags
}

// stringOrNull maps empty API strings to null string values.
func stringOrNull(value string) types.String {
	if value == "" {
		return types.StringNull()
	}

	return types.StringValue(value)
}

// int64OrNull maps absent API integers to null integer values.
func int64OrNull(value *int64) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}

	return types.Int64Value(*value)
}

// domainsList converts the API domain list into a list value.
func domainsList(ctx context.Context, domains []subscriptionDomain) (types.List, diag.Diagnostics) {
	if len(domains) == 0 {
		return types.ListNull(domainObjectType), nil
	}

	var diags diag.Diagnostics

	elements := make([]attr.Value, 0, len(domains))

	for _, domain := range domains {
		objectValue, objectDiags := types.ObjectValue(domainObjectType.AttrTypes, map[string]attr.Value{
			"uuid":                    stringOrNull(domain.UUID),
			"share_code":              stringOrNull(domain.ShareCode),
			"tenant_uuid":             stringOrNull(domain.TenantUUID),
			"dns_domain_uuid":         stringOrNull(domain.DNSDomainUUID),
			"sharer_tenant_uuid":      stringOrNull(domain.SharerTenantUUID),
			"dns_provider_uuid":       stringOrNull(domain.DNSProviderUUID),
			"dns_provider_type":       stringOrNull(domain.DNSProviderType),
			"share_subscription_uuid": stringOrNull(domain.ShareSubscriptionUUID),
			"expire_at":               stringOrNull(domain.ExpireAt),
			"status":                  stringOrNull(domain.Status),
			"created_at":              stringOrNull(domain.CreatedAt),
			"updated_at":              stringOrNull(domain.UpdatedAt),
		})

		diags.Append(objectDiags...)

		if diags.HasError() {
			return types.ListNull(domainObjectType), diags
		}

		elements = append(elements, objectValue)
	}

	list, listDiags := types.ListValue(domainObjectType, elements)
	diags.Append(listDiags...)

	return list, diags
}
