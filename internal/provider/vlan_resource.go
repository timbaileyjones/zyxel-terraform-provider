package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/timbaileyjones/terraform-provider-zyxel/internal/zyxelclient"
)

var _ resource.Resource = &VLANResource{}
var _ resource.ResourceWithConfigure = &VLANResource{}
var _ resource.ResourceWithImportState = &VLANResource{}

// VLANResource manages a spare 802.1Q VLAN's existence and name. It does
// not assign ports, change PVIDs, or touch VLAN 1 -- those operations can
// isolate a switch that sits in the path to an upstream router.
type VLANResource struct {
	registry *zyxelclient.Registry
}

// NewVLANResource is the resource constructor.
func NewVLANResource() resource.Resource { return &VLANResource{} }

// Metadata sets the Terraform type name.
func (r *VLANResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vlan"
}

type vlanModel struct {
	ID     types.String `tfsdk:"id"`
	Device types.String `tfsdk:"device"`
	VLANID types.Int64  `tfsdk:"vlan_id"`
	Name   types.String `tfsdk:"name"`
}

// Schema defines the resource attributes and blocks.
func (r *VLANResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Creates or names an 802.1Q VLAN with no port membership. VLAN 1 (the default/management VLAN) cannot be managed. Port assignment, tagging, and PVID changes are not supported yet -- those can isolate the switch from the rest of the LAN.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "`<device>:<vlan_id>`.",
			},
			"device": schema.StringAttribute{
				Required:    true,
				Description: "Name of a `device {}` block configured on the provider.",
			},
			"vlan_id": schema.Int64Attribute{
				Required: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
				Description: "VLAN ID from 2 to 4094. VLAN 1 is refused.",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "VLAN name (identification only).",
			},
		},
	}
}

// Configure receives the shared *zyxelclient.Registry from the provider.
func (r *VLANResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
func (r *VLANResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vlanModel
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
func (r *VLANResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state vlanModel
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
	v, ok := zyxelclient.GetVlan(config, int(state.VLANID.ValueInt64()))
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}
	state.Name = types.StringValue(v.Name)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update writes the planned configuration to the device.
func (r *VLANResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan vlanModel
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
func (r *VLANResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state vlanModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	client, err := r.registry.Get(state.Device.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unknown device", err.Error())
		return
	}
	id := int(state.VLANID.ValueInt64())
	_, err = client.UpdateConfig(func(config []byte) ([]byte, error) {
		return zyxelclient.RemoveVlan(config, id)
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to write switch configuration", err.Error())
	}
}

// ImportState treats the import ID as documented on the resource.
func (r *VLANResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	device, vlanID, ok := strings.Cut(req.ID, ":")
	if !ok || device == "" || vlanID == "" {
		resp.Diagnostics.AddError("Invalid import ID", "Expected `<device>:<vlan_id>`, e.g. `closet_switch:4090`.")
		return
	}
	id, err := strconv.Atoi(vlanID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", "vlan_id must be an integer.")
		return
	}
	if id == 1 {
		resp.Diagnostics.AddError("VLAN 1 cannot be imported", zyxelclient.ErrManageVLAN1.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("device"), device)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("vlan_id"), int64(id))...)
}

func (r *VLANResource) applyAndRead(_ context.Context, plan *vlanModel, diags *diag.Diagnostics) {
	id := int(plan.VLANID.ValueInt64())
	client, err := r.registry.Get(plan.Device.ValueString())
	if err != nil {
		diags.AddError("Unknown device", err.Error())
		return
	}
	confirmed, err := client.UpdateConfig(func(config []byte) ([]byte, error) {
		return zyxelclient.EnsureVlan(config, id, plan.Name.ValueString())
	})
	if err != nil {
		diags.AddError("Failed to write switch configuration", err.Error())
		return
	}
	v, ok := zyxelclient.GetVlan(confirmed, id)
	if !ok {
		diags.AddError("VLAN did not take effect", fmt.Sprintf("Wrote vlan %d but it was not present when reading the configuration back.", id))
		return
	}
	plan.ID = types.StringValue(fmt.Sprintf("%s:%d", plan.Device.ValueString(), id))
	plan.Name = types.StringValue(v.Name)
}
