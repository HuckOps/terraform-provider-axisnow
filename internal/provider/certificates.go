// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &certificateResource{}
	_ resource.ResourceWithConfigure   = &certificateResource{}
	_ resource.ResourceWithImportState = &certificateResource{}
)

// NewCertificateResource returns a new certificate resource.
func NewCertificateResource() resource.Resource {
	return &certificateResource{}
}

// certificateResource manages an X.509 certificate, either uploaded with its
// private key or applied for through the platform. Application certificates
// start pending and are issued once the DNS validation record, exposed
// through the dcv_delegation attribute, resolves.
type certificateResource struct {
	client *apiClient
}

// certificateIssuerAttrTypes describes the object type of the issuer block.
var certificateIssuerAttrTypes = map[string]attr.Type{
	"country":           types.StringType,
	"organization":      types.StringType,
	"organization_unit": types.StringType,
	"common_name":       types.StringType,
}

// certificateSubjectAttrTypes describes the object type of the subject block.
var certificateSubjectAttrTypes = map[string]attr.Type{
	"common_name":       types.StringType,
	"organization":      types.StringType,
	"organization_unit": types.StringType,
}

// certificateDCVAttrTypes describes the object type of the dcv_delegation
// block.
var certificateDCVAttrTypes = map[string]attr.Type{
	"uuid":         types.StringType,
	"cname":        types.StringType,
	"cname_target": types.StringType,
	"status":       types.StringType,
	"zone":         types.StringType,
}

// certificateModel describes the certificate data model, shared by the
// resource and the certificates data source. PrivateKey never comes back from
// the API and the request domain is not echoed back, so both are preserved
// from the existing state on refresh. Computed attributes use types package
// values because they are unknown in the plan during creation.
type certificateModel struct {
	UUID            types.String `tfsdk:"uuid"`
	Name            types.String `tfsdk:"name"`
	Certificate     types.String `tfsdk:"certificate"`
	PrivateKey      types.String `tfsdk:"private_key"`
	Domain          types.String `tfsdk:"domain"`
	Type            types.String `tfsdk:"type"`
	SubjectNames    types.List   `tfsdk:"subject_names"`
	Issuer          types.Object `tfsdk:"issuer"`
	Subject         types.Object `tfsdk:"subject"`
	OrderType       types.String `tfsdk:"order_type"`
	OrderStatus     types.String `tfsdk:"order_status"`
	DCVDelegation   types.Object `tfsdk:"dcv_delegation"`
	IssueTime       types.Int64  `tfsdk:"issue_time"`
	ExpireTime      types.Int64  `tfsdk:"expire_time"`
	ReferencedCount types.Int64  `tfsdk:"referenced_count"`
	RenewalStatus   types.String `tfsdk:"renewal_status"`
	CertificateECC  types.String `tfsdk:"certificate_ecc"`
	ManagedBy       types.String `tfsdk:"managed_by"`
	ExternalRef     types.String `tfsdk:"external_ref"`
	CreatedAt       types.String `tfsdk:"created_at"`
	UpdatedAt       types.String `tfsdk:"updated_at"`
}

// Metadata returns the full resource type name.
func (r *certificateResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_certificate"
}

// Schema defines the resource schema.
func (r *certificateResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	issuerAttributes := func(computed bool) map[string]schema.Attribute {
		attribute := func(description string) *schema.StringAttribute {
			attr := &schema.StringAttribute{
				MarkdownDescription: description,
			}

			if computed {
				attr.Computed = true
			} else {
				attr.Required = true
			}

			return attr
		}

		return map[string]schema.Attribute{
			"country":           attribute("Country of the issuer."),
			"organization":      attribute("Organization of the issuer."),
			"organization_unit": attribute("Organization unit of the issuer."),
			"common_name":       attribute("Common name of the issuer."),
		}
	}

	subjectAttributes := func(computed bool) map[string]schema.Attribute {
		attribute := func(description string) *schema.StringAttribute {
			attr := &schema.StringAttribute{
				MarkdownDescription: description,
			}

			if computed {
				attr.Computed = true
			} else {
				attr.Required = true
			}

			return attr
		}

		return map[string]schema.Attribute{
			"common_name":       attribute("Common name of the subject."),
			"organization":      attribute("Organization of the subject."),
			"organization_unit": attribute("Organization unit of the subject."),
		}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an X.509 certificate, either uploaded with its private key or applied " +
			"for through the platform. For an upload the API parses the PEM content and derives the domains, " +
			"issuer, subject and validity period from the certificate. For an application the platform starts " +
			"a DNS validation order; the required CNAME record is exposed through `dcv_delegation` and can be " +
			"created with another Terraform provider, after which the platform issues the certificate. Updates " +
			"apply the changed attributes only; uploaded certificate content is replaced in place, keeping the " +
			"uuid and every reference to it. Changing the requested domain replaces the certificate.",
		Attributes: map[string]schema.Attribute{
			"uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the certificate.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Custom name of the certificate. Required for an upload; for an application " +
					"the server derives the name from the requested domain.",
				Optional: true,
				Computed: true,
			},
			"certificate": schema.StringAttribute{
				MarkdownDescription: "PEM content of the certificate, including intermediate certificates. Required " +
					"for an upload and forbidden for an application, where the platform fills it in once the " +
					"certificate is issued.",
				Optional: true,
				Computed: true,
			},
			"private_key": schema.StringAttribute{
				MarkdownDescription: "PEM content of the private key. Required for an upload, forbidden for an " +
					"application, never returned by the API.",
				Optional:  true,
				Sensitive: true,
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "Domains to apply the certificate for, multiple domains separated by commas. " +
					"Required for an application and forbidden for an upload. Changing the domain replaces the " +
					"certificate.",
				Optional: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "Type of the certificate, `upload` or `application`.",
				Computed:            true,
			},
			"subject_names": schema.ListAttribute{
				MarkdownDescription: "Domains of the certificate, from the Subject Alternative Name or the " +
					"requested domains while the application is pending.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"issuer": schema.SingleNestedAttribute{
				MarkdownDescription: "Issuer of the certificate. Null while the application is pending or failed.",
				Computed:            true,
				Attributes:          issuerAttributes(true),
			},
			"subject": schema.SingleNestedAttribute{
				MarkdownDescription: "Holder of the certificate. Null while the application is pending or failed.",
				Computed:            true,
				Attributes:          subjectAttributes(true),
			},
			"order_type": schema.StringAttribute{
				MarkdownDescription: "Order type of the certificate, `auto` or `manual` for an application, null " +
					"for an upload.",
				Computed: true,
			},
			"order_status": schema.StringAttribute{
				MarkdownDescription: "Order status of the certificate, one of `pending`, `success` or `failed` for " +
					"an application, null for an upload.",
				Computed: true,
			},
			"dcv_delegation": schema.SingleNestedAttribute{
				MarkdownDescription: "DNS validation record of an application certificate: create a CNAME from " +
					"`cname` to `cname_target` on the domain's DNS to complete the validation. Null for uploads " +
					"and while no record exists yet.",
				Computed: true,
				Attributes: map[string]schema.Attribute{
					"uuid": schema.StringAttribute{
						MarkdownDescription: "UUID of the DCV delegation.",
						Computed:            true,
					},
					"cname": schema.StringAttribute{
						MarkdownDescription: "Name of the CNAME record to create.",
						Computed:            true,
					},
					"cname_target": schema.StringAttribute{
						MarkdownDescription: "Target of the CNAME record to create.",
						Computed:            true,
					},
					"status": schema.StringAttribute{
						MarkdownDescription: "Stored validation status of the record, for example `not_found` or " +
							"`verified`.",
						Computed: true,
					},
					"zone": schema.StringAttribute{
						MarkdownDescription: "DNS zone the record belongs to.",
						Computed:            true,
					},
				},
			},
			"issue_time": schema.Int64Attribute{
				MarkdownDescription: "Start of the validity period, as a unix timestamp. Null while the application " +
					"is pending or failed.",
				Computed: true,
			},
			"expire_time": schema.Int64Attribute{
				MarkdownDescription: "End of the validity period, as a unix timestamp. Null while the application " +
					"is pending or failed.",
				Computed: true,
			},
			"referenced_count": schema.Int64Attribute{
				MarkdownDescription: "Number of times the certificate is referenced by policy rules.",
				Computed:            true,
			},
			"renewal_status": schema.StringAttribute{
				MarkdownDescription: "Renewal status evaluated by the platform, one of `waiting`, `renewing`, " +
					"`failed`, `unneeded`, `superseded` or `unsupported`. Always `unsupported` for uploaded " +
					"certificates.",
				Computed: true,
			},
			"certificate_ecc": schema.StringAttribute{
				MarkdownDescription: "PEM content of the ECC certificate, when one was issued alongside the " +
					"primary certificate.",
				Computed: true,
			},
			"managed_by": schema.StringAttribute{
				MarkdownDescription: "Identifier of the external platform that manages this certificate. Setting " +
					"an empty string clears the value; removing the attribute keeps the current value.",
				Optional: true,
				Computed: true,
			},
			"external_ref": schema.StringAttribute{
				MarkdownDescription: "UUID of the corresponding object on the managing platform, lowercase. " +
					"Setting an empty string clears the value; removing the attribute keeps the current value.",
				Optional: true,
				Computed: true,
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Creation timestamp of the certificate.",
				Computed:            true,
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "Last update timestamp of the certificate.",
				Computed:            true,
			},
		},
	}
}

// Configure receives the API client built by the provider.
func (r *certificateResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// Create uploads the certificate or starts the application and reads it back
// for canonical state.
func (r *certificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan certificateModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	// certificate is computed, so an application leaves it unknown in the plan
	// rather than null and only a known value means the user set content.
	upload := (!plan.Certificate.IsNull() && !plan.Certificate.IsUnknown()) ||
		(!plan.PrivateKey.IsNull() && !plan.PrivateKey.IsUnknown())
	apply := !plan.Domain.IsNull() && !plan.Domain.IsUnknown()

	switch {
	case upload && apply:
		resp.Diagnostics.AddError(
			"Conflicting certificate attributes",
			"Set either certificate and private_key to upload a certificate, or domain to apply for one, "+
				"but not both.",
		)

		return
	case !upload && !apply:
		resp.Diagnostics.AddError(
			"Missing certificate attributes",
			"Set certificate and private_key to upload a certificate, or domain to apply for one.",
		)

		return
	}

	request := createCertificateRequest{
		ManagedBy:   stringPtrFromModel(plan.ManagedBy),
		ExternalRef: stringPtrFromModel(plan.ExternalRef),
	}

	if upload {
		if plan.Certificate.IsNull() || plan.PrivateKey.IsNull() {
			resp.Diagnostics.AddError(
				"Incomplete upload",
				"Uploading a certificate requires both certificate and private_key.",
			)

			return
		}

		if plan.Name.IsNull() || plan.Name.IsUnknown() {
			resp.Diagnostics.AddError(
				"Missing certificate name",
				"Uploading a certificate requires name.",
			)

			return
		}

		request.Type = "upload"
		request.Name = plan.Name.ValueString()
		request.Certificate = plan.Certificate.ValueString()
		request.PrivateKey = plan.PrivateKey.ValueString()
	} else {
		request.Type = "application"
		request.Domain = plan.Domain.ValueString()
	}

	entity, err := r.client.createCertificate(ctx, request)

	if err != nil {
		resp.Diagnostics.AddError("Error creating certificate", err.Error())

		return
	}

	// The create response omits the renewal status and the DCV delegation,
	// so read the certificate back for canonical state. On read failure the
	// create response is used as a fallback.
	if readBack, readErr := r.client.getCertificate(ctx, entity.UUID); readErr == nil && readBack != nil {
		entity = readBack
	}

	plan.applyEntity(ctx, entity)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read refreshes the state from the API. A missing certificate is removed
// from state.
func (r *certificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state certificateModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	entity, err := r.client.getCertificate(ctx, state.UUID.ValueString())

	if err != nil {
		resp.Diagnostics.AddError("Error reading certificate", err.Error())

		return
	}

	if entity == nil {
		resp.State.RemoveResource(ctx)

		return
	}

	state.applyEntity(ctx, entity)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update applies the changed attributes. The API keeps omitted fields, so
// unchanged certificate content is left out, application certificates carry
// no replaceable content, and the ownership fields follow the empty string
// clears, omit keeps convention.
func (r *certificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan certificateModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

	if resp.Diagnostics.HasError() {
		return
	}

	var state certificateModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	request := updateCertificateRequest{}

	if !plan.Name.IsNull() && !plan.Name.IsUnknown() {
		request.Name = plan.Name.ValueString()
	} else {
		request.Name = state.Name.ValueString()
	}

	certificateSet := !plan.Certificate.IsNull() && !plan.Certificate.IsUnknown()
	privateKeySet := !plan.PrivateKey.IsNull() && !plan.PrivateKey.IsUnknown()

	if certificateSet && privateKeySet &&
		(!plan.Certificate.Equal(state.Certificate) || !plan.PrivateKey.Equal(state.PrivateKey)) {
		request.Certificate = plan.Certificate.ValueStringPointer()
		request.PrivateKey = plan.PrivateKey.ValueStringPointer()
	}

	if !plan.ManagedBy.IsNull() && !plan.ManagedBy.IsUnknown() {
		managedBy := plan.ManagedBy.ValueString()
		request.ManagedBy = &managedBy
	}

	if !plan.ExternalRef.IsNull() && !plan.ExternalRef.IsUnknown() {
		externalRef := plan.ExternalRef.ValueString()
		request.ExternalRef = &externalRef
	}

	entity, err := r.client.updateCertificate(ctx, state.UUID.ValueString(), request)

	if err != nil {
		resp.Diagnostics.AddError("Error updating certificate", err.Error())

		return
	}

	if readBack, readErr := r.client.getCertificate(ctx, entity.UUID); readErr == nil && readBack != nil {
		entity = readBack
	}

	plan.applyEntity(ctx, entity)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete removes the certificate.
func (r *certificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state certificateModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.deleteCertificate(ctx, state.UUID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting certificate", err.Error())
	}
}

// ImportState imports a certificate by its uuid. The API never echoes the
// request domain back, so an application certificate's domain is restored
// from the server-derived name, which joins the requested domains with a
// comma and a space. Keep the configuration domains in the same order to
// avoid a replacement plan after the import.
func (r *certificateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var state certificateModel

	state.UUID = types.StringValue(req.ID)

	entity, err := r.client.getCertificate(ctx, req.ID)

	if err != nil {
		resp.Diagnostics.AddError("Error importing certificate", err.Error())

		return
	}

	if entity == nil {
		resp.Diagnostics.AddError(
			"Certificate not found",
			"No certificate with uuid "+req.ID+" exists.",
		)

		return
	}

	state.applyEntity(ctx, entity)

	if entity.Type == "application" && entity.Name != "" {
		state.Domain = types.StringValue(strings.ReplaceAll(entity.Name, ", ", ","))
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// applyEntity copies the API entity into the model. The private key never
// comes back from the API and the request domain is not echoed back, so both
// are left untouched.
func (m *certificateModel) applyEntity(ctx context.Context, entity *certificateEntity) {
	m.UUID = types.StringValue(entity.UUID)
	m.Name = stringOrNull(entity.Name)

	// An upload keeps the content the user configured; only an application has
	// the platform fill the certificate in once it is issued, and an import has
	// no configured value to keep.
	if entity.Type == "application" || m.Certificate.IsNull() || m.Certificate.IsUnknown() {
		m.Certificate = stringOrNull(entity.Certificate)
	}
	m.Type = types.StringValue(entity.Type)
	m.OrderType = stringOrNull(entity.OrderType)
	m.OrderStatus = stringOrNull(entity.OrderStatus)
	m.DCVDelegation = dcvDelegationObject(ctx, entity.DCVDelegation)
	m.ReferencedCount = types.Int64Value(entity.ReferencedCount)
	m.RenewalStatus = stringPtrOrNull(entity.RenewalStatus)
	m.CertificateECC = stringOrNull(entity.CertificateECC)
	m.ManagedBy = ownershipOrNull(entity.ManagedBy, m.ManagedBy)
	m.ExternalRef = ownershipOrNull(entity.ExternalRef, m.ExternalRef)

	if len(entity.SubjectNames) > 0 {
		// The API does not guarantee SAN ordering between reads; sorting keeps
		// the state stable so refreshes do not report a spurious update.
		subjectNames := make([]string, len(entity.SubjectNames))
		copy(subjectNames, entity.SubjectNames)
		sort.Strings(subjectNames)

		list, diags := types.ListValueFrom(ctx, types.StringType, subjectNames)
		m.SubjectNames = list

		if diags.HasError() {
			m.SubjectNames = types.ListNull(types.StringType)
		}
	} else {
		m.SubjectNames = types.ListNull(types.StringType)
	}

	m.Issuer = certificateIssuerObject(ctx, entity.Issuer)
	m.Subject = certificateSubjectObject(ctx, entity.Subject)
	m.IssueTime = positiveInt64OrNull(entity.IssueTime)
	m.ExpireTime = positiveInt64OrNull(entity.ExpireTime)
	m.CreatedAt = stringOrNull(entity.CreatedAt)
	m.UpdatedAt = stringOrNull(entity.UpdatedAt)
}

// certificateIssuerObject converts the API issuer into an object value.
func certificateIssuerObject(ctx context.Context, issuer *certificateIssuer) types.Object {
	if issuer == nil {
		return types.ObjectNull(certificateIssuerAttrTypes)
	}

	value, diags := types.ObjectValueFrom(ctx, certificateIssuerAttrTypes, &certificateIssuerAttrs{
		Country:          stringPtrOrNull(issuer.Country),
		Organization:     stringPtrOrNull(issuer.Organization),
		OrganizationUnit: stringPtrOrNull(issuer.OrganizationUnit),
		CommonName:       stringPtrOrNull(issuer.CommonName),
	})

	if diags.HasError() {
		return types.ObjectNull(certificateIssuerAttrTypes)
	}

	return value
}

// certificateSubjectObject converts the API subject into an object value.
func certificateSubjectObject(ctx context.Context, subject *certificateSubject) types.Object {
	if subject == nil {
		return types.ObjectNull(certificateSubjectAttrTypes)
	}

	value, diags := types.ObjectValueFrom(ctx, certificateSubjectAttrTypes, &certificateSubjectAttrs{
		CommonName:       stringPtrOrNull(subject.CommonName),
		Organization:     stringPtrOrNull(subject.Organization),
		OrganizationUnit: stringPtrOrNull(subject.OrganizationUnit),
	})

	if diags.HasError() {
		return types.ObjectNull(certificateSubjectAttrTypes)
	}

	return value
}

// dcvDelegationObject converts the API DCV delegation into an object value.
func dcvDelegationObject(ctx context.Context, delegation *dcvDelegation) types.Object {
	if delegation == nil {
		return types.ObjectNull(certificateDCVAttrTypes)
	}

	value, diags := types.ObjectValueFrom(ctx, certificateDCVAttrTypes, &certificateDCVAttrs{
		UUID:        stringOrNull(delegation.UUID),
		CNAME:       stringOrNull(delegation.CNAME),
		CNAMETarget: stringOrNull(delegation.CNAMETarget),
		Status:      stringOrNull(delegation.Status),
		Zone:        stringOrNull(delegation.Zone),
	})

	if diags.HasError() {
		return types.ObjectNull(certificateDCVAttrTypes)
	}

	return value
}

// certificateIssuerAttrs carries the issuer object attribute values.
type certificateIssuerAttrs struct {
	Country          types.String `tfsdk:"country"`
	Organization     types.String `tfsdk:"organization"`
	OrganizationUnit types.String `tfsdk:"organization_unit"`
	CommonName       types.String `tfsdk:"common_name"`
}

// certificateSubjectAttrs carries the subject object attribute values.
type certificateSubjectAttrs struct {
	CommonName       types.String `tfsdk:"common_name"`
	Organization     types.String `tfsdk:"organization"`
	OrganizationUnit types.String `tfsdk:"organization_unit"`
}

// certificateDCVAttrs carries the dcv_delegation object attribute values.
type certificateDCVAttrs struct {
	UUID        types.String `tfsdk:"uuid"`
	CNAME       types.String `tfsdk:"cname"`
	CNAMETarget types.String `tfsdk:"cname_target"`
	Status      types.String `tfsdk:"status"`
	Zone        types.String `tfsdk:"zone"`
}

// stringPtrFromModel maps a null or unknown model string to a nil pointer and
// every other value to a pointer of its value.
func stringPtrFromModel(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	valueString := value.ValueString()

	return &valueString
}

// ownershipOrNull maps an absent ownership field to a null value, but keeps
// an explicitly configured empty string. The API omits cleared ownership
// fields from responses, and keeping the empty string matches the
// configuration that cleared the value.
func ownershipOrNull(entity *string, previous types.String) types.String {
	if entity != nil {
		return types.StringValue(*entity)
	}

	if !previous.IsNull() && !previous.IsUnknown() && previous.ValueString() == "" {
		return previous
	}

	return types.StringNull()
}

// positiveInt64OrNull maps absent or placeholder-zero API integers, such as
// the validity timestamps of a pending application, to null values.
func positiveInt64OrNull(value *int64) types.Int64 {
	if value == nil || *value <= 0 {
		return types.Int64Null()
	}

	return types.Int64Value(*value)
}
