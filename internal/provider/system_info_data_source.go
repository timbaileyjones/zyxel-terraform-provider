package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/timbaileyjones/terraform-provider-zyxel/internal/zyxelclient"
)

var _ datasource.DataSource = &SystemInfoDataSource{}
var _ datasource.DataSourceWithConfigure = &SystemInfoDataSource{}

// SystemInfoDataSource implements the zyxel_system_info data source.
type SystemInfoDataSource struct {
	registry *zyxelclient.Registry
}

// NewSystemInfoDataSource is the datasource.DataSource constructor
// registered with the provider.
func NewSystemInfoDataSource() datasource.DataSource {
	return &SystemInfoDataSource{}
}

// Metadata sets the data source type name to "zyxel_system_info".
func (d *SystemInfoDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system_info"
}

type systemInfoModel struct {
	Device          types.String `tfsdk:"device"`
	ProductModel    types.String `tfsdk:"product_model"`
	SystemName      types.String `tfsdk:"system_name"`
	FirmwareVersion types.String `tfsdk:"firmware_version"`
	HardwareVersion types.String `tfsdk:"hardware_version"`
	SerialNumber    types.String `tfsdk:"serial_number"`
	MACAddress      types.String `tfsdk:"mac_address"`
}

// Schema defines the zyxel_system_info data source's attributes.
func (d *SystemInfoDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads identifying information from a switch via `show system-information`.",
		Attributes: map[string]schema.Attribute{
			"device": schema.StringAttribute{
				Required:    true,
				Description: "Name of a `device {}` block configured on the provider.",
			},
			"product_model": schema.StringAttribute{
				Computed:    true,
				Description: "Device model, e.g. XMG1915-18EP.",
			},
			"system_name": schema.StringAttribute{
				Computed: true,
			},
			"firmware_version": schema.StringAttribute{
				Computed: true,
			},
			"hardware_version": schema.StringAttribute{
				Computed: true,
			},
			"serial_number": schema.StringAttribute{
				Computed: true,
			},
			"mac_address": schema.StringAttribute{
				Computed: true,
			},
		},
	}
}

// Configure receives the shared *zyxelclient.Registry from the provider.
func (d *SystemInfoDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	registry, ok := req.ProviderData.(*zyxelclient.Registry)
	if !ok {
		resp.Diagnostics.AddError("Unexpected data source configure type", fmt.Sprintf("Expected *zyxelclient.Registry, got: %T", req.ProviderData))
		return
	}
	d.registry = registry
}

// Read fetches system information from the device via `show
// system-information`.
func (d *SystemInfoDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data systemInfoModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client, err := d.registry.Get(data.Device.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unknown device", err.Error())
		return
	}

	info, err := client.GetSystemInfo()
	if err != nil {
		resp.Diagnostics.AddError("Failed to read system information", err.Error())
		return
	}

	data.ProductModel = types.StringValue(info.ProductModel)
	data.SystemName = types.StringValue(info.SystemName)
	data.FirmwareVersion = types.StringValue(info.FirmwareVersion)
	data.HardwareVersion = types.StringValue(info.HardwareVersion)
	data.SerialNumber = types.StringValue(info.SerialNumber)
	data.MACAddress = types.StringValue(info.MACAddress)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
