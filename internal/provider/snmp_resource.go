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

var _ resource.Resource = &SNMPResource{}
var _ resource.ResourceWithConfigure = &SNMPResource{}
var _ resource.ResourceWithImportState = &SNMPResource{}

// SNMPResource manages whether SNMP management is allowed (`service-control snmp`).
type SNMPResource struct {
	registry *zyxelclient.Registry
}

// NewSNMPResource is the resource constructor.
func NewSNMPResource() resource.Resource { return &SNMPResource{} }

// Metadata sets the Terraform type name.
func (r *SNMPResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_snmp"
}

type snmpModel struct {
	ID      types.String `tfsdk:"id"`
	Device  types.String `tfsdk:"device"`
	Enabled types.Bool   `tfsdk:"enabled"`
}

// Schema defines the resource attributes and blocks.
func (r *SNMPResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Enables or disables SNMP management on the switch (`service-control snmp` / `no service-control snmp`). Communities, traps, and SNMPv3 users are not managed yet.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Same as `device`.",
			},
			"device": schema.StringAttribute{
				Required:    true,
				Description: "Name of a `device {}` block configured on the provider.",
			},
			"enabled": schema.BoolAttribute{
				Required:    true,
				Description: "Whether SNMP management is allowed.",
			},
		},
	}
}

// Configure receives the shared *zyxelclient.Registry from the provider.
func (r *SNMPResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
func (r *SNMPResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan snmpModel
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
func (r *SNMPResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state snmpModel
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
	state.Enabled = types.BoolValue(zyxelclient.SNMPEnabled(config))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the planned configuration to the device.
func (r *SNMPResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan snmpModel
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
func (r *SNMPResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state snmpModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client, err := r.registry.Get(state.Device.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unknown device", err.Error())
		return
	}
	// Destroy leaves SNMP disabled, matching the near-default factory state
	// on the lab XMG1915 (`no service-control snmp`).
	_, err = client.UpdateConfig(func(config []byte) ([]byte, error) {
		return zyxelclient.SetSNMPEnabled(config, false), nil
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to write switch configuration", err.Error())
	}
}

// ImportState treats the import ID as documented on the resource.
func (r *SNMPResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("device"), req, resp)
}

func (r *SNMPResource) applyAndRead(_ context.Context, plan *snmpModel, diags *diag.Diagnostics) {
	client, err := r.registry.Get(plan.Device.ValueString())
	if err != nil {
		diags.AddError("Unknown device", err.Error())
		return
	}
	confirmed, err := client.UpdateConfig(func(config []byte) ([]byte, error) {
		return zyxelclient.SetSNMPEnabled(config, plan.Enabled.ValueBool()), nil
	})
	if err != nil {
		diags.AddError("Failed to write switch configuration", err.Error())
		return
	}
	plan.ID = plan.Device
	plan.Enabled = types.BoolValue(zyxelclient.SNMPEnabled(confirmed))
}
