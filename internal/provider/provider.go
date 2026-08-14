// Package provider implements the Terraform provider for Zyxel XMG1915-
// family managed switches.
package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/timbaileyjones/terraform-provider-zyxel/internal/zyxelclient"
)

var _ provider.Provider = &ZyxelProvider{}

// ZyxelProvider is the top-level Terraform provider implementation.
type ZyxelProvider struct {
	// version is injected by main.go at build time; "dev" for local builds.
	version string
}

// New returns a provider constructor, the shape providerserver.Serve
// expects.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &ZyxelProvider{version: version}
	}
}

// Metadata sets the provider type name to "zyxel".
func (p *ZyxelProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "zyxel"
	resp.Version = p.version
}

// deviceModel mirrors one `device {}` block in the provider config.
type deviceModel struct {
	Name     types.String `tfsdk:"name"`
	Host     types.String `tfsdk:"host"`
	Port     types.Int64  `tfsdk:"port"`
	Username types.String `tfsdk:"username"`
	Password types.String `tfsdk:"password"`
}

// zyxelProviderModel mirrors the whole provider config block.
type zyxelProviderModel struct {
	Devices []deviceModel `tfsdk:"device"`
}

// Schema defines the provider's device {} block.
func (p *ZyxelProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages Zyxel XMG1915-family (and similar 1915-series) switches over SSH/SFTP. Early versions are experimental; do not point this at a switch in the path to your ISP router until you have a spare lab device.",
		Blocks: map[string]schema.Block{
			"device": schema.ListNestedBlock{
				Description: "One managed switch. Declare one block per switch; resources and data sources address a switch by its `name` here.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Required:    true,
							Description: "Unique name used by resources/data sources to select this switch (e.g. `device = \"closet_switch\"`). Not sent to the device.",
						},
						"host": schema.StringAttribute{
							Required:    true,
							Description: "IP address or hostname of the switch's management interface.",
						},
						"port": schema.Int64Attribute{
							Optional:    true,
							Description: "SSH/SFTP port. Defaults to 22.",
						},
						"username": schema.StringAttribute{
							Required:    true,
							Description: "Login username (the switch's `admin` account or another configured login account).",
						},
						"password": schema.StringAttribute{
							Required:    true,
							Sensitive:   true,
							Description: "Login password. Marked sensitive so Terraform redacts it from CLI/log output -- this does not encrypt terraform.tfstate itself; use an encrypted state backend for that.",
						},
					},
				},
			},
		},
	}
}

// Configure validates the configured device {} blocks and builds the
// zyxelclient.Registry shared with every resource and data source.
func (p *ZyxelProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data zyxelProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	seen := make(map[string]struct{}, len(data.Devices))
	devices := make([]zyxelclient.DeviceConfig, 0, len(data.Devices))
	for i, d := range data.Devices {
		name := d.Name.ValueString()
		if name == "" {
			resp.Diagnostics.AddAttributeError(
				path.Root("device").AtListIndex(i).AtName("name"),
				"Missing device name",
				"Each device block must have a non-empty name.",
			)
			continue
		}
		if _, dup := seen[name]; dup {
			resp.Diagnostics.AddAttributeError(
				path.Root("device").AtListIndex(i).AtName("name"),
				"Duplicate device name",
				fmt.Sprintf("Device name %q is used by more than one device block; names must be unique.", name),
			)
			continue
		}
		seen[name] = struct{}{}

		devices = append(devices, zyxelclient.DeviceConfig{
			Name:     name,
			Host:     d.Host.ValueString(),
			Port:     d.Port.ValueInt64(),
			Username: d.Username.ValueString(),
			Password: d.Password.ValueString(),
		})
	}

	if resp.Diagnostics.HasError() {
		return
	}

	registry := zyxelclient.NewRegistry(devices)
	resp.DataSourceData = registry
	resp.ResourceData = registry
}

// Resources lists the provider's managed resources.
func (p *ZyxelProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewNTPResource,
		NewTimezoneResource,
		NewHostnameResource,
		NewSNMPResource,
		NewSyslogResource,
		NewVLANResource,
	}
}

// DataSources lists the provider's data sources.
func (p *ZyxelProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewSystemInfoDataSource,
	}
}
