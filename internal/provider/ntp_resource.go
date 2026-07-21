package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/timbaileyjones/terraform-provider-zyxel/internal/zyxelclient"
)

var _ resource.Resource = &NTPResource{}
var _ resource.ResourceWithConfigure = &NTPResource{}
var _ resource.ResourceWithImportState = &NTPResource{}

// NTPResource implements the zyxel_ntp resource: a per-device singleton
// (one instance manages the one NTP configuration a switch has), not a
// collection of NTP settings.
type NTPResource struct {
	registry *zyxelclient.Registry
}

// NewNTPResource is the resource.Resource constructor registered with the
// provider.
func NewNTPResource() resource.Resource {
	return &NTPResource{}
}

// Metadata sets the resource type name to "zyxel_ntp".
func (r *NTPResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ntp"
}

type ntpModel struct {
	ID      types.String `tfsdk:"id"`
	Device  types.String `tfsdk:"device"`
	Servers types.List   `tfsdk:"servers"`
}

// Schema defines the zyxel_ntp resource's attributes.
func (r *NTPResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages NTP time synchronization on a Zyxel switch (the `timesync server ...` / `timesync ntp` config directives).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Same as `device` -- this resource manages a single, per-device NTP configuration, not a collection.",
			},
			"device": schema.StringAttribute{
				Required:    true,
				Description: "Name of a `device {}` block configured on the provider.",
			},
			"servers": schema.ListAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "NTP server hostnames/IPs, in the order they should appear on the switch.",
			},
		},
	}
}

// Configure receives the shared *zyxelclient.Registry from the provider.
func (r *NTPResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	registry, ok := req.ProviderData.(*zyxelclient.Registry)
	if !ok {
		resp.Diagnostics.AddError("Unexpected resource configure type", fmt.Sprintf("Expected *zyxelclient.Registry, got: %T", req.ProviderData))
		return
	}
	r.registry = registry
}

// Create writes the planned NTP servers to the device and reads them back
// into state.
func (r *NTPResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ntpModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	r.applyAndRead(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read refreshes state from the device's current timesync directives.
func (r *NTPResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ntpModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client, err := r.registry.Get(state.Device.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unknown device", err.Error())
		return
	}

	config, err := client.GetConfig()
	if err != nil {
		resp.Diagnostics.AddError("Failed to read switch configuration", err.Error())
		return
	}

	servers, present := zyxelclient.GetTimesyncServers(config)
	if !present {
		// Directive is gone from the device (e.g. changed out-of-band) --
		// tell Terraform this resource no longer exists so it plans a
		// recreate instead of erroring.
		resp.State.RemoveResource(ctx)
		return
	}

	listVal, diags := types.ListValueFrom(ctx, types.StringType, servers)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.Servers = listVal

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the plan's new NTP servers to the device and reads them
// back into state, same as Create.
func (r *NTPResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ntpModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	r.applyAndRead(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete removes the timesync directives from the device's config.
func (r *NTPResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ntpModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client, err := r.registry.Get(state.Device.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unknown device", err.Error())
		return
	}

	config, err := client.GetConfig()
	if err != nil {
		resp.Diagnostics.AddError("Failed to read switch configuration", err.Error())
		return
	}

	updated := zyxelclient.RemoveTimesync(config)
	if err := client.PutConfig(updated); err != nil {
		resp.Diagnostics.AddError("Failed to write switch configuration", err.Error())
		return
	}
}

// ImportState treats the import ID as the device name, e.g.
// `terraform import zyxel_ntp.example closet_switch`.
func (r *NTPResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("device"), req, resp)
}

// applyAndRead writes the plan's desired servers to the device, then reads
// the result back so state reflects exactly what the device now reports
// rather than blindly trusting the plan -- consistent with the write-path
// validation documented in ZYXEL_CLI_OVERVIEW.md §5 (the device re-
// serializes on write, so what we wrote isn't necessarily byte-identical to
// what's actually there afterward).
func (r *NTPResource) applyAndRead(ctx context.Context, plan *ntpModel, diags *diag.Diagnostics) {
	client, err := r.registry.Get(plan.Device.ValueString())
	if err != nil {
		diags.AddError("Unknown device", err.Error())
		return
	}

	var servers []string
	diags.Append(plan.Servers.ElementsAs(ctx, &servers, false)...)
	if diags.HasError() {
		return
	}

	config, err := client.GetConfig()
	if err != nil {
		diags.AddError("Failed to read switch configuration", err.Error())
		return
	}

	updated := zyxelclient.SetTimesyncServers(config, servers)
	if err := client.PutConfig(updated); err != nil {
		diags.AddError("Failed to write switch configuration", err.Error())
		return
	}

	confirmed, err := client.GetConfig()
	if err != nil {
		diags.AddError("Failed to verify switch configuration after write", err.Error())
		return
	}

	actualServers, present := zyxelclient.GetTimesyncServers(confirmed)
	if !present {
		diags.AddError("NTP configuration did not take effect", "Wrote timesync directives but they were not present when reading the configuration back.")
		return
	}

	listVal, valueDiags := types.ListValueFrom(ctx, types.StringType, actualServers)
	diags.Append(valueDiags...)
	if diags.HasError() {
		return
	}

	plan.ID = plan.Device
	plan.Servers = listVal
}
