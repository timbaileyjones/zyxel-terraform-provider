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

var _ resource.Resource = &TimezoneResource{}
var _ resource.ResourceWithConfigure = &TimezoneResource{}
var _ resource.ResourceWithImportState = &TimezoneResource{}

// TimezoneResource manages `time timezone` / `time daylight-saving-time`.
type TimezoneResource struct {
	registry *zyxelclient.Registry
}

// NewTimezoneResource is the resource constructor.
func NewTimezoneResource() resource.Resource { return &TimezoneResource{} }

// Metadata sets the Terraform type name.
func (r *TimezoneResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_timezone"
}

type timezoneModel struct {
	ID             types.String `tfsdk:"id"`
	Device         types.String `tfsdk:"device"`
	Offset         types.Int64  `tfsdk:"offset"`
	DaylightSaving types.Bool   `tfsdk:"daylight_saving"`
}

// Schema defines the resource attributes and blocks.
func (r *TimezoneResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages the switch clock's UTC offset (`time timezone`, e.g. `-500` for UTC−5) and daylight-saving enable flag. Start/end dates are not managed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Same as `device`.",
			},
			"device": schema.StringAttribute{
				Required:    true,
				Description: "Name of a `device {}` block configured on the provider.",
			},
			"offset": schema.Int64Attribute{
				Required:    true,
				Description: "UTC offset in ZyNOS form: hours×100, so `-500` is UTC−5 and `-630` is UTC−6:30. Range −1200 to 1200.",
			},
			"daylight_saving": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Whether `time daylight-saving-time` is enabled. Defaults to false.",
			},
		},
	}
}

// Configure receives the shared *zyxelclient.Registry from the provider.
func (r *TimezoneResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// Create writes the planned configuration to the device.
func (r *TimezoneResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan timezoneModel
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

// Read refreshes state from the device.
func (r *TimezoneResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state timezoneModel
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
	offset, ok := zyxelclient.GetTimezoneOffset(config)
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}
	state.Offset = types.Int64Value(int64(offset))
	state.DaylightSaving = types.BoolValue(zyxelclient.DaylightSavingEnabled(config))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the planned configuration to the device.
func (r *TimezoneResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan timezoneModel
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

// Delete removes this resource's directives from the device.
func (r *TimezoneResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state timezoneModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client, err := r.registry.Get(state.Device.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unknown device", err.Error())
		return
	}
	_, err = client.UpdateConfig(func(config []byte) ([]byte, error) {
		return zyxelclient.RemoveTimezone(config), nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to write switch configuration", err.Error())
	}
}

// ImportState treats the import ID as documented on the resource.
func (r *TimezoneResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("device"), req, resp)
}

func (r *TimezoneResource) applyAndRead(_ context.Context, plan *timezoneModel, diags *diag.Diagnostics) {
	offset := plan.Offset.ValueInt64()
	if offset < -1200 || offset > 1200 {
		diags.AddAttributeError(path.Root("offset"), "Invalid timezone offset", "offset must be between -1200 and 1200 (ZyNOS hours×100 form).")
		return
	}
	dst := false
	if !plan.DaylightSaving.IsNull() && !plan.DaylightSaving.IsUnknown() {
		dst = plan.DaylightSaving.ValueBool()
	}
	client, err := r.registry.Get(plan.Device.ValueString())
	if err != nil {
		diags.AddError("Unknown device", err.Error())
		return
	}
	confirmed, err := client.UpdateConfig(func(config []byte) ([]byte, error) {
		return zyxelclient.SetTimezone(config, int(offset), dst), nil
	})
	if err != nil {
		diags.AddError("Failed to write switch configuration", err.Error())
		return
	}
	got, ok := zyxelclient.GetTimezoneOffset(confirmed)
	if !ok {
		diags.AddError("Timezone did not take effect", "Wrote time timezone but it was not present when reading the configuration back.")
		return
	}
	plan.ID = plan.Device
	plan.Offset = types.Int64Value(int64(got))
	plan.DaylightSaving = types.BoolValue(zyxelclient.DaylightSavingEnabled(confirmed))
}
