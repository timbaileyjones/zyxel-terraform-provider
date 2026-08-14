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

var _ resource.Resource = &HostnameResource{}
var _ resource.ResourceWithConfigure = &HostnameResource{}
var _ resource.ResourceWithImportState = &HostnameResource{}

// HostnameResource manages the `hostname` config directive.
type HostnameResource struct {
	registry *zyxelclient.Registry
}

// NewHostnameResource is the resource constructor.
func NewHostnameResource() resource.Resource { return &HostnameResource{} }

// Metadata sets the Terraform type name.
func (r *HostnameResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_hostname"
}

type hostnameModel struct {
	ID     types.String `tfsdk:"id"`
	Device types.String `tfsdk:"device"`
	Name   types.String `tfsdk:"name"`
}

// Schema defines the resource attributes and blocks.
func (r *HostnameResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages the switch's `hostname` (the system name used for identification). This may be absent from `config` when left at the factory default even if `show system-information` still reports a name.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Same as `device`.",
			},
			"device": schema.StringAttribute{
				Required:    true,
				Description: "Name of a `device {}` block configured on the provider.",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Hostname, 1–64 printable characters. Spaces are allowed and will be quoted in the config file.",
			},
		},
	}
}

// Configure receives the shared *zyxelclient.Registry from the provider.
func (r *HostnameResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
func (r *HostnameResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan hostnameModel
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
func (r *HostnameResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state hostnameModel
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
	name, ok := zyxelclient.GetHostname(config)
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}
	state.Name = types.StringValue(name)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the planned configuration to the device.
func (r *HostnameResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan hostnameModel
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
func (r *HostnameResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state hostnameModel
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
		return zyxelclient.RemoveHostname(config), nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to write switch configuration", err.Error())
	}
}

// ImportState treats the import ID as documented on the resource.
func (r *HostnameResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("device"), req, resp)
}

func (r *HostnameResource) applyAndRead(_ context.Context, plan *hostnameModel, diags *diag.Diagnostics) {
	client, err := r.registry.Get(plan.Device.ValueString())
	if err != nil {
		diags.AddError("Unknown device", err.Error())
		return
	}
	confirmed, err := client.UpdateConfig(func(config []byte) ([]byte, error) {
		return zyxelclient.SetHostname(config, plan.Name.ValueString()), nil
	})
	if err != nil {
		diags.AddError("Failed to write switch configuration", err.Error())
		return
	}
	name, ok := zyxelclient.GetHostname(confirmed)
	if !ok {
		diags.AddError("Hostname did not take effect", "Wrote hostname but it was not present when reading the configuration back.")
		return
	}
	plan.ID = plan.Device
	plan.Name = types.StringValue(name)
}
