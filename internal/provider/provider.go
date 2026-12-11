// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure AxisNowProvider satisfies various provider interfaces.
var _ provider.Provider = &axisnowProvider{}
var _ provider.ProviderWithFunctions = &axisnowProvider{}
var _ provider.ProviderWithEphemeralResources = &axisnowProvider{}
var _ provider.ProviderWithActions = &axisnowProvider{}

// axisnowProvider defines the provider implementation.
type axisnowProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
}

// axisnowProviderModel describes the provider data model.
type axisnowProviderModel struct {
	APIToken   types.String `tfsdk:"api_token"`
	APIBaseURL types.String `tfsdk:"api_base_url"`
}

// Metadata returns the provider type name and version.
func (p *axisnowProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "axisnow"
	resp.Version = p.version
}

// Schema defines the provider schema.
func (p *axisnowProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Terraform provider for AxisNow tenant resources, using the AxisNow client API.",
		Attributes: map[string]schema.Attribute{
			"api_token": schema.StringAttribute{
				MarkdownDescription: "Bearer token used to authenticate against the AxisNow client API. May also be set through the AXISNOW_API_TOKEN environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
			"api_base_url": schema.StringAttribute{
				MarkdownDescription: "Base URL of the AxisNow client API. Defaults to `https://api.axisnow.io/client/v1`.",
				Optional:            true,
			},
		},
	}
}

// Configure builds the API client and injects it into resources and data
// sources.
func (p *axisnowProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data axisnowProviderModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	token := ""

	if !data.APIToken.IsNull() {
		token = data.APIToken.ValueString()
	}

	if token == "" {
		token = os.Getenv("AXISNOW_API_TOKEN")
	}

	if token == "" {
		resp.Diagnostics.AddError(
			"Missing AxisNow API token",
			"Set the api_token provider attribute or the AXISNOW_API_TOKEN environment variable.",
		)

		return
	}

	baseURL := defaultAPIBaseURL

	if !data.APIBaseURL.IsNull() {
		baseURL = data.APIBaseURL.ValueString()
	}

	client := newAPIClient(baseURL, token)
	resp.DataSourceData = client
	resp.ResourceData = client
}

// Resources returns the resources implemented by this provider.
func (p *axisnowProvider) Resources(ctx context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewSubscriptionResource,
		NewOriginObjectResource,
		NewCertificateResource,
		NewEndpointResource,
	}
}

// EphemeralResources returns the ephemeral resources implemented by this provider.
func (p *axisnowProvider) EphemeralResources(ctx context.Context) []func() ephemeral.EphemeralResource {
	return []func() ephemeral.EphemeralResource{}
}

// DataSources returns the data sources implemented by this provider.
func (p *axisnowProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewOriginObjectsDataSource,
		NewCertificatesDataSource,
		NewEndpointsDataSource,
	}
}

// Functions returns the provider-defined functions.
func (p *axisnowProvider) Functions(ctx context.Context) []func() function.Function {
	return []func() function.Function{}
}

// Actions returns the provider-defined actions.
func (p *axisnowProvider) Actions(ctx context.Context) []func() action.Action {
	return []func() action.Action{}
}

// New returns a function that builds a new provider instance.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &axisnowProvider{
			version: version,
		}
	}
}
