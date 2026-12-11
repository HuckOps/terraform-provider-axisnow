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
	_ datasource.DataSource              = &certificatesDataSource{}
	_ datasource.DataSourceWithConfigure = &certificatesDataSource{}
)

// NewCertificatesDataSource returns a new certificates data source.
func NewCertificatesDataSource() datasource.DataSource {
	return &certificatesDataSource{}
}

// certificatesDataSource fetches certificates by uuid through the
// POST /certificates/filter endpoint.
type certificatesDataSource struct {
	client *apiClient
}

// certificatesDataSourceModel describes the data source data model.
type certificatesDataSourceModel struct {
	CertificateUUIDs []string           `tfsdk:"certificate_uuids"`
	Certificates     []certificateModel `tfsdk:"certificates"`
}

// Metadata returns the full data source type name.
func (d *certificatesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_certificates"
}

// Schema defines the data source schema.
func (d *certificatesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	issuerAttributes := func() map[string]schema.Attribute {
		return map[string]schema.Attribute{
			"country": schema.StringAttribute{
				MarkdownDescription: "Country of the issuer.",
				Computed:            true,
			},
			"organization": schema.StringAttribute{
				MarkdownDescription: "Organization of the issuer.",
				Computed:            true,
			},
			"organization_unit": schema.StringAttribute{
				MarkdownDescription: "Organization unit of the issuer.",
				Computed:            true,
			},
			"common_name": schema.StringAttribute{
				MarkdownDescription: "Common name of the issuer.",
				Computed:            true,
			},
		}
	}

	subjectAttributes := func() map[string]schema.Attribute {
		return map[string]schema.Attribute{
			"common_name": schema.StringAttribute{
				MarkdownDescription: "Common name of the subject.",
				Computed:            true,
			},
			"organization": schema.StringAttribute{
				MarkdownDescription: "Organization of the subject.",
				Computed:            true,
			},
			"organization_unit": schema.StringAttribute{
				MarkdownDescription: "Organization unit of the subject.",
				Computed:            true,
			},
		}
	}

	certificateAttributes := func() map[string]schema.Attribute {
		return map[string]schema.Attribute{
			"uuid": schema.StringAttribute{
				MarkdownDescription: "UUID of the certificate.",
				Computed:            true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Custom name of the certificate.",
				Computed:            true,
			},
			"certificate": schema.StringAttribute{
				MarkdownDescription: "PEM content of the certificate, including intermediate certificates.",
				Computed:            true,
			},
			"private_key": schema.StringAttribute{
				MarkdownDescription: "Always null: the API never returns private keys.",
				Computed:            true,
				Sensitive:           true,
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "Type of the certificate, `upload` or `application`.",
				Computed:            true,
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "Null in filter results: the API does not echo the requested domains back.",
				Computed:            true,
			},
			"subject_names": schema.ListAttribute{
				MarkdownDescription: "Domains of the certificate, from the Subject Alternative Name or the " +
					"requested domains while the application is pending.",
				Computed:    true,
				ElementType: types.StringType,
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
				MarkdownDescription: "DNS validation record of an application certificate, with `uuid`, `cname`, " +
					"`cname_target`, `status` and `zone`. Null for uploads and while no record exists yet.",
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
						MarkdownDescription: "Stored validation status of the record.",
						Computed:            true,
					},
					"zone": schema.StringAttribute{
						MarkdownDescription: "DNS zone the record belongs to.",
						Computed:            true,
					},
				},
			},
			"issuer": schema.SingleNestedAttribute{
				MarkdownDescription: "Issuer of the certificate. Null while the application is pending or failed.",
				Computed:            true,
				Attributes:          issuerAttributes(),
			},
			"subject": schema.SingleNestedAttribute{
				MarkdownDescription: "Holder of the certificate.",
				Computed:            true,
				Attributes:          subjectAttributes(),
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
					"`failed`, `unneeded`, `superseded` or `unsupported`.",
				Computed: true,
			},
			"certificate_ecc": schema.StringAttribute{
				MarkdownDescription: "PEM content of the ECC certificate, when one was issued alongside the " +
					"primary certificate.",
				Computed: true,
			},
			"managed_by": schema.StringAttribute{
				MarkdownDescription: "Identifier of the external platform that manages this certificate, if set.",
				Computed:            true,
			},
			"external_ref": schema.StringAttribute{
				MarkdownDescription: "UUID of the corresponding object on the managing platform, if set.",
				Computed:            true,
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Creation timestamp of the certificate.",
				Computed:            true,
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "Last update timestamp of the certificate.",
				Computed:            true,
			},
		}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Fetches one or more certificates by uuid through the certificates filter endpoint.",
		Attributes: map[string]schema.Attribute{
			"certificate_uuids": schema.ListAttribute{
				MarkdownDescription: "UUIDs of the certificates to fetch.",
				Required:            true,
				ElementType:         types.StringType,
			},
			"certificates": schema.ListNestedAttribute{
				MarkdownDescription: "List of matching certificates.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: certificateAttributes(),
				},
			},
		},
	}
}

// Configure receives the API client built by the provider.
func (d *certificatesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

// Read fetches the certificates matching the configured uuids.
func (d *certificatesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config certificatesDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)

	if resp.Diagnostics.HasError() {
		return
	}

	entities, _, err := d.client.filterCertificates(ctx, config.CertificateUUIDs, 1, int64(len(config.CertificateUUIDs)))

	if err != nil {
		resp.Diagnostics.AddError("Error filtering certificates", err.Error())

		return
	}

	certificates := make([]certificateModel, 0, len(entities))

	for i := range entities {
		var certificate certificateModel

		certificate.applyEntity(ctx, &entities[i])
		certificates = append(certificates, certificate)
	}

	config.Certificates = certificates

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
